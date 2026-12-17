package formula

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// ShiftFormula translates relative A1 references in src by dRow rows and dCol
// columns, preserving absolute ($) components, sheet qualifiers, strings, and
// everything else. References shifted outside the worksheet become #REF!.
// The leading '=' is preserved when present.
func ShiftFormula(src string, sheet uint16, sheets SheetResolver, dRow, dCol int) (string, error) {
	if dRow == 0 && dCol == 0 {
		return src, nil
	}
	prefix := ""
	work := src
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	lex, err := NewLexerWithSheets(work, sheet, sheets)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(prefix)
	last := 0
	for {
		tok, err := lex.Next()
		if err != nil {
			return "", err
		}
		if tok.Kind == TokEOF {
			break
		}
		if tok.Kind != TokRef {
			continue
		}
		end := tok.Pos + len(tok.Text)
		if tok.Pos < last || end > len(work) {
			return "", fmt.Errorf("formula: invalid reference position while shifting")
		}
		b.WriteString(work[last:tok.Pos])
		b.WriteString(shiftRefText(tok.Text, int(tok.Coord.Row()), int(tok.Coord.Col()), dRow, dCol))
		last = end
	}
	b.WriteString(work[last:])
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: shifted formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

// shiftRefText rebuilds one reference token after applying relative shifts.
// original carries the '$' absolute markers from the source text.
func shiftRefText(original string, row, col, dRow, dCol int) string {
	absCol := strings.HasPrefix(original, "$")
	body := original
	if absCol {
		body = body[1:]
	}
	absRow := strings.IndexByte(body, '$') >= 0

	newRow, newCol := row, col
	if !absRow {
		newRow += dRow
	}
	if !absCol {
		newCol += dCol
	}
	if newRow < 0 || newRow >= int(cell.MaxRows) || newCol < 0 || newCol >= int(cell.MaxCols) {
		return "#REF!"
	}

	var b strings.Builder
	if absCol {
		b.WriteByte('$')
	}
	b.WriteString(cell.ColumnName(uint32(newCol)))
	if absRow {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(newRow + 1))
	return b.String()
}
