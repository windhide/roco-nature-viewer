//go:build windows

// win_windows.go Win32 透明置顶窗(UpdateLayeredWindow 每像素 alpha)与托盘。
package main

import (
	"fmt"
	"image"
	"log"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"rocomsniff/internal/sniff"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procRegisterClassExW   = user32.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32.NewProc("DefWindowProcW")
	procShowWindow         = user32.NewProc("ShowWindow")
	procUpdateLayeredWnd   = user32.NewProc("UpdateLayeredWindow")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procDispatchMessageW   = user32.NewProc("DispatchMessageW")
	procPostQuitMessage    = user32.NewProc("PostQuitMessage")
	procSetTimer           = user32.NewProc("SetTimer")
	procSetForeground      = user32.NewProc("SetForegroundWindow")
	procDestroyWindow      = user32.NewProc("DestroyWindow")
	procPostMessageW       = user32.NewProc("PostMessageW")
	procFillRectProc       = user32.NewProc("FillRect")
	procShellNotifyIconW   = shell32.NewProc("Shell_NotifyIconW")
	procLoadImageW         = user32.NewProc("LoadImageW")
	procCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	procAppendMenuW        = user32.NewProc("AppendMenuW")
	procTrackPopupMenuEx   = user32.NewProc("TrackPopupMenuEx")
	procGetCursorPos       = user32.NewProc("GetCursorPos")
	procMessageBoxW        = user32.NewProc("MessageBoxW")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procSetTextColor       = gdi32.NewProc("SetTextColor")
	procSetBkMode          = gdi32.NewProc("SetBkMode")
	procTextOutW           = gdi32.NewProc("TextOutW")
	procCreateFontW        = gdi32.NewProc("CreateFontW")
	procGetTextExtent32    = gdi32.NewProc("GetTextExtentPoint32W")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procCreateMutexW       = kernel32.NewProc("CreateMutexW")
)

const (
	wsExLayered    = 0x00080000
	wsExTopmost    = 0x00000008
	wsExToolWin    = 0x00000080
	wsPopup        = 0x80000000
	csHredraw      = 0x0002
	csVredraw      = 0x0001
	ulwAlpha       = 0x02
	swHide         = 0
	swShowNoActivate = 4
	swShow         = 5
	imageIcon      = 1
	loadFromFile   = 0x00000010
	nimAdd         = 0
	nimDelete      = 2
	nifMessage     = 0x01
	nifIcon        = 0x02
	nifTip         = 0x04
	tpmRightAlign  = 0x0008
	mfChecked      = 0x0008
	mbOk           = 0x0
	mbIconError    = 0x10
	wmPaint        = 0x000F
	wmDestroy      = 0x0002
	wmTimer        = 0x0113
	wmCommand      = 0x0111
	wmTray         = 0xBFA1
	wmLButtonDown  = 0x0201
	wmRButtonDown  = 0x0204
	wmNclButtonDown = 0x00A1
	htCaption      = 2
	biSrcOver      = 0
	acSrcOver      = 0x00
	acSrcAlpha     = 0x01
)

// row 是一行待渲染内容。
type row struct {
	text  string
	icon  int // 血条图标序号(0=无)
	shiny bool
	big   bool
}

// appState 是窗口与应用的共享状态。
type appState struct {
	mu       sync.Mutex
	renderMu sync.Mutex // GDI/DIB 串行化

	col    *sniff.Collector
	st     *Settings
	dumper *captureDumper

	hwnd      uintptr
	w, h      int32
	hdcMem    uintptr
	hbmp      uintptr
	bits      []byte
	fontText  uintptr
	fontBig   uintptr

	rows       []row
	lastAct    time.Time // 最近内容更新时刻(用于空闲隐藏)
	visible    bool
	spectating bool
	trayHnd    uintptr

	// PVP 观战缓存
	pvpActive bool
	pvpKeys   map[string]bool
	pvpUnits  []row
}

var app *appState

// runWindow 创建窗口、托盘并进入消息循环(阻塞至退出)。
func runWindow(a *appState) error {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	clsName, _ := syscall.UTF16PtrFromString("RocomOverlayClass")
	wc := wndClassEx{
		Size:      uint32(unsafe.Sizeof(wndClassEx{})),
		Style:     csHredraw | csVredraw,
		WndProc:   syscall.NewCallback(wndProc),
		Inst:      hInst,
		ClassName: clsName,
	}
	if rc, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); rc == 0 {
		return fmt.Errorf("RegisterClassExW 失败")
	}
	title, _ := syscall.UTF16PtrFromString("rocom-overlay")
	hwnd, _, err := procCreateWindowExW.Call(
		uintptr(wsExLayered|wsExTopmost|wsExToolWin),
		uintptr(unsafe.Pointer(clsName)), uintptr(unsafe.Pointer(title)), uintptr(wsPopup),
		uintptr(int64(a.st.WinX)), uintptr(int64(a.st.WinY)),
		uintptr(a.w), uintptr(a.h),
		0, 0, hInst, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW 失败: %v", err)
	}
	a.hwnd = hwnd
	ensureDIB(a)
	ensureFonts(a)
	procSetTimer.Call(hwnd, 1, 200)
	addTray(a)
	a.visible = true
	procShowWindow.Call(hwnd, swShow)

	// 采集节拍:定时器 + hub 刷新都触发 collect
	go func() {
		ch := a.col.Hub().Subscribe()
		for range ch {
			wakeCollect(a)
		}
	}()

	var msg msgW
	for {
		rc, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if rc == 0 || int32(rc) == -1 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	delTray(a)
	procKillTimerCfg(a.hwnd, 1)
	return nil
}

// fatalWindow 弹出致命错误对话框(不阻塞流程,仅记录+提示)。
func fatalWindow(msg string) {
	log.Printf("致命: %s", msg)
	t, _ := syscall.UTF16PtrFromString("rocom-overlay")
	m, _ := syscall.UTF16PtrFromString(msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)),
		uintptr(unsafe.Pointer(t)), uintptr(mbOk|mbIconError))
}

// SingleInstanceOK 单实例互斥;已有实例返回 false。
func SingleInstanceOK() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\rocom-overlay-single`)
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return true
	}
	const errorAlreadyExists = 183
	return err == nil || err.(syscall.Errno) != errorAlreadyExists
}

// wndClassEx 对应 WNDCLASSEX。
type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Inst       uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   uintptr
	ClassName  *uint16
	IconSm     uintptr
}

// msgW 对应 MSG。
type msgW struct {
	Hwnd   uintptr
	Msg    uint32
	WParam uintptr
	LParam uintptr
	Time   uint32
	Pt     point
}

// point 对应 POINT。
type point struct{ X, Y int32 }

// size 对应 SIZE。
type size struct{ W, H int32 }

// notifyIconData 对应 NOTIFYICONDATA。
type notifyIconData struct {
	Size            uint32
	Hwnd            uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	TimeoutVersion  uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        [16]byte
	BalloonIcon     uintptr
}

// blendFunc 对应 BLENDFUNCTION。
type blendFunc struct {
	Op, Flags, SrcConstAlpha, AlphaFmt byte
}

// wndProc 窗口过程。
func wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case wmTimer:
		if wp == 1 {
			wakeCollect(app)
		}
		return 0
	case wmTray:
		switch uint32(lp) & 0xffff {
		case 0x0204, 0x0207, 0x0201: // 右键抬起/左键
			showMenu(app)
		}
		return 0
	case wmCommand:
		switch wp & 0xffff {
		case 1001:
			toggleVisible()
		case 1002:
			toggleSpectate()
		case 1003:
			saveSettings(app.st)
			procPostQuitMessage.Call(0)
		}
		return 0
	case wmLButtonDown:
		// 按住拖动:伪装成标题栏
		procPostMessageW.Call(hwnd, wmNclButtonDown, htCaption, lp)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	rc, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return rc
}

// showMenu 托盘右键菜单。
func showMenu(a *appState) {
	if a == nil {
		return
	}
	menu, _, _ := procCreatePopupMenu.Call()
	item := func(id uintptr, text string, checked bool) {
		t, _ := syscall.UTF16PtrFromString(text)
		flags := uintptr(tpmRightAlign)
		if checked {
			flags |= mfChecked
		}
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(t)))
	}
	a.mu.Lock()
	vis, spec := a.visible, a.spectating
	a.mu.Unlock()
	item(1001, "显示 / 隐藏", vis)
	item(1002, "观战模式", spec)
	item(1003, "退出", false)
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForeground.Call(a.hwnd)
	procTrackPopupMenuEx.Call(menu, uintptr(tpmRightAlign),
		uintptr(pt.X), uintptr(pt.Y), a.hwnd, 0)
}

// trayData 组装托盘结构。
func trayData(a *appState) *notifyIconData {
	nid := &notifyIconData{
		Size:            uint32(unsafe.Sizeof(notifyIconData{})),
		Hwnd:            a.hwnd,
		ID:              1,
		Flags:           nifMessage | nifIcon | nifTip,
		CallbackMessage: wmTray,
		Icon:            a.trayHnd,
	}
	tip := utf16Of("rocom-overlay")
	copy(nid.Tip[:], tip)
	return nid
}

// addTray 注册托盘图标。
func addTray(a *appState) {
	if p := loadTrayIcon(); p != "" {
		pt, _ := syscall.UTF16PtrFromString(p)
		h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(pt)),
			imageIcon, 16, 16, loadFromFile)
		a.trayHnd = h
	}
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(trayData(a))))
}

// delTray 移除托盘图标。
func delTray(a *appState) {
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(trayData(a))))
}

// ensureDIB 创建窗口尺寸的 32bpp DIB(每像素 alpha,预乘)。
func ensureDIB(a *appState) {
	if a.hdcMem != 0 {
		procDeleteDC.Call(a.hdcMem)
		procDeleteObject.Call(a.hbmp)
	}
	hdcScreen, _, _ := user32.NewProc("GetDC").Call(0)
	defer user32.NewProc("ReleaseDC").Call(0, hdcScreen)

	var bi bitmapInfoHeader
	bi.Size = uint32(unsafe.Sizeof(bi))
	bi.Width = a.w
	bi.Height = -a.h // top-down
	bi.Planes = 1
	bi.BitCount = 32
	var bitsPtr uintptr
	hbmp, _, _ := procCreateDIBSection.Call(hdcScreen,
		uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	procSelectObject.Call(hdcMem, hbmp)
	a.hdcMem = hdcMem
	a.hbmp = hbmp
	a.bits = unsafe.Slice((*byte)(unsafe.Pointer(bitsPtr)), uintptr(a.w)*uintptr(a.h)*4)
}

// bitmapInfoHeader 对应 BITMAPINFOHEADER。
type bitmapInfoHeader struct {
	Size        uint32
	Width       int32
	Height      int32
	Planes      uint16
	BitCount    uint16
	Compression uint32
	SizeImage   uint32
	XPpm        int32
	YPpm        int32
	ClrUsed     uint32
	ClrImportant uint32
}

// mustFont 创建字体;失败返回 0。
func mustFont(height int32, bold bool) uintptr {
	weight := uintptr(400)
	if bold {
		weight = 700
	}
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	h, _, _ := procCreateFontW.Call(uintptr(int64(-height)), 0, 0, 0, weight,
		0, 0, 0, 1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE*/, 0, uintptr(unsafe.Pointer(face)))
	return h
}

// ensureFonts 创建常用字体。
func ensureFonts(a *appState) {
	a.fontText = mustFont(18, false)
	a.fontBig = mustFont(24, true)
}

// utf16Of 快捷转 UTF-16。
func utf16Of(s string) []uint16 {
	u, _ := syscall.UTF16FromString(s)
	return u
}

// drawTextTo 在 DIB 上描边绘制一行文本;返回行宽。
func drawTextTo(a *appState, text string, x, y int32, font uintptr) int32 {
	if a.hdcMem == 0 || text == "" {
		return 0
	}
	procSelectObject.Call(a.hdcMem, font)
	procSetBkMode.Call(a.hdcMem, 1 /*TRANSPARENT*/)
	w := textWidthOf(a, font, text)
	// 8 方向描边(深灰)
	procSetTextColor.Call(a.hdcMem, 0x00303030)
	for _, d := range [][2]int32{{-1, 0}, {1, 0}, {0, -1}, {0, 1},
		{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		drawTextPlain(a, text, x+int32(d[0]), y+int32(d[1]))
	}
	// 白色主体
	procSetTextColor.Call(a.hdcMem, 0x00FFFFFF)
	drawTextPlain(a, text, x, y)
	return w
}

func drawTextPlain(a *appState, text string, x, y int32) {
	u := utf16Of(text)
	procTextOutW.Call(a.hdcMem, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)))
}

// textWidthOf 量取文本宽度。
func textWidthOf(a *appState, font uintptr, text string) int32 {
	procSelectObject.Call(a.hdcMem, font)
	u := utf16Of(text)
	var sz size
	procGetTextExtent32.Call(a.hdcMem, uintptr(unsafe.Pointer(&u[0])),
		uintptr(len(u)), uintptr(unsafe.Pointer(&sz)))
	return sz.W
}

// drawIcon 把血条图标像素拷到 DIB (x,y) 处。
func drawIcon(a *appState, idx int, x, y int32) {
	iconMu.Lock()
	img, ok := bloodIcons[idx]
	iconMu.Unlock()
	if !ok {
		return
	}
	drawImageIcon(a, &img, x, y)
}

// drawImageIcon 把 RGBA 像素(预乘)逐行拷贝到 DIB。
func drawImageIcon(a *appState, img *imageRGBA, x, y int32) {
	if a.bits == nil {
		return
	}
	stride := uintptr(a.w) * 4
	w, h := int32(img.Rect.Dx()), int32(img.Rect.Dy())
	for row := int32(0); row < h; row++ {
		dy := y + row
		if dy < 0 || dy >= a.h {
			continue
		}
		for col := int32(0); col < w; col++ {
			dx := x + col
			if dx < 0 || dx >= a.w {
				continue
			}
			off := uintptr(dy)*stride + uintptr(dx)*4
			src := (row*int32(img.Stride) + col*4)
			a.bits[off+0] = img.Pix[src+0]
			a.bits[off+1] = img.Pix[src+1]
			a.bits[off+2] = img.Pix[src+2]
			a.bits[off+3] = img.Pix[src+3]
		}
	}
}

// imageRGBA 是 image.RGBA 的别名(避免到处 import image)。
type imageRGBA = image.RGBA

// composeAndBlit alpha 修正后整帧上屏。
func composeAndBlit(a *appState) {
	if a.hwnd == 0 || len(a.bits) == 0 {
		return
	}
	// alpha 修正:GDI 文本写 RGB 但 alpha=0 → 非 0 像素置为不透明
	n := uintptr(a.w) * uintptr(a.h)
	for i := uintptr(0); i < n; i++ {
		p := i * 4
		if a.bits[p+3] == 0 {
			if a.bits[p]|a.bits[p+1]|a.bits[p+2] != 0 {
				a.bits[p+3] = 255
			}
		}
	}
	var srcPos, dstPos point
	var wSize, sSize size
	wSize.W, wSize.H = a.w, a.h
	sSize.W, sSize.H = a.w, a.h
	hdcScreen, _, _ := user32.NewProc("GetDC").Call(0)
	defer user32.NewProc("ReleaseDC").Call(0, hdcScreen)
	bf := blendFunc{Op: acSrcOver, Flags: 0, SrcConstAlpha: 255, AlphaFmt: acSrcAlpha}
	procUpdateLayeredWnd.Call(a.hwnd, hdcScreen, uintptr(unsafe.Pointer(&dstPos)),
		uintptr(unsafe.Pointer(&wSize)), a.hdcMem, uintptr(unsafe.Pointer(&srcPos)),
		uintptr(unsafe.Pointer(&sSize)), uintptr(unsafe.Pointer(&bf)), ulwAlpha, uintptr(0x02))
}

// applyVisibility 应用可见性(空闲隐藏)。
func applyVisibility(a *appState, show bool) {
	procShowWindow.Call(a.hwnd, boolShow(show))
	a.visible = show
}

func boolShow(v bool) uintptr {
	if v {
		return swShowNoActivate
	}
	return swHide
}

// killTimer 收尾清理。
func procKillTimerCfg(hwnd uintptr, id uintptr) {
	user32.NewProc("KillTimer").Call(hwnd, id)
}

// windowVisible 窗口当前是否可见。
func windowVisible() bool {
	app.mu.Lock()
	defer app.mu.Unlock()
	return app.visible
}

// stopDisplay 立即隐藏(空闲)。
func stopDisplay() {
	app.mu.Lock()
	defer app.mu.Unlock()
	applyVisibility(app, false)
}

// resumeDisplay 恢复显示。
func resumeDisplay() {
	app.mu.Lock()
	defer app.mu.Unlock()
	app.lastAct = time.Now()
	applyVisibility(app, true)
}

// setSpectating 设置观战模式并刷新。
func setSpectating(v bool) {
	app.mu.Lock()
	app.spectating = v
	app.mu.Unlock()
	wakeCollect(app)
}

// spectating 当前观战状态。
func spectating() bool {
	app.mu.Lock()
	defer app.mu.Unlock()
	return app.spectating
}
