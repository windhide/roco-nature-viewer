// Package nature 维护精灵性格表与加减成效果。
package nature

// Nature 表示一个性格。
type Nature struct {
	Name string
	Pos  string // 加成项: atk/def/spa/spd/spe 或空
	Neg  string // 减项
}

// Stats 名的中文显示。
var statNames = map[string]string{
	"atk": "物攻", "def": "物防", "spa": "魔攻", "spd": "魔抗", "spe": "速度",
}

// table 是 25 个标准性格(加/减项,无加减的性格五项留空)。
var table = map[string]Nature{
	"勤奋": {Name: "勤奋"},
	"坦率": {Name: "坦率"},
	"认真": {Name: "认真"},
	"浮躁": {Name: "浮躁"},
	"害羞": {Name: "害羞"},
	"怕寂寞": {Name: "怕寂寞"},
	"勇敢": {Name: "勇敢", Pos: "atk", Neg: "spe"},
	"固执": {Name: "固执", Pos: "atk", Neg: "spa"},
	"顽皮": {Name: "顽皮", Pos: "atk", Neg: "spd"},
	"大胆": {Name: "大胆", Pos: "def", Neg: "atk"},
	"悠闲": {Name: "悠闲", Pos: "def", Neg: "spe"},
	"淘气": {Name: "淘气", Pos: "def", Neg: "spa"},
	"乐天": {Name: "乐天", Pos: "def", Neg: "spd"},
	"谨慎": {Name: "谨慎", Pos: "spd", Neg: "atk"},
	"温顺": {Name: "温顺", Pos: "spd", Neg: "def"},
	"慎重": {Name: "慎重", Pos: "spd", Neg: "spa"},
	"自大": {Name: "自大", Pos: "spd", Neg: "spe"},
	"胆小": {Name: "胆小", Pos: "spe", Neg: "atk"},
	"急躁": {Name: "急躁", Pos: "spe", Neg: "def"},
	"爽朗": {Name: "爽朗", Pos: "spe", Neg: "spa"},
	"天真": {Name: "天真", Pos: "spe", Neg: "spd"},
	"冷静": {Name: "冷静", Pos: "spa", Neg: "atk"},
	"温和": {Name: "温和", Pos: "spa", Neg: "def"},
	"马虎": {Name: "马虎", Pos: "spa", Neg: "spd"},
	"稳重": {Name: "稳重", Pos: "spa", Neg: "spe"},
}

// Of 按名称取性格;未知返回零值+ok=false。
func Of(name string) (Nature, bool) {
	n, ok := table[name]
	return n, ok
}

// Effect 返回性格的加/减显示,如 "物攻+ 速度-"。
func (n Nature) Effect() string {
	var parts []string
	if n.Pos != "" {
		parts = append(parts, statNames[n.Pos]+"+")
	}
	if n.Neg != "" {
		parts = append(parts, statNames[n.Neg]+"-")
	}
	if len(parts) == 0 {
		return "无加减"
	}
	return join(parts)
}

func join(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " "
		}
		out += p
	}
	return out
}

// Names 返回全部性格名。
func Names() []string {
	out := make([]string, 0, len(table))
	for k := range table {
		out = append(out, k)
	}
	return out
}
