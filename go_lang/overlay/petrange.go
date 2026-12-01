// petrange.go 元素属性表与段位(range)解析。
// elemNames 来自原程序 main.map.init.0 的真实数据。
package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// elemNames 元素属性 ID → 名称。
var elemNames = map[uint64]string{
	1: "普通", 2: "草", 3: "火", 4: "水", 5: "光", 6: "地", 7: "冰",
	8: "龙", 9: "电", 10: "毒", 11: "虫", 12: "武", 13: "翼", 14: "萌",
	15: "幽", 16: "恶", 17: "机械", 18: "幻", 19: "首领", 20: "巨兽",
	21: "黑魔法", 22: "异核", 23: "污染", 24: "奇异",
}

// elemOf 元素显示名。
func elemOf(id uint64) string {
	if n, ok := elemNames[id]; ok {
		return n
	}
	return ""
}

// rangeEntry 是一段编号/数值区间与显示名。
type rangeEntry struct {
	lo, hi int64
	name   string
}

// parsePetRangesText 解析用户段位配置文本:每行 "起始-结束 显示名"。
func parsePetRangesText(text string) []rangeEntry {
	var out []rangeEntry
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if e, ok := parseRange(line); ok {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].lo < out[j].lo })
	return out
}

// parseRange 解析一行 "1-100 新手"。
func parseRange(line string) (rangeEntry, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return rangeEntry{}, false
	}
	bounds := strings.SplitN(fields[0], "-", 2)
	if len(bounds) != 2 {
		return rangeEntry{}, false
	}
	lo, err1 := strconv.ParseInt(bounds[0], 10, 64)
	hi, err2 := strconv.ParseInt(bounds[1], 10, 64)
	if err1 != nil || err2 != nil || hi < lo {
		return rangeEntry{}, false
	}
	return rangeEntry{lo: lo, hi: hi, name: strings.Join(fields[1:], " ")}, true
}

// parseRace 解析 "3=火" 形式的种族/元素映射行。
func parseRace(line string) (uint64, string, bool) {
	id, name, ok := strings.Cut(strings.TrimSpace(line), "=")
	if !ok {
		return 0, "", false
	}
	v, err := strconv.ParseUint(strings.TrimSpace(id), 10, 64)
	if err != nil {
		return 0, "", false
	}
	return v, strings.TrimSpace(name), true
}

// splitList 通用分隔切分。
func splitList(s string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return strings.ContainsRune("/、,，;；|+", r)
	}) {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// parseLevelSkills 解析 "30=技能A,技能B" 形式的等级技能表。
func parseLevelSkills(text string) map[int64][]string {
	out := map[int64][]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lv, skills, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v, err := strconv.ParseInt(strings.TrimSpace(lv), 10, 64)
		if err != nil {
			continue
		}
		out[v] = splitList(skills)
	}
	return out
}

// parseBloodSkills 解析血脉技能配置(每行一个技能名)。
func parseBloodSkills(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

// lookupRange 按种族号查段位名。
func lookupRange(ranges []rangeEntry, species uint32) string {
	v := int64(species)
	for _, r := range ranges {
		if v >= r.lo && v <= r.hi {
			return r.name
		}
	}
	return ""
}

// lookupRangeBySize 按数值(血量/资质)查段位名。
func lookupRangeBySize(ranges []rangeEntry, v int64) string {
	for _, r := range ranges {
		if v >= r.lo && v <= r.hi {
			return r.name
		}
	}
	return ""
}

// lookupRow 组装一只精灵的段位/信息行。
func lookupRow(name string, level int64, ranges []rangeEntry) string {
	if rn := lookupRangeBySize(ranges, level); rn != "" {
		return fmt.Sprintf("%s %s", name, rn)
	}
	return name
}
