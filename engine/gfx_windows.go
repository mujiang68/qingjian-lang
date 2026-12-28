//go:build windows

package main

// 2D 窗口 / 绘图 / 键盘 —— 直接用 Windows 的 user32 + gdi32（纯 syscall，零第三方依赖）
//
// 思路：内存里开一块 32 位像素缓冲区（CreateDIBSection，每个 uint32 是 0x00RRGGBB），
// 青简程序用 清屏/画矩形/画线/写文字 往缓冲区里画，刷新() 时用 StretchBlt 放大贴到窗口上。
// 消息循环用 PeekMessage 非阻塞地抽，窗口关掉后 窗口已关() 变真。

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	gfxUser32   = syscall.NewLazyDLL("user32.dll")
	gfxGdi32    = syscall.NewLazyDLL("gdi32.dll")
	gfxKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW = gfxUser32.NewProc("RegisterClassExW")
	procCreateWindowExW  = gfxUser32.NewProc("CreateWindowExW")
	procDefWindowProcW   = gfxUser32.NewProc("DefWindowProcW")
	procShowWindow       = gfxUser32.NewProc("ShowWindow")
	procUpdateWindow     = gfxUser32.NewProc("UpdateWindow")
	procPeekMessageW     = gfxUser32.NewProc("PeekMessageW")
	procTranslateMessage = gfxUser32.NewProc("TranslateMessage")
	procDispatchMessageW = gfxUser32.NewProc("DispatchMessageW")
	procPostQuitMessage  = gfxUser32.NewProc("PostQuitMessage")
	procDestroyWindow    = gfxUser32.NewProc("DestroyWindow")
	procBeginPaint       = gfxUser32.NewProc("BeginPaint")
	procEndPaint         = gfxUser32.NewProc("EndPaint")
	procGetDC            = gfxUser32.NewProc("GetDC")
	procReleaseDC        = gfxUser32.NewProc("ReleaseDC")
	procGetClientRect    = gfxUser32.NewProc("GetClientRect")
	procAdjustWindowRect = gfxUser32.NewProc("AdjustWindowRect")
	procLoadCursorW      = gfxUser32.NewProc("LoadCursorW")

	procGetModuleHandleW = gfxKernel32.NewProc("GetModuleHandleW")

	procCreateCompatibleDC = gfxGdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection   = gfxGdi32.NewProc("CreateDIBSection")
	procSelectObject       = gfxGdi32.NewProc("SelectObject")
	procDeleteObject       = gfxGdi32.NewProc("DeleteObject")
	procDeleteDC           = gfxGdi32.NewProc("DeleteDC")
	procStretchBlt         = gfxGdi32.NewProc("StretchBlt")
	procSetStretchBltMode  = gfxGdi32.NewProc("SetStretchBltMode")
)

type gfxWndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type gfxMsg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	ptX      int32
	ptY      int32
	lPrivate uint32
}

type gfxRect struct {
	left, top, right, bottom int32
}

type gfxPaintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     gfxRect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type gfxBitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type gfxBitmapInfo struct {
	header gfxBitmapInfoHeader
	colors [1]uint32
}

type gfxState struct {
	hwnd      uintptr
	memDC     uintptr
	hBitmap   uintptr
	oldBitmap uintptr
	bits      []uint32
	bufW      int
	bufH      int
	scale     int
	winW      int
	winH      int
	keys      [256]bool
	keyQueue  []int
	closed    bool
	opened    bool
}

var gfx *gfxState
var gfxProc uintptr
var gfxClassPtr *uint16
var gfxClassRegistered bool

func gfxWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	g := gfx
	switch uint32(msg) {
	case 0x0002: // WM_DESTROY
		if g != nil {
			g.closed = true
		}
		procPostQuitMessage.Call(0)
		return 0
	case 0x000F: // WM_PAINT
		var ps gfxPaintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if g != nil {
			g.blitTo(hdc)
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x0014: // WM_ERASEBKGND：别擦，自己画
		return 1
	case 0x0100: // WM_KEYDOWN
		if g != nil {
			k := int(wParam & 0xFF)
			g.keys[k] = true
			// bit 30 = 之前已经按下（按住不放的自动重复），自动重复不进队列
			if lParam&0x40000000 == 0 && len(g.keyQueue) < 64 {
				g.keyQueue = append(g.keyQueue, k)
			}
		}
		return 0
	case 0x0101: // WM_KEYUP
		if g != nil {
			g.keys[int(wParam&0xFF)] = false
		}
		return 0
	case 0x0010: // WM_CLOSE
		procDestroyWindow.Call(hwnd)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func (g *gfxState) pump() {
	var m gfxMsg
	for {
		r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1 /*PM_REMOVE*/)
		if r == 0 {
			break
		}
		if m.message == 0x0012 { // WM_QUIT
			g.closed = true
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (g *gfxState) blitTo(hdc uintptr) {
	if g.memDC == 0 || g.bits == nil {
		return
	}
	var rc gfxRect
	procGetClientRect.Call(g.hwnd, uintptr(unsafe.Pointer(&rc)))
	cw, ch := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if cw <= 0 || ch <= 0 {
		return
	}
	if g.hwnd == 0 {
		return
	}
	procSetStretchBltMode.Call(hdc, 3) // COLORONCOLOR：最近邻放大，像素不糊
	procStretchBlt.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), g.memDC, 0, 0, uintptr(g.bufW), uintptr(g.bufH), 0x00CC0020 /*SRCCOPY*/)
}

func gfxEnsure() *gfxState {
	if gfx == nil || !gfx.opened {
		errf(0, "还没开窗口呢：先调用 开窗口(宽, 高, \"标题\")")
	}
	return gfx
}

// ---------- 给青简用的底层函数 ----------

func windowOpen(w, h int, title string, scale int) {
	if w < 16 || h < 16 || w > 4096 || h > 4096 {
		errf(0, "开窗口() 的宽高要在 16~4096 之间（现在 %d × %d）", w, h)
	}
	if scale < 1 || scale > 8 {
		errf(0, "开窗口() 的缩放倍数要在 1~8 之间（现在是 %d）", scale)
	}
	if gfx != nil && gfx.opened {
		errf(0, "窗口已经开着呢，先 关窗口() 再开新的")
	}
	runtime.LockOSThread()

	if gfxProc == 0 {
		gfxProc = syscall.NewCallback(gfxWndProc)
	}

	clsName := "QingJianGfxWindow"
	if gfxClassPtr == nil {
		gfxClassPtr, _ = syscall.UTF16PtrFromString(clsName)
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)

	if !gfxClassRegistered {
		cursor, _, _ := procLoadCursorW.Call(0, uintptr(32512)) // IDC_ARROW
		var wc gfxWndClassEx
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		wc.style = 0x0002 | 0x0001 // CS_HREDRAW | CS_VREDRAW
		wc.lpfnWndProc = gfxProc
		wc.hInstance = hInst
		wc.hCursor = cursor
		wc.hbrBackground = 0
		wc.lpszClassName = gfxClassPtr
		atom, _, lastErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			if e, ok := lastErr.(syscall.Errno); !ok || e != 1410 { // 1410 = ERROR_CLASS_ALREADY_EXISTS
				errf(0, "开窗口失败：注册窗口类没成功（错误 %v）", lastErr)
			}
		}
		gfxClassRegistered = true
	}

	// 先建内存位图（32 位，顶行在前）
	screenDC, _, _ := procGetDC.Call(0)
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		errf(0, "开窗口失败：CreateCompatibleDC 没成功")
	}
	var bi gfxBitmapInfo
	bi.header.biSize = uint32(unsafe.Sizeof(gfxBitmapInfoHeader{}))
	bi.header.biWidth = int32(w)
	bi.header.biHeight = -int32(h) // 负高度 = 顶行在前
	bi.header.biPlanes = 1
	bi.header.biBitCount = 32
	bi.header.biCompression = 0 // BI_RGB
	var bitsPtr unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	if hbm == 0 {
		procDeleteDC.Call(memDC)
		procReleaseDC.Call(0, screenDC)
		errf(0, "开窗口失败：CreateDIBSection 没成功")
	}
	oldBmp, _, _ := procSelectObject.Call(memDC, hbm)
	procReleaseDC.Call(0, screenDC)

	g := &gfxState{
		memDC:     memDC,
		hBitmap:   hbm,
		oldBitmap: oldBmp,
		bits:      unsafe.Slice((*uint32)(bitsPtr), w*h),
		bufW:      w,
		bufH:      h,
		scale:     scale,
		winW:      w * scale,
		winH:      h * scale,
		opened:    true,
	}
	// 先放好 gfx，窗口创建过程里的消息进 wndProc 时能拿到状态
	gfx = g

	const wsOverlappedWindow = 0x00CF0000
	const wsVisible = 0x10000000
	rc := gfxRect{0, 0, int32(g.winW), int32(g.winH)}
	procAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), 0, wsOverlappedWindow)
	outW := int(rc.right - rc.left)
	outH := int(rc.bottom - rc.top)

	titlePtr, _ := syscall.UTF16PtrFromString(title)
	hwnd, _, lastErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(gfxClassPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(wsOverlappedWindow|wsVisible),
		80, 60,
		uintptr(outW), uintptr(outH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		// 回滚
		procSelectObject.Call(memDC, oldBmp)
		procDeleteObject.Call(hbm)
		procDeleteDC.Call(memDC)
		gfx = nil
		errf(0, "开窗口失败：CreateWindowExW 没成功（错误 %v）", lastErr)
	}
	g.hwnd = hwnd
	procShowWindow.Call(hwnd, 5) // SW_SHOW
	procUpdateWindow.Call(hwnd)
	g.pump()
}

func windowClose() {
	g := gfx
	if g == nil || !g.opened {
		return
	}
	if !g.closed {
		procDestroyWindow.Call(g.hwnd)
		g.pump()
	}
	g.closed = true
	if g.memDC != 0 && g.hBitmap != 0 {
		procSelectObject.Call(g.memDC, g.oldBitmap)
		procDeleteObject.Call(g.hBitmap)
		procDeleteDC.Call(g.memDC)
	}
	g.hBitmap = 0
	g.memDC = 0
	g.bits = nil
	g.opened = false
}

func windowClosed() bool {
	if gfx == nil || !gfx.opened {
		return true
	}
	gfx.pump()
	return gfx.closed
}

func windowFlush() {
	g := gfxEnsure()
	g.pump()
	if g.closed {
		return
	}
	hdc, _, _ := procGetDC.Call(g.hwnd)
	if hdc != 0 {
		g.blitTo(hdc)
		procReleaseDC.Call(g.hwnd, hdc)
	}
}

func windowSize() (int, int) {
	g := gfxEnsure()
	return g.bufW, g.bufH
}

func windowClear(color uint32) {
	g := gfxEnsure()
	if g.closed || g.bits == nil {
		return
	}
	c := color & 0xFFFFFF
	for i := range g.bits {
		g.bits[i] = c
	}
}

func windowRect(x, y, w, h int, color uint32) {
	g := gfxEnsure()
	if g.closed || g.bits == nil || w <= 0 || h <= 0 {
		return
	}
	x0, y0, x1, y1 := x, y, x+w, y+h
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > g.bufW {
		x1 = g.bufW
	}
	if y1 > g.bufH {
		y1 = g.bufH
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	c := color & 0xFFFFFF
	for yy := y0; yy < y1; yy++ {
		base := yy * g.bufW
		for xx := x0; xx < x1; xx++ {
			g.bits[base+xx] = c
		}
	}
}

func windowPoint(x, y int, color uint32) {
	g := gfxEnsure()
	if g.closed || g.bits == nil {
		return
	}
	if x < 0 || x >= g.bufW || y < 0 || y >= g.bufH {
		return
	}
	g.bits[y*g.bufW+x] = color & 0xFFFFFF
}

func windowLine(x1, y1, x2, y2 int, color uint32) {
	g := gfxEnsure()
	if g.closed || g.bits == nil {
		return
	}
	c := color & 0xFFFFFF
	dx := x2 - x1
	if dx < 0 {
		dx = -dx
	}
	dy := y2 - y1
	if dy < 0 {
		dy = -dy
	}
	sx := 1
	if x1 > x2 {
		sx = -1
	}
	sy := 1
	if y1 > y2 {
		sy = -1
	}
	err := dx - dy
	for {
		if x1 >= 0 && x1 < g.bufW && y1 >= 0 && y1 < g.bufH {
			g.bits[y1*g.bufW+x1] = c
		}
		if x1 == x2 && y1 == y2 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x1 += sx
		}
		if e2 < dx {
			err += dx
			y1 += sy
		}
	}
}

func windowText(x, y int, s string, color uint32, scale int) {
	g := gfxEnsure()
	if g.closed || g.bits == nil {
		return
	}
	if scale < 1 {
		scale = 1
	}
	c := color & 0xFFFFFF
	cx := x
	for _, r := range s {
		glyph := gfxGlyph(r)
		for row := 0; row < 7; row++ {
			line := glyph[row]
			for col := 0; col < 5; col++ {
				if line[col] != '1' {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						px := cx + col*scale + dx
						py := y + row*scale + dy
						if px >= 0 && px < g.bufW && py >= 0 && py < g.bufH {
							g.bits[py*g.bufW+px] = c
						}
					}
				}
			}
		}
		cx += 6 * scale
	}
}

func windowKeyDown(vk int) bool {
	g := gfxEnsure()
	if vk < 0 || vk > 255 {
		return false
	}
	g.pump()
	return g.keys[vk]
}

func windowTakeKey() int {
	g := gfxEnsure()
	g.pump()
	if len(g.keyQueue) == 0 {
		return 0
	}
	k := g.keyQueue[0]
	g.keyQueue = g.keyQueue[1:]
	return k
}

func windowSleep(ms int) {
	if ms < 0 {
		ms = 0
	}
	if gfx != nil && gfx.opened && !gfx.closed {
		gfx.pump()
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

// ---------- 5×7 点阵字库（半角，大写；小写自动转大写） ----------

var gfxFont = map[rune][7]string{
	' ': {"00000", "00000", "00000", "00000", "00000", "00000", "00000"},
	'0': {"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	'1': {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	'2': {"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
	'3': {"11111", "00010", "00100", "00010", "00001", "10001", "01110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	'6': {"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
	'A': {"01110", "10001", "10001", "11111", "10001", "10001", "10001"},
	'B': {"11110", "10001", "10001", "11110", "10001", "10001", "11110"},
	'C': {"01110", "10001", "10000", "10000", "10000", "10001", "01110"},
	'D': {"11110", "10001", "10001", "10001", "10001", "10001", "11110"},
	'E': {"11111", "10000", "10000", "11110", "10000", "10000", "11111"},
	'F': {"11111", "10000", "10000", "11110", "10000", "10000", "10000"},
	'G': {"01110", "10001", "10000", "10111", "10001", "10001", "01111"},
	'H': {"10001", "10001", "10001", "11111", "10001", "10001", "10001"},
	'I': {"01110", "00100", "00100", "00100", "00100", "00100", "01110"},
	'J': {"00111", "00010", "00010", "00010", "00010", "10010", "01100"},
	'K': {"10001", "10010", "10100", "11000", "10100", "10010", "10001"},
	'L': {"10000", "10000", "10000", "10000", "10000", "10000", "11111"},
	'M': {"10001", "11011", "10101", "10101", "10001", "10001", "10001"},
	'N': {"10001", "11001", "10101", "10011", "10001", "10001", "10001"},
	'O': {"01110", "10001", "10001", "10001", "10001", "10001", "01110"},
	'P': {"11110", "10001", "10001", "11110", "10000", "10000", "10000"},
	'Q': {"01110", "10001", "10001", "10001", "10101", "10010", "01101"},
	'R': {"11110", "10001", "10001", "11110", "10100", "10010", "10001"},
	'S': {"01111", "10000", "10000", "01110", "00001", "00001", "11110"},
	'T': {"11111", "00100", "00100", "00100", "00100", "00100", "00100"},
	'U': {"10001", "10001", "10001", "10001", "10001", "10001", "01110"},
	'V': {"10001", "10001", "10001", "10001", "10001", "01010", "00100"},
	'W': {"10001", "10001", "10001", "10101", "10101", "11011", "10001"},
	'X': {"10001", "10001", "01010", "00100", "01010", "10001", "10001"},
	'Y': {"10001", "10001", "01010", "00100", "00100", "00100", "00100"},
	'Z': {"11111", "00001", "00010", "00100", "01000", "10000", "11111"},
	':': {"00000", "00100", "00100", "00000", "00100", "00100", "00000"},
	'!': {"00100", "00100", "00100", "00100", "00100", "00000", "00100"},
	'-': {"00000", "00000", "00000", "11111", "00000", "00000", "00000"},
	'.': {"00000", "00000", "00000", "00000", "00000", "00100", "00000"},
	'?': {"01110", "10001", "00001", "00010", "00100", "00000", "00100"},
	'/': {"00001", "00010", "00010", "00100", "01000", "01000", "10000"},
	'+': {"00000", "00100", "00100", "11111", "00100", "00100", "00000"},
	',': {"00000", "00000", "00000", "00000", "00100", "00100", "01000"},
	'=': {"00000", "00000", "11111", "00000", "11111", "00000", "00000"},
	'(': {"00010", "00100", "01000", "01000", "01000", "00100", "00010"},
	')': {"01000", "00100", "00010", "00010", "00010", "00100", "01000"},
	'%': {"11001", "11010", "00010", "00100", "01000", "01011", "10011"},
}

func gfxGlyph(r rune) [7]string {
	if r >= 'a' && r <= 'z' {
		r = r - 'a' + 'A'
	}
	if gl, ok := gfxFont[r]; ok {
		return gl
	}
	return gfxFont['?']
}
