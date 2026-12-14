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
	TokLParen
	TokRParen
	TokComma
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
