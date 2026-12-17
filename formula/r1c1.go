package formula

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// ToR1C1 converts A1 references in src to R1C1 notation relative to anchor.
// Absolute ($) components become R<n>/C<n>, relative components become
// R[<offset>]/C[<offset>] (bare R/C when the offset is zero). Strings,
// structured references, sheet qualifiers, operators, and the leading '=' are
// preserved. The anchor supplies both the base row/column and the parse sheet.
func ToR1C1(src string, sheets SheetResolver, anchor cell.Coord) (string, error) {
	prefix := ""
	work := src
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	lex, err := NewLexerWithSheets(work, anchor.Sheet(), sheets)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(prefix)
	last := 0
	baseRow, baseCol := anchor.Row(), anchor.Col()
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
			return "", fmt.Errorf("formula: invalid reference position while converting to R1C1")
		}
		b.WriteString(work[last:tok.Pos])
		absCol, absRow := a1AbsFlags(tok.Text)
		row, col := uint32(tok.Coord.Row()), uint32(tok.Coord.Col())
		b.WriteString(r1c1Axis('R', absRow, row, baseRow))
		b.WriteString(r1c1Axis('C', absCol, col, baseCol))
		last = end
	}
	b.WriteString(work[last:])
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: converted formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

func a1AbsFlags(text string) (absCol, absRow bool) {
	if strings.HasPrefix(text, "$") {
		absCol = true
		text = text[1:]
	}
	if strings.IndexByte(text, '$') >= 0 {
		absRow = true
	}
	return absCol, absRow
}

func r1c1Axis(letter byte, abs bool, pos, base uint32) string {
	if abs {
		return string(letter) + strconv.FormatUint(uint64(pos)+1, 10)
	}
	off := int64(pos) - int64(base)
	if off == 0 {
		return string(letter)
	}
	return string(letter) + "[" + strconv.FormatInt(off, 10) + "]"
}

// FromR1C1 converts R1C1 cell/range references in src to A1 notation resolved
// at anchor. Strings, structured references, sheet qualifiers, function names,
// operators, and the leading '=' are preserved. References whose resolved
// row/column falls outside the worksheet become #REF!.
func FromR1C1(src string, anchor cell.Coord) (string, error) {
	prefix := ""
	work := src
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	baseRow, baseCol := anchor.Row(), anchor.Col()
	var b strings.Builder
	b.WriteString(prefix)
	for i := 0; i < len(work); {
		c := work[i]
		switch {
		case c == '"':
			j := i + 1
			closed := false
			for j < len(work) {
				if work[j] == '"' {
					if j+1 < len(work) && work[j+1] == '"' {
						j += 2
						continue
					}
					j++
					closed = true
					break
				}
				j++
			}
			if !closed {
				return "", fmt.Errorf("formula: unterminated string at %d", i)
			}
			b.WriteString(work[i:j])
			i = j
		case c == '\'':
			j := i + 1
			closed := false
			for j < len(work) {
				if work[j] == '\'' {
					if j+1 < len(work) && work[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					closed = true
					break
				}
				j++
			}
			if !closed {
				return "", fmt.Errorf("formula: unterminated sheet name at %d", i)
			}
			b.WriteString(work[i:j])
			i = j
		case c == '[':
			j := i + 1
			depth := 1
			for j < len(work) && depth > 0 {
				ch := work[j]
				if ch == '\'' && j+1 < len(work) {
					j += 2
					continue
				}
				if ch == '[' {
					depth++
				} else if ch == ']' {
					depth--
				}
				j++
			}
			if depth != 0 {
				return "", fmt.Errorf("formula: unterminated bracket at %d", i)
			}
			b.WriteString(work[i:j])
			i = j
		case c == 'R' || c == 'r':
			if i > 0 && (isIdentPart(work[i-1]) || work[i-1] == '.') {
				b.WriteByte(c)
				i++
				continue
			}
			if repl, n, ok := parseFromR1C1Token(work[i:], baseRow, baseCol); ok {
				b.WriteString(repl)
				i += n
				continue
			}
			b.WriteByte(c)
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: converted formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

type r1c1AxisPart struct {
	abs bool
	n   int
}

func parseR1C1AxisPart(s string, i int) (part r1c1AxisPart, next int, ok bool) {
	if i >= len(s) {
		return r1c1AxisPart{}, i, true
	}
	switch s[i] {
	case '[':
		j := strings.IndexByte(s[i:], ']')
		if j < 0 {
			return r1c1AxisPart{}, i, false
		}
		num := s[i+1 : i+j]
		if num == "" || num == "+" || num == "-" {
			return r1c1AxisPart{}, i, false
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			return r1c1AxisPart{}, i, false
		}
		return r1c1AxisPart{n: n}, i + j + 1, true
	default:
		if s[i] < '0' || s[i] > '9' {
			return r1c1AxisPart{}, i, true
		}
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		n, err := strconv.Atoi(s[start:i])
		if err != nil || n < 1 {
			return r1c1AxisPart{}, i, false
		}
		return r1c1AxisPart{abs: true, n: n}, i, true
	}
}

func resolveR1C1Axis(p r1c1AxisPart, base uint32) int {
	if p.abs {
		return p.n - 1
	}
	return int(base) + p.n
}

// parseFromR1C1Token parses one R1C1 cell reference at the start of s and
// returns its A1 replacement and consumed length.
func parseFromR1C1Token(s string, baseRow, baseCol uint32) (string, int, bool) {
	rowPart, next, ok := parseR1C1AxisPart(s, 1)
	if !ok {
		return "", 0, false
	}
	if next >= len(s) || (s[next] != 'C' && s[next] != 'c') {
		return "", 0, false
	}
	colPart, end, ok := parseR1C1AxisPart(s, next+1)
	if !ok {
		return "", 0, false
	}
	if end < len(s) {
		c := s[end]
		if isIdentPart(c) || c == '.' || c == '(' || c == '[' {
			return "", 0, false
		}
		j := end
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j < len(s) && s[j] == '!' {
			return "", 0, false
		}
	}
	row := resolveR1C1Axis(rowPart, baseRow)
	col := resolveR1C1Axis(colPart, baseCol)
	if row < 0 || row >= int(cell.MaxRows) || col < 0 || col >= int(cell.MaxCols) {
		return "#REF!", end, true
	}
	var b strings.Builder
	if colPart.abs {
		b.WriteByte('$')
	}
	b.WriteString(cell.ColumnName(uint32(col)))
	if rowPart.abs {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(row + 1))
	return b.String(), end, true
}
