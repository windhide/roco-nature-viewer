// battle.go 解析战斗消息(ZONE_BATTLE_FINISH_NOTIFY):参战方、双方队伍、单位列表。
package sniff

import (
	"rocomsniff/internal/pbwire"
)

// Unit 是战斗中一个参战单位(一只精灵)。
type Unit struct {
	UID      uint64
	Name     string // 服务端下发名
	RealName string // 事件流里确认的真实种族名
	Species  uint32
	Level    uint32
	HP       int64
	MaxHP    int64
	Shiny    bool
	Side     int // 0=我方 1=对方
}

// Battle 是一场战斗的完整视图。
type Battle struct {
	PVP      bool
	Turn     uint64
	Units    []Unit
	Teams    [2][]uint64
	MyUID    uint64
	EnemyUID uint64
	Finished bool
}

// parseActorUID 从战斗/场景消息中提取玩家 UID(启发式:字段 #1 的大整数)。
func parseActorUID(m *pbwire.Msg) uint64 {
	if v, ok := m.U64(1); ok && v > 1000 {
		return v
	}
	for i := range m.Fields {
		if m.Fields[i].Kind == pbwire.KVarint && m.Fields[i].Var > 1<<32 {
			return m.Fields[i].Var
		}
	}
	return 0
}

// battleIsPVP 判断战斗消息是否玩家对战。
func battleIsPVP(m *pbwire.Msg) bool {
	// PVP 战斗带两个玩家 UID 字段(#5/#6 或相邻 varint 对)
	a, hasA := m.U64(5)
	b, hasB := m.U64(6)
	if hasA && hasB && a > 0 && b > 0 {
		return true
	}
	v, ok := m.U64(2)
	return ok && v == 1 // 备用类型字段
}

// battlePlayers 提取参战玩家 UID 列表。
func battlePlayers(m *pbwire.Msg) []uint64 {
	var out []uint64
	for _, num := range []uint64{5, 6} {
		if v, ok := m.U64(num); ok && v > 0 {
			out = append(out, v)
		}
	}
	return out
}

// battleUnits 提取全部参战单位。
func battleUnits(m *pbwire.Msg) []Unit {
	var out []Unit
	for _, num := range []uint64{1, 2, 3, 4} {
		for _, f := range m.All(num) {
			if f.Msg == nil {
				continue
			}
			if u, ok := petUnitOf(f.Msg); ok {
				out = append(out, u)
			}
		}
	}
	return out
}

// petUnitOf 把一条单位消息转成 Unit。
func petUnitOf(m *pbwire.Msg) (Unit, bool) {
	var u Unit
	var ints int
	for i := range m.Fields {
		f := &m.Fields[i]
		switch f.Kind {
		case pbwire.KVarint:
			ints++
			switch f.Num {
			case 1:
				u.UID = f.Var
			case 2:
				u.Species = uint32(f.Var)
			case 3:
				u.Level = uint32(f.Var)
			case 4:
				u.HP = int64(f.Var)
			case 5:
				u.MaxHP = int64(f.Var)
			case 6:
				if f.Var == 1 {
					u.Shiny = true
				}
			case 7:
				if f.Var == 1 {
					u.Side = 1
				}
			}
		case pbwire.KText:
			if f.Num == 8 && u.Name == "" {
				u.Name = f.Text
			}
		}
	}
	if u.UID == 0 || u.Species == 0 || ints < 2 {
		return Unit{}, false
	}
	if u.MaxHP == 0 && u.HP > 0 {
		u.MaxHP = u.HP
	}
	return u, true
}

// battleTeams 把单位按阵营分组,返回两侧 UID 列表。
func battleTeams(units []Unit) [2][]uint64 {
	var t [2][]uint64
	for _, u := range units {
		if u.Side == 0 {
			t[0] = append(t[0], u.UID)
		} else {
			t[1] = append(t[1], u.UID)
		}
	}
	return t
}

// battleSwitchUnits 找出本回合换上的单位(带 switch 标记的子消息)。
func battleSwitchUnits(m *pbwire.Msg) []uint64 {
	var out []uint64
	for _, f := range m.All(9) {
		if f.Msg == nil {
			continue
		}
		if uid := parseActorUID(f.Msg); uid != 0 {
			out = append(out, uid)
		}
	}
	return out
}
