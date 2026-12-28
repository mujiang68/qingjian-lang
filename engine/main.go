package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const helpText = `青简 —— 用中文写程序的语言（附：青简比特 · 用 0 和 1 写的指令体系）

用法：
  青简 程序.qj          运行一个青简程序
  青简                   进入交互模式
  青简 -e "代码"         直接运行一段代码
  青简 --检查 程序.qj     只做版本检查和语法检查，不运行
  青简 程序.qjb          运行比特程序（纯 0/1，见「青简 比特 --帮助」）
  青简 比特 ...          青简比特：0/1 指令体系（运行 / 汇编 / 反汇编）
  青简 --版本            查看语言版本与引擎版本
  青简 --帮助            显示这份帮助
`

var stdin = bufio.NewReaderSize(os.Stdin, 1<<16)

// readStdinLine 读一行（不带换行符）。第二个返回值：false 表示输入到头了。
func readStdinLine() (string, bool) {
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		return "", false
	}
	line = strings.TrimRight(line, "\r\n")
	return line, true
}

func main() {
	setConsoleUTF8()
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		return repl()
	}
	switch args[0] {
	case "-v", "--version", "--版本", "版本":
		fmt.Printf("青简 %s ｜ 引擎 %s ｜ 比特格式 %d\n", LangVersion, EngineVersion, bitFormatVersion)
		return 0
	case "-h", "--help", "--帮助", "帮助":
		fmt.Print(helpText)
		return 0
	case "-e":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, `用法：青简 -e "代码"`)
			return 2
		}
		wd, _ := os.Getwd()
		ev := NewEvaluator(wd)
		if execSource(ev, args[1], false) {
			return 0
		}
		return 1
	case "--检查", "检查":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "用法：青简 --检查 程序.qj")
			return 2
		}
		return checkFile(args[1])
	case "比特", "比特机", "qjb":
		return runBitCLI(args[1:])
	}
	return runFile(args[0])
}

func runFile(path string) int {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".qjb", ".qja":
		return runBitFile(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "青简：找不到文件「%s」\n", path)
		return 2
	}
	abs, _ := filepath.Abs(path)
	ev := NewEvaluator(filepath.Dir(abs))
	if execSource(ev, string(data), false) {
		return 0
	}
	return 1
}

// checkFile 只做版本判定 + 语法检查，不执行。
func checkFile(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "青简：找不到文件「%s」\n", path)
		return 2
	}
	src := string(data)

	h := parseHeader(src)
	if !h.Has {
		fmt.Printf("版本检查：文件没有写版本头，按「青简 %s」处理 —— 通过。\n", LangVersion)
	} else if e := checkHeader(h); e != nil {
		fmt.Fprintln(os.Stderr, formatErr(e))
		return 1
	} else {
		fmt.Printf("版本检查：程序声明「青简 %d.%d」，引擎 %s 可以运行 —— 通过。\n", h.Major, h.Minor, EngineVersion)
	}

	ok := true
	func() {
		defer func() {
			if r := recover(); r != nil {
				ok = false
				if qe, is := r.(*QJErr); is {
					fmt.Fprintln(os.Stderr, formatErr(qe))
				} else {
					fmt.Fprintln(os.Stderr, "青简内部错误：", r)
				}
			}
		}()
		toks := lex(src)
		(&Parser{toks: toks}).parseProgram()
	}()
	if !ok {
		return 1
	}
	fmt.Println("语法检查：通过。")
	return 0
}

// execSource：解析并运行一段源码。echo=true 时（交互模式），单条表达式直接打印结果。
func execSource(ev *Evaluator, src string, echo bool) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if qe, is := r.(*QJErr); is {
				fmt.Fprintln(os.Stderr, formatErr(qe))
			} else {
				fmt.Fprintln(os.Stderr, "青简内部错误：", r)
			}
			ok = false
		}
	}()

	h := parseHeader(src)
	if e := checkHeader(h); e != nil {
		panic(e)
	}
	toks := lex(src)
	prog := (&Parser{toks: toks}).parseProgram()

	if echo && len(prog.Stmts) == 1 {
		if es, is := prog.Stmts[0].(*ExprStmt); is {
			v := ev.eval(es.X, ev.globals)
			if v != nil {
				fmt.Println(toText(v, false))
			}
			return true
		}
	}

	sig := ev.execBlock(prog, ev.globals)
	if sig != nil {
		switch sig.kind {
		case sigBreak:
			fmt.Fprintln(os.Stderr, "青简错误：「跳出」只能写在循环里面")
		case sigContinue:
			fmt.Fprintln(os.Stderr, "青简错误：「跳过」只能写在循环里面")
		case sigReturn:
			fmt.Fprintln(os.Stderr, "青简错误：「返」只能写在法（函数）里面")
		}
		return false
	}
	return true
}

func repl() int {
	wd, _ := os.Getwd()
	ev := NewEvaluator(wd)
	fmt.Printf("青简 %s（引擎 %s）—— 用中文写程序\n", LangVersion, EngineVersion)
	fmt.Println("直接输入代码回车运行；以「：」结尾的代码块，空一行执行。输入「离开」退出。")
	fmt.Println()

	var buf []string
	for {
		prompt := "青简> "
		if len(buf) > 0 {
			prompt = "   ...  "
		}
		fmt.Print(prompt)
		line, ok := readStdinLine()
		if !ok {
			fmt.Println()
			break
		}
		if len(buf) == 0 {
			s := strings.TrimSpace(line)
			if s == "" {
				continue
			}
			if s == "离开" || s == "退出" || s == "exit" || s == "quit" {
				break
			}
			if strings.HasSuffix(s, "：") || strings.HasSuffix(s, ":") {
				buf = append(buf, line)
				continue
			}
			execSource(ev, line, true)
		} else {
			if strings.TrimSpace(line) == "" {
				src := strings.Join(buf, "\n")
				buf = nil
				execSource(ev, src, true)
			} else {
				buf = append(buf, line)
			}
		}
	}
	return 0
}
