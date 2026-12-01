// Package pbwire 是无 schema 的 protobuf wire-format 通用解码器。
// 按启发式区分嵌套消息 / 文本 / packed varint,供上层按字段号探测游戏结构。
package pbwire

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Kind 是字段值类型。
type Kind uint8

const (
	KVarint Kind = iota
	KFixed64
	KFixed32
	KBytes
	KText
)

func (k Kind) String() string {
	switch k {
	case KVarint:
		return "varint"
	case KFixed64:
		return "fixed64"
	case KFixed32:
		return "fixed32"
	case KText:
		return "text"
	default:
		return "bytes"
	}
}

// Field 是一个解码出的字段。
type Field struct {
	Num  uint64
	Kind Kind
	Var  uint64
	Raw  []byte // KBytes/KText 原始内容
	Msg  *Msg   // KBytes 且子内容可解析为消息时非 nil
	Text string // KText 时非空
}

// Msg 是一层消息的字段集合。
type Msg struct {
	Fields []Field
}

// All 返回指定字段号的全部字段。
func (m *Msg) All(num uint64) []*Field {
	var out []*Field
	if m == nil {
		return nil
	}
	for i := range m.Fields {
		if m.Fields[i].Num == num {
			out = append(out, &m.Fields[i])
		}
	}
	return out
}

// Get 返回指定字段号的第一个字段;无则返回 nil。
func (m *Msg) Get(num uint64) *Field {
	fs := m.All(num)
	if len(fs) == 0 {
		return nil
	}
	return fs[0]
}

// U64 返回字段号的第一个 varint 值。
func (m *Msg) U64(num uint64) (uint64, bool) {
	f := m.Get(num)
	if f == nil || f.Kind != KVarint {
		return 0, false
	}
	return f.Var, true
}

// I64 同 U64 但转 int64。
func (m *Msg) I64(num uint64) (int64, bool) {
	v, ok := m.U64(num)
	return int64(v), ok
}

// Blob 返回字段号的第一个 bytes/text 原始内容。
func (m *Msg) Blob(num uint64) ([]byte, bool) {
	f := m.Get(num)
	if f == nil || (f.Kind != KBytes && f.Kind != KText) {
		return nil, false
	}
	return f.Raw, true
}

// Sub 返回字段号的第一个嵌套消息(懒解析,调用前 Raw 已解码)。
func (m *Msg) Sub(num uint64) *Msg {
	f := m.Get(num)
	if f == nil {
		return nil
	}
	return f.Msg
}

const maxDepth = 12
const maxFieldCount = 4096

// Decode 解析一段 protobuf 消息;数据非法时字段尽量保留(已解析部分)。
func Decode(data []byte) *Msg {
	m, _ := decodeAt(data, 0)
	if m == nil {
		return &Msg{}
	}
	return m
}

// decodeAt 在指定深度解析消息;失败返回 ok=false。
func decodeAt(data []byte, depth int) (*Msg, bool) {
	if depth > maxDepth {
		return nil, false
	}
	m := &Msg{}
	i := 0
	for i < len(data) {
		key, n := binary.Uvarint(data[i:])
		if n <= 0 {
			return nil, false
		}
		i += n
		num := key >> 3
		wire := uint64(key) & 7
		if num == 0 || num > (1<<29) {
			return nil, false
		}
		switch wire {
		case 0: // varint
			v, n := binary.Uvarint(data[i:])
			if n <= 0 {
				return nil, false
			}
			i += n
			m.Fields = append(m.Fields, Field{Num: num, Kind: KVarint, Var: v})
		case 1: // fixed64
			if i+8 > len(data) {
				return nil, false
			}
			m.Fields = append(m.Fields, Field{Num: num, Kind: KFixed64,
				Var: binary.LittleEndian.Uint64(data[i:])})
			i += 8
		case 2: // bytes
			l, n := binary.Uvarint(data[i:])
			if n <= 0 || i+n+int(l) > len(data) || int(l) < 0 {
				return nil, false
			}
			i += n
			raw := data[i : i+int(l)]
			i += int(l)
			f := Field{Num: num, Kind: KBytes, Raw: raw}
			switch {
			case isText(raw):
				f.Kind = KText
				f.Text = string(raw)
			case depth < maxDepth:
				if sub, ok := decodeAt(raw, depth+1); ok && quality(sub)*4 >= len(raw) {
					f.Msg = sub
				}
			}
			m.Fields = append(m.Fields, f)
		case 5: // fixed32
			if i+4 > len(data) {
				return nil, false
			}
			m.Fields = append(m.Fields, Field{Num: num, Kind: KFixed32,
				Var: uint64(binary.LittleEndian.Uint32(data[i:]))})
			i += 4
		default:
			return nil, false
		}
		if len(m.Fields) > maxFieldCount {
			return nil, false
		}
	}
	return m, true
}

// quality 评价一个 Msg 解码结果的"可信度"(字段数占比等)。
func quality(m *Msg) int {
	if m == nil {
		return 0
	}
	q := 0
	for i := range m.Fields {
		f := &m.Fields[i]
		switch f.Kind {
		case KVarint:
			q += 2
		case KFixed32, KFixed64:
			q++
		case KText:
			q += 2
		case KBytes:
			if f.Msg != nil {
				q += quality(f.Msg)
			} else {
				q++
			}
		}
	}
	return q
}

// isText 判断字节串是否更像 UTF-8 文本(可打印占比高)。
func isText(b []byte) bool {
	if len(b) == 0 || !utf8.Valid(b) {
		return false
	}
	score := 0
	for _, r := range string(b) {
		switch {
		case r >= 0x20 && r < 0x7f, r == '\n', r == '\t':
			score += 2
		case r >= 0x4e00 && r <= 0x9fff, r >= 0x3040 && r <= 0x30ff: // CJK / kana
			score += 2
		case r >= 0x80:
			score++
		default:
			score -= 2
		}
	}
	return score*2 > len(b)*2
}

// isMsg 判断字节串能否作为一条 protobuf 消息完整解析。
func isMsg(b []byte) bool {
	if len(b) == 0 || isText(b) {
		return false
	}
	_, ok := decodeAt(b, 1)
	return ok
}

// isBlob 判断字段是否应视为不透明字节(既非文本也非消息)。
func isBlob(f *Field) bool {
	return f.Kind == KBytes && f.Msg == nil
}

// scan 递归遍历消息树,对每个字段调用 fn(path, field)。
func scan(m *Msg, fn func(path []uint64, f *Field)) {
	var walk func(m *Msg, path []uint64)
	walk = func(m *Msg, path []uint64) {
		for i := range m.Fields {
			f := &m.Fields[i]
			fn(path, f)
			if f.Msg != nil {
				walk(f.Msg, append(append([]uint64{}, path...), f.Num))
			}
		}
	}
	walk(m, nil)
}

// PackedVarints 解析 packed repeated varint 的原始字节。
func PackedVarints(raw []byte) []uint64 {
	var out []uint64
	i := 0
	for i < len(raw) {
		v, n := binary.Uvarint(raw[i:])
		if n <= 0 {
			return out
		}
		i += n
		out = append(out, v)
	}
	return out
}

// isPackedVarint 判断字节串是否更像 packed varint 序列(全部可解析)。
func isPackedVarint(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	i, n := 0, 0
	for i < len(raw) {
		_, k := binary.Uvarint(raw[i:])
		if k <= 0 {
			return false
		}
		i += k
		n++
		if n > 1024 {
			return false
		}
	}
	return true
}

// joinUints 以逗号连接 uint 列表。
func joinUints(xs []uint64) string {
	parts := make([]string, len(xs))
	for i, v := range xs {
		parts[i] = fmt.Sprint(v)
	}
	return strings.Join(parts, ",")
}

// hexLimit 返回字节串的十六进制预览,最多 limit 字节。
func hexLimit(b []byte, limit int) string {
	if len(b) > limit {
		return fmt.Sprintf("%x…(%d bytes)", b[:limit], len(b))
	}
	return fmt.Sprintf("%x", b)
}

// String 返回 Msg 的调试表示(限深)。
func (m *Msg) String() string {
	var sb strings.Builder
	dump(m, &sb, 0, 4)
	return sb.String()
}

func dump(m *Msg, sb *strings.Builder, depth, maxDepth int) {
	for i := range m.Fields {
		f := &m.Fields[i]
		fmt.Fprintf(sb, "%s#%d(%s) ", strings.Repeat("  ", depth), f.Num, f.Kind)
		switch f.Kind {
		case KVarint:
			fmt.Fprintf(sb, "%d\n", f.Var)
		case KFixed64:
			fmt.Fprintf(sb, "0x%016x\n", f.Var)
		case KFixed32:
			fmt.Fprintf(sb, "0x%08x\n", f.Var)
		case KText:
			fmt.Fprintf(sb, "%q\n", f.Text)
		default:
			if f.Msg != nil && depth < maxDepth {
				fmt.Fprintf(sb, "{\n")
				dump(f.Msg, sb, depth+1, maxDepth)
				fmt.Fprintf(sb, "%s}\n", strings.Repeat("  ", depth))
			} else {
				fmt.Fprintf(sb, "%s\n", hexLimit(f.Raw, 24))
			}
		}
	}
}
