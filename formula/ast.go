package formula

import "github.com/The-A-Suite/calc-go-engine/cell"

// Node is a formula AST node.
type Node interface{ isNode() }

// NumberNode is a numeric literal.
type NumberNode struct{ Value float64 }

// StringNode is a text literal.
type StringNode struct{ Value string }

// BoolNode is TRUE/FALSE.
type BoolNode struct{ Value bool }

// ErrorNode is an error literal such as #REF!.
type ErrorNode struct{ Err cell.ErrorCode }

// RefNode is a single-cell reference. ExplicitSheet records whether the sheet
// was written in the formula (Sheet2!A1) rather than defaulted.
type RefNode struct {
	Coord         cell.Coord
	ExplicitSheet bool
}

// RangeNode is a rectangular A1:B2 reference.
type RangeNode struct{ From, To cell.Coord }

// NameNode is a bare defined name. Sheet is -1 for an unqualified name (which
// resolves against the current sheet) or an explicit sheet index.
type NameNode struct {
	Name  string
	Sheet int
}

// UnaryNode is a prefix + or -.
type UnaryNode struct {
	Op TokenKind
	X  Node
}

// PercentNode is the postfix % operator.
type PercentNode struct{ X Node }

// BinaryNode is an infix operator.
type BinaryNode struct {
	Op   TokenKind
	L, R Node
}

// CallNode is a built-in function call.
type CallNode struct {
	Name string
	Args []Node
}

func (*NumberNode) isNode()  {}
func (*StringNode) isNode()  {}
func (*BoolNode) isNode()    {}
func (*ErrorNode) isNode()   {}
func (*RefNode) isNode()     {}
func (*RangeNode) isNode()   {}
func (*NameNode) isNode()    {}
func (*UnaryNode) isNode()   {}
func (*PercentNode) isNode() {}
func (*BinaryNode) isNode()  {}
func (*CallNode) isNode()    {}
