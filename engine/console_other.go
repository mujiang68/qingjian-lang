//go:build !windows

package main

// 非 Windows 平台不需要改控制台代码页（终端默认就是 UTF-8）。
func setConsoleUTF8() {}
