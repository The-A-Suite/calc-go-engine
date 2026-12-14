package formula

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// MaxFormulaChars is Excel's .xlsx formula length cap.
const MaxFormulaChars = 8192

// errorLiterals are matched longest-first when lexing an error primary.
var errorLiterals = []string{
	"#GETTING_DATA",
	"#BLOCKED!",
	"#UNKNOWN!",
	"#CONNECT!",
	"#VALUE!",
	"#SPILL!",
	"#FIELD!",
	"#CALC!",
	"#NULL!",
	"#DIV/0!",
	"#NAME?",
	"#REF!",
	"#NUM!",
	"#N/A",
}

// Lexer tokenizes a canonical (en-US) formula string.
type Lexer struct {
	src    string
	pos    int
	sheet  uint16
	sheets SheetResolver
}

// NewLexer returns a lexer for src. A leading '=' is optional and ignored.
func NewLexer(src string, sheet uint16) (*Lexer, error) {
	return NewLexerWithSheets(src, sheet, nil)
}

// NewLexerWithSheets returns a lexer that can resolve sheet-qualified
// references such as Sheet2!A1.
func NewLexerWithSheets(src string, sheet uint16, sheets SheetResolver) (*Lexer, error) {
	if len(src) > 0 && src[0] == '=' {
		src = src[1:]
	}
	if len(src) > MaxFormulaChars {
		return nil, fmt.Errorf("formula: exceeds %d characters", MaxFormulaChars)
	}
	return &Lexer{src: src, sheet: sheet, sheets: sheets}, nil
}

// Next returns the next token.
func (l *Lexer) Next() (Token, error) {
	for l.pos < len(l.src) {
		switch l.src[l.pos] {
		case ' ', '\t', '\n', '\r':
			l.pos++
			continue
		}
		break
	}

	start := l.pos
	if start >= len(l.src) {
		return Token{Kind: TokEOF, Pos: start}, nil
	}

	c := l.src[l.pos]
	switch {
	case c >= '0' && c <= '9':
		return l.lexNumber()
	case c == '.' && l.pos+1 < len(l.src) && isDigit(l.src[l.pos+1]):
		return l.lexNumber()
	case c == '"':
		return l.lexString()
	case c == '\'':
		return l.lexQuotedSheet()
	case c == '#':
		return l.lexError()
	case isIdentStart(c):
		return l.lexIdent()
	}

	switch c {
	case '(':
		l.pos++
		return Token{Kind: TokLParen, Pos: start}, nil
	case ')':
		l.pos++
		return Token{Kind: TokRParen, Pos: start}, nil
	case ',':
		l.pos++
		return Token{Kind: TokComma, Pos: start}, nil
	case ':':
		l.pos++
		return Token{Kind: TokColon, Pos: start}, nil
	case '+':
		l.pos++
		return Token{Kind: TokPlus, Pos: start}, nil
	case '-':
		l.pos++
		return Token{Kind: TokMinus, Pos: start}, nil
	case '*':
		l.pos++
		return Token{Kind: TokStar, Pos: start}, nil
	case '/':
		l.pos++
		return Token{Kind: TokSlash, Pos: start}, nil
	case '^':
		l.pos++
		return Token{Kind: TokCaret, Pos: start}, nil
	case '%':
		l.pos++
		return Token{Kind: TokPercent, Pos: start}, nil
	case '&':
		l.pos++
		return Token{Kind: TokAmp, Pos: start}, nil
	case '=':
		l.pos++
		return Token{Kind: TokEq, Pos: start}, nil
	case '<':
		l.pos++
		if l.pos < len(l.src) {
			switch l.src[l.pos] {
			case '=':
				l.pos++
				return Token{Kind: TokLte, Pos: start}, nil
			case '>':
				l.pos++
				return Token{Kind: TokNeq, Pos: start}, nil
			}
		}
		return Token{Kind: TokLt, Pos: start}, nil
	case '>':
		l.pos++
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return Token{Kind: TokGte, Pos: start}, nil
		}
		return Token{Kind: TokGt, Pos: start}, nil
	}

	return Token{}, fmt.Errorf("formula: unexpected character %q at %d", c, start)
}

func (l *Lexer) lexNumber() (Token, error) {
	start := l.pos
	for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
		l.pos++
	}
	if l.pos < len(l.src) && l.src[l.pos] == '.' {
		l.pos++
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.pos++
		}
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		save := l.pos
		l.pos++
		if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.pos++
		}
		if l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
				l.pos++
			}
		} else {
			l.pos = save // not an exponent; leave for identifier/operator
		}
	}
	text := l.src[start:l.pos]
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return Token{}, fmt.Errorf("formula: invalid number %q at %d", text, start)
	}
	return Token{Kind: TokNumber, Text: text, Num: f, Pos: start}, nil
}

func (l *Lexer) lexString() (Token, error) {
	start := l.pos
	l.pos++ // opening quote
	var b strings.Builder
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '"' {
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '"' {
				b.WriteByte('"')
				l.pos += 2
				continue
			}
			l.pos++
			return Token{Kind: TokString, Text: b.String(), Pos: start}, nil
		}
		b.WriteByte(c)
		l.pos++
	}
	return Token{}, fmt.Errorf("formula: unterminated string at %d", start)
}

func (l *Lexer) lexError() (Token, error) {
	start := l.pos
	rest := l.src[l.pos:]
	for _, lit := range errorLiterals {
		if len(rest) >= len(lit) && strings.EqualFold(rest[:len(lit)], lit) {
			l.pos += len(lit)
			code, _ := cell.ErrFromLiteral(lit)
			return Token{Kind: TokError, Text: lit, Err: code, Pos: start}, nil
		}
	}
	return Token{}, fmt.Errorf("formula: unrecognized error literal at %d", start)
}

func (l *Lexer) lexIdent() (Token, error) {
	start := l.pos
	for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
		l.pos++
	}
	text := l.src[start:l.pos]
	upper := strings.ToUpper(text)

	// "Sheet1!A1" or "Sheet1!Name" is a qualified reference/name.
	if bang := l.peekBang(); bang >= 0 {
		if l.sheets == nil {
			return Token{}, fmt.Errorf("formula: sheet-qualified reference without a sheet table at %d", start)
		}
		id, ok := l.sheets.SheetID(text)
		if !ok {
			return Token{}, fmt.Errorf("formula: unknown sheet %q at %d", text, start)
		}
		l.pos = bang + 1
		return l.qualified(id)
	}

	// A following '(' (ignoring spaces) makes this a function call, including
	// TRUE()/FALSE(), which are therefore not boolean literals.
	if l.peekCall() {
		return Token{Kind: TokIdent, Text: upper, Pos: start}, nil
	}
	if upper == "TRUE" || upper == "FALSE" {
		return Token{Kind: TokBool, Text: upper, Bool: upper == "TRUE", Pos: start}, nil
	}
	if coord, ok := cell.ParseA1(text, l.sheet); ok {
		return Token{Kind: TokRef, Text: text, Coord: coord, Pos: start}, nil
	}
	return Token{Kind: TokIdent, Text: upper, Pos: start}, nil
}

// lexQuotedSheet lexes a quoted sheet prefix such as 'My Sheet'! and attaches
// the resolved sheet to the following token.
func (l *Lexer) lexQuotedSheet() (Token, error) {
	start := l.pos
	l.pos++ // opening quote
	var b strings.Builder
	closed := false
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '\'' {
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '\'' {
				b.WriteByte('\'')
				l.pos += 2
				continue
			}
			l.pos++
			closed = true
			break
		}
		b.WriteByte(c)
		l.pos++
	}
	if !closed {
		return Token{}, fmt.Errorf("formula: unterminated sheet name at %d", start)
	}
	for l.pos < len(l.src) && (l.src[l.pos] == ' ' || l.src[l.pos] == '\t') {
		l.pos++
	}
	if l.pos >= len(l.src) || l.src[l.pos] != '!' {
		return Token{}, fmt.Errorf("formula: expected '!' after sheet name at %d", start)
	}
	l.pos++
	if l.sheets == nil {
		return Token{}, fmt.Errorf("formula: sheet-qualified reference without a sheet table at %d", start)
	}
	id, ok := l.sheets.SheetID(b.String())
	if !ok {
		return Token{}, fmt.Errorf("formula: unknown sheet %q at %d", b.String(), start)
	}
	return l.qualified(id)
}

// qualified lexes the token following a sheet prefix and records its sheet.
func (l *Lexer) qualified(id uint16) (Token, error) {
	tok, err := l.Next()
	if err != nil {
		return Token{}, err
	}
	if tok.Kind == TokEOF {
		return Token{}, fmt.Errorf("formula: missing reference after sheet qualifier")
	}
	tok.Sheet = id
	tok.HasSheet = true
	if tok.Kind == TokRef {
		tok.Coord = cell.MakeCoord(id, tok.Coord.Row(), tok.Coord.Col())
	}
	return tok, nil
}

// peekBang returns the position of a '!' after optional spaces, or -1.
func (l *Lexer) peekBang() int {
	i := l.pos
	for i < len(l.src) {
		switch l.src[i] {
		case ' ', '\t', '\n', '\r':
			i++
			continue
		}
		break
	}
	if i < len(l.src) && l.src[i] == '!' {
		return i
	}
	return -1
}

func (l *Lexer) peekCall() bool {
	i := l.pos
	for i < len(l.src) {
		switch l.src[i] {
		case ' ', '\t', '\n', '\r':
			i++
			continue
		}
		break
	}
	return i < len(l.src) && l.src[i] == '('
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isIdentStart(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_' || c == '$'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || isDigit(c) || c == '.'
}
