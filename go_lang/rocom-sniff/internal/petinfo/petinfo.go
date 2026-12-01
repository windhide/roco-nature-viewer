// Package petinfo 加载内嵌的宠物/蛋数据(wiki 抓取),提供图鉴查询。
package petinfo

import (
	"embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed assets/data
var embedded embed.FS

// Pet 是一只精灵的图鉴条目(JSON 键为 wiki 抓取时的中文字段名)。
type Pet struct {
	No       string `json:"唯一编号"` // pet_000004
	Dex      string `json:"图鉴编号"` // 001
	Name     string `json:"精灵名"`
	Elem     string `json:"属性"`
	EggGroup string `json:"孵蛋组别"`
	GroupID  string `json:"蛋组ID"`
	Stage    string `json:"阶数"`
	Form     string `json:"形态"`
	IconFile string `json:"图标文件"` // PetAvatar_3004.png
	IconURL  string `json:"图标URL"`
	Page     string `json:"精灵页"`
}

// Egg 是一颗蛋的图鉴条目。
type Egg struct {
	No       string `json:"唯一编号"`
	Name     string `json:"蛋名"`      // 点点的蛋
	Pet      string `json:"可孵化精灵"` // 可孵化精灵
	Elem     string `json:"属性"`
	IconFile string `json:"图标文件"` // Item_107240.png
	IconURL  string `json:"图标URL"`
	How      string `json:"获取方式"`
	Desc     string `json:"描述"`
}

// Range 是一段图鉴编号的显示名(pet_ranges.txt)。
type Range struct {
	Lo, Hi uint32
	Name   string
}

// DB 是加载完成的数据集。
type DB struct {
	pets      map[uint32]*Pet // 按图标编号(即种族号)
	petsByNo  map[string]*Pet
	eggs      map[uint32]*Egg // 按图标编号(物品配置号)
	groups    []string        // 孵蛋组别名
	ranges    []Range
	iconCount int
}

// LoadEmbedded 用内嵌资源加载数据。
func LoadEmbedded() (*DB, error) {
	return LoadFS(embedded)
}

// LoadFS 从任意 fs.FS 加载 assets/data 下数据(根即含 assets)。
func LoadFS(fsys fs.FS) (*DB, error) {
	db := &DB{
		pets:     map[uint32]*Pet{},
		petsByNo: map[string]*Pet{},
		eggs:     map[uint32]*Egg{},
	}
	var petList []*Pet
	if err := readJSON(fsys, "pets.json", &petList); err != nil {
		return nil, fmt.Errorf("petinfo: %w", err)
	}
	for _, p := range petList {
		n := iconNumber(p.IconFile)
		if n == 0 {
			continue
		}
		db.pets[n] = p
		db.petsByNo[p.No] = p
	}
	var eggRaw []*Egg
	if err := readJSON(fsys, "eggs.json", &eggRaw); err != nil {
		return nil, fmt.Errorf("petinfo: %w", err)
	}
	for _, e := range eggRaw {
		e.No = strings.TrimSpace(e.No)
		n := iconNumber(e.IconFile)
		if n == 0 {
			continue
		}
		db.eggs[n] = e
	}
	db.scanIcons(fsys)
	db.groups = readGroups(fsys)
	db.ranges = readRanges(fsys)
	return db, nil
}

// readJSON 读入并反序列化一个 assets/data 下 JSON。
func readJSON(fsys fs.FS, name string, v any) error {
	b, err := fs.ReadFile(fsys, path.Join("assets", "data", name))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// scanIcons 统计数据目录里的资源文件数(健康检查用)。
func (db *DB) scanIcons(fsys fs.FS) {
	entries, err := fs.ReadDir(fsys, path.Join("assets", "data"))
	if err != nil {
		return
	}
	db.iconCount = countFiles(entries)
}

func countFiles(entries []fs.DirEntry) int {
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			n++
		}
	}
	return n
}

var iconNumRe = regexp.MustCompile(`(\d+)\.(?:png|webp|jpg)$`)

// iconNumber 从图标文件名取编号,如 PetAvatar_3004.png → 3004。
func iconNumber(iconFile string) uint32 {
	m := iconNumRe.FindStringSubmatch(iconFile)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseUint(m[1], 10, 32)
	return uint32(v)
}

// splitList 按分隔符切属性列表,如 "火/水" → [火 水]。
func splitList(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return strings.ContainsRune("/、,，;；|+", r)
	})
	var out []string
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func readGroups(fsys fs.FS) []string {
	b, err := fs.ReadFile(fsys, path.Join("assets", "data", "egg_groups.csv"))
	if err != nil {
		return nil
	}
	r := csv.NewReader(strings.NewReader(string(b)))
	rows, err := r.ReadAll()
	if err != nil {
		return nil
	}
	var out []string
	for i, row := range rows {
		if i == 0 || len(row) == 0 || strings.TrimSpace(row[0]) == "" {
			continue
		}
		out = append(out, row[0])
	}
	return out
}

func readRanges(fsys fs.FS) []Range {
	b, err := fs.ReadFile(fsys, path.Join("assets", "data", "pet_ranges.txt"))
	if err != nil {
		return nil
	}
	var out []Range
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		seg := strings.Fields(line)
		if len(seg) < 2 {
			continue
		}
		bounds := strings.SplitN(seg[0], "-", 2)
		if len(bounds) != 2 {
			continue
		}
		lo, err1 := strconv.ParseUint(bounds[0], 10, 32)
		hi, err2 := strconv.ParseUint(bounds[1], 10, 32)
		if err1 != nil || err2 != nil {
			continue
		}
		out = append(out, Range{Lo: uint32(lo), Hi: uint32(hi), Name: seg[1]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Lo < out[j].Lo })
	return out
}

// IconCount 返回数据文件数。
func (db *DB) IconCount() int { return db.iconCount }

// PetCount 返回精灵条目数。
func (db *DB) PetCount() int { return len(db.pets) }

// EggCount 返回蛋条目数。
func (db *DB) EggCount() int { return len(db.eggs) }

// AvatarOfSpecies 按种族号(图标编号)查精灵。
func (db *DB) AvatarOfSpecies(species uint32) (*Pet, bool) {
	p, ok := db.pets[species]
	return p, ok
}

// PetByNo 按唯一编号(pet_000004)查精灵。
func (db *DB) PetByNo(no string) (*Pet, bool) {
	p, ok := db.petsByNo[no]
	return p, ok
}

// AvatarURL 返回精灵头像 URL;查不到返回空。
func (db *DB) AvatarURL(species uint32) string {
	if p, ok := db.pets[species]; ok {
		return p.IconURL
	}
	return ""
}

// EggOf 按物品配置号查蛋。
func (db *DB) EggOf(configID uint32) (*Egg, bool) {
	e, ok := db.eggs[configID]
	return e, ok
}

// EggIconURL 返回蛋图标 URL。
func (db *DB) EggIconURL(configID uint32) string {
	if e, ok := db.eggs[configID]; ok {
		return e.IconURL
	}
	return ""
}

// Ranges 返回全部编号段。
func (db *DB) Ranges() []Range { return db.ranges }

// RangeOf 返回种族号所在段名(无命中返回空)。
func (db *DB) RangeOf(species uint32) string {
	for _, r := range db.ranges {
		if species >= r.Lo && species <= r.Hi {
			return r.Name
		}
	}
	return ""
}

// Groups 返回孵蛋组别名列表。
func (db *DB) Groups() []string { return db.groups }
