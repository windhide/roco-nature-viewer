// settings.go 程序设置:exe 目录旁 settings.json 持久化。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Settings 是用户可调配置。
type Settings struct {
	Device      string `json:"device"`       // 抓包网卡(空=自动)
	Port        int    `json:"port"`         // 游戏服端口(默认 8195)
	WinX        int    `json:"win_x"`        // 窗口位置(记忆)
	WinY        int    `json:"win_y"`
	DisplaySecs int    `json:"display_secs"` // 空闲隐藏秒数(0=常显)
	Dump        bool   `json:"dump"`         // 落盘原始抓包
	PetRanges   string `json:"pet_ranges"`   // 段位配置文本
	LevelSkill  string `json:"level_skill"`  // 等级技能文本
	BloodSkill  string `json:"blood_skill"`  // 血脉技能文本
}

// defaultSettings 出厂默认。
func defaultSettings() *Settings {
	return &Settings{
		Port:        8195,
		DisplaySecs: 30,
	}
}

// exeDir 返回可执行文件所在目录。
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// settingsPath 设置文件路径。
func settingsPath() string {
	return filepath.Join(exeDir(), "settings.json")
}

// loadSettings 读取设置;缺失/损坏回退默认。
func loadSettings() *Settings {
	st := defaultSettings()
	b, err := os.ReadFile(settingsPath())
	if err == nil {
		_ = json.Unmarshal(b, st)
	}
	if st.Port <= 0 {
		st.Port = 8195
	}
	if st.DisplaySecs < 0 {
		st.DisplaySecs = 0
	}
	return st
}

// saveSettings 写回设置。
func saveSettings(st *Settings) {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(settingsPath(), b, 0o644)
}

// windowPos 返回记忆的窗口位置(负值按屏幕默认)。
func windowPos(st *Settings) (int, int) {
	return st.WinX, st.WinY
}

// petRanges 解析后的段位表(设置变更时重建)。
func (st *Settings) petRanges() []rangeEntry {
	return parsePetRangesText(st.PetRanges)
}

// levelSkills 解析后的等级技能表。
func (st *Settings) levelSkills() map[int64][]string {
	return parseLevelSkills(st.LevelSkill)
}

// bloodSkillList 解析后的血脉技能;配置为空时用内置表。
func (st *Settings) bloodSkillList() []string {
	if s := strings.TrimSpace(st.BloodSkill); s != "" {
		return parseBloodSkills(s)
	}
	var out []string
	for name := range bloodSkillSet {
		out = append(out, name)
	}
	return out
}
