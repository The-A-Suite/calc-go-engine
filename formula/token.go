package formula

import "github.com/The-A-Suite/calc-go-engine/cell"

// TokenKind enumerates lexical token kinds.
type TokenKind uint8

const (
	TokEOF TokenKind = iota
	TokNumber
	TokString
	TokBool
	TokError
	TokIdent
	TokRef
	TokStructRef
	TokLParen
	TokRParen
	TokLBrace
	TokRBrace
	TokComma
	TokSemi
	TokColon
	TokPlus
	TokMinus
	TokStar
	TokSlash
	TokCaret
	TokPercent
	TokAmp
	TokEq
	TokNeq
	TokLt
	TokLte
	TokGt
	TokGte
	TokAt
	TokHash
)

// Token is a single lexical token.
type Token struct {
	Kind     TokenKind
	Text     string
	Num      float64
	Bool     bool
	Err      cell.ErrorCode
	Coord    cell.Coord
	Coord2   cell.Coord // second endpoint for synthetic whole-column/row ranges
	Sheet    uint16     // resolved sheet for a qualified reference or name
	HasSheet bool
	Pos      int

	// Synthetic whole-column/whole-row range metadata produced by rewrite
	// scanners (never emitted directly by the lexer).
	wholeCol      bool
	wholeRow      bool
	wholeEnd      int // end of the second endpoint label
	wholeMid      int // start of the second endpoint label
	wholeFirstEnd int // end of the first endpoint label
	wholeAbs1     bool
	wholeAbs2     bool
}
