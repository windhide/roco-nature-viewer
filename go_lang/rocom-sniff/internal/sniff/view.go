// view.go 对外快照:WorldView 及各子视图(供 overlay 渲染)。
package sniff

import (
	"fmt"
	"sort"
	"time"

	"rocomsniff/internal/home"
)

// EggView 是一颗蛋的展示条目。
type EggView struct {
	ConfigID uint64
	Name     string
	Count    uint64
	Slots    []uint64
	Size     string
}

// HatchView 是一个孵蛋位的展示条目。
type HatchView struct {
	ConfigID uint64
	Name     string
	EndAt    time.Time
	Done     bool
	Remain   time.Duration
}

// BattleView 是战斗的展示快照。
type BattleView struct {
	PVP      bool
	Turn     uint64
	MyUID    uint64
	EnemyUID uint64
	Units    []Unit
}

// AccountView 是账号的展示快照。
type AccountView struct {
	UID     uint64
	Name    string
	ConnID  string
	Updated time.Time
}

// World 是 Collector 的全量只读快照。
type World struct {
	Accounts []AccountView
	Active   uint64
	Home     HomeInfo
	Eggs     []EggView
	Hatches  []HatchView
	Battle   *BattleView
	Recent   []Msg
	Stats    map[string]int64
	Notes    []string
	Updated  time.Time
}

// HomeInfo 是场景视图(带空场提示)。
type HomeInfo struct {
	MyUID  uint64
	Count  int
	Actors []home.Actor
	Note   string
}

// WorldView 生成当前世界快照(浅拷贝,调用方可安全读取)。
func (c *Collector) WorldView() *World {
	c.mu.Lock()
	defer c.mu.Unlock()
	w := &World{
		Active:  c.activeUID,
		Stats:   map[string]int64{},
		Updated: time.Now(),
	}
	for k, v := range c.stats {
		w.Stats[k] = v
	}
	acc := c.activeAccountLocked()
	if acc == nil {
		w.Notes = append(w.Notes, c.homeEmptyNote())
		w.Recent = c.recentMsgs(8)
		return w
	}
	w.Home = c.homeView(acc)
	w.Eggs = c.eggsView(acc)
	w.Hatches = c.hatchesView(acc)
	if acc.Battle != nil && !acc.Battle.Finished {
		bv := &BattleView{
			PVP:      acc.Battle.PVP,
			Turn:     acc.Battle.Turn,
			MyUID:    acc.Battle.MyUID,
			EnemyUID: acc.Battle.EnemyUID,
			Units:    append([]Unit{}, acc.Battle.Units...),
		}
		w.Battle = bv
	}
	for _, a := range c.accounts {
		w.Accounts = append(w.Accounts, AccountView{
			UID:     a.UID,
			Name:    a.Name,
			ConnID:  a.ConnID,
			Updated: a.updated,
		})
	}
	sort.Slice(w.Accounts, func(i, j int) bool { return w.Accounts[i].UID < w.Accounts[j].UID })
	w.Recent = c.recentMsgs(8)
	return w
}

// homeView 生成场景视图。
func (c *Collector) homeView(acc *Account) HomeInfo {
	v := acc.Home.View()
	hv := HomeInfo{
		MyUID:  v.MyUID,
		Count:  v.Count,
		Actors: v.Actors,
	}
	if v.Empty() {
		hv.Note = c.homeEmptyNote()
	}
	return hv
}

// eggsView 生成蛋列表视图(按配置号排序)。
func (c *Collector) eggsView(acc *Account) []EggView {
	var out []EggView
	for _, e := range acc.Eggs {
		out = append(out, EggView{
			ConfigID: e.ConfigID,
			Name:     c.ResolveEggName(*e),
			Count:    e.Count,
			Slots:    e.Slots,
			Size:     eggSizeOf(e.Slots),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ConfigID < out[j].ConfigID })
	return out
}

// hatchesView 生成孵蛋位视图(按结束时间排序,进行中的在前)。
func (c *Collector) hatchesView(acc *Account) []HatchView {
	now := time.Now()
	var out []HatchView
	for _, h := range acc.Hatches {
		out = append(out, HatchView{
			ConfigID: h.Egg.ConfigID,
			Name:     c.ResolveEggName(h.Egg),
			EndAt:    h.EndAt,
			Done:     h.Done || now.After(h.EndAt),
			Remain:   h.EndAt.Sub(now),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Done != out[j].Done {
			return !out[i].Done
		}
		return out[i].EndAt.Before(out[j].EndAt)
	})
	return out
}

// homeEmptyNote 空场景时的提示文案。
func (c *Collector) homeEmptyNote() string {
	if c.stats["msg"] == 0 {
		return "尚未捕获到游戏流量(需在游戏内重新登录以建立会话密钥)"
	}
	return "等待场景同步…"
}

// eggSizeOf 由花纹槽数推断蛋规格显示。
func eggSizeOf(slots []uint64) string {
	switch len(slots) {
	case 0:
		return ""
	case 1:
		return "1花纹"
	case 2:
		return "2花纹"
	default:
		return fmt.Sprintf("%d花纹", len(slots))
	}
}

// eggHatchOf 蛋的标准孵化时长(未知返回 0)。
func eggHatchOf(configID uint64) time.Duration {
	// 官方常规孵化周期 8 小时;特殊蛋由服务端 deadline 字段覆盖
	return 8 * time.Hour
}

// standardEggName 由种族名拼标准蛋名。
func standardEggName(species uint32) string {
	if n := debugPetName(species); n != "" {
		return n + "的蛋"
	}
	return fmt.Sprintf("%d号蛋", species)
}

// variantEgg 异色/变异蛋名。
func variantEgg(base string) string {
	return base + "(异色)"
}
