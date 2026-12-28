package main

// 青简的“2D 图形标准库”：窗口、像素绘制、键盘、延时。
// 底层实现见 gfx_windows.go（Windows 真窗口）和 gfx_stub.go（其他平台占位）。
// 这些名字会被注册进内置函数表，青简程序直接调用。

func bOpenWindow(ev *Evaluator, args []Value) Value {
	argc("开窗口", args, 3, 4)
	w := asInt(args[0], 0, "开窗口() 的宽度")
	h := asInt(args[1], 0, "开窗口() 的高度")
	title, ok := args[2].(string)
	if !ok {
		errf(0, "开窗口() 的标题要是一段文字")
	}
	scale := 1
	if len(args) == 4 {
		scale = asInt(args[3], 0, "开窗口() 的缩放倍数")
	}
	windowOpen(w, h, title, scale)
	return true
}

func bCloseWindow(ev *Evaluator, args []Value) Value {
	argc("关窗口", args, 0, 0)
	windowClose()
	return nil
}

func bWindowClosed(ev *Evaluator, args []Value) Value {
	argc("窗口已关", args, 0, 0)
	return windowClosed()
}

func bWindowWidth(ev *Evaluator, args []Value) Value {
	argc("窗口宽", args, 0, 0)
	w, _ := windowSize()
	return float64(w)
}

func bWindowHeight(ev *Evaluator, args []Value) Value {
	argc("窗口高", args, 0, 0)
	_, h := windowSize()
	return float64(h)
}

func bColor(ev *Evaluator, args []Value) Value {
	argc("颜色", args, 3, 3)
	r := clamp255(asInt(args[0], 0, "颜色() 的红色"))
	g := clamp255(asInt(args[1], 0, "颜色() 的绿色"))
	b := clamp255(asInt(args[2], 0, "颜色() 的蓝色"))
	return float64(uint32(r)<<16 | uint32(g)<<8 | uint32(b))
}

func clamp255(n int) int {
	if n < 0 {
		return 0
	}
	if n > 255 {
		return 255
	}
	return n
}

func colorArg(v Value, what string) uint32 {
	f, ok := asNum(v)
	if !ok {
		errf(0, "%s 必须是颜色（用 颜色(红, 绿, 蓝) 生成）", what)
	}
	return uint32(int64(f)) & 0xFFFFFF
}

func bClearScreen(ev *Evaluator, args []Value) Value {
	argc("清屏", args, 1, 1)
	windowClear(colorArg(args[0], "清屏() 的颜色"))
	return nil
}

func bDrawPoint(ev *Evaluator, args []Value) Value {
	argc("画点", args, 3, 3)
	x := asInt(args[0], 0, "画点() 的 x")
	y := asInt(args[1], 0, "画点() 的 y")
	windowPoint(x, y, colorArg(args[2], "画点() 的颜色"))
	return nil
}

func bDrawRect(ev *Evaluator, args []Value) Value {
	argc("画矩形", args, 5, 5)
	x := asInt(args[0], 0, "画矩形() 的 x")
	y := asInt(args[1], 0, "画矩形() 的 y")
	w := asInt(args[2], 0, "画矩形() 的宽")
	h := asInt(args[3], 0, "画矩形() 的高")
	windowRect(x, y, w, h, colorArg(args[4], "画矩形() 的颜色"))
	return nil
}

func bDrawLine(ev *Evaluator, args []Value) Value {
	argc("画线", args, 5, 5)
	x1 := asInt(args[0], 0, "画线() 的 x1")
	y1 := asInt(args[1], 0, "画线() 的 y1")
	x2 := asInt(args[2], 0, "画线() 的 x2")
	y2 := asInt(args[3], 0, "画线() 的 y2")
	windowLine(x1, y1, x2, y2, colorArg(args[4], "画线() 的颜色"))
	return nil
}

func bDrawText(ev *Evaluator, args []Value) Value {
	argc("写文字", args, 4, 5)
	x := asInt(args[0], 0, "写文字() 的 x")
	y := asInt(args[1], 0, "写文字() 的 y")
	s, ok := args[2].(string)
	if !ok {
		errf(0, "写文字() 要写的得是文字")
	}
	color := colorArg(args[3], "写文字() 的颜色")
	scale := 1
	if len(args) == 5 {
		scale = asInt(args[4], 0, "写文字() 的放大倍数")
	}
	windowText(x, y, s, color, scale)
	return nil
}

func bFlush(ev *Evaluator, args []Value) Value {
	argc("刷新", args, 0, 0)
	windowFlush()
	return nil
}

func bKeyDown(ev *Evaluator, args []Value) Value {
	argc("按键", args, 1, 1)
	vk := asInt(args[0], 0, "按键() 的键码")
	return windowKeyDown(vk)
}

func bTakeKey(ev *Evaluator, args []Value) Value {
	argc("取按键", args, 0, 0)
	return float64(windowTakeKey())
}

func bSleep(ev *Evaluator, args []Value) Value {
	argc("延时", args, 1, 1)
	ms := asInt(args[0], 0, "延时() 的毫秒数")
	windowSleep(ms)
	return nil
}

var gfxBuiltins = map[string]func(*Evaluator, []Value) Value{
	"开窗口":  bOpenWindow,
	"关窗口":  bCloseWindow,
	"窗口已关": bWindowClosed,
	"窗口宽":  bWindowWidth,
	"窗口高":  bWindowHeight,
	"颜色":   bColor,
	"清屏":   bClearScreen,
	"画点":   bDrawPoint,
	"画矩形":  bDrawRect,
	"画线":   bDrawLine,
	"写文字":  bDrawText,
	"刷新":   bFlush,
	"按键":   bKeyDown,
	"取按键":  bTakeKey,
	"延时":   bSleep,
}

func init() {
	for name, fn := range gfxBuiltins {
		builtins[name] = fn
	}
}
