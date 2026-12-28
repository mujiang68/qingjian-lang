package main

import "fmt"

// 运算符优先级（数字越大越先算）
var precedence = map[string]int{
	"||": 1,
	"&&": 2,
	"==": 3, "!=": 3,
	"<": 4, ">": 4, "<=": 4, ">=": 4,
	"+": 5, "-": 5,
	"*": 6, "/": 6, "//": 6, "%": 6,
	"**": 7,
}

type Parser struct {
	toks []Token
	pos  int
}

func tokDesc(t Token) string {
	switch t.Type {
	case tEOF:
		return "文件结尾"
	case tNewline:
		return "换行"
	case tIndent:
		return "缩进"
	case tDedent:
		return "缩进结束"
	case tNumber:
		return fmtNum(t.Num)
	case tString:
		return "“" + t.Str + "”"
	}
	if t.Str != "" {
		return t.Str
	}
	return "?"
}

// ---------- 基础工具 ----------

func (p *Parser) peek() Token { return p.toks[p.pos] }

func (p *Parser) isType(tt TokType) bool { return p.peek().Type == tt }

func (p *Parser) isOp(op string) bool {
	t := p.peek()
	return t.Type == tOp && t.Str == op
}

func (p *Parser) isKW(kw string) bool {
	t := p.peek()
	return t.Type == tKW && t.Str == kw
}

func (p *Parser) advance() Token {
	t := p.peek()
	if t.Type != tEOF {
		p.pos++
	}
	return t
}

func (p *Parser) skipNewlines() {
	for p.isType(tNewline) {
		p.advance()
	}
}

func (p *Parser) errHere(msg string) {
	t := p.peek()
	panic(&QJErr{Msg: msg, Line: t.Line})
}

func (p *Parser) errGot(msg string, t Token) {
	panic(&QJErr{Msg: msg, Line: t.Line})
}

func (p *Parser) expectOp(op, msg string) Token {
	if p.isOp(op) {
		return p.advance()
	}
	t := p.peek()
	p.errGot(fmt.Sprintf("%s（看到的是「%s」）", msg, tokDesc(t)), t)
	return Token{}
}

// ---------- 程序 ----------

func (p *Parser) parseProgram() *Block {
	b := &Block{Line: 1}
	p.skipNewlines()
	for !p.isType(tEOF) {
		if p.isType(tIndent) {
			p.errHere("这一行多了缩进，最外层不需要缩进")
		}
		s := p.parseStmt()
		if !isCompound(s) {
			p.checkStmtEnd()
		}
		b.Stmts = append(b.Stmts, s)
		p.skipNewlines()
	}
	return b
}

func isCompound(s Stmt) bool {
	switch s.(type) {
	case *IfStmt, *WhileStmt, *ForInStmt, *ForRangeStmt, *FuncDefStmt:
		return true
	}
	return false
}

func (p *Parser) checkStmtEnd() {
	if p.isType(tNewline) || p.isType(tDedent) || p.isType(tEOF) {
		return
	}
	t := p.peek()
	p.errGot(fmt.Sprintf("这一句后面多了「%s」，是不是忘了换行，或者句子没写对？", tokDesc(t)), t)
}

// ---------- 语句 ----------

func (p *Parser) parseStmt() Stmt {
	t := p.peek()
	if t.Type == tKW {
		switch t.Str {
		case "若":
			return p.parseIf()
		case "当":
			return p.parseWhile()
		case "遍历":
			return p.parseFor()
		case "法":
			return p.parseFunc()
		case "说":
			return p.parseSay()
		case "令":
			return p.parseLet()
		case "返":
			p.advance()
			if p.isType(tNewline) || p.isType(tDedent) || p.isType(tEOF) {
				return &ReturnStmt{Val: nil, Line: t.Line}
			}
			return &ReturnStmt{Val: p.parseExpr(), Line: t.Line}
		case "跳出":
			p.advance()
			return &BreakStmt{Line: t.Line}
		case "跳过":
			p.advance()
			return &ContinueStmt{Line: t.Line}
		case "引入":
			p.advance()
			if !p.isType(tString) {
				p.errHere("「引入」后面要跟一个字符串路径，比如「引入 \"工具.qj\"」")
			}
			s := p.advance()
			return &ImportStmt{Path: s.Str, Line: t.Line}
		}
	}
	return p.parseExprStmt()
}

func (p *Parser) parseExprStmt() Stmt {
	line := p.peek().Line
	e := p.parseExpr()
	if p.isOp("=") {
		p.advance()
		v := p.parseExpr()
		switch lhs := e.(type) {
		case *Var:
			return &AssignStmt{Name: lhs.Name, Val: v, Line: line}
		case *IndexExpr:
			return &IndexAssignStmt{Obj: lhs.Obj, Idx: lhs.Idx, Val: v, Line: line}
		}
		p.errHere("等号左边只能是一个变量或「列表[下标]」")
	}
	return &ExprStmt{X: e, Line: line}
}

func (p *Parser) parseLet() Stmt {
	line := p.advance().Line // 令
	if !p.isType(tIdent) {
		p.errHere("「令」后面要跟一个变量名")
	}
	name := p.advance().Str
	if p.isKW("为") || p.isOp("=") {
		p.advance()
	} else {
		p.errHere("变量名后面要写「为」或「=」")
	}
	val := p.parseExpr()
	return &AssignStmt{Name: name, Val: val, Line: line}
}

func (p *Parser) parseSay() Stmt {
	line := p.advance().Line // 说
	// 说（甲，乙） 这种带括号的写法：括号里第一层出现逗号就按“多个参数”处理
	if p.isOp("(") && p.parenHasComma() {
		p.advance() // (
		items := []Expr{}
		if !p.isOp(")") {
			items = append(items, p.parseExpr())
			for p.isOp(",") {
				p.advance()
				items = append(items, p.parseExpr())
			}
		}
		p.expectOp(")", "说(...) 少了右括号「)」")
		return &SayStmt{Items: items, Line: line}
	}
	items := []Expr{p.parseExpr()}
	for p.isOp(",") {
		p.advance()
		items = append(items, p.parseExpr())
	}
	return &SayStmt{Items: items, Line: line}
}

// parenHasComma：当前位置是「(」，往后数到与它配对的「)」之前，
// 第一层（不在别的括号里）有没有逗号。
func (p *Parser) parenHasComma() bool {
	depth := 0
	for i := p.pos; i < len(p.toks); i++ {
		t := p.toks[i]
		if t.Type != tOp {
			continue
		}
		switch t.Str {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
			if depth == 0 {
				return false
			}
		case ",":
			if depth == 1 {
				return true
			}
		}
	}
	return false
}

func (p *Parser) parseIf() Stmt {
	line := p.advance().Line // 若
	test := p.parseExpr()
	body := p.parseBlock()
	arms := []IfArm{{Cond: test, Body: body}}
	p.skipNewlines()
	for p.isKW("否则若") {
		p.advance()
		t := p.parseExpr()
		b := p.parseBlock()
		arms = append(arms, IfArm{Cond: t, Body: b})
		p.skipNewlines()
	}
	var orelse *Block
	if p.isKW("否则") {
		p.advance()
		orelse = p.parseBlock()
	}
	return &IfStmt{Arms: arms, Else: orelse, Line: line}
}

func (p *Parser) parseWhile() Stmt {
	line := p.advance().Line // 当
	test := p.parseExpr()
	body := p.parseBlock()
	return &WhileStmt{Cond: test, Body: body, Line: line}
}

func (p *Parser) parseFor() Stmt {
	line := p.advance().Line // 遍历
	if !p.isType(tIdent) {
		p.errHere("「遍历」后面要跟一个变量名，比如「遍历 甲 从 1 到 10：」")
	}
	name := p.advance().Str
	if p.isKW("在") {
		p.advance()
		it := p.parseExpr()
		body := p.parseBlock()
		return &ForInStmt{Name: name, Iter: it, Body: body, Line: line}
	}
	if p.isKW("从") {
		p.advance()
		start := p.parseExpr()
		if !p.isKW("到") {
			p.errHere("「从 ... 到 ...」里少了「到」")
		}
		p.advance()
		stop := p.parseExpr()
		var step Expr
		if p.isKW("步") {
			p.advance()
			step = p.parseExpr()
		}
		body := p.parseBlock()
		return &ForRangeStmt{Name: name, Start: start, Stop: stop, Step: step, Body: body, Line: line}
	}
	p.errHere("「遍历 变量」后面要写「在 列表」或「从 起点 到 终点」")
	return nil
}

func (p *Parser) parseFunc() Stmt {
	line := p.advance().Line // 法
	if !p.isType(tIdent) {
		p.errHere("「法」后面要跟函数名，比如「法 加(甲, 乙)：」")
	}
	name := p.advance().Str
	p.expectOp("(", "函数名后面要跟「(参数)」")
	params := []string{}
	if !p.isOp(")") {
		for {
			if !p.isType(tIdent) {
				p.errHere("参数必须是变量名")
			}
			params = append(params, p.advance().Str)
			if p.isOp(",") {
				p.advance()
				continue
			}
			break
		}
	}
	p.expectOp(")", "参数列表少了右括号「)」")
	body := p.parseBlock()
	return &FuncDefStmt{Name: name, Params: params, Body: body, Line: line}
}

func (p *Parser) parseBlock() *Block {
	if !p.isOp(":") {
		t := p.peek()
		p.errGot(fmt.Sprintf("这里缺少「：」（看到的是「%s」）", tokDesc(t)), t)
	}
	colon := p.advance()

	if p.isType(tNewline) {
		p.advance()
		p.skipNewlines()
		if !p.isType(tIndent) {
			p.errGot("「：」后面要换行，并把语句块缩进 4 个空格", colon)
		}
		p.advance() // INDENT
		b := &Block{Line: colon.Line}
		for {
			p.skipNewlines()
			if p.isType(tDedent) {
				p.advance()
				break
			}
			if p.isType(tEOF) {
				break
			}
			if p.isType(tIndent) {
				p.errHere("这一行的缩进比上面多了一层，是不是多敲了空格？")
			}
			s := p.parseStmt()
			if !isCompound(s) {
				p.checkStmtEnd()
			}
			b.Stmts = append(b.Stmts, s)
		}
		if len(b.Stmts) == 0 {
			p.errGot("缩进的语句块里至少要有一句", colon)
		}
		return b
	}
	// 单行写法：若 甲 > 3：说 "大了"
	s := p.parseStmt()
	if !isCompound(s) {
		p.checkStmtEnd()
	}
	return &Block{Stmts: []Stmt{s}, Line: colon.Line}
}

// ---------- 表达式 ----------

func (p *Parser) opValue(t Token) string {
	if t.Type == tOp {
		if _, ok := precedence[t.Str]; ok {
			return t.Str
		}
	}
	if t.Type == tKW {
		if v, ok := wordOps[t.Str]; ok {
			return v
		}
	}
	return ""
}

func (p *Parser) parseExpr() Expr { return p.parseExprPrec(1) }

func (p *Parser) parseExprPrec(minPrec int) Expr {
	left := p.parseUnary()
	for {
		t := p.peek()
		if t.Type != tOp && t.Type != tKW {
			break
		}
		op := p.opValue(t)
		if op == "" {
			break
		}
		prec, ok := precedence[op]
		if !ok || prec < minPrec {
			break
		}
		p.advance()
		nextMin := prec + 1
		if op == "**" {
			nextMin = prec
		}
		right := p.parseExprPrec(nextMin)
		left = &BinOp{Op: op, L: left, R: right, Line: t.Line}
	}
	return left
}

func (p *Parser) parseUnary() Expr {
	t := p.peek()
	if t.Type == tOp && (t.Str == "-" || t.Str == "+" || t.Str == "!") {
		p.advance()
		return &UnaryOp{Op: t.Str, X: p.parseUnary(), Line: t.Line}
	}
	if t.Type == tKW && t.Str == "非" {
		p.advance()
		return &UnaryOp{Op: "!", X: p.parseUnary(), Line: t.Line}
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() Expr {
	node := p.parsePrimary()
	for {
		if p.isOp("(") {
			tok := p.advance()
			args := []Expr{}
			if !p.isOp(")") {
				args = append(args, p.parseExpr())
				for p.isOp(",") {
					p.advance()
					if p.isOp(")") {
						break
					}
					args = append(args, p.parseExpr())
				}
			}
			p.expectOp(")", "函数调用少了右括号「)」")
			node = &CallExpr{Fn: node, Args: args, Line: tok.Line}
		} else if p.isOp("[") {
			tok := p.advance()
			node = p.parseSubscript(node, tok)
		} else {
			break
		}
	}
	return node
}

func (p *Parser) parseSubscript(obj Expr, tok Token) Expr {
	if p.isOp(":") {
		p.advance()
		var stop Expr
		if !p.isOp("]") {
			stop = p.parseExpr()
		}
		p.expectOp("]", "下标少了右括号「]」")
		return &SliceExpr{Obj: obj, Start: nil, Stop: stop, Line: tok.Line}
	}
	start := p.parseExpr()
	if p.isOp(":") {
		p.advance()
		var stop Expr
		if !p.isOp("]") {
			stop = p.parseExpr()
		}
		p.expectOp("]", "下标少了右括号「]」")
		return &SliceExpr{Obj: obj, Start: start, Stop: stop, Line: tok.Line}
	}
	p.expectOp("]", "下标少了右括号「]」")
	return &IndexExpr{Obj: obj, Idx: start, Line: tok.Line}
}

func (p *Parser) parsePrimary() Expr {
	t := p.peek()
	switch t.Type {
	case tNumber:
		p.advance()
		return &Literal{Val: t.Num, Line: t.Line}
	case tString:
		p.advance()
		return p.makeString(t)
	case tKW:
		switch t.Str {
		case "真":
			p.advance()
			return &Literal{Val: true, Line: t.Line}
		case "假":
			p.advance()
			return &Literal{Val: false, Line: t.Line}
		case "空":
			p.advance()
			return &Literal{Val: nil, Line: t.Line}
		}
	case tIdent:
		p.advance()
		return &Var{Name: t.Str, Line: t.Line}
	case tOp:
		switch t.Str {
		case "(":
			p.advance()
			e := p.parseExpr()
			p.expectOp(")", "少了右括号「)」")
			return e
		case "[":
			p.advance()
			items := []Expr{}
			for !p.isOp("]") {
				items = append(items, p.parseExpr())
				if p.isOp(",") {
					p.advance()
					continue
				}
				break
			}
			p.expectOp("]", "列表少了右括号「]」")
			return &ListLit{Items: items, Line: t.Line}
		case "{":
			p.advance()
			keys := []Expr{}
			vals := []Expr{}
			for !p.isOp("}") {
				k := p.parseExpr()
				p.expectOp(":", "字典里 键 和 值 之间要用冒号「：」")
				v := p.parseExpr()
				keys = append(keys, k)
				vals = append(vals, v)
				if p.isOp(",") {
					p.advance()
					continue
				}
				break
			}
			p.expectOp("}", "字典少了右括号「}」")
			return &DictLit{Keys: keys, Vals: vals, Line: t.Line}
		}
	}
	p.errGot(fmt.Sprintf("这里应该是一个值（数字、文字、变量……），却看到了「%s」", tokDesc(t)), t)
	return nil
}

func (p *Parser) makeString(tok Token) Expr {
	raw := tok.Str
	if !containsRune(raw, '{') {
		return &Literal{Val: raw, Line: tok.Line}
	}
	rs := []rune(raw)
	parts := []InterpPart{}
	var buf []rune
	flushLit := func() {
		if len(buf) > 0 {
			parts = append(parts, InterpPart{Lit: string(buf)})
			buf = nil
		}
	}
	i := 0
	for i < len(rs) {
		c := rs[i]
		if c == '\\' && i+1 < len(rs) && (rs[i+1] == '{' || rs[i+1] == '}') {
			buf = append(buf, rs[i+1])
			i += 2
			continue
		}
		if c == '{' {
			flushLit()
			depth := 1
			j := i + 1
			for j < len(rs) && depth > 0 {
				if rs[j] == '{' {
					depth++
				} else if rs[j] == '}' {
					depth--
				}
				j++
			}
			if depth != 0 {
				panic(&QJErr{Msg: "字符串里的「{」没有配对的「}」", Line: tok.Line})
			}
			inner := trimSpace(string(rs[i+1 : j-1]))
			if inner == "" {
				panic(&QJErr{Msg: "字符串里的「{}」中间要写一个表达式", Line: tok.Line})
			}
			sub := &Parser{toks: lex(inner)}
			e := sub.parseExpr()
			parts = append(parts, InterpPart{E: e})
			i = j
			continue
		}
		buf = append(buf, c)
		i++
	}
	flushLit()
	return &InterpStr{Parts: parts, Line: tok.Line}
}

func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}

func trimSpace(s string) string {
	// 只去掉头和尾的空格/制表符
	rs := []rune(s)
	a, b := 0, len(rs)
	for a < b && (rs[a] == ' ' || rs[a] == '\t' || rs[a] == '\n' || rs[a] == '\r') {
		a++
	}
	for b > a && (rs[b-1] == ' ' || rs[b-1] == '\t' || rs[b-1] == '\n' || rs[b-1] == '\r') {
		b--
	}
	return string(rs[a:b])
}
