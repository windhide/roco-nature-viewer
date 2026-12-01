// bloodicon.go 内嵌血条图标与托盘/窗口图标资源。
package main

import (
	"embed"
	"fmt"
	"image"
	"image/png"
	_ "image/png"
	"os"
	"path/filepath"
	"sync"
)

//go:embed blood_icons
var bloodIconsFS embed.FS

//go:embed appicon.ico
var appIconICO []byte

var (
	iconMu     sync.Mutex
	bloodIcons = map[int]image.RGBA{} // 序号(1..24) → 像素
	iconSize   = 0
)

// loadBloodIcons 解码全部血条 PNG(幂等)。
func loadBloodIcons() error {
	iconMu.Lock()
	defer iconMu.Unlock()
	if len(bloodIcons) > 0 {
		return nil
	}
	entries, err := bloodIconsFS.ReadDir("blood_icons")
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		var idx int
		if _, err := fmt.Sscanf(name, "%d.png", &idx); err != nil {
			continue
		}
		f, err := bloodIconsFS.Open("blood_icons/" + name)
		if err != nil {
			continue
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			continue
		}
		b := img.Bounds()
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				rgba.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		bloodIcons[idx] = *rgba
		if b.Dx() > iconSize {
			iconSize = b.Dx()
		}
	}
	if len(bloodIcons) == 0 {
		return fmt.Errorf("无可用血条图标")
	}
	return nil
}

// bloodIconSize 图标边长(像素)。
func bloodIconSize() int { return iconSize }

// loadTrayIcon 把内嵌 ico 写入临时文件并返回路径(LoadImage 用)。
func loadTrayIcon() string {
	p := filepath.Join(os.TempDir(), "rocom-overlay-appicon.ico")
	if err := os.WriteFile(p, appIconICO, 0o644); err != nil {
		return ""
	}
	return p
}
