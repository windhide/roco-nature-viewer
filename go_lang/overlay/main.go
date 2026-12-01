//go:build windows

// main.go rocom-overlay 入口:抓包 → 世界状态 → 透明置顶窗渲染。
package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/whoisnian/rocom-parse/capture"

	"rocomsniff/internal/opname"
	"rocomsniff/internal/petinfo"
	"rocomsniff/internal/petnames"
	"rocomsniff/internal/pump"
	"rocomsniff/internal/sniff"
	"rocomsniff/internal/vault"
)

func main() {
	setupLog()
	st := loadSettings()
	if !SingleInstanceOK() {
		log.Printf("已有实例在运行,退出")
		return
	}
	if err := loadBloodIcons(); err != nil {
		log.Printf("血条图标加载失败(仅文本显示): %v", err)
	}

	db, err := petinfo.LoadEmbedded()
	if err != nil {
		log.Printf("图鉴数据加载失败: %v", err)
	}
	store := vault.New(ExePath("vault.json"))
	if err := store.Ensure(); err != nil {
		log.Printf("账号库初始化失败: %v", err)
	}

	dumper := startDebugDump(st)
	col := sniff.New(db, store)
	app = &appState{
		col:    col,
		st:     st,
		dumper: dumper,
		w:      460,
		h:      520,
		pvpKeys: map[string]bool{},
	}

	stop := make(chan struct{})
	go startCapture(col, st, stop)
	go debugLoop(col, dumper, stop)

	if err := runWindow(app); err != nil {
		fatalWindow(err.Error())
	}
	close(stop)
	dumper.Close()
}

// ExePath 拼出 exe 目录下路径。
func ExePath(name string) string {
	return exeDir() + string(os.PathSeparator) + name
}

// setupLog 日志写到 exe 目录 overlay.log 与 stdout。
func setupLog() {
	f, err := os.OpenFile(ExePath("overlay.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	log.SetFlags(log.LstdFlags | log.Lshortfile)
}

// startCapture 建引擎、打开包源并驱动 Collector(阻塞)。
func startCapture(col *sniff.Collector, st *Settings, stop <-chan struct{}) {
	eng := capture.NewEngine(st.Port)
	col.AddEngine(eng)
	for {
		src, closer, err := pump.Live(st.Device, st.Port)
		if err != nil {
			log.Printf("抓包源打开失败(3s 后重试): %v", err)
			select {
			case <-stop:
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}
		log.Printf("抓包开始: port=%d device=%s", st.Port, deviceName(st.Device))
		go func() {
			<-stop
			if closer != nil {
				closer.Close()
			}
		}()
		eng.Process(src)
		log.Printf("抓包源结束,重试")
		select {
		case <-stop:
			return
		case <-time.After(1 * time.Second):
		}
	}
}

func deviceName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "(自动)"
	}
	return name
}

// wakeCollect 触发一次采集与渲染。
func wakeCollect(a *appState) {
	if a == nil {
		return
	}
	collect(a)
}

// collect 拉取世界快照,生成行并渲染;空闲超时隐藏。
func collect(a *appState) {
	w := a.col.WorldView()
	rows := rowsFromWorld(w)
	a.mu.Lock()
	changed := rowsChanged(a.rows, rows)
	a.rows = rows
	if changed && len(rows) > 0 {
		a.lastAct = time.Now()
	}
	a.mu.Unlock()
	if a.dumper != nil {
		a.dumper.OnRows(rowTexts(rows))
	}
	// 空闲隐藏
	if st := a.st.DisplaySecs; st > 0 && changed {
		a.mu.Lock()
		idle := time.Since(a.lastAct) > time.Duration(st)*time.Second
		a.mu.Unlock()
		if idle && windowVisible() {
			stopDisplay()
		} else if !idle && !windowVisible() {
			resumeDisplay()
		}
	}
	renderFrame(a)
}

// rowsChanged 判断行集合是否变化。
func rowsChanged(a, b []row) bool {
	if len(a) != len(b) {
		return true
	}
	for i := range a {
		if a[i] != b[i] {
			return true
		}
	}
	return false
}

func rowTexts(rows []row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.text
	}
	return out
}

// rowsFromWorld 把世界快照转成展示行。
func rowsFromWorld(w *sniff.World) []row {
	var rows []row

	// 顶部:状态摘要
	rows = append(rows, row{
		text: fmt.Sprintf("消息 %d  蛋 %d  孵化 %d  场景 %d人",
			w.Stats["msg"], len(w.Eggs), len(w.Hatches), w.Home.Count),
		big: true,
	})
	for _, n := range w.Notes {
		rows = append(rows, row{text: n})
	}

	// 战斗(PVP 优先)
	if w.Battle != nil {
		rows = append(rows, battleRows(w.Battle)...)
	}

	// 敌方精灵详情(观战/血条)
	rows = append(rows, petRows(w)...)

	// 孵化位
	for _, h := range w.Hatches {
		t := "已可孵化"
		if !h.Done && h.Remain > 0 {
			t = "剩余 " + relTime(h.Remain)
		}
		rows = append(rows, row{text: fmt.Sprintf("孵: %s %s", h.Name, t)})
	}

	// 背包蛋
	for _, e := range w.Eggs {
		rows = append(rows, row{text: fmt.Sprintf("蛋: %s x%d %s", e.Name, e.Count, e.Size)})
	}

	// 场景玩家
	if w.Home.Count > 0 {
		rows = append(rows, row{text: fmt.Sprintf("— 场景 %d 人 —", w.Home.Count)})
		for _, ac := range w.Home.Actors {
			name := ac.Name
			if name == "" {
				name = strconv.FormatUint(ac.UID, 10)
			}
			rows = append(rows, row{text: fmt.Sprintf("  %s", name)})
		}
	}

	// 最近消息
	if len(w.Recent) > 0 {
		last := w.Recent[len(w.Recent)-1]
		rows = append(rows, row{text: "最近: " + sniff.DebugSummary(&last)})
	}
	return rows
}

// battleRows 战斗行。
func battleRows(b *sniff.BattleView) []row {
	var rows []row
	tag := "战斗"
	if b.PVP {
		tag = "PVP战斗"
	}
	rows = append(rows, row{text: fmt.Sprintf("— %s 回合%d —", tag, b.Turn), big: true})
	for i := range b.Units {
		u := &b.Units[i]
		side := "我方"
		if u.Side == 1 {
			side = "敌方"
		}
		rows = append(rows, row{
			text: fmt.Sprintf("%s %s Lv%d %s/%s %d%%",
				side, petUnitName(u), u.Level, trimNum(u.HP), trimNum(u.MaxHP), pctOf(u.HP, u.MaxHP)),
			icon:  bloodIconIndex(pctOf(u.HP, u.MaxHP)),
			shiny: u.Shiny,
		})
	}
	return rows
}

// petUnitName 单位显示名。
func petUnitName(u *sniff.Unit) string {
	if u.Name != "" {
		return u.Name
	}
	if u.RealName != "" {
		return u.RealName
	}
	if n, ok := petnames.Table[u.Species]; ok {
		return n
	}
	return strconv.FormatUint(uint64(u.Species), 10)
}

// petRows 场景中敌方/他人精灵信息(带图鉴属性)。
func petRows(w *sniff.World) []row {
	var rows []row
	for i := range w.Home.Actors {
		ac := &w.Home.Actors[i]
		if ac.Species == 0 {
			continue
		}
		line := petName(ac.Species, ac.Name)
		if p, ok := petDB().AvatarOfSpecies(ac.Species); ok && p != nil {
			line += fmt.Sprintf(" 属性:%s 组:%s", p.Elem, p.EggGroup)
		}
		if ac.Level > 0 {
			line += fmt.Sprintf(" Lv%d", ac.Level)
		}
		rows = append(rows, row{text: line, shiny: ac.Shiny})
	}
	return rows
}

// petName 精灵显示名。
func petName(species uint32, fallback string) string {
	if fallback != "" {
		return fallback
	}
	if n, ok := petnames.Table[species]; ok {
		return n
	}
	return "#" + strconv.FormatUint(uint64(species), 10)
}

// petDB 惰性图鉴句柄(渲染线程只读)。
var (
	dbOnce sync.Once
	dbRef  *petinfo.DB
)

func petDB() *petinfo.DB {
	dbOnce.Do(func() {
		if d, err := petinfo.LoadEmbedded(); err == nil {
			dbRef = d
		}
	})
	return dbRef
}

// appendPetInfo 把图鉴信息并入一行。
func appendPetInfo(line string, species uint32) string {
	if db := petDB(); db != nil {
		if p, ok := db.AvatarOfSpecies(species); ok && p != nil {
			line += fmt.Sprintf(" [%s/%s]", p.Elem, p.Stage)
		}
	}
	return line
}

// petInfoLines 一只精灵卡的多行详情(种族/性格/资质)。
func petInfoLines(c petcard0) []string {
	var out []string
	head := c.nick
	if head == "" {
		head = petName(c.species, "")
	}
	out = append(out, fmt.Sprintf("%s Lv%d %s", head, c.level, elemOf(c.elemID)))
	if c.nature != "" {
		out = append(out, "性格: "+c.nature)
	}
	if len(c.talent) > 0 {
		out = append(out, "资质: "+intsJoined(c.talent))
	}
	return out
}

// petcard0 展示用的精灵卡字段(petcard.Card 的最小投影)。
type petcard0 struct {
	nick    string
	species uint32
	level   uint32
	nature  string
	talent  []uint64
	elemID  uint64
}

// intsJoined 数字列表拼接。
func intsJoined(xs []uint64) string {
	parts := make([]string, len(xs))
	for i, v := range xs {
		parts[i] = strconv.FormatUint(v, 10)
	}
	return strings.Join(parts, " ")
}

// wrapSegs 把一行切分成限宽多行(按显示宽度)。
func wrapSegs(s string, width int) []string {
	if len(s) <= width {
		return []string{s}
	}
	var out []string
	for len(s) > width {
		out = append(out, s[:width])
		s = s[width:]
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

// wrapSkillSegs 技能列表限宽换行。
func wrapSkillSegs(skills []string, width int) []string {
	return wrapSegs(strings.Join(skills, " "), width)
}

// pvpLines PVP 观战行。
func pvpLines(units []row) []row {
	out := make([]row, len(units))
	copy(out, units)
	return out
}

// idlePlaceholder 空闲占位行。
func idlePlaceholder() []row {
	return []row{{text: "等待游戏流量…(需要 Npcap + 游戏内重新登录)"}}
}

// snapshotCard 当前敌人卡片行集。
func snapshotCard(w *sniff.World) []row {
	if w.Battle == nil {
		return nil
	}
	return battleRows(w.Battle)
}

// relTime 时长显示。
func relTime(d time.Duration) string {
	d = d.Round(time.Minute)
	h := int(d / time.Hour)
	m := int(d % time.Hour / time.Minute)
	if h > 0 {
		return fmt.Sprintf("%dh%02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// learnMyActor 学习自己 UID 并应用观战过滤。
func learnMyActor(w *sniff.World) uint64 {
	return w.Active
}

// currentActor 当前自己 Actor(简化:场景中 Active UID)。
func currentActor(w *sniff.World) (uid uint64, ok bool) {
	if w.Active != 0 && w.Home.Count > 0 {
		return w.Active, true
	}
	return 0, false
}

// pickEnemyUnit 挑选敌人单位(血量最低的敌方单位)。
func pickEnemyUnit(b *sniff.BattleView) *sniff.Unit {
	var enemy *sniff.Unit
	for i := range b.Units {
		u := &b.Units[i]
		if u.Side == 1 && (enemy == nil || u.HP < enemy.HP) {
			enemy = u
		}
	}
	return enemy
}

// realNameFromEvents 从事件流确认真实种族名。
func realNameFromEvents(species uint32) string {
	return petName(species, "")
}

// applyShinyFromEvents 闪光标记应用。
func applyShinyFromEvents(r *row, shiny bool) {
	if shiny {
		r.shiny = true
		r.text = drawShinyIcon(r.text, true)
	}
}

// carryFullInfo 拼接完整信息行。
func carryFullInfo(base string, extras ...string) string {
	return strings.TrimRight(base+" "+strings.Join(extras, " "), " ")
}

// noteRealPet 记录真实精灵(观战缓存)。
func noteRealPet(a *appState, key string) {
	a.mu.Lock()
	a.pvpKeys[key] = true
	a.mu.Unlock()
}

// cachedRealPetName 观战缓存名。
func cachedRealPetName(a *appState, key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pvpKeys[key] {
		return key
	}
	return ""
}

// toggleVisible 托盘菜单:显示/隐藏。
func toggleVisible() {
	app.mu.Lock()
	vis := app.visible
	app.mu.Unlock()
	if vis {
		stopDisplay()
	} else {
		resumeDisplay()
	}
}

// toggleSpectate 托盘菜单:观战模式。
func toggleSpectate() {
	setSpectating(!spectating())
}

// trace 调试日志(条件开)。
func trace(format string, args ...any) {
	if app != nil && app.st.Dump {
		log.Printf("[trace] "+format, args...)
	}
}

// opName 操作码可读名。
func opName(op uint16) string { return opname.Lookup(op) }

// renderFrame 按当前 rows 渲染一帧。
func renderFrame(a *appState) {
	a.renderMu.Lock()
	defer a.renderMu.Unlock()
	a.mu.Lock()
	rows := append([]row{}, a.rows...)
	a.mu.Unlock()
	if len(rows) == 0 {
		rows = idlePlaceholder()
	}
	// 清屏(全透明)
	fillBits(a, 0)
	y := int32(8)
	for i := range rows {
		font := a.fontText
		if rows[i].big {
			font = a.fontBig
		}
		text := rows[i].text
		if rows[i].shiny {
			text = drawShinyIcon(text, true)
		}
		x := int32(8)
		if rows[i].icon > 0 && bloodIconSize() > 0 {
			drawIcon(a, rows[i].icon, x, y+2)
			x += int32(bloodIconSize()) + 6
		}
		drawTextTo(a, text, x, y, font)
		y += int32(lineHeight(rows[i].big))
	}
	composeAndBlit(a)
}

// lineHeight 行高。
func lineHeight(big bool) int {
	if big {
		return 34
	}
	return 26
}

// fillBits 清空 DIB。
func fillBits(a *appState, v byte) {
	if len(a.bits) == 0 {
		return
	}
	for i := range a.bits {
		a.bits[i] = v
	}
}
