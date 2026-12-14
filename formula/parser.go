package formula

import (
	"fmt"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// MaxNestingDepth bounds recursive parse depth (matches Excel's 64-level cap).
const MaxNestingDepth = 64

// Binding powers (higher binds tighter). See §3.2.
const (
	bpCompare = 1
	bpConcat  = 2
	bpAdd     = 3
	bpMul     = 4
	bpPow     = 5
	bpPercent = 6
	bpUnary   = 7
	bpRange   = 8
)

func infixBP(k TokenKind) int {
	switch k {
	case TokEq, TokNeq, TokLt, TokLte, TokGt, TokGte:
		return bpCompare
	case TokAmp:
		return bpConcat
	case TokPlus, TokMinus:
		return bpAdd
	case TokStar, TokSlash:
		return bpMul
	case TokCaret:
		return bpPow
	case TokColon:
		return bpRange
	}
	return 0
}

// Parser is a Pratt parser over the token stream.
type Parser struct {
	lex   *Lexer
	tok   Token
	depth int
}

// Parse parses a formula string (an optional leading '=' is allowed).
func Parse(src string, sheet uint16) (Node, error) {
	return ParseWithSheets(src, sheet, nil)
}

// ParseWithSheets parses a formula string, resolving sheet-qualified
// references through sheets (nil disables them).
func ParseWithSheets(src string, sheet uint16, sheets SheetResolver) (Node, error) {
	lex, err := NewLexerWithSheets(src, sheet, sheets)
	if err != nil {
		return nil, err
	}
	p := &Parser{lex: lex}
	if err := p.advance(); err != nil {
		return nil, err
	}
	n, err := p.parseExpr(0)
	if err != nil {
		return nil, err
	}
	if p.tok.Kind != TokEOF {
		return nil, fmt.Errorf("formula: unexpected token %q at %d", p.tok.Text, p.tok.Pos)
	}
	return n, nil
}

func (p *Parser) advance() error {
	tok, err := p.lex.Next()
	if err != nil {
		return err
	}
	p.tok = tok
	return nil
}

func (p *Parser) parseExpr(minBP int) (Node, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > MaxNestingDepth {
		return nil, fmt.Errorf("formula: nesting depth exceeds %d", MaxNestingDepth)
	}

	left, err := p.parsePrefix()
	if err != nil {
		return nil, err
	}

	for {
		if p.tok.Kind == TokPercent {
			if bpPercent <= minBP {
				return left, nil
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			left = &PercentNode{X: left}
			continue
		}

		bp := infixBP(p.tok.Kind)
		if bp == 0 || bp <= minBP {
			return left, nil
		}
		op := p.tok.Kind
		pos := p.tok.Pos
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseExpr(bp)
		if err != nil {
			return nil, err
		}

		if op == TokColon {
			ln, ok1 := left.(*RefNode)
			rn, ok2 := right.(*RefNode)
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("formula: ':' requires two cell references at %d", pos)
			}
			// A sheet qualifier on either endpoint applies to the whole range.
			if ln.Coord.Sheet() != rn.Coord.Sheet() {
				switch {
				case ln.ExplicitSheet && !rn.ExplicitSheet:
					rn.Coord = cell.MakeCoord(ln.Coord.Sheet(), rn.Coord.Row(), rn.Coord.Col())
				case !ln.ExplicitSheet && rn.ExplicitSheet:
					ln.Coord = cell.MakeCoord(rn.Coord.Sheet(), ln.Coord.Row(), ln.Coord.Col())
				}
			}
			left = &RangeNode{From: ln.Coord, To: rn.Coord}
			continue
		}
		left = &BinaryNode{Op: op, L: left, R: right}
	}
}

func (p *Parser) parsePrefix() (Node, error) {
	tok := p.tok
	switch tok.Kind {
	case TokNumber:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &NumberNode{Value: tok.Num}, nil
	case TokString:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &StringNode{Value: tok.Text}, nil
	case TokBool:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &BoolNode{Value: tok.Bool}, nil
	case TokError:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &ErrorNode{Err: tok.Err}, nil
	case TokRef:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return &RefNode{Coord: tok.Coord, ExplicitSheet: tok.HasSheet}, nil
	case TokIdent:
		return p.parseCallOrName()
	case TokLParen:
		if err := p.advance(); err != nil {
			return nil, err
		}
		n, err := p.parseExpr(0)
		if err != nil {
			return nil, err
		}
		if p.tok.Kind != TokRParen {
			return nil, fmt.Errorf("formula: expected ')' at %d", p.tok.Pos)
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		return n, nil
	case TokMinus, TokPlus:
		if err := p.advance(); err != nil {
			return nil, err
		}
		x, err := p.parseExpr(bpUnary)
		if err != nil {
			return nil, err
		}
		return &UnaryNode{Op: tok.Kind, X: x}, nil
	}
	return nil, fmt.Errorf("formula: unexpected token %q at %d", tok.Text, tok.Pos)
}

// parseCallOrName handles an identifier in expression position: followed by
// '(' it is a built-in call, otherwise it is a defined name.
func (p *Parser) parseCallOrName() (Node, error) {
	tok := p.tok
	name := tok.Text
	pos := tok.Pos
	sheet := -1
	if tok.HasSheet {
		sheet = int(tok.Sheet)
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.Kind != TokLParen {
		return &NameNode{Name: name, Sheet: sheet}, nil
	}
	if sheet >= 0 {
		return nil, fmt.Errorf("formula: sheet-qualified function calls are not supported at %d", pos)
	}
	if err := p.advance(); err != nil {
		return nil, err
	}

	call := &CallNode{Name: name}
	if p.tok.Kind == TokRParen {
		if err := p.advance(); err != nil {
			return nil, err
		}
		return call, nil
	}

	for {
		arg, err := p.parseExpr(0)
		if err != nil {
			return nil, err
		}
		call.Args = append(call.Args, arg)

		switch p.tok.Kind {
		case TokComma:
			if err := p.advance(); err != nil {
				return nil, err
			}
		case TokRParen:
			if err := p.advance(); err != nil {
				return nil, err
			}
			return call, nil
		default:
			return nil, fmt.Errorf("formula: expected ',' or ')' in %s at %d", name, p.tok.Pos)
		}
	}
}
