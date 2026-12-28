package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Value 是青简里所有运行时值的总称：
// nil（空）、bool（真/假）、float64（数）、string（文）、
// *List（列）、*Dict（典）、*UserFunc / *Builtin（法）。
type Value = any

// ---------- 数据 ----------

type List struct {
	Items []Value
}

// Dict 是保持插入顺序的字典。
type Dict struct {
	keys []Value
	vals []Value
	idx  map[any]int
}

func NewDict() *Dict {
	return &Dict{idx: map[any]int{}}
}

func (d *Dict) get(k any) (Value, bool) {
	i, ok := d.idx[k]
	if !ok {
		return nil, false
	}
	return d.vals[i], true
}

func (d *Dict) set(k any, v Value) {
	if i, ok := d.idx[k]; ok {
		d.vals[i] = v
		return
	}
	d.idx[k] = len(d.keys)
	d.keys = append(d.keys, k)
	d.vals = append(d.vals, v)
}

func isHashable(v Value) bool {
	switch v.(type) {
	case *List, *Dict:
		return false
	}
	return true
}

// ---------- 函数 ----------

type UserFunc struct {
	Name    string
	Params  []string
	Body    *Block
	Closure *Env
}

type Builtin struct {
	Name string
	Fn   func(ev *Evaluator, args []Value) Value
}

// ---------- 环境（作用域） ----------

type Env struct {
	vars   map[string]Value
	parent *Env
}

func NewEnv(parent *Env) *Env {
	return &Env{vars: map[string]Value{}, parent: parent}
}

func (e *Env) get(name string, line int) Value {
	for x := e; x != nil; x = x.parent {
		if v, ok := x.vars[name]; ok {
			return v
		}
	}
	hint := ""
	for _, w := range []string{"大于", "小于", "等于", "且", "或", "与", "非"} {
		if strings.Contains(name, w) {
			hint = "（名字里出现了运算符的字，是不是忘了在运算符两边加空格？）"
			break
		}
	}
	errf(line, "没有定义过「%s」这个变量%s", name, hint)
	return nil
}

// assign：最近的一层里已经有这个名字就改它，没有就在当前层新建。
func (e *Env) assign(name string, v Value) {
	for x := e; x != nil; x = x.parent {
		if _, ok := x.vars[name]; ok {
			x.vars[name] = v
			return
		}
	}
	e.vars[name] = v
}

func (e *Env) define(name string, v Value) {
	e.vars[name] = v
}

// ---------- 控制流信号 ----------

const (
	sigReturn   = 1
	sigBreak    = 2
	sigContinue = 3
)

type signal struct {
	kind int
	val  Value
}

// ---------- 求值器 ----------

type Evaluator struct {
	globals   *Env
	callDepth int
	baseDir   string
	loaded    map[string]bool
}

func NewEvaluator(baseDir string) *Evaluator {
	ev := &Evaluator{globals: NewEnv(nil), baseDir: baseDir, loaded: map[string]bool{}}
	for name, fn := range builtins {
		ev.globals.define(name, &Builtin{Name: name, Fn: fn})
	}
	return ev
}

// ---------- 执行语句 ----------

func (ev *Evaluator) execBlock(b *Block, env *Env) *signal {
	for _, s := range b.Stmts {
		if sig := ev.execStmt(s, env); sig != nil {
			return sig
		}
	}
	return nil
}

func (ev *Evaluator) execStmt(s Stmt, env *Env) *signal {
	switch st := s.(type) {
	case *AssignStmt:
		env.assign(st.Name, ev.eval(st.Val, env))
		return nil

	case *IndexAssignStmt:
		obj := ev.eval(st.Obj, env)
		idx := ev.eval(st.Idx, env)
		val := ev.eval(st.Val, env)
		switch o := obj.(type) {
		case *List:
			i := checkIndex(idx, len(o.Items), st.Line)
			o.Items[i] = val
		case *Dict:
			if !isHashable(idx) {
				errf(st.Line, "列表和字典不能当字典的键")
			}
			o.set(idx, val)
		default:
			errf(st.Line, "只有列表和字典能用下标赋值")
		}
		return nil

	case *SayStmt:
		parts := make([]string, len(st.Items))
		for i, it := range st.Items {
			parts[i] = toText(ev.eval(it, env), false)
		}
		fmt.Println(strings.Join(parts, " "))
		return nil

	case *ExprStmt:
		ev.eval(st.X, env)
		return nil

	case *IfStmt:
		for _, arm := range st.Arms {
			if truthy(ev.eval(arm.Cond, env)) {
				return ev.execBlock(arm.Body, env)
			}
		}
		if st.Else != nil {
			return ev.execBlock(st.Else, env)
		}
		return nil

	case *WhileStmt:
		guard := 0
		for truthy(ev.eval(st.Cond, env)) {
			guard++
			if guard > 5000000 {
				errf(st.Line, "这个循环跑了 500 万次还没停，可能是死循环（条件一直成立）")
			}
			sig := ev.execBlock(st.Body, env)
			if sig != nil {
				if sig.kind == sigBreak {
					break
				}
				if sig.kind == sigContinue {
					continue
				}
				return sig
			}
		}
		return nil

	case *ForInStmt:
		seq := ev.eval(st.Iter, env)
		var items []Value
		switch x := seq.(type) {
		case *List:
			items = x.Items
		case string:
			for _, r := range x {
				items = append(items, string(r))
			}
		case *Dict:
			items = x.keys
		default:
			errf(st.Line, "「遍历 ... 在 ...」后面要跟列表、文字或字典，得到的是 %s", toText(seq, true))
		}
		for _, it := range items {
			env.assign(st.Name, it)
			sig := ev.execBlock(st.Body, env)
			if sig != nil {
				if sig.kind == sigBreak {
					break
				}
				if sig.kind == sigContinue {
					continue
				}
				return sig
			}
		}
		return nil

	case *ForRangeStmt:
		start := asInt(ev.eval(st.Start, env), st.Line, "「从」后面的数")
		stop := asInt(ev.eval(st.Stop, env), st.Line, "「到」后面的数")
		step := 1
		if st.Step != nil {
			step = asInt(ev.eval(st.Step, env), st.Line, "「步」后面的数")
		}
		if step == 0 {
			errf(st.Line, "「步」不能是 0")
		}
		for i := start; (step > 0 && i <= stop) || (step < 0 && i >= stop); i += step {
			env.assign(st.Name, float64(i))
			sig := ev.execBlock(st.Body, env)
			if sig != nil {
				if sig.kind == sigBreak {
					break
				}
				if sig.kind == sigContinue {
					continue
				}
				return sig
			}
		}
		return nil

	case *FuncDefStmt:
		env.define(st.Name, &UserFunc{Name: st.Name, Params: st.Params, Body: st.Body, Closure: env})
		return nil

	case *ReturnStmt:
		var v Value
		if st.Val != nil {
			v = ev.eval(st.Val, env)
		}
		return &signal{kind: sigReturn, val: v}

	case *BreakStmt:
		return &signal{kind: sigBreak}

	case *ContinueStmt:
		return &signal{kind: sigContinue}

	case *ImportStmt:
		ev.doImport(st.Path, st.Line)
		return nil

	case *Block:
		return ev.execBlock(st, env)
	}
	errf(0, "内部错误：不认识的语句 %T", s)
	return nil
}

// ---------- 求值表达式 ----------

func (ev *Evaluator) eval(e Expr, env *Env) Value {
	switch x := e.(type) {
	case *Literal:
		return x.Val
	case *Var:
		return env.get(x.Name, x.Line)
	case *InterpStr:
		var b strings.Builder
		for _, part := range x.Parts {
			if part.E == nil {
				b.WriteString(part.Lit)
			} else {
				b.WriteString(toText(ev.eval(part.E, env), false))
			}
		}
		return b.String()
	case *UnaryOp:
		v := ev.eval(x.X, env)
		switch x.Op {
		case "-":
			if f, ok := asNum(v); ok {
				return -f
			}
			errf(x.Line, "「-」只能用在数字前面")
		case "+":
			if f, ok := asNum(v); ok {
				return f
			}
			errf(x.Line, "「+」只能用在数字前面")
		case "!":
			return !truthy(v)
		}
	case *BinOp:
		return ev.binop(x, env)
	case *ListLit:
		items := make([]Value, len(x.Items))
		for i, it := range x.Items {
			items[i] = ev.eval(it, env)
		}
		return &List{Items: items}
	case *DictLit:
		d := NewDict()
		for i := range x.Keys {
			k := ev.eval(x.Keys[i], env)
			if !isHashable(k) {
				errf(x.Line, "列表和字典不能当字典的键")
			}
			d.set(k, ev.eval(x.Vals[i], env))
		}
		return d
	case *IndexExpr:
		return ev.indexValue(ev.eval(x.Obj, env), ev.eval(x.Idx, env), x.Line)
	case *SliceExpr:
		return ev.sliceValue(x, env)
	case *CallExpr:
		return ev.callExpr(x, env)
	}
	errf(0, "内部错误：不认识的表达式 %T", e)
	return nil
}

func (ev *Evaluator) binop(e *BinOp, env *Env) Value {
	op := e.Op
	if op == "&&" {
		if !truthy(ev.eval(e.L, env)) {
			return false
		}
		return truthy(ev.eval(e.R, env))
	}
	if op == "||" {
		if truthy(ev.eval(e.L, env)) {
			return true
		}
		return truthy(ev.eval(e.R, env))
	}

	a := ev.eval(e.L, env)
	b := ev.eval(e.R, env)

	switch op {
	case "+":
		switch x := a.(type) {
		case float64:
			if y, ok := b.(float64); ok {
				return x + y
			}
		case string:
			if y, ok := b.(string); ok {
				return x + y
			}
		case *List:
			if y, ok := b.(*List); ok {
				items := make([]Value, 0, len(x.Items)+len(y.Items))
				items = append(items, x.Items...)
				items = append(items, y.Items...)
				return &List{Items: items}
			}
		}
		errf(e.Line, "%s 和 %s 不能相加（文字和数字要先用 转文() 或 转数() 转一下）", toText(a, true), toText(b, true))

	case "*":
		if x, ok := asNum(a); ok {
			if y, ok2 := asNum(b); ok2 {
				return x * y
			}
		}
		if s, ok := a.(string); ok {
			if n, ok2 := asNum(b); ok2 {
				return repeatStr(s, n, e.Line)
			}
		}
		if s, ok := b.(string); ok {
			if n, ok2 := asNum(a); ok2 {
				return repeatStr(s, n, e.Line)
			}
		}
		if l, ok := a.(*List); ok {
			if n, ok2 := asNum(b); ok2 {
				return repeatList(l, n, e.Line)
			}
		}
		if l, ok := b.(*List); ok {
			if n, ok2 := asNum(a); ok2 {
				return repeatList(l, n, e.Line)
			}
		}
		errf(e.Line, "「*」两边必须是数字，得到的是 %s 和 %s", toText(a, true), toText(b, true))

	case "-", "/", "//", "%", "**":
		x, ok1 := asNum(a)
		y, ok2 := asNum(b)
		if !ok1 || !ok2 {
			errf(e.Line, "「%s」两边必须是数字，得到的是 %s 和 %s", op, toText(a, true), toText(b, true))
		}
		switch op {
		case "-":
			return x - y
		case "/":
			if y == 0 {
				errf(e.Line, "除数不能是 0")
			}
			return x / y
		case "//":
			if y == 0 {
				errf(e.Line, "除数不能是 0")
			}
			return math.Floor(x / y)
		case "%":
			if y == 0 {
				errf(e.Line, "除数不能是 0")
			}
			return math.Mod(x, y)
		case "**":
			return math.Pow(x, y)
		}

	case "==":
		return equal(a, b)
	case "!=":
		return !equal(a, b)

	case "<", ">", "<=", ">=":
		if x, ok := asNum(a); ok {
			if y, ok2 := asNum(b); ok2 {
				switch op {
				case "<":
					return x < y
				case ">":
					return x > y
				case "<=":
					return x <= y
				default:
					return x >= y
				}
			}
		}
		if x, ok := a.(string); ok {
			if y, ok2 := b.(string); ok2 {
				switch op {
				case "<":
					return x < y
				case ">":
					return x > y
				case "<=":
					return x <= y
				default:
					return x >= y
				}
			}
		}
		errf(e.Line, "「%s」两边要都是数字或都是文字，得到的是 %s 和 %s", op, toText(a, true), toText(b, true))
	}
	errf(e.Line, "内部错误：不认识的运算符 %s", op)
	return nil
}

func repeatStr(s string, n float64, line int) string {
	if n <= 0 {
		return ""
	}
	if n > 10000000 {
		errf(line, "重复次数太大了（%s）", fmtNum(n))
	}
	return strings.Repeat(s, int(n))
}

func repeatList(l *List, n float64, line int) Value {
	if n <= 0 {
		return &List{}
	}
	if n > 10000000 {
		errf(line, "重复次数太大了（%s）", fmtNum(n))
	}
	cnt := int(n)
	items := make([]Value, 0, len(l.Items)*cnt)
	for i := 0; i < cnt; i++ {
		items = append(items, l.Items...)
	}
	return &List{Items: items}
}

// ---------- 下标 / 切片 / 调用 ----------

func (ev *Evaluator) indexValue(obj, idx Value, line int) Value {
	switch x := obj.(type) {
	case *List:
		i := checkIndex(idx, len(x.Items), line)
		return x.Items[i]
	case string:
		rs := []rune(x)
		i := checkIndex(idx, len(rs), line)
		return string(rs[i])
	case *Dict:
		if !isHashable(idx) {
			errf(line, "列表和字典不能当字典的键")
		}
		v, ok := x.get(idx)
		if !ok {
			errf(line, "字典里没有 %s 这个键", toText(idx, true))
		}
		return v
	}
	errf(line, "%s 不能用下标取东西", toText(obj, true))
	return nil
}

func checkIndex(idx Value, n int, line int) int {
	f, ok := asNum(idx)
	if !ok || f != math.Trunc(f) {
		errf(line, "下标必须是整数，得到的是 %s", toText(idx, true))
	}
	i := int(f)
	if i < 0 {
		i += n
	}
	if i < 0 || i >= n {
		errf(line, "下标越界：一共 %d 项，写的是 %s（下标从 0 开始）", n, fmtNum(f))
	}
	return i
}

func (ev *Evaluator) sliceValue(e *SliceExpr, env *Env) Value {
	obj := ev.eval(e.Obj, env)

	bound := func(ex Expr, def int, n int, what string) int {
		if ex == nil {
			return def
		}
		f, ok := asNum(ev.eval(ex, env))
		if !ok || f != math.Trunc(f) {
			errf(e.Line, "%s必须是整数", what)
		}
		v := int(f)
		if v < 0 {
			v += n
		}
		if v < 0 {
			v = 0
		}
		if v > n {
			v = n
		}
		return v
	}

	switch x := obj.(type) {
	case *List:
		n := len(x.Items)
		a := bound(e.Start, 0, n, "切片起点")
		b := bound(e.Stop, n, n, "切片终点")
		if b < a {
			b = a
		}
		items := make([]Value, b-a)
		copy(items, x.Items[a:b])
		return &List{Items: items}
	case string:
		rs := []rune(x)
		n := len(rs)
		a := bound(e.Start, 0, n, "切片起点")
		b := bound(e.Stop, n, n, "切片终点")
		if b < a {
			b = a
		}
		return string(rs[a:b])
	}
	errf(e.Line, "只有列表和文字才能切片（比如 列[1:3]）")
	return nil
}

func (ev *Evaluator) callExpr(e *CallExpr, env *Env) Value {
	fn := ev.eval(e.Fn, env)
	args := make([]Value, len(e.Args))
	for i, a := range e.Args {
		args[i] = ev.eval(a, env)
	}
	switch f := fn.(type) {
	case *UserFunc:
		return ev.callUser(f, args, e.Line)
	case *Builtin:
		return ev.callBuiltin(f, args, e.Line)
	}
	errf(e.Line, "%s 不是函数，不能用括号调用", toText(fn, true))
	return nil
}

func (ev *Evaluator) callBuiltin(f *Builtin, args []Value, line int) (res Value) {
	defer func() {
		if r := recover(); r != nil {
			if qe, ok := r.(*QJErr); ok {
				if qe.Line == 0 {
					qe.Line = line
				}
				panic(qe)
			}
			panic(&QJErr{Msg: fmt.Sprintf("调用「%s」时参数不对：%v", f.Name, r), Line: line})
		}
	}()
	return f.Fn(ev, args)
}

func (ev *Evaluator) callUser(f *UserFunc, args []Value, line int) Value {
	if len(args) != len(f.Params) {
		errf(line, "「%s」需要 %d 个参数，却给了 %d 个", f.Name, len(f.Params), len(args))
	}
	ev.callDepth++
	if ev.callDepth > 2000 {
		ev.callDepth--
		errf(line, "函数一层套一层太深了（超过 2000 层），可能是忘了写结束条件")
	}
	defer func() { ev.callDepth-- }()

	local := NewEnv(f.Closure)
	for i, p := range f.Params {
		local.define(p, args[i])
	}
	sig := ev.execBlock(f.Body, local)
	if sig != nil {
		if sig.kind == sigReturn {
			return sig.val
		}
		errf(line, "「跳出」「跳过」只能写在循环里面")
	}
	return nil
}

// ---------- 引入 ----------

func (ev *Evaluator) doImport(path string, line int) {
	p := path
	if !filepath.IsAbs(p) {
		p = filepath.Join(ev.baseDir, p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		errf(line, "引入的路径不对：%s", path)
	}
	if ev.loaded[abs] {
		return
	}
	data, rerr := os.ReadFile(abs)
	if rerr != nil {
		errf(line, "引入不了「%s」：找不到这个文件", path)
	}
	src := string(data)
	h := parseHeader(src)
	if e := checkHeader(h); e != nil {
		e.Line = line
		panic(e)
	}
	ev.loaded[abs] = true
	old := ev.baseDir
	ev.baseDir = filepath.Dir(abs)
	defer func() { ev.baseDir = old }()

	toks := lex(src)
	prog := (&Parser{toks: toks}).parseProgram()
	sig := ev.execBlock(prog, ev.globals)
	if sig != nil {
		errf(line, "被引入的「%s」里出现了不该出现在最外层的「返 / 跳出 / 跳过」", path)
	}
}
