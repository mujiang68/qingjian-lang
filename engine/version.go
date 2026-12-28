package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// 语言规范版本：程序在文件第一行用「#青简 1.0」声明自己要的版本。
// 引擎版本：本实现自己的版本号（主.次.修订），修订号不影响兼容性。
const (
	LangMajor     = 1
	LangMinor     = 3
	LangVersion   = "1.3"
	EngineVersion = "1.3.0"
)

// 比特程序（.qjb）的格式版本号，另见 bitvm.go。

// 版本头：文件第一行（可留空白）写「#青简 1.0」或「# 青简 1.0」，后面可带 .修订号。
var headerRe = regexp.MustCompile(`^#\s*青简\s+(\d+)(?:\.(\d+))?(?:\.(\d+))?\s*$`)

type Header struct {
	Has   bool
	Major int
	Minor int
	Patch int
	Raw   string
}

// parseHeader 读文件第一行，看它是不是版本声明。不是就当没有声明。
func parseHeader(src string) Header {
	s := strings.TrimPrefix(src, "\ufeff")
	line := s
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		line = s[:i]
	}
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	m := headerRe.FindStringSubmatch(line)
	if m == nil {
		return Header{}
	}
	h := Header{Has: true, Raw: strings.Join(strings.Fields(line), " ")}
	h.Major, _ = strconv.Atoi(m[1])
	if m[2] != "" {
		h.Minor, _ = strconv.Atoi(m[2])
	}
	if m[3] != "" {
		h.Patch, _ = strconv.Atoi(m[3])
	}
	return h
}

// checkHeader 判定版本文档里的三条规则：
//  1. 主版本号必须和引擎一致（不一样说明语法可能不兼容，直接拒绝）
//  2. 主版本相同：引擎的次版本号 >= 程序要求的次版本号才能跑（程序要 1.2 而引擎只有 1.0 → 请升级）
//  3. 次版本号更旧（程序写 1.0，引擎 1.x）→ 正常兼容
//
// 没写版本头 → 按当前版本（1.0）处理，不算错。
func checkHeader(h Header) *QJErr {
	if !h.Has {
		return nil
	}
	if h.Major != LangMajor {
		return &QJErr{
			Msg:  fmt.Sprintf("版本不兼容：程序声明「青简 %d.%d」，本引擎实现的是「青简 %s」（主版本号不同，语法可能不一样）", h.Major, h.Minor, LangVersion),
			Line: 1,
		}
	}
	if h.Minor > LangMinor {
		return &QJErr{
			Msg:  fmt.Sprintf("程序要求「青简 %d.%d」，本引擎（%s）只支持到「青简 %s」，请升级引擎", h.Major, h.Minor, EngineVersion, LangVersion),
			Line: 1,
		}
	}
	return nil
}

// parseVersionStr 把 "1.2.3" 这样的版本串拆成数字数组。
func parseVersionStr(s string) ([]int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// compareVersion 比较两个版本号：a < b 返回 -1，相等 0，a > b 返回 1。
// 缺的段按 0 算，例如 "1.0" == "1.0.0"。
func compareVersion(a, b string) (int, bool) {
	pa, ok1 := parseVersionStr(a)
	pb, ok2 := parseVersionStr(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x < y {
			return -1, true
		}
		if x > y {
			return 1, true
		}
	}
	return 0, true
}
