package main

import "fmt"

// QJErr 是青简的所有用户可见错误：带行号的中文提示。
type QJErr struct {
	Msg  string
	Line int
}

func (e *QJErr) Error() string { return e.Msg }

// errf 抛出一个带行号的中文错误（panic 出来，由最外层统一接住）。
func errf(line int, format string, a ...any) {
	panic(&QJErr{Msg: fmt.Sprintf(format, a...), Line: line})
}

func formatErr(e *QJErr) string {
	if e.Line > 0 {
		return fmt.Sprintf("青简错误（第 %d 行）：%s", e.Line, e.Msg)
	}
	return "青简错误：" + e.Msg
}
