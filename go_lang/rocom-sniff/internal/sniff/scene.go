// scene.go 场景事件流:PlayActs 拆包、出生(spawn)事件、单位名称补全。
package sniff

import (
	"rocomsniff/internal/opname"
	"rocomsniff/internal/pbwire"
	"rocomsniff/internal/petnames"
)

// sceneEvent 是一条场景行为事件。
type sceneEvent struct {
	Kind uint64
	UID  uint64
	Arg  uint64
	Text string
}

// sceneActs 把 PlayActs(含 BATCH)拆成扁平事件列表。
func sceneActs(body []byte) []sceneEvent {
	m := pbwire.Decode(body)
	var out []sceneEvent
	var walk func(mm *pbwire.Msg)
	walk = func(mm *pbwire.Msg) {
		for i := range mm.Fields {
			f := &mm.Fields[i]
			if f.Msg != nil {
				if ev, ok := sceneActor(f.Msg); ok {
					out = append(out, ev)
				}
				walk(f.Msg)
			}
		}
	}
	walk(m)
	return out
}

// sceneActor 把一条事件消息解析为 sceneEvent。
func sceneActor(m *pbwire.Msg) (sceneEvent, bool) {
	var ev sceneEvent
	var ints int
	for i := range m.Fields {
		f := &m.Fields[i]
		switch f.Kind {
		case pbwire.KVarint:
			ints++
			switch f.Num {
			case 1:
				ev.Kind = f.Var
			case 2:
				ev.UID = f.Var
			case 3:
				ev.Arg = f.Var
			}
		case pbwire.KText:
			if ev.Text == "" {
				ev.Text = f.Text
			}
		}
	}
	if ints < 2 {
		return sceneEvent{}, false
	}
	return ev, true
}

// spawnOf 判断事件是否"精灵出生/出现"并取其种族号。
func spawnOf(ev sceneEvent) (uid, species uint64, ok bool) {
	// 出生事件:Kind 已知集合之外且带种族号参数
	if ev.UID == 0 || ev.Arg == 0 {
		return 0, 0, false
	}
	return ev.UID, ev.Arg, true
}

// fillUnitNames 用场景事件与已知数据补全单位名称。
func fillUnitNames(units []Unit, events []sceneEvent) {
	byUID := map[uint64]uint64{}
	for _, ev := range events {
		if uid, sp, ok := spawnOf(ev); ok {
			byUID[uid] = sp
		}
	}
	for i := range units {
		u := &units[i]
		if u.Species == 0 {
			u.Species = uint32(byUID[u.UID])
		}
		if u.Name == "" || u.Name == u.RealName {
			u.RealName = debugPetName(u.Species)
		}
	}
}

// debugPetName 种族号→显示名(轻量表优先)。
func debugPetName(species uint32) string {
	if species == 0 {
		return ""
	}
	if n, ok := petnames.Table[species]; ok {
		return n
	}
	return ""
}

// opKnown 列出 sniff 关心的操作码名称(调试/日志用)。
func opKnown(op uint16) string { return opname.Lookup(op) }
