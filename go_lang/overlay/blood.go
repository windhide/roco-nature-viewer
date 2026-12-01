// blood.go 血脉技能集合与血量百分比工具。
// bloodSkillSet 来自原程序 main.map.init.1 的真实数据。
package main

import (
	"fmt"
	"strconv"
)

// bloodSkillSet 已知血脉技能名集合(用于战斗/事件行标注)。
var bloodSkillSet = map[string]bool{
	"晒太阳":   true,
	"先发制人":  true,
	"倾泻":    true,
	"焚烧烙印":  true,
	"有效预防":  true,
	"风隐":    true,
	"吓退":    true,
	"欺诈契约":  true,
}

// pctOf 血量百分比(0-100,容错)。
func pctOf(hp, max int64) int {
	if max <= 0 {
		return 0
	}
	p := int(hp * 100 / max)
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// bloodIconIndex 血量百分比 → 血条图标序号(1..24)。
func bloodIconIndex(pct int) int {
	if pct <= 0 {
		return 1
	}
	idx := pct/4 + 1 // 每 4% 一档,共 25 档取前 24
	if idx > 24 {
		idx = 24
	}
	return idx
}

// trimNum 数字截尾显示(大数缩写)。
func trimNum(v int64) string {
	switch {
	case v >= 1_0000_0000:
		return fmt.Sprintf("%.1f亿", float64(v)/1_0000_0000)
	case v >= 10000:
		return fmt.Sprintf("%.1f万", float64(v)/10000)
	default:
		return strconv.FormatInt(v, 10)
	}
}
