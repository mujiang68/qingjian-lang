package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// argc 检查参数个数，不对就报中文错误。
func argc(name string, args []Value, min, max int) {
	n := len(args)
	if n < min || n > max {
		if min == max {
			errf(0, "「%s」需要 %d 个参数，却给了 %d 个", name, min, n)
		}
		errf(0, "「%s」需要 %d 到 %d 个参数，却给了 %d 个", name, min, max, n)
	}
}

func mustNum(v Value, what string) float64 {
	f, ok := asNum(v)
	if !ok {
		errf(0, "%s必须是数字，得到的是 %s", what, toText(v, true))
	}
	return f
}

// ---------- 基础 ----------

func bLen(ev *Evaluator, args []Value) Value {
	argc("长度", args, 1, 1)
	switch x := args[0].(type) {
	case *List:
		return float64(len(x.Items))
	case string:
		return float64(len([]rune(x)))
	case *Dict:
		return float64(len(x.keys))
	}
	errf(0, "长度() 只能量列表、文字或字典")
	return nil
}

func bNum(ev *Evaluator, args []Value) Value {
	argc("转数", args, 1, 1)
	switch x := args[0].(type) {
	case float64:
		return x
	case bool:
		if x {
			return float64(1)
		}
		return float64(0)
	case string:
		s := strings.TrimSpace(x)
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			errf(0, "「%s」不是数字，转不成数", x)
		}
		return f
	}
	errf(0, "%s 转不成数字", toText(args[0], true))
	return nil
}

func bText(ev *Evaluator, args []Value) Value {
	argc("转文", args, 1, 1)
	return toText(args[0], false)
}

func bInput(ev *Evaluator, args []Value) Value {
	argc("输入", args, 0, 1)
	if len(args) == 1 {
		fmt.Print(toText(args[0], false))
	}
	line, ok := readStdinLine()
	if !ok {
		return ""
	}
	return line
}

// ---------- 列表 ----------

func bRange(ev *Evaluator, args []Value) Value {
	argc("范围", args, 1, 3)
	ai, bi, si := 0, 0, 1
	if len(args) == 1 {
		bi = asInt(args[0], 0, "范围() 的终点")
	} else {
		ai = asInt(args[0], 0, "范围() 的起点")
		bi = asInt(args[1], 0, "范围() 的终点")
		if len(args) == 3 {
			si = asInt(args[2], 0, "范围() 的步长")
		}
	}
	if si == 0 {
		errf(0, "范围() 的步长不能是 0")
	}
	items := []Value{}
	if si > 0 {
		for i := ai; i <= bi; i += si {
			items = append(items, float64(i))
		}
	} else {
		for i := ai; i >= bi; i += si {
			items = append(items, float64(i))
		}
	}
	return &List{Items: items}
}

func needList(v Value, name string) *List {
	l, ok := v.(*List)
	if !ok {
		errf(0, "%s 的参数必须是列表，得到的是 %s", name, toText(v, true))
	}
	return l
}

func bAppend(ev *Evaluator, args []Value) Value {
	argc("附加", args, 2, 2)
	l := needList(args[0], "附加()")
	l.Items = append(l.Items, args[1])
	return l
}

func bInsert(ev *Evaluator, args []Value) Value {
	argc("插入", args, 3, 3)
	l := needList(args[0], "插入()")
	i := asInt(args[1], 0, "插入() 的位置")
	n := len(l.Items)
	if i < 0 {
		i += n
	}
	if i < 0 {
		i = 0
	}
	if i > n {
		i = n
	}
	items := make([]Value, 0, n+1)
	items = append(items, l.Items[:i]...)
	items = append(items, args[2])
	items = append(items, l.Items[i:]...)
	l.Items = items
	return l
}

func bDelete(ev *Evaluator, args []Value) Value {
	argc("删除", args, 1, 2)
	l := needList(args[0], "删除()")
	n := len(l.Items)
	if n == 0 {
		errf(0, "列表是空的，没东西可删")
	}
	i := n - 1
	if len(args) == 2 {
		i = asInt(args[1], 0, "删除() 的位置")
	}
	if i < 0 {
		i += n
	}
	if i < 0 || i >= n {
		errf(0, "删除() 的位置越界了")
	}
	l.Items = append(l.Items[:i], l.Items[i+1:]...)
	return l
}

func bPop(ev *Evaluator, args []Value) Value {
	argc("移出", args, 1, 1)
	l := needList(args[0], "移出()")
	n := len(l.Items)
	if n == 0 {
		errf(0, "列表是空的，没东西可移出")
	}
	last := l.Items[n-1]
	l.Items = l.Items[:n-1]
	return last
}

func bSort(ev *Evaluator, args []Value) Value {
	argc("排序", args, 1, 1)
	l := needList(args[0], "排序()")
	items := append([]Value{}, l.Items...)
	if len(items) == 0 {
		return &List{Items: items}
	}
	allNum, allStr := true, true
	for _, it := range items {
		if _, ok := it.(float64); !ok {
			allNum = false
		}
		if _, ok := it.(string); !ok {
			allStr = false
		}
	}
	if !allNum && !allStr {
		errf(0, "列表里的元素没法互相比较大小（比如数字和文字混在一起）")
	}
	sort.SliceStable(items, func(i, j int) bool {
		if allNum {
			return items[i].(float64) < items[j].(float64)
		}
		return items[i].(string) < items[j].(string)
	})
	return &List{Items: items}
}

func bReverse(ev *Evaluator, args []Value) Value {
	argc("反转", args, 1, 1)
	switch x := args[0].(type) {
	case *List:
		items := make([]Value, len(x.Items))
		for i, it := range x.Items {
			items[len(x.Items)-1-i] = it
		}
		return &List{Items: items}
	case string:
		rs := []rune(x)
		for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
			rs[i], rs[j] = rs[j], rs[i]
		}
		return string(rs)
	}
	errf(0, "反转() 只能用在列表或文字上")
	return nil
}

func bSlice(ev *Evaluator, args []Value) Value {
	argc("切片", args, 2, 3)
	start := asInt(args[1], 0, "切片() 的起点")
	stop := 0
	hasStop := len(args) == 3
	if hasStop {
		stop = asInt(args[2], 0, "切片() 的终点")
	}
	switch x := args[0].(type) {
	case *List:
		n := len(x.Items)
		a, b := normSlice(start, stop, hasStop, n, 0)
		items := make([]Value, b-a)
		copy(items, x.Items[a:b])
		return &List{Items: items}
	case string:
		rs := []rune(x)
		n := len(rs)
		a, b := normSlice(start, stop, hasStop, n, 0)
		return string(rs[a:b])
	}
	errf(0, "切片() 只能用在列表或文字上")
	return nil
}

func normSlice(start, stop int, hasStop bool, n int, _ int) (int, int) {
	a := start
	if a < 0 {
		a += n
	}
	b := n
	if hasStop {
		b = stop
		if b < 0 {
			b += n
		}
	}
	if a < 0 {
		a = 0
	}
	if a > n {
		a = n
	}
	if b < 0 {
		b = 0
	}
	if b > n {
		b = n
	}
	if b < a {
		b = a
	}
	return a, b
}

func bFind(ev *Evaluator, args []Value) Value {
	argc("查找", args, 2, 2)
	switch x := args[0].(type) {
	case *List:
		for i, it := range x.Items {
			if equal(it, args[1]) {
				return float64(i)
			}
		}
		return float64(-1)
	case string:
		sub, ok := args[1].(string)
		if !ok {
			errf(0, "在文字里查找时，要找的也必须是文字")
		}
		idx := strings.Index(x, sub)
		if idx < 0 {
			return float64(-1)
		}
		return float64(utf8.RuneCountInString(x[:idx]))
	}
	errf(0, "查找() 只能用在列表或文字上")
	return nil
}

func bContains(ev *Evaluator, args []Value) Value {
	argc("包含", args, 2, 2)
	switch x := args[0].(type) {
	case *List:
		for _, it := range x.Items {
			if equal(it, args[1]) {
				return true
			}
		}
		return false
	case string:
		sub, ok := args[1].(string)
		if !ok {
			errf(0, "在文字里查找时，要找的也必须是文字")
		}
		return strings.Contains(x, sub)
	case *Dict:
		if !isHashable(args[1]) {
			return false
		}
		_, ok := x.get(args[1])
		return ok
	}
	errf(0, "包含() 只能用在列表、文字或字典上")
	return nil
}

func bSum(ev *Evaluator, args []Value) Value {
	argc("求和", args, 1, 1)
	l := needList(args[0], "求和()")
	total := 0.0
	for _, it := range l.Items {
		f, ok := asNum(it)
		if !ok {
			errf(0, "求和() 的列表里只能有数字")
		}
		total += f
	}
	return total
}

func bMax(ev *Evaluator, args []Value) Value {
	argc("最大", args, 1, 1)
	return minMax(needList(args[0], "最大()"), true)
}

func bMin(ev *Evaluator, args []Value) Value {
	argc("最小", args, 1, 1)
	return minMax(needList(args[0], "最小()"), false)
}

func minMax(l *List, wantMax bool) Value {
	if len(l.Items) == 0 {
		if wantMax {
			errf(0, "空列表没有最大值")
		}
		errf(0, "空列表没有最小值")
	}
	allNum, allStr := true, true
	for _, it := range l.Items {
		if _, ok := it.(float64); !ok {
			allNum = false
		}
		if _, ok := it.(string); !ok {
			allStr = false
		}
	}
	if !allNum && !allStr {
		errf(0, "列表里的元素没法互相比较大小")
	}
	best := l.Items[0]
	for _, it := range l.Items[1:] {
		var better bool
		if allNum {
			if wantMax {
				better = it.(float64) > best.(float64)
			} else {
				better = it.(float64) < best.(float64)
			}
		} else {
			if wantMax {
				better = it.(string) > best.(string)
			} else {
				better = it.(string) < best.(string)
			}
		}
		if better {
			best = it
		}
	}
	return best
}

// ---------- 数学 ----------

func bAbs(ev *Evaluator, args []Value) Value {
	argc("绝对", args, 1, 1)
	return math.Abs(mustNum(args[0], "绝对() 的参数"))
}

func bFloor(ev *Evaluator, args []Value) Value {
	argc("取整", args, 1, 1)
	return math.Trunc(mustNum(args[0], "取整() 的参数"))
}

func bSqrt(ev *Evaluator, args []Value) Value {
	argc("平方根", args, 1, 1)
	x := mustNum(args[0], "平方根() 的参数")
	if x < 0 {
		errf(0, "负数没有平方根")
	}
	return math.Sqrt(x)
}

func bRandom(ev *Evaluator, args []Value) Value {
	argc("随机", args, 2, 2)
	a := asInt(args[0], 0, "随机() 的参数")
	b := asInt(args[1], 0, "随机() 的参数")
	if a > b {
		a, b = b, a
	}
	return float64(a + rand.Intn(b-a+1))
}

func bTime(ev *Evaluator, args []Value) Value {
	argc("时间", args, 0, 0)
	return math.Round(float64(time.Now().UnixNano())/1e9*1000) / 1000
}

// ---------- 其他 ----------

func bType(ev *Evaluator, args []Value) Value {
	argc("类型", args, 1, 1)
	switch args[0].(type) {
	case nil:
		return "空"
	case bool:
		return "真假"
	case float64:
		return "数"
	case string:
		return "文"
	case *List:
		return "列"
	case *Dict:
		return "典"
	case *Builtin, *UserFunc:
		return "法"
	}
	return "未知"
}

func bChr(ev *Evaluator, args []Value) Value {
	argc("字符", args, 1, 1)
	code := asInt(args[0], 0, "字符() 的编码")
	if code < 0 || code > 0x10FFFF || (code >= 0xD800 && code <= 0xDFFF) {
		errf(0, "字符() 的编码超出范围了：%d", code)
	}
	return string(rune(code))
}

func bOrd(ev *Evaluator, args []Value) Value {
	argc("编码", args, 1, 1)
	s, ok := args[0].(string)
	if !ok {
		errf(0, "编码() 需要一个字")
	}
	rs := []rune(s)
	if len(rs) != 1 {
		errf(0, "编码() 需要一个字（只给了一个字串里的 %d 个字）", len(rs))
	}
	return float64(rs[0])
}

func bReadFile(ev *Evaluator, args []Value) Value {
	argc("读文", args, 1, 1)
	path, ok := args[0].(string)
	if !ok {
		errf(0, "读文() 的参数要是文字的路径")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		errf(0, "读不到文件「%s」", path)
	}
	return string(data)
}

func bWriteFile(ev *Evaluator, args []Value) Value {
	argc("写文", args, 2, 2)
	path, ok := args[0].(string)
	if !ok {
		errf(0, "写文() 的第一个参数要是文字的路径")
	}
	err := os.WriteFile(path, []byte(toText(args[1], false)), 0644)
	if err != nil {
		errf(0, "写不了文件「%s」", path)
	}
	return nil
}

// ---------- 版本 ----------

func bVersion(ev *Evaluator, args []Value) Value {
	argc("版本", args, 0, 0)
	return LangVersion
}

func bEngineVersion(ev *Evaluator, args []Value) Value {
	argc("引擎版本", args, 0, 0)
	return EngineVersion
}

func bCompareVer(ev *Evaluator, args []Value) Value {
	argc("版本比较", args, 2, 2)
	a, ok1 := args[0].(string)
	b, ok2 := args[1].(string)
	if !ok1 || !ok2 {
		errf(0, "版本比较() 需要两个文字的版本号，比如 \"1.0\" 和 \"1.2\"")
	}
	c, ok := compareVersion(a, b)
	if !ok {
		errf(0, "版本号写得不对：「%s」和「%s」（应该像 1.0、1.2.3 这样）", a, b)
	}
	return float64(c)
}

var builtins = map[string]func(*Evaluator, []Value) Value{
	"长度": bLen, "转数": bNum, "转文": bText, "输入": bInput,
	"范围": bRange, "附加": bAppend, "插入": bInsert, "删除": bDelete,
	"移出": bPop, "排序": bSort, "反转": bReverse, "切片": bSlice,
	"查找": bFind, "包含": bContains, "求和": bSum, "最大": bMax,
	"最小": bMin, "绝对": bAbs, "取整": bFloor, "平方根": bSqrt,
	"随机": bRandom, "时间": bTime, "类型": bType, "字符": bChr,
	"编码": bOrd, "读文": bReadFile, "写文": bWriteFile,
	"版本": bVersion, "引擎版本": bEngineVersion, "版本比较": bCompareVer,
}
