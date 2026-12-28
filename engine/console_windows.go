//go:build windows

package main

import "syscall"

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procSetConsoleOutputCP = kernel32.NewProc("SetConsoleOutputCP")
	procSetConsoleCP       = kernel32.NewProc("SetConsoleCP")
)

// setConsoleUTF8 把 Windows 控制台的输入/输出代码页切到 UTF-8（65001），
// 这样中文输出和中文输入都不会乱码。
func setConsoleUTF8() {
	procSetConsoleOutputCP.Call(uintptr(65001))
	procSetConsoleCP.Call(uintptr(65001))
}
