package main

import (
	"math"
	"strconv"
	"strings"
)

// fmtNum 把数字变成给人看的样子：整数不带 .0。
func fmtNum(f float64) string {
	if math.IsNaN(f) {
		return "非数"
	}
	if math.IsInf(f, 1) {
		return "无穷大"
	}
	if math.IsInf(f, -1) {
		return "负无穷大"
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatFloat(f, 'f', 0, 64)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// toText 把任意值变成文字。nested=true 表示它在列表/字典里面，字符串要带引号。
func toText(v Value, nested bool) string {
	switch x := v.(type) {
	case nil:
		return "空"
	case bool:
		if x {
			return "真"
		}
		return "假"
	case float64:
		return fmtNum(x)
	case string:
		if nested {
			return "“" + x + "”"
		}
		return x
	case *List:
		parts := make([]string, len(x.Items))
		for i, it := range x.Items {
			parts[i] = toText(it, true)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Dict:
		parts := make([]string, len(x.keys))
		for i := range x.keys {
			parts[i] = toText(x.keys[i], true) + ": " + toText(x.vals[i], true)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case *Builtin:
		return "<法 " + x.Name + ">"
	case *UserFunc:
		return "<法 " + x.Name + ">"
	}
	return "?"
}

// truthy 判断一个值算“真”还是“假”。
func truthy(v Value) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return len(x) > 0
	case *List:
		return len(x.Items) > 0
	case *Dict:
		return len(x.keys) > 0
	}
	return true
}

func asNum(v Value) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

// asInt 要求一个值是整数（1.0 这种也算），不是就报错。
func asInt(v Value, line int, what string) int {
	f, ok := asNum(v)
	if !ok || f != math.Trunc(f) {
		errf(line, "%s必须是整数，得到的是 %s", what, toText(v, true))
	}
	return int(f)
}

// equal 判等：类型不同就是不相等（1 不等于 "1"，真 不等于 1）。
func equal(a, b Value) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case *List:
		y, ok := b.(*List)
		if !ok || len(x.Items) != len(y.Items) {
			return false
		}
		for i := range x.Items {
			if !equal(x.Items[i], y.Items[i]) {
				return false
			}
		}
		return true
	case *Dict:
		y, ok := b.(*Dict)
		if !ok || len(x.keys) != len(y.keys) {
			return false
		}
		for i, k := range x.keys {
			v, found := y.get(k)
			if !found || !equal(v, x.vals[i]) {
				return false
			}
		}
		return true
	}
	// 剩下的都是指针类型（函数）——比地址
	return a == b
}
