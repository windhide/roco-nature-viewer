// Package petcard 解析精灵卡片数据(ZONE_GET_PET_INFO_BY_PAGE_RSP / 单只精灵数据)。
package petcard

import (
	"fmt"
	"strings"

	"rocomsniff/internal/nature"
	"rocomsniff/internal/pbwire"
)

// Card 是一只精灵的解析结果。
type Card struct {
	UID       uint64   // 精灵实例 ID
	Species   uint32   // 种族号(图标编号)
	Nick      string   // 昵称(空则用种族名)
	Level     uint32
	Exp       uint64
	Shiny     bool
	Nature    string   // 性格名
	Talent    []uint64 // 资质(攻击/防御/魔攻/魔抗/速度)
	Skills    []uint64 // 技能配置号
	ConfigID  uint64   // 服务端内部配置引用
}

// Equal 比较两只精灵卡是否等价(用于增量刷新)。
func (c Card) Equal(o Card) bool {
	return c.UID == o.UID && c.Species == o.Species && c.Nick == o.Nick &&
		c.Level == o.Level && c.Exp == o.Exp && c.Shiny == o.Shiny &&
		c.Nature == o.Nature && fmt.Sprint(c.Talent) == fmt.Sprint(o.Talent) &&
		fmt.Sprint(c.Skills) == fmt.Sprint(o.Skills)
}

// Effect 性格加减显示,如 "物攻+ 速度-"。
func (c Card) NatureEffect() string {
	if n, ok := nature.Of(c.Nature); ok {
		return n.Effect()
	}
	return ""
}

// PageInfo 从分页响应取 (total_pages, page_index)。
func PageInfo(body []byte) (uint64, uint64) {
	m := pbwire.Decode(body)
	total, _ := m.U64(2)
	page, _ := m.U64(3)
	return total, page
}

// ParsePage 解析一页精灵列表。
func ParsePage(body []byte) []Card {
	m := pbwire.Decode(body)
	var out []Card
	for _, f := range m.All(1) { // repeated PetInfo
		if f.Msg != nil {
			if c, ok := parsePetMsg(f.Msg); ok {
				out = append(out, c)
			}
		}
	}
	return out
}

// ParsePetData 解析单只精灵数据(升级/进化/获得等推送)。
func ParsePetData(body []byte) []Card {
	m := pbwire.Decode(body)
	var out []Card
	// 顶层若直接是 PetInfo
	if c, ok := parsePetMsg(m); ok {
		return []Card{c}
	}
	for _, num := range []uint64{1, 2, 3} {
		for _, f := range m.All(num) {
			if f.Msg != nil {
				if c, ok := parsePetMsg(f.Msg); ok {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

// parsePetMsg 从一条 PetInfo 消息提取卡片。
func parsePetMsg(m *pbwire.Msg) (Card, bool) {
	var c Card
	var ints int
	for i := range m.Fields {
		f := &m.Fields[i]
		switch f.Kind {
		case pbwire.KVarint:
			ints++
			switch f.Num {
			case 1:
				c.UID = f.Var
			case 2:
				c.Species = uint32(f.Var)
			case 3:
				c.Level = uint32(f.Var)
			case 4:
				c.Exp = f.Var
			case 5:
				if f.Var == 1 {
					c.Shiny = true
				}
			}
		case pbwire.KText:
			if f.Num == 6 && c.Nick == "" {
				c.Nick = strings.TrimSpace(f.Text)
			}
		}
	}
	// 资质/技能:packed repeated
	for _, num := range []uint64{7, 8} {
		for _, f := range m.All(num) {
			if f.Kind == pbwire.KBytes || f.Kind == pbwire.KText {
				vs := pbwire.PackedVarints(f.Raw)
				if num == 7 && len(vs) > 0 && len(vs) <= 6 {
					c.Talent = vs
				}
				if num == 8 && len(vs) > 0 {
					c.Skills = vs
				}
			}
		}
	}
	// 性格:可能是 varint 索引或文本
	if c.Nature == "" {
		for _, num := range []uint64{9, 10} {
			if v, ok := m.U64(num); ok {
				if names := nature.Names(); int(v) < len(names) {
					c.Nature = names[v]
				}
			} else if b, ok := m.Blob(num); ok {
				c.Nature = strings.TrimSpace(string(b))
			}
		}
	}
	if c.UID == 0 || c.Species == 0 || ints < 2 {
		return Card{}, false
	}
	return c, true
}
