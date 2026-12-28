package main

// ============================================================
// 语法树（AST）
// ============================================================

// ---------- 表达式 ----------

type Expr interface{ isExpr() }

type Literal struct {
	Val  Value
	Line int
}

type InterpPart struct {
	Lit string // 字面部分
	E   Expr   // 如果 E != nil，这一部分是 {表达式}
}

type InterpStr struct {
	Parts []InterpPart
	Line  int
}

type Var struct {
	Name string
	Line int
}

type BinOp struct {
	Op   string
	L, R Expr
	Line int
}

type UnaryOp struct {
	Op   string
	X    Expr
	Line int
}

type ListLit struct {
	Items []Expr
	Line  int
}

type DictLit struct {
	Keys []Expr
	Vals []Expr
	Line int
}

type IndexExpr struct {
	Obj, Idx Expr
	Line     int
}

type SliceExpr struct {
	Obj, Start, Stop Expr
	Line             int
}

type CallExpr struct {
	Fn   Expr
	Args []Expr
	Line int
}

func (*Literal) isExpr()   {}
func (*InterpStr) isExpr() {}
func (*Var) isExpr()       {}
func (*BinOp) isExpr()     {}
func (*UnaryOp) isExpr()   {}
func (*ListLit) isExpr()   {}
func (*DictLit) isExpr()   {}
func (*IndexExpr) isExpr() {}
func (*SliceExpr) isExpr() {}
func (*CallExpr) isExpr()  {}

// ---------- 语句 ----------

type Stmt interface{ isStmt() }

type AssignStmt struct {
	Name string
	Val  Expr
	Line int
}

type IndexAssignStmt struct {
	Obj, Idx, Val Expr
	Line          int
}

type SayStmt struct {
	Items []Expr
	Line  int
}

type ExprStmt struct {
	X    Expr
	Line int
}

type IfArm struct {
	Cond Expr
	Body *Block
}

type IfStmt struct {
	Arms []IfArm
	Else *Block
	Line int
}

type WhileStmt struct {
	Cond Expr
	Body *Block
	Line int
}

type ForInStmt struct {
	Name string
	Iter Expr
	Body *Block
	Line int
}

type ForRangeStmt struct {
	Name         string
	Start, Stop  Expr
	Step         Expr
	Body         *Block
	Line         int
}

type FuncDefStmt struct {
	Name   string
	Params []string
	Body   *Block
	Line   int
}

type ReturnStmt struct {
	Val  Expr
	Line int
}

type BreakStmt struct{ Line int }

type ContinueStmt struct{ Line int }

type ImportStmt struct {
	Path string
	Line int
}

type Block struct {
	Stmts []Stmt
	Line  int
}

func (*AssignStmt) isStmt()      {}
func (*IndexAssignStmt) isStmt() {}
func (*SayStmt) isStmt()         {}
func (*ExprStmt) isStmt()        {}
func (*IfStmt) isStmt()          {}
func (*WhileStmt) isStmt()       {}
func (*ForInStmt) isStmt()       {}
func (*ForRangeStmt) isStmt()    {}
func (*FuncDefStmt) isStmt()     {}
func (*ReturnStmt) isStmt()      {}
func (*BreakStmt) isStmt()       {}
func (*ContinueStmt) isStmt()    {}
func (*ImportStmt) isStmt()      {}
func (*Block) isStmt()           {}
