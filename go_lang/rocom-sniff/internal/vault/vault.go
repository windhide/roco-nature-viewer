// Package vault 持久化已见过的账号(uid/名称/最近活跃),跨启动保留。
package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Entry 是一条账号记录。
type Entry struct {
	UID   string    `json:"uid"`
	Name  string    `json:"name,omitempty"`
	First time.Time `json:"first"`
	Last  time.Time `json:"last"`
	Seen  int       `json:"seen"`
}

// Vault 是带落盘的账号库。
type Vault struct {
	mu    sync.Mutex
	path  string
	m     map[string]*Entry
	dirty bool
}

// New 返回绑定到 path(JSON 文件)的 Vault,不立即读盘。
func New(path string) *Vault {
	return &Vault{path: path, m: map[string]*Entry{}}
}

// Ensure 确保目录与文件存在并加载已有记录。
func (v *Vault) Ensure() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(v.path), 0o755); err != nil {
		return err
	}
	b, err := os.ReadFile(v.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var entries []*Entry
	if json.Unmarshal(b, &entries) == nil {
		for _, e := range entries {
			if e != nil && e.UID != "" {
				v.m[e.UID] = e
			}
		}
	}
	v.dirty = false
	return nil
}

// Get 取一条记录。
func (v *Vault) Get(uid string) (Entry, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	e, ok := v.m[uid]
	if !ok {
		return Entry{}, false
	}
	return *e, true
}

// Active 返回最近活跃(按 Last 降序)的前 limit 条;limit<=0 表示全部。
func (v *Vault) Active(limit int) []Entry {
	all := v.List()
	sort.Slice(all, func(i, j int) bool { return all[i].Last.After(all[j].Last) })
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all
}

// List 返回全部记录(按 UID 排序)。
func (v *Vault) List() []Entry {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make([]Entry, 0, len(v.m))
	for _, e := range v.m {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UID < out[j].UID })
	return out
}

// Touch 更新/插入一条账号记录(合并首次时间,Seen 累加)。
func (v *Vault) Touch(uid, name string) {
	if uid == "" {
		return
	}
	now := time.Now()
	v.mu.Lock()
	defer v.mu.Unlock()
	e, ok := v.m[uid]
	if !ok {
		v.m[uid] = &Entry{UID: uid, Name: name, First: now, Last: now, Seen: 1}
		v.dirty = true
		return
	}
	if name != "" && name != e.Name {
		e.Name = name
	}
	e.Last = now
	e.Seen++
	v.dirty = true
}

// SaveDirty 在有改动时把记录写回 JSON 文件。
func (v *Vault) SaveDirty() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.dirty {
		return nil
	}
	entries := make([]*Entry, 0, len(v.m))
	for _, e := range v.m {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].UID < entries[j].UID })
	b, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(v.path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(v.path, b, 0o644); err != nil {
		return err
	}
	v.dirty = false
	return nil
}
