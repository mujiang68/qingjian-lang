//go:build !windows

package main

// 非 Windows 平台的空实现：窗口/绘图功能保留接口，调用时给中文提示。

func windowOpen(w, h int, title string, scale int) {
	errf(0, "窗口功能现在只支持 Windows（这个系统上用不了 开窗口()）")
}
func windowClose()                        {}
func windowClosed() bool                  { return true }
func windowFlush()                        {}
func windowSize() (int, int)              { return 0, 0 }
func windowClear(color uint32)            {}
func windowRect(x, y, w, h int, c uint32) {}
func windowPoint(x, y int, c uint32)      {}
func windowLine(x1, y1, x2, y2 int, c uint32) {}
func windowText(x, y int, s string, c uint32, scale int) {}
func windowKeyDown(vk int) bool { return false }
func windowTakeKey() int        { return 0 }
func windowSleep(ms int)        {}
