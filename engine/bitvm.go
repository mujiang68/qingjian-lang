package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ===== 青简比特机（.qjb）—— 程序本身就是 0 和 1 =====
//
// 文件结构（只允许 0、1 和空白，空白只为看起来方便）：
//
//	[8 位 格式版本号] [16 位格] [16 位格] ...
//
// 版本号目前只有 00000001（= 1）。
//
// 每个 16 位格：OOOO AA BB IIIIIIII
//
//	OOOO     4 位 操作码（16 种）
//	AA       2 位 甲寄存器号（R0~R3）
//	BB       2 位 乙寄存器号（R0~R3）
//	IIIIIIII 8 位 立即数 / 地址 / 字符码（0~255）
//
// 例外：「印文」(1110) 占两格 —— 第一格是操作码本身，第二格是 16 位 Unicode 码点。
// 地址数的是"第几格"（16 位一格，从 0 开始，印文 的字符码格也算一格）。

const bitFormatVersion = 1

// 16 个操作码
const (
	opHalt   byte = 0  // 停
	opSet    byte = 1  // 置数  R甲 = 立即数
	opAdd    byte = 2  // 加    R甲 += R乙
	opSub    byte = 3  // 减    R甲 -= R乙
	opMul    byte = 4  // 乘    R甲 *= R乙
	opDiv    byte = 5  // 除    R甲 /= R乙（整数，向零取整）
	opMod    byte = 6  // 取余  R甲 %= R乙
	opPrint  byte = 7  // 印数  打印 R甲（十进制，带换行）
	opPutc   byte = 8  // 印符  打印码点为 R甲 的字符（不带换行）
	opJump   byte = 9  // 跳    跳到 地址
	opJz     byte = 10 // 零跳  R甲 == 0 时跳到 地址
	opJnz    byte = 11 // 非零跳 R甲 != 0 时跳到 地址
	opJeq    byte = 12 // 等跳  R甲 == R乙 时跳到 地址
	opJlt    byte = 13 // 小跳  R甲 < R乙 时跳到 地址
	opPrintc byte = 14 // 印文  下一格是 Unicode 码点，打印这个字
	opRead   byte = 15 // 读入  从键盘读一个整数到 R甲
)

var bitOpNames = [16]string{
	"停", "置数", "加", "减", "乘", "除", "取余", "印数",
	"印符", "跳", "零跳", "非零跳", "等跳", "小跳", "印文", "读入",
}

var bitOpAlias = map[string]byte{
	"停止": opHalt,
	"加数": opAdd,
	"加":  opAdd,
}

const bitHelpText = `青简比特 —— 用 0 和 1 直接写的指令体系（.qjb 文件）

用法：
  青简 比特 程序.qjb                    运行比特程序（纯 0/1）
  青简 比特 源码.qja                    把中文助记符汇编成 0/1 后直接运行
  青简 比特 --汇编 源码.qja 输出.qjb     只汇编，生成 .qjb 文件
  青简 比特 --反汇编 程序.qjb            把 0/1 翻回中文助记符（带每格原始位）
  青简 比特 --版本                      查看比特格式版本

文件格式（空白可随便加，只看 0 和 1）：
  开头 8 位：格式版本号 00000001
  之后每 16 位一格：OOOO AA BB IIIIIIII
     OOOO      操作码（4 位，共 16 种）
     AA / BB   寄存器 R0~R3（各 2 位）
     IIIIIIII  8 位 立即数 / 地址 / 字符码（0~255）

  例：  0001 00 00 00000001   →  置数 R0 1
        0010 00 01 00000000   →  加 R0 R1
        0111 00 00 00000000   →  印数 R0
        0000 00 00 00000000   →  停

  16 个操作码（按 0000~1111 排）：
    0000 停      0001 置数    0010 加      0011 减
    0100 乘      0101 除      0110 取余    0111 印数
    1000 印符    1001 跳      1010 零跳    1011 非零跳
    1100 等跳    1101 小跳    1110 印文    1111 读入

  只有「印文」(1110) 占两格：第二格 16 位是 Unicode 码点（够写全部常用汉字）。
  地址 = 第几格（16 位一格，从 0 开始数；版本号那 8 位不算）。`

// bitInstr 是一条解开后的指令。
type bitInstr struct {
	word int   // 位于第几格（16 位一格，从 0 开始）
	op   byte  // 操作码 0~15
	a, b byte  // 甲、乙寄存器 0~3
	imm  byte  // 8 位立即数 / 地址
	text rune  // 印文 的字符
	raw  uint16 // 这一格的原始 16 位
}

// bitWord 把各字段拼成一个 16 位的格。
func bitWord(op, a, b byte, imm int) uint16 {
	return uint16(op&0xF)<<12 | uint16(a&3)<<10 | uint16(b&3)<<8 | uint16(imm&0xFF)
}

// wordBits 把一格变成 16 个 0/1。
func wordBits(w uint16) string {
	s := strconv.FormatUint(uint64(w), 2)
	for len(s) < 16 {
		s = "0" + s
	}
	return s
}

// bitsFromText 从 .qjb 文本里只挑出 0 和 1，别的字符一律报错（空白除外）。
func bitsFromText(src string) (string, error) {
	var sb strings.Builder
	line := 1
	for _, r := range src {
		switch r {
		case '\n':
			line++
		case ' ', '\t', '\r', '　', '\ufeff':
			// 空白，忽略
		case '0', '1':
			sb.WriteRune(r)
		default:
			return "", fmt.Errorf("比特程序里只能有 0 和 1（第 %d 行出现了「%c」）", line, r)
		}
	}
	return sb.String(), nil
}

// decodeBits 把 0/1 串解成指令表，同时返回总格数。
func decodeBits(bits string) ([]bitInstr, int, error) {
	if len(bits) < 8 {
		return nil, 0, fmt.Errorf("太短了：开头要有 8 位格式版本号（现在是 %d 位）", len(bits))
	}
	ver, _ := strconv.ParseUint(bits[:8], 2, 16)
	if int(ver) != bitFormatVersion {
		return nil, 0, fmt.Errorf("不认识的格式版本 %d（本引擎只认版本 %d，二进制是 00000001）", ver, bitFormatVersion)
	}
	rest := bits[8:]
	if len(rest) == 0 {
		return nil, 0, fmt.Errorf("只有版本号，后面没有指令")
	}
	if len(rest)%16 != 0 {
		return nil, 0, fmt.Errorf("指令区有 %d 位，不是 16 的整数倍（每格 16 位；是不是少写或多写了几位？）", len(rest))
	}
	total := len(rest) / 16
	var out []bitInstr
	for w := 0; w < total; {
		val, _ := strconv.ParseUint(rest[w*16:(w+1)*16], 2, 16)
		word := uint16(val)
		in := bitInstr{word: w, op: byte(word >> 12), a: byte((word >> 10) & 3), b: byte((word >> 8) & 3), imm: byte(word & 0xFF), raw: word}
		if in.op == opPrintc {
			if w+1 >= total {
				return nil, 0, fmt.Errorf("第 %d 格的「印文」后面少了一格字符码（要再写 16 位）", w)
			}
			cpv, _ := strconv.ParseUint(rest[(w+1)*16:(w+2)*16], 2, 16)
			cp := rune(cpv)
			if !isPrintableRune(cp) {
				return nil, 0, fmt.Errorf("第 %d 格「印文」的字符码 %d 不是有效字符", w+1, cpv)
			}
			in.text = cp
			out = append(out, in)
			w += 2
			continue
		}
		out = append(out, in)
		w++
	}
	return out, total, nil
}

func isPrintableRune(r rune) bool {
	if r == '\n' || r == '\t' {
		return true
	}
	return r >= 0x20 && r <= 0xFFFF && !(r >= 0xD800 && r <= 0xDFFF)
}

// runBits 执行一个比特程序，结果直接打到屏幕上。
func runBits(bits string) error {
	prog, total, err := decodeBits(bits)
	if err != nil {
		return err
	}
	byWord := make(map[int]int, len(prog))
	for i, in := range prog {
		byWord[in.word] = i
	}
	var regs [4]int64
	pc := 0
	const maxSteps = 20_000_000
	for steps := 0; ; steps++ {
		if steps > maxSteps {
			return fmt.Errorf("跑了 %d 步还没停，可能是死循环（检查「跳」和条件跳的地址）", maxSteps)
		}
		idx, ok := byWord[pc]
		if !ok {
			if pc < 0 || pc >= total {
				return fmt.Errorf("程序计数器跑到了第 %d 格，指令区只有 %d 格（是不是忘了写「停」，或跳转地址写错了？）", pc, total)
			}
			return fmt.Errorf("程序计数器落在第 %d 格——那是「印文」的字符码，不是指令开头（地址要指向指令）", pc)
		}
		in := prog[idx]
		switch in.op {
		case opHalt:
			return nil
		case opSet:
			regs[in.a] = int64(in.imm)
			pc++
		case opAdd:
			regs[in.a] += regs[in.b]
			pc++
		case opSub:
			regs[in.a] -= regs[in.b]
			pc++
		case opMul:
			regs[in.a] *= regs[in.b]
			pc++
		case opDiv:
			if regs[in.b] == 0 {
				return fmt.Errorf("第 %d 格「除」：除数是 0", in.word)
			}
			regs[in.a] /= regs[in.b]
			pc++
		case opMod:
			if regs[in.b] == 0 {
				return fmt.Errorf("第 %d 格「取余」：除数是 0", in.word)
			}
			regs[in.a] %= regs[in.b]
			pc++
		case opPrint:
			fmt.Println(regs[in.a])
			pc++
		case opPutc:
			r := regs[in.a]
			if r < 0 || r > 0xFFFF || !isPrintableRune(rune(r)) {
				return fmt.Errorf("第 %d 格「印符」：R%d 的值 %d 不是可显示的字符码（0~65535，常用 32~65535；9=制表，10=换行）", in.word, in.a, r)
			}
			fmt.Print(string(rune(r)))
			pc++
		case opJump:
			pc = int(in.imm)
		case opJz:
			if regs[in.a] == 0 {
				pc = int(in.imm)
			} else {
				pc++
			}
		case opJnz:
			if regs[in.a] != 0 {
				pc = int(in.imm)
			} else {
				pc++
			}
		case opJeq:
			if regs[in.a] == regs[in.b] {
				pc = int(in.imm)
			} else {
				pc++
			}
		case opJlt:
			if regs[in.a] < regs[in.b] {
				pc = int(in.imm)
			} else {
				pc++
			}
		case opPrintc:
			fmt.Print(string(in.text))
			pc += 2
		case opRead:
			line, ok := readStdinLine()
			if !ok {
				return fmt.Errorf("第 %d 格「读入」：键盘输入已经结束了，没读到整数", in.word)
			}
			s := strings.TrimSpace(line)
			v, e := strconv.ParseInt(s, 10, 64)
			if e != nil {
				return fmt.Errorf("第 %d 格「读入」：要一个整数，读到的是「%s」", in.word, s)
			}
			regs[in.a] = v
			pc++
		default:
			return fmt.Errorf("第 %d 格：不认识的操作码 %d", in.word, in.op)
		}
	}
}

// formatBitInstr 把一条指令写成中文助记符。
func formatBitInstr(in bitInstr) string {
	switch in.op {
	case opHalt:
		return "停"
	case opSet:
		return fmt.Sprintf("置数 R%d %d", in.a, in.imm)
	case opAdd, opSub, opMul, opDiv, opMod:
		return fmt.Sprintf("%s R%d R%d", bitOpNames[in.op], in.a, in.b)
	case opPrint, opPutc, opRead:
		return fmt.Sprintf("%s R%d", bitOpNames[in.op], in.a)
	case opJump:
		return fmt.Sprintf("跳 %d", in.imm)
	case opJz, opJnz:
		return fmt.Sprintf("%s R%d %d", bitOpNames[in.op], in.a, in.imm)
	case opJeq, opJlt:
		return fmt.Sprintf("%s R%d R%d %d", bitOpNames[in.op], in.a, in.b, in.imm)
	case opPrintc:
		return fmt.Sprintf("印文 %s（码点 %d，占 2 格）", string(in.text), in.text)
	}
	return fmt.Sprintf("未知操作码 %d", in.op)
}

// disasmBits 把 0/1 程序翻成带原始位的助记符清单。
func disasmBits(bits string) (string, error) {
	prog, total, err := decodeBits(bits)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "比特格式版本 %d（00000001）｜ %d 格 × 16 位 = %d 位（%d 字节）｜ %d 条指令\n",
		bitFormatVersion, total, 8+total*16, (8+total*16)/8, len(prog))
	for _, in := range prog {
		raw := fmt.Sprintf("%04b %02b %02b %08b", in.raw>>12, (in.raw>>10)&3, (in.raw>>8)&3, in.raw&0xFF)
		fmt.Fprintf(&sb, "%3d  %s  %s\n", in.word, raw, formatBitInstr(in))
		if in.op == opPrintc {
			fmt.Fprintf(&sb, "%3d  %016b  ↑ 「印文」的字符码（%s）\n", in.word+1, uint16(in.text), string(in.text))
		}
	}
	return sb.String(), nil
}

// runBitFile 读取并运行 .qjb（或 .qja：先汇编再运行）。
func runBitFile(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "青简比特：找不到文件「%s」\n", path)
		return 2
	}
	var bits string
	if strings.EqualFold(filepath.Ext(path), ".qja") {
		bits, err = assembleBits(string(data))
		if err != nil {
			fmt.Fprintln(os.Stderr, "比特汇编错误："+err.Error())
			return 1
		}
		// 汇编结果为了好看带了换行，解码前先把空白去掉
		bits, err = bitsFromText(bits)
		if err != nil {
			fmt.Fprintln(os.Stderr, "比特错误："+err.Error())
			return 1
		}
	} else {
		bits, err = bitsFromText(string(data))
		if err != nil {
			fmt.Fprintln(os.Stderr, "比特错误："+err.Error())
			return 1
		}
	}
	if err := runBits(bits); err != nil {
		fmt.Fprintln(os.Stderr, "比特错误："+err.Error())
		return 1
	}
	return 0
}

// runBitCLI 处理「青简 比特 ...」。
func runBitCLI(args []string) int {
	if len(args) == 0 {
		fmt.Print(bitHelpText)
		return 0
	}
	switch args[0] {
	case "-h", "--帮助", "--help", "帮助":
		fmt.Print(bitHelpText)
		return 0
	case "--版本", "-v", "版本":
		fmt.Printf("比特格式版本 %d（%08b）｜ 每格 16 位：OOOO AA BB IIIIIIII ｜ 引擎 %s\n", bitFormatVersion, bitFormatVersion, EngineVersion)
		return 0
	case "--反汇编", "反汇编":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "用法：青简 比特 --反汇编 程序.qjb")
			return 2
		}
		data, err := os.ReadFile(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "青简比特：找不到文件「%s」\n", args[1])
			return 2
		}
		bits, err := bitsFromText(string(data))
		if err != nil {
			fmt.Fprintln(os.Stderr, "比特错误："+err.Error())
			return 1
		}
		out, err := disasmBits(bits)
		if err != nil {
			fmt.Fprintln(os.Stderr, "比特错误："+err.Error())
			return 1
		}
		fmt.Print(out)
		return 0
	case "--汇编", "汇编":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "用法：青简 比特 --汇编 源码.qja 输出.qjb")
			return 2
		}
		data, err := os.ReadFile(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "青简比特：找不到文件「%s」\n", args[1])
			return 2
		}
		bits, err := assembleBits(string(data))
		if err != nil {
			fmt.Fprintln(os.Stderr, "比特汇编错误："+err.Error())
			return 1
		}
		if err := os.WriteFile(args[2], []byte(bits), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "青简比特：写不了「%s」（%v）\n", args[2], err)
			return 2
		}
		words := strings.Count(bits, "\n") - 1
		if words < 0 {
			words = 0
		}
		fmt.Printf("已汇编：%s → %s（%d 格，%d 字节）\n", args[1], args[2], words, len(bits))
		return 0
	default:
		return runBitFile(args[0])
	}
}
