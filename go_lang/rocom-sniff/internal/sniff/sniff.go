// Package sniff 组合 capture 引擎与各解析器,维护按账号划分的世界状态,
// 产出 WorldView 快照供 UI 消费;并实现 capture.KeyStore 以持久化会话密钥。
package sniff

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/gopacket"
	"github.com/whoisnian/rocom-parse/capture"

	"rocomsniff/internal/bag"
	"rocomsniff/internal/home"
	"rocomsniff/internal/opname"
	"rocomsniff/internal/petcard"
	"rocomsniff/internal/petinfo"
	"rocomsniff/internal/petnames"
	"rocomsniff/internal/pbwire"
	"rocomsniff/internal/vault"
)

// Msg 是一条应用层消息(capture.Message 别名)。
type Msg = capture.Message

const recentCap = 64

// Hub 是刷新广播器:Broadcast 唤醒所有订阅的 UI。
type Hub struct {
	mu   sync.Mutex
	subs map[chan struct{}]struct{}
}

// NewHub 创建广播器。
func NewHub() *Hub {
	return &Hub{subs: map[chan struct{}]struct{}{}}
}

// Subscribe 注册一个订阅通道。
func (h *Hub) Subscribe() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan struct{}, 1)
	h.subs[ch] = struct{}{}
	return ch
}

// Broadcast 通知全部订阅者(非阻塞,合并重复)。
func (h *Hub) Broadcast() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Source 包装一个原始包数据源,带名称与错误。
type Source struct {
	Name string
	src  gopacket.PacketDataSource
	err  error
}

// NewSource 创建包源包装。
func NewSource(name string, src gopacket.PacketDataSource) *Source {
	return &Source{Name: name, src: src}
}

// ReadPacketData 透传包数据。
func (s *Source) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	if s.err != nil {
		return nil, gopacket.CaptureInfo{}, s.err
	}
	return s.src.ReadPacketData()
}

// SetErr 记录包源错误(读取线程外标记)。
func (s *Source) SetErr(err error) { s.err = err }

// Account 是一个已登录账号的完整状态。
type Account struct {
	UID      uint64
	Name     string
	ConnID   string
	Home     *home.State
	Eggs     map[string]*bag.Egg
	Hatches  map[string]*bag.Hatch
	Battle   *Battle
	updated  time.Time
}

// Collector 聚合多引擎消息流,维护世界状态。
type Collector struct {
	mu      sync.Mutex
	db      *petinfo.DB
	store   *vault.Vault
	hub     *Hub
	engines []*capture.Engine

	accounts    map[string]*Account // key = uid 数字串
	connAccount map[string]string   // connID → account key
	activeUID   uint64
	activeKey   string

	stats   map[string]int64
	recent  []Msg
	keys    map[string][]byte
	rounds  map[string]*bag.Round // connID → 进行中的背包分页聚合
}

// New 创建 Collector;db/store 可为 nil(降级运行)。
func New(db *petinfo.DB, store *vault.Vault) *Collector {
	return &Collector{
		db:          db,
		store:       store,
		hub:         NewHub(),
		accounts:    map[string]*Account{},
		connAccount: map[string]string{},
		stats:       map[string]int64{},
		keys:        map[string][]byte{},
		rounds:      map[string]*bag.Round{},
	}
}

// Hub 返回刷新广播器。
func (c *Collector) Hub() *Hub { return c.hub }

// AddEngine 挂接一个 capture 引擎,后台消费其消息流。
func (c *Collector) AddEngine(e *capture.Engine) {
	c.mu.Lock()
	c.engines = append(c.engines, e)
	c.mu.Unlock()
	e.Keys = c
	go c.consume(e)
}

// AddSource 把裸包源喂给引擎处理(阻塞,调用方自行开 goroutine)。
func (c *Collector) AddSource(e *capture.Engine, src *gopacket.PacketSource) {
	e.Process(src)
}

// consume 消费引擎输出。
func (c *Collector) consume(e *capture.Engine) {
	for m := range e.Out {
		c.add(m)
		c.hub.Broadcast()
	}
}

// add 处理一条消息:归属账号、按 opcode 分发。
func (c *Collector) add(m Msg) {
	c.mu.Lock()
	c.bumpStatLocked("msg")
	c.accountOf(m)
	c.recent = append(c.recent, m)
	if len(c.recent) > recentCap {
		c.recent = c.recent[len(c.recent)-recentCap:]
	}
	c.mu.Unlock()

	switch m.Opcode {
	case opname.OpZoneLoginRsp:
		c.collectAccount(m)
	case opname.OpZoneGetPetInfoByPageRsp:
		c.ingestPets(m)
	case opname.OpZoneGetBagItemInfoByPageRsp:
		c.ingestBag(m)
	case opname.OpZoneGetAllHatchStatusRsp, opname.OpZoneCrackEggRsp,
		opname.OpZoneStopHatchRsp, opname.OpZoneSceneEndThrowRsp:
		c.ingestHatch(m)
	case opname.OpZonePlayerSyncNotify:
		if body := m.AppBody; len(body) > 0 {
			st, uid := home.ParseSnapshot(body)
			c.mu.Lock()
			if acc := c.activeAccountLocked(); acc != nil {
				acc.Home = st
				if uid != 0 {
					acc.Home.SetMyUID(uid)
					c.activeUID = uid
				}
				acc.updated = time.Now()
			}
			c.mu.Unlock()
		}
	case opname.OpZoneScenePlayActsNotify, opname.OpZoneScenePlayActsBatchNotify:
		if body := m.AppBody; len(body) > 0 {
			c.mu.Lock()
			if acc := c.activeAccountLocked(); acc != nil {
				acc.Home.ApplyActs(body)
				acc.updated = time.Now()
			}
			c.mu.Unlock()
		}
	case opname.OpZoneBattleFinishNotify:
		c.ingestBattle(m)
	}
	c.saveVaultDirty()
}

// accountOf 归属消息到账号(按会话;未知会话挂到活跃账号)。
func (c *Collector) accountOf(m Msg) *Account {
	if key, ok := c.connAccount[m.Session]; ok {
		return c.accounts[key]
	}
	acc := c.activeAccountLocked()
	if acc != nil {
		c.connAccount[m.Session] = accKey(acc.UID)
		acc.ConnID = m.Session
	}
	return acc
}

// activeAccountLocked 返回活跃账号(无则 lazily 创建)。
func (c *Collector) activeAccountLocked() *Account {
	if c.activeKey != "" {
		return c.accounts[c.activeKey]
	}
	acc := &Account{
		Home:    home.NewState(),
		Eggs:    map[string]*bag.Egg{},
		Hatches: map[string]*bag.Hatch{},
		updated: time.Now(),
	}
	c.activeKey = accKey(acc.UID)
	c.accounts[c.activeKey] = acc
	return acc
}

func accKey(uid uint64) string { return fmt.Sprintf("uid:%d", uid) }

// collectAccount 解析登录响应,建立/绑定账号。
func (c *Collector) collectAccount(m Msg) {
	uid, name := parseLogin(m.AppBody)
	c.mu.Lock()
	defer c.mu.Unlock()
	if uid == 0 {
		return
	}
	key := accKey(uid)
	acc, ok := c.accounts[key]
	if !ok {
		acc = &Account{
			Home:    home.NewState(),
			Eggs:    map[string]*bag.Egg{},
			Hatches: map[string]*bag.Hatch{},
		}
		c.accounts[key] = acc
	}
	acc.UID = uid
	if name != "" {
		acc.Name = name
	}
	acc.ConnID = m.Session
	acc.updated = time.Now()
	c.connAccount[m.Session] = key
	c.activeUID = uid
	c.activeKey = key
	c.bumpStatLocked("login")
	if c.store != nil {
		c.store.Touch(fmt.Sprint(uid), name)
	}
}

// singleAccountKey 当前活跃账号 key。
func (c *Collector) singleAccountKey() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.activeKey
}

// parseLogin 从 ZONE_LOGIN_RSP 提取 (uid, 名称)。
func parseLogin(body []byte) (uint64, string) {
	m := pbwire.Decode(body)
	uid, _ := m.U64(1)
	var name string
	if f := m.Get(2); f != nil && f.Kind == pbwire.KText {
		name = strings.TrimSpace(f.Text)
	}
	return uid, name
}

// UID 当前活跃账号 UID。
func (c *Collector) UID() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.activeUID
}

// SelfActor 当前账号在场景中的 Actor。
func (c *Collector) SelfActor() (home.Actor, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	acc := c.activeAccountLocked()
	if acc == nil || acc.Home == nil {
		return home.Actor{}, false
	}
	v := acc.Home.View()
	for _, a := range v.Actors {
		if a.UID == v.MyUID {
			return a, true
		}
	}
	return home.Actor{}, false
}

// ingestPets 全量精灵分页入库。
func (c *Collector) ingestPets(m Msg) {
	cards := petcard.ParsePage(m.AppBody)
	if len(cards) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	acc := c.activeAccountLocked()
	if acc == nil {
		return
	}
	c.bumpStatLocked("pets")
	acc.updated = time.Now()
}

// ingestBag 背包蛋分页聚合。
func (c *Collector) ingestBag(m Msg) {
	eggs := bag.ParsePage(m.AppBody)
	if len(eggs) == 0 {
		return
	}
	total, page := bag.PageInfo(m.AppBody)
	c.mu.Lock()
	defer c.mu.Unlock()
	round := c.rounds[m.Session]
	if round == nil {
		round = bag.NewRound(total)
		c.rounds[m.Session] = round
	}
	round.AddPage(page, eggs)
	if !round.Complete() {
		return
	}
	all := round.Collect()
	delete(c.rounds, m.Session)
	acc := c.activeAccountLocked()
	if acc == nil {
		return
	}
	c.mergeEggs(acc, all)
	c.bumpStatLocked("bag")
	acc.updated = time.Now()
}

// ingestHatch 孵蛋状态。
func (c *Collector) ingestHatch(m Msg) {
	eggs := bag.ParseHatches(m.AppBody)
	if len(eggs) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	acc := c.activeAccountLocked()
	if acc == nil {
		return
	}
	c.mergeHatches(acc, eggs)
	c.updateHatchDeadlines(m.AppBody, acc)
	c.bumpStatLocked("hatch")
	acc.updated = time.Now()
}

// mergeEggs 合并蛋列表进账号状态。
func (c *Collector) mergeEggs(acc *Account, eggs []bag.Egg) {
	for i := range eggs {
		e := eggs[i]
		cp := e
		acc.Eggs[e.Key()] = &cp
		c.fillEggByConfigID(&cp)
	}
}

// mergeHatches 合并孵蛋位。
func (c *Collector) mergeHatches(acc *Account, eggs []bag.Egg) {
	for i := range eggs {
		e := eggs[i]
		cp := e
		h := acc.Hatches[e.Key()]
		if h == nil {
			h = &bag.Hatch{}
			acc.Hatches[e.Key()] = h
		}
		h.Egg = cp
		c.fillEggByConfigID(&cp)
	}
}

// updateHatchDeadlines 从孵蛋消息提取截止时间字段。
func (c *Collector) updateHatchDeadlines(body []byte, acc *Account) {
	m := pbwire.Decode(body)
	sec, _ := m.U64(4)
	if sec == 0 {
		return
	}
	end := time.Unix(int64(sec), 0)
	for _, h := range acc.Hatches {
		if h.EndAt.IsZero() || h.EndAt.Before(time.Now()) {
			h.EndAt = end
		}
	}
}

// fillEggByConfigID 用图鉴/轻量表补蛋名。
func (c *Collector) fillEggByConfigID(e *bag.Egg) {
	c.fillEggByEggDataID(e)
	if id := uint32(e.ConfigID); id > 0 {
		if eg, ok := c.db.EggOf(id); ok && eg != nil {
			if e.Name == "" {
				e.Name = eg.Name
			}
			return
		}
		if n, ok := petnames.Eggs[id]; ok && e.Name == "" {
			e.Name = n
			return
		}
	}
}

// fillEggByEggDataID 由蛋数据(槽位/组别)推断名称。
func (c *Collector) fillEggByEggDataID(e *bag.Egg) {
	if e.Name != "" {
		return
	}
	if len(e.Slots) > 0 {
		e.Name = standardEggName(uint32(e.Slots[0]))
	}
}

// ResolveEggName 展示名。
func (c *Collector) ResolveEggName(e bag.Egg) string {
	if e.Name != "" {
		return e.Name
	}
	return fmt.Sprintf("蛋#%d", e.ConfigID)
}

// recentMsgs 最近 n 条消息(拷贝)。
func (c *Collector) recentMsgs(n int) []Msg {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.recent) > n {
		start := len(c.recent) - n
		return append([]Msg{}, c.recent[start:]...)
	}
	return append([]Msg{}, c.recent...)
}

// bumpStatLocked 计数(持锁调用)。
func (c *Collector) bumpStatLocked(k string) { c.stats[k]++ }

// SaveKey 实现 capture.KeyStore:落盘会话密钥。
func (c *Collector) SaveKey(connID string, key []byte) {
	c.mu.Lock()
	c.keys[connID] = append([]byte{}, key...)
	c.bumpStatLocked("keys")
	c.mu.Unlock()
	if c.store != nil {
		c.saveVaultDirty()
	}
}

// LoadKey 实现 capture.KeyStore:恢复会话密钥。
func (c *Collector) LoadKey(connID string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.keys[connID]
	return k, ok
}

// splitSession 拆 "server|client" 会话串。
func splitSession(connID string) (server, client string) {
	server, client, _ = strings.Cut(connID, "|")
	return server, client
}

// saveVaultDirty 异步落盘账号库。
func (c *Collector) saveVaultDirty() {
	if c.store != nil {
		_ = c.store.SaveDirty()
	}
}

// DebugSummary 消息的调试摘要(操作码 + 方向 + body 大小)。
func DebugSummary(m *Msg) string {
	return fmt.Sprintf("%s %s body=%dB session=%s",
		opname.Lookup(m.Opcode), m.Direction, len(m.AppBody), m.Session)
}

// RemoteOf 会话串里的对端(服务器)地址。
func RemoteOf(m *Msg) string {
	server, _ := splitSession(m.Session)
	return server
}

// ingestBattle 处理战斗结束通知。
func (c *Collector) ingestBattle(m Msg) {
	mt := pbwire.Decode(m.AppBody)
	c.mu.Lock()
	defer c.mu.Unlock()
	acc := c.activeAccountLocked()
	if acc == nil {
		return
	}
	b := acc.Battle
	if b == nil {
		b = &Battle{}
		acc.Battle = b
	}
	b.PVP = battleIsPVP(mt)
	b.Turn, _ = mt.U64(3)
	units := battleUnits(mt)
	fillUnitNames(units, sceneActs(m.AppBody))
	if len(units) > 0 {
		b.Units = units
		b.Teams = battleTeams(units)
		if players := battlePlayers(mt); len(players) >= 2 {
			b.MyUID, b.EnemyUID = players[0], players[1]
		}
	}
	b.Finished = true
	acc.updated = time.Now()
	c.bumpStatLocked("battle")
}

// Engine 多引擎访问(调试)。
func (c *Collector) Engine() *capture.Engine {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.engines) == 0 {
		return nil
	}
	return c.engines[0]
}
