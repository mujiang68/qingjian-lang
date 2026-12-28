package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 比特汇编器：把「中文助记符」写成的人类可读源码（.qja）翻成纯 0/1 的 .qjb。
//
// 源码例子：
//
//	# 1 + 2 = 3
//	置数 R0 1
//	置数 R1 2
//	加 R0 R1
//	印数 R0
//	停
//
// 语法：一行一条指令；标签写「循环:」（单独一行，或放一行开头）；
// 操作数用空格或逗号隔开；# 或 ＃ 到行尾是注释；印文 后面直接写要打的字（可带引号）。

type asmItem struct {
	lineNo int
	op     byte
	regs   []byte
	immTok string
	text   string
}

func bitOpByName(name string) (byte, bool) {
	if v, ok := bitOpAlias[name]; ok {
		return v, true
	}
	for i, n := range bitOpNames {
		if n == name {
			return byte(i), true
		}
	}
	return 0, false
}

func parseAsmReg(tok string) (byte, bool) {
	t := strings.TrimSpace(tok)
	if len(t) == 2 && (t[0] == 'R' || t[0] == 'r') && t[1] >= '0' && t[1] <= '3' {
		return t[1] - '0', true
	}
	return 0, false
}

func splitOperands(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == '，' || r == '、'
	})
}

// cutLabel：行首书不是「名字:」或「名字：」？是就返回名字和剩下的内容。
func cutLabel(s string) (name, rest string, ok bool) {
	i := strings.IndexAny(s, ":：")
	if i <= 0 {
		return "", "", false
	}
	left := s[:i]
	if strings.ContainsAny(left, " \t") {
		return "", "", false
	}
	_, size := utf8.DecodeRuneInString(s[i:])
	return left, s[i+size:], true
}

func unescapeAsmText(s string) string {
	var sb strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			switch rs[i+1] {
			case 'n':
				sb.WriteRune('\n')
				i++
				continue
			case 't':
				sb.WriteRune('\t')
				i++
				continue
			case '\\':
				sb.WriteRune('\\')
				i++
				continue
			}
		}
		sb.WriteRune(rs[i])
	}
	return sb.String()
}

func assembleBits(src string) (string, error) {
	labels := map[string]int{}
	var items []asmItem
	word := 0

	for idx, rawLine := range strings.Split(src, "\n") {
		lineNo := idx + 1
		s := rawLine
		if i := strings.IndexAny(s, "#＃"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(strings.ReplaceAll(s, "　", " "))

		// 行首可以有多个标签
		for {
			name, rest, ok := cutLabel(s)
			if !ok {
				break
			}
			if _, dup := labels[name]; dup {
				return "", fmt.Errorf("第 %d 行：标签「%s」重复定义了", lineNo, name)
			}
			labels[name] = word
			s = strings.TrimSpace(rest)
		}
		if s == "" {
			continue
		}

		mnem := s
		rest := ""
		if i := strings.IndexAny(s, " \t"); i >= 0 {
			mnem = s[:i]
			rest = strings.TrimSpace(s[i:])
		}

		if mnem == "印文" {
			text := unescapeAsmText(strings.Trim(rest, "\"“”"))
			if text == "" {
				return "", fmt.Errorf("第 %d 行：印文 后面要写要打印的字", lineNo)
			}
			items = append(items, asmItem{lineNo: lineNo, op: opPrintc, text: text})
			word += 2 * utf8.RuneCountInString(text)
			continue
		}

		op, ok := bitOpByName(mnem)
		if !ok {
			return "", fmt.Errorf("第 %d 行：不认识的指令「%s」（可用：停 置数 加 减 乘 除 取余 印数 印符 跳 零跳 非零跳 等跳 小跳 印文 读入）", lineNo, mnem)
		}
		args := splitOperands(rest)
		it := asmItem{lineNo: lineNo, op: op}

		need := func(n int) error {
			if len(args) != n {
				return fmt.Errorf("第 %d 行：「%s」需要 %d 个操作数，却写了 %d 个", lineNo, mnem, n, len(args))
			}
			return nil
		}
		reg := func(k int) (byte, error) {
			r, ok := parseAsmReg(args[k])
			if !ok {
				return 0, fmt.Errorf("第 %d 行：「%s」的第 %d 个操作数应该是寄存器 R0~R3，写的是「%s」", lineNo, mnem, k+1, args[k])
			}
			return r, nil
		}

		switch op {
		case opHalt:
			if err := need(0); err != nil {
				return "", err
			}
		case opSet:
			if err := need(2); err != nil {
				return "", err
			}
			r, err := reg(0)
			if err != nil {
				return "", err
			}
			it.regs = []byte{r}
			it.immTok = args[1]
		case opAdd, opSub, opMul, opDiv, opMod:
			if err := need(2); err != nil {
				return "", err
			}
			r1, err := reg(0)
			if err != nil {
				return "", err
			}
			r2, err := reg(1)
			if err != nil {
				return "", err
			}
			it.regs = []byte{r1, r2}
		case opPrint, opPutc, opRead:
			if err := need(1); err != nil {
				return "", err
			}
			r, err := reg(0)
			if err != nil {
				return "", err
			}
			it.regs = []byte{r}
		case opJump:
			if err := need(1); err != nil {
				return "", err
			}
			it.immTok = args[0]
		case opJz, opJnz:
			if err := need(2); err != nil {
				return "", err
			}
			r, err := reg(0)
			if err != nil {
				return "", err
			}
			it.regs = []byte{r}
			it.immTok = args[1]
		case opJeq, opJlt:
			if err := need(3); err != nil {
				return "", err
			}
			r1, err := reg(0)
			if err != nil {
				return "", err
			}
			r2, err := reg(1)
			if err != nil {
				return "", err
			}
			it.regs = []byte{r1, r2}
			it.immTok = args[2]
		}
		items = append(items, it)
		word++
	}

	// 第二遍：把数字 / 标签解析成地址并拼成 16 位格
	resolve := func(tok string, lineNo int) (int, error) {
		if v, ok := labels[tok]; ok {
			return v, nil
		}
		n, err := strconv.Atoi(tok)
		if err != nil {
			return 0, fmt.Errorf("第 %d 行：看不懂数字/地址「%s」（写 0~255 的整数，或一个定义过的标签）", lineNo, tok)
		}
		if n < 0 || n > 255 {
			return 0, fmt.Errorf("第 %d 行：%d 超出 8 位范围（只能是 0~255）", lineNo, n)
		}
		return n, nil
	}

	var words []uint16
	for _, it := range items {
		switch it.op {
		case opHalt:
			words = append(words, bitWord(opHalt, 0, 0, 0))
		case opSet:
			v, err := resolve(it.immTok, it.lineNo)
			if err != nil {
				return "", err
			}
			words = append(words, bitWord(opSet, it.regs[0], 0, v))
		case opAdd, opSub, opMul, opDiv, opMod:
			words = append(words, bitWord(it.op, it.regs[0], it.regs[1], 0))
		case opPrint, opPutc, opRead:
			words = append(words, bitWord(it.op, it.regs[0], 0, 0))
		case opJump:
			v, err := resolve(it.immTok, it.lineNo)
			if err != nil {
				return "", err
			}
			words = append(words, bitWord(opJump, 0, 0, v))
		case opJz, opJnz:
			v, err := resolve(it.immTok, it.lineNo)
			if err != nil {
				return "", err
			}
			words = append(words, bitWord(it.op, it.regs[0], 0, v))
		case opJeq, opJlt:
			v, err := resolve(it.immTok, it.lineNo)
			if err != nil {
				return "", err
			}
			words = append(words, bitWord(it.op, it.regs[0], it.regs[1], v))
		case opPrintc:
			for _, r := range it.text {
				if r > 0xFFFF {
					return "", fmt.Errorf("第 %d 行：印文 里的「%c」码点超过 16 位（只能打基本平面的字）", it.lineNo, r)
				}
				words = append(words, bitWord(opPrintc, 0, 0, 0), uint16(r))
			}
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "%08b\n", bitFormatVersion)
	for _, w := range words {
		sb.WriteString(wordBits(w))
		sb.WriteByte('\n')
	}
	return sb.String(), nil
}
