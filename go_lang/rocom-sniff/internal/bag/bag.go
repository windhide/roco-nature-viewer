// Package bag 解析背包里的蛋:背包分页(ZONE_GET_BAG_ITEM_INFO_BY_PAGE_RSP)与孵蛋状态
// (ZONE_GET_ALL_HATCH_STATUS_RSP 等)。游戏 proto schema 未知,字段号经抓包比对确定。
package bag

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"rocomsniff/internal/pbwire"
)

// Hatch 是一个孵蛋位(进行中的蛋)。
type Hatch struct {
	Egg   Egg
	EndAt time.Time
	Done  bool
}

// Egg 是一颗蛋(背包物品维度)。
type Egg struct {
	ConfigID  uint64   // 物品配置号(Item_107240 → 107240)
	Name      string   // 展示名(由上层图鉴补全)
	Count     uint64   // 背包内数量
	Slots     []uint64 // 花纹槽(孵蛋组别提示)
	Total     uint64   // 分页总数(仅解析分页时填写)
	Page      uint64
	Raw       *pbwire.Msg
}

// Key 返回去重键:配置号 + 槽位签名(同配置不同花纹视为不同蛋)。
func (e Egg) Key() string {
	return fmt.Sprintf("%d|%s", e.ConfigID, slotSig(e.Slots))
}

func slotSig(slots []uint64) string {
	if len(slots) == 0 {
		return "-"
	}
	parts := make([]string, len(slots))
	for i, v := range slots {
		parts[i] = strconv.FormatUint(v, 10)
	}
	return strings.Join(parts, ".")
}

// ParsePage 解析一页背包物品,挑出蛋类条目。
func ParsePage(body []byte) []Egg {
	m := pbwire.Decode(body)
	var out []Egg
	for _, it := range m.All(1) { // repeated Item
		if it.Msg == nil {
			continue
		}
		if e, ok := matchEgg(it.Msg); ok {
			out = append(out, e)
		}
	}
	return out
}

// matchEgg 判断一个物品消息是否蛋:有 egg_data 子消息或槽位花纹特征。
func matchEgg(item *pbwire.Msg) (Egg, bool) {
	var e Egg
	for _, f := range item.Fields {
		switch {
		case f.Num == 1 && f.Kind == pbwire.KVarint:
			e.ConfigID = f.Var
		case f.Num == 2 && f.Kind == pbwire.KVarint:
			e.Count = f.Var
		}
	}
	ed := findEggData(item)
	if ed == nil {
		return Egg{}, false
	}
	e.Slots = eggSlots(ed)
	e.Raw = ed
	return e, true
}

// findEggData 在物品消息里找 egg_data 子消息(常见字段号优先)。
func findEggData(item *pbwire.Msg) *pbwire.Msg {
	for _, num := range []uint64{6, 10, 5, 7, 8} {
		for _, f := range item.All(num) {
			if f.Msg != nil && looksLikeEggData(f.Msg) {
				return f.Msg
			}
		}
	}
	// 兜底:任何子消息带 3 个以上 varint 且有槽位特征
	for i := range item.Fields {
		f := &item.Fields[i]
		if f.Msg != nil && looksLikeEggData(f.Msg) {
			return f.Msg
		}
	}
	return nil
}

// looksLikeEggData: egg_data 至少含组别/进度类 varint 字段。
func looksLikeEggData(m *pbwire.Msg) bool {
	var ints int
	for i := range m.Fields {
		if m.Fields[i].Kind == pbwire.KVarint {
			ints++
		}
	}
	return ints >= 2 && len(m.Fields) <= 16
}

// eggSlots 取花纹槽字段(#1/#2/#3 之一为 packed 或重复 varint)。
func eggSlots(ed *pbwire.Msg) []uint64 {
	for _, num := range []uint64{1, 2, 3} {
		for _, f := range ed.All(num) {
			switch f.Kind {
			case pbwire.KBytes, pbwire.KText:
				if vs := pbwire.PackedVarints(f.Raw); len(vs) > 0 && len(vs) < 8 {
					return vs
				}
			case pbwire.KVarint:
				return []uint64{f.Var}
			}
		}
	}
	return nil
}

// SortedFields 返回消息字段的调试摘要 "#1=3 #2=abc"。
func SortedFields(m *pbwire.Msg) string {
	parts := make([]string, 0, len(m.Fields))
	for i := range m.Fields {
		f := &m.Fields[i]
		switch f.Kind {
		case pbwire.KVarint:
			parts = append(parts, fmt.Sprintf("#%d=%d", f.Num, f.Var))
		case pbwire.KText:
			parts = append(parts, fmt.Sprintf("#%d=%q", f.Num, f.Text))
		case pbwire.KFixed32, pbwire.KFixed64:
			parts = append(parts, fmt.Sprintf("#%d=0x%x", f.Num, f.Var))
		default:
			parts = append(parts, fmt.Sprintf("#%d=bytes(%d)", f.Num, len(f.Raw)))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, " ")
}

// Round 聚合一次全量拉取的背包分页,收齐 total 页后产出完整蛋列表。
type Round struct {
	total uint64
	pages map[uint64][]Egg
}

// NewRound 创建分页聚合;total 来自 PageInfo,未知传 0(按连续空页截断)。
func NewRound(total uint64) *Round {
	return &Round{total: total, pages: map[uint64][]Egg{}}
}

// AddPage 登记一页解析结果。
func (r *Round) AddPage(page uint64, eggs []Egg) {
	if r.pages == nil {
		r.pages = map[uint64][]Egg{}
	}
	r.pages[page] = eggs
}

// Complete 判断是否已收齐。
func (r *Round) Complete() bool {
	if r.total == 0 {
		return false
	}
	return uint64(len(r.pages)) >= r.total
}

// Collect 汇总所有页(按页序),展平蛋列表。
func (r *Round) Collect() []Egg {
	pages := make([]uint64, 0, len(r.pages))
	for p := range r.pages {
		pages = append(pages, p)
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i] < pages[j] })
	var out []Egg
	for _, p := range pages {
		out = append(out, r.pages[p]...)
	}
	return out
}

// PageInfo 从分页响应取 (total_pages, page_index)。
func PageInfo(body []byte) (uint64, uint64) {
	m := pbwire.Decode(body)
	total, _ := m.U64(2)
	page, _ := m.U64(3)
	return total, page
}

// ParseHatches 解析孵蛋状态响应。按内容特征在三种已知布局间择优:
// 总数字段、egg_data 列表、槽位数组。
func ParseHatches(body []byte) []Egg {
	if eggs := parseHatchesByEggData(body); len(eggs) > 0 {
		return eggs
	}
	if eggs := parseHatchesByTotal(body); len(eggs) > 0 {
		return eggs
	}
	return parseHatchesBySlots(body)
}

// parseHatchesByTotal: 顶层 #1=总数,#2=repeated 蛋。
func parseHatchesByTotal(body []byte) []Egg {
	m := pbwire.Decode(body)
	total, ok := m.U64(1)
	if !ok || total == 0 || total > 200 {
		return nil
	}
	var out []Egg
	for _, f := range m.All(2) {
		if f.Msg == nil {
			continue
		}
		if e, ok := buildEgg(f.Msg); ok {
			out = append(out, e)
		}
	}
	if uint64(len(out)) != total {
		return nil
	}
	return out
}

// parseHatchesByEggData: 顶层就是 repeated egg_data(带组别字段)。
func parseHatchesByEggData(body []byte) []Egg {
	m := pbwire.Decode(body)
	var out []Egg
	for i := range m.Fields {
		f := &m.Fields[i]
		if f.Msg == nil {
			continue
		}
		if e, ok := buildEgg(f.Msg); ok {
			out = append(out, e)
		}
	}
	return out
}

// parseHatchesBySlots: 槽位结构,每个槽 = {idx, egg_data…}。
func parseHatchesBySlots(body []byte) []Egg {
	m := pbwire.Decode(body)
	var out []Egg
	for i := range m.Fields {
		f := &m.Fields[i]
		if f.Msg == nil {
			continue
		}
		for j := range f.Msg.Fields {
			sf := &f.Msg.Fields[j]
			if sf.Msg == nil {
				continue
			}
			if e, ok := buildEgg(sf.Msg); ok {
				out = append(out, e)
			}
		}
	}
	return out
}

// buildEgg 从孵蛋条目消息构造 Egg(配置号/槽位)。
func buildEgg(m *pbwire.Msg) (Egg, bool) {
	var e Egg
	sawInt := 0
	for i := range m.Fields {
		f := &m.Fields[i]
		switch f.Kind {
		case pbwire.KVarint:
			sawInt++
			switch f.Num {
			case 1:
				e.ConfigID = f.Var
			case 2:
				e.Count = f.Var
			}
		}
	}
	if e.ConfigID == 0 {
		// 有些布局配置号在别的字段号,取第一个大 varint
		for i := range m.Fields {
			if m.Fields[i].Kind == pbwire.KVarint && m.Fields[i].Var > 1000 {
				e.ConfigID = m.Fields[i].Var
				break
			}
		}
	}
	if e.ConfigID == 0 || sawInt < 2 {
		return Egg{}, false
	}
	if len(e.Slots) == 0 {
		e.Slots = eggSlots(m)
	}
	e.Raw = m
	return e, true
}
