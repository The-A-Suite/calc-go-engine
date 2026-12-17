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
	Sheet    uint16 // resolved sheet for a qualified reference or name
	HasSheet bool
	Pos      int
}
