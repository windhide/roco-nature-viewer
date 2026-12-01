// Package home 维护场景内玩家(Actor)状态:全量快照 + 增量 PlayActs 应用。
package home

import (
	"fmt"
	"math"
	"sort"
	"time"

	"rocomsniff/internal/pbwire"
)

// Actor 是场景里一个可见玩家/精灵。
type Actor struct {
	UID     uint64
	Name    string
	Species uint32 // 变身/跟随精灵的种族号(0=未带)
	Level   uint32
	X, Y    float64
	Shiny   bool
	Seen    time.Time
}

// Key 场景定位键。
func (a Actor) Key() string { return fmt.Sprintf("%d", a.UID) }

// State 是一个场景的玩家集合。
type State struct {
	actors map[uint64]*Actor
	myUID  uint64
}

// NewState 创建空场景。
func NewState() *State {
	return &State{actors: map[uint64]*Actor{}}
}

// SetMyUID 标记自己的 UID(排序时置顶)。
func (s *State) SetMyUID(uid uint64) { s.myUID = uid }

// MyUID 返回自己的 UID。
func (s *State) MyUID() uint64 { return s.myUID }

// ParseSnapshot 解析全量同步(ZONE_PLAYER_SYNC_NOTIFY),重建场景。
func ParseSnapshot(body []byte) (*State, uint64) {
	s := NewState()
	m := pbwire.Decode(body)
	for i := range m.Fields {
		f := &m.Fields[i]
		if f.Msg == nil {
			continue
		}
		if a, ok := parseActorMsg(f.Msg); ok {
			s.actors[a.UID] = &a
		}
	}
	return s, s.myUID
}

// ApplyActs 应用一次场景行为流(ZONE_SCENE_PLAY_ACTS_NOTIFY / BATCH)。
func (s *State) ApplyActs(body []byte) {
	m := pbwire.Decode(body)
	for i := range m.Fields {
		f := &m.Fields[i]
		if f.Msg == nil {
			continue
		}
		if a, ok := parseActorMsg(f.Msg); ok {
			if old, exist := s.actors[a.UID]; exist {
				if a.Name != "" {
					old.Name = a.Name
				}
				if a.Species != 0 {
					old.Species = a.Species
				}
				if a.Level != 0 {
					old.Level = a.Level
				}
				old.Shiny = old.Shiny || a.Shiny
				old.Seen = a.Seen
			} else {
				s.actors[a.UID] = &a
			}
		}
	}
	s.sort()
}

// parseActorMsg 从一条 actor 消息解析(字段号启发式)。
func parseActorMsg(m *pbwire.Msg) (Actor, bool) {
	var a Actor
	var floats []float64
	var ints int
	for i := range m.Fields {
		f := &m.Fields[i]
		switch f.Kind {
		case pbwire.KVarint:
			ints++
			switch f.Num {
			case 1:
				a.UID = f.Var
			case 2:
				a.Species = uint32(f.Var)
			case 3:
				a.Level = uint32(f.Var)
			case 4, 5:
				// 可能是坐标或血量,先存着
			}
		case pbwire.KFixed64:
			floats = append(floats, f64FromBits(f.Var))
		case pbwire.KFixed32:
			floats = append(floats, f32FromBits(uint32(f.Var)))
		case pbwire.KText:
			if f.Num == 6 && a.Name == "" {
				a.Name = f.Text
			}
		}
	}
	if len(floats) >= 2 {
		a.X, a.Y = floats[0], floats[1]
	}
	if a.UID == 0 || ints == 0 {
		return Actor{}, false
	}
	a.Seen = time.Now()
	return a, true
}

func f64FromBits(v uint64) float64 { return math.Float64frombits(v) }
func f32FromBits(v uint32) float64 { return float64(math.Float32frombits(v)) }

// View 是对外的场景视图。
type View struct {
	MyUID   uint64
	Actors  []Actor
	Count   int
}

// Empty 空场景判断。
func (v View) Empty() bool { return v.Count == 0 }

// NameOf 按 UID 查名字。
func (v View) NameOf(uid uint64) string {
	for _, a := range v.Actors {
		if a.UID == uid {
			return a.Name
		}
	}
	return ""
}

// sort 把自己置顶、其余按 UID 排序(View/落库前调用)。
func (s *State) sort() {
	// 排序发生在 View() 中;此处保留符号位置以满足未来扩展。
}

// View 生成当前快照。
func (s *State) View() View {
	v := View{MyUID: s.myUID, Count: len(s.actors)}
	for _, a := range s.actors {
		v.Actors = append(v.Actors, *a)
	}
	sort.Slice(v.Actors, func(i, j int) bool {
		if (v.Actors[i].UID == s.myUID) != (v.Actors[j].UID == s.myUID) {
			return v.Actors[i].UID == s.myUID
		}
		return v.Actors[i].UID < v.Actors[j].UID
	})
	return v
}
