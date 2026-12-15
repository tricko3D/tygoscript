package syntax

import (
	"fmt"
	"strings"
)

type Pos struct {
	File         string
	Line, Column int
}

func (p Pos) At() Pos         { return p }
func (p Pos) String() string  { return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Column) }
func (p Pos) Fail(msg string) { panic(Diagnostic{p, msg}) }

type Diagnostic struct {
	Pos
	Message string
}

func (d Diagnostic) Error() string { return d.Pos.String() + ": " + d.Message }

type Type struct {
	Pos
	Name string
	Args []Type
}

func (t Type) String() string {
	if len(t.Args) == 0 {
		return t.Name
	}
	args := make([]string, len(t.Args))
	for i, x := range t.Args {
		args[i] = x.String()
	}
	return t.Name + "<" + strings.Join(args, ",") + ">"
}

type Param struct {
	Pos
	Name string
	Type Type
}
type Import struct {
	Pos
	Module, Name, Alias string
}
type Function struct {
	Pos
	Name, Access, Accessor string
	Generics, Params       []Param
	Result                 Type
	Body                   Block
	Native                 bool
	Library, Symbol        string
}
type Field struct {
	Param
	Access string
}
type Record struct {
	Pos
	Name, Kind, Access string
	Generics           []Param
	Base               Type
	Interfaces         []Type
	Fields             []Field
	Methods            []Function
}
type Alias struct {
	Pos
	Name, Access string
	Generics     []Param
	Type         Type
}
type Unit struct {
	Imports   []Import
	Functions []Function
	Records   []Record
	Aliases   []Alias
}

type Expr interface {
	At() Pos
	expression()
}
type ExprBase struct{ Pos }

func (ExprBase) expression() {}

type Name struct {
	ExprBase
	Text string
}
type Literal struct {
	ExprBase
	Text string
}
type Unary struct {
	ExprBase
	Op    string
	Value Expr
}
type Binary struct {
	ExprBase
	Op          string
	Left, Right Expr
}
type Member struct {
	ExprBase
	Object   Expr
	Field    string
	Optional bool
}
type Index struct {
	ExprBase
	Object, Key Expr
	Optional    bool
}
type Call struct {
	ExprBase
	Target        Expr
	Types         []Type
	Args          []Expr
	New, Optional bool
}
type Lambda struct {
	ExprBase
	Fn Function
}
type Pattern struct {
	Pos
	As     Type
	Name   string
	Inner  *Pattern
	Fields []PatternField
}
type PatternField struct {
	Key   string
	Value Pattern
}
type MatchArm struct {
	Pattern     Pattern
	Guard, Body Expr
}
type Match struct {
	ExprBase
	Subject Expr
	Arms    []MatchArm
}
type SelectArm struct {
	Pos
	Binding, Op string
	Args        []Expr
	Body        Expr
}
type Select struct {
	ExprBase
	Arms []SelectArm
}

type Stmt interface {
	At() Pos
	statement()
}
type StmtBase struct{ Pos }

func (StmtBase) statement() {}

type Block []Stmt
type Let struct {
	StmtBase
	Pattern  Pattern
	Type     Type
	Value    Expr
	Constant bool
}
type Assign struct {
	StmtBase
	Target, Value Expr
	Op            string
}
type Return struct {
	StmtBase
	Value    Expr
	Implicit bool
}
type If struct {
	StmtBase
	Condition  Expr
	Then, Else Block
}
type Loop struct {
	StmtBase
	Init, Update Stmt
	Condition    Expr
	Body         Block
}
type Jump struct {
	StmtBase
	Break bool
}
type Evaluate struct {
	StmtBase
	Value  Expr
	Launch bool
}
