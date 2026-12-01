// Package petnames 提供轻量种族号→名称查询(由 pets.json/eggs.json 预生成的 TSV)。
package petnames

import (
	_ "embed"
	"strconv"
	"strings"
)

//go:embed names.tsv
var namesTSV string

//go:embed eggs.tsv
var eggsTSV string

// Table 是种族号 → 精灵名。
var Table = map[uint32]string{}

// Eggs 是物品配置号 → 蛋名。
var Eggs = map[uint32]string{}

func init() {
	load(namesTSV, Table)
	load(eggsTSV, Eggs)
}

func load(tsv string, into map[uint32]string) {
	for _, line := range strings.Split(tsv, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		id, name, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		v, err := strconv.ParseUint(strings.TrimSpace(id), 10, 32)
		if err != nil {
			continue
		}
		into[uint32(v)] = strings.TrimSpace(name)
	}
}
