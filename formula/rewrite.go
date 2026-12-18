package formula

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// Axis selects rows or columns for structural reference rewriting.
type Axis uint8

const (
	// AxisRow rewrites row coordinates.
	AxisRow Axis = iota
	// AxisCol rewrites column coordinates.
	AxisCol
)

type rewriteEdit struct {
	start int
	end   int
	text  string
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func wholeColToken(tok Token) (col uint32, abs, ok bool) {
	if tok.Kind != TokIdent {
		return 0, false, false
	}
	s := tok.Text
	if strings.HasPrefix(s, "$") {
		abs = true
		s = s[1:]
	}
	if !allColumnLetters(s) {
		return 0, false, false
	}
	col, ok = cell.ColumnIndex(s)
	if !ok {
		return 0, false, false
	}
	return col, abs, true
}

func wholeRowToken(tok Token) (row uint32, abs, ok bool) {
	s := tok.Text
	switch tok.Kind {
	case TokNumber:
		if !allDigits(s) {
			return 0, false, false
		}
	case TokIdent:
		if strings.HasPrefix(s, "$") {
			abs = true
			s = s[1:]
		}
		if !allDigits(s) {
			return 0, false, false
		}
	default:
		return 0, false, false
	}
	n, ok := parseWholeRowDigits(s)
	if !ok {
		return 0, false, false
	}
	return n - 1, abs, true
}

func formatWholeCol(abs bool, col uint32) string {
	s := cell.ColumnName(col)
	if abs {
		return "$" + s
	}
	return s
}

func formatWholeRow(abs bool, row uint32) string {
	s := strconv.FormatUint(uint64(row)+1, 10)
	if abs {
		return "$" + s
	}
	return s
}

func makeWholeToken(first, second Token, formulaSheet uint16, isCol bool, a, b uint32, abs1, abs2 bool) Token {
	sheet := formulaSheet
	hasSheet := false
	if first.HasSheet {
		sheet = first.Sheet
		hasSheet = true
	} else if second.HasSheet {
		sheet = second.Sheet
		hasSheet = true
	}
	var c1, c2 cell.Coord
	if isCol {
		c1 = cell.MakeCoord(sheet, 0, a)
		c2 = cell.MakeCoord(sheet, 0, b)
	} else {
		c1 = cell.MakeCoord(sheet, a, 0)
		c2 = cell.MakeCoord(sheet, b, 0)
	}
	return Token{
		Kind:          TokRef,
		Text:          first.Text,
		Pos:           first.Pos,
		Coord:         c1,
		Coord2:        c2,
		Sheet:         sheet,
		HasSheet:      hasSheet,
		wholeCol:      isCol,
		wholeRow:      !isCol,
		wholeFirstEnd: first.Pos + len(first.Text),
		wholeMid:      second.Pos,
		wholeEnd:      second.Pos + len(second.Text),
		wholeAbs1:     abs1,
		wholeAbs2:     abs2,
	}
}

// recognizeWholeRef detects A:C or 1:3 token runs and synthesizes a single
// whole-column/whole-row TokRef token spanning both endpoints.
func recognizeWholeRef(toks []Token, i int, formulaSheet uint16) (Token, int, bool) {
	if i+2 >= len(toks) || toks[i+1].Kind != TokColon {
		return Token{}, 0, false
	}
	first, second := toks[i], toks[i+2]
	if a, abs1, ok1 := wholeColToken(first); ok1 {
		if b, abs2, ok2 := wholeColToken(second); ok2 {
			return makeWholeToken(first, second, formulaSheet, true, a, b, abs1, abs2), 3, true
		}
	}
	if a, abs1, ok1 := wholeRowToken(first); ok1 {
		if b, abs2, ok2 := wholeRowToken(second); ok2 {
			return makeWholeToken(first, second, formulaSheet, false, a, b, abs1, abs2), 3, true
		}
	}
	return Token{}, 0, false
}

func wholeRefError(work string, tok Token) []rewriteEdit {
	return []rewriteEdit{{fullRefStart(work, tok), tok.wholeEnd, "#REF!"}}
}

// rewriteWholeEdits replaces a whole range's endpoint labels. When replaceQual
// is set, the leading qualifier is replaced as well (empty qual removes it).
func rewriteWholeEdits(work string, tok Token, aText, bText string, replaceQual bool, qual string) []rewriteEdit {
	sep := work[tok.wholeFirstEnd:tok.wholeMid]
	if !strings.Contains(sep, ":") || strings.Contains(sep, "!") {
		sep = ":"
	}
	if replaceQual {
		return []rewriteEdit{{fullRefStart(work, tok), tok.wholeEnd, qual + aText + sep + bText}}
	}
	return []rewriteEdit{
		{tok.Pos, tok.wholeFirstEnd, aText},
		{tok.wholeMid, tok.wholeEnd, bText},
	}
}

func wholeInsideCol(tok Token, r1, c1, r2, c2 uint32) bool {
	if r1 != 0 || r2 != cell.MaxRows-1 {
		return false
	}
	a, b := tok.Coord.Col(), tok.Coord2.Col()
	return a >= c1 && a <= c2 && b >= c1 && b <= c2
}

func wholeInsideRow(tok Token, r1, c1, r2, c2 uint32) bool {
	if c1 != 0 || c2 != cell.MaxCols-1 {
		return false
	}
	a, b := tok.Coord.Row(), tok.Coord2.Row()
	return a >= r1 && a <= r2 && b >= r1 && b <= r2
}

// RewriteInsert rewrites references in text for an insertion of count
// rows/columns at position at on targetSheet. Relative and absolute references
// alike move; ranges spanning the insertion point expand.
func RewriteInsert(text string, formulaSheet, targetSheet uint16, sheets SheetResolver, axis Axis, at, count uint32) (string, error) {
	if count == 0 {
		return text, nil
	}
	return rewriteFormula(text, formulaSheet, sheets, func(work string, toks []Token) ([]rewriteEdit, error) {
		return rewriteRefs(toks, formulaSheet, func(a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if effectiveRefSheet(a, b, single, formulaSheet) != targetSheet {
				return nil, false
			}
			if a.wholeCol {
				if axis != AxisCol {
					return nil, false
				}
				c1, c2 := int64(a.Coord.Col()), int64(a.Coord2.Col())
				clo, chi := minMax(c1, c2)
				if clo >= int64(at) {
					clo += int64(count)
					chi += int64(count)
				} else if chi >= int64(at) {
					chi += int64(count)
				}
				if chi >= int64(cell.MaxCols) {
					return wholeRefError(work, a), true
				}
				n1, n2 := orderPair(c1 <= c2, clo, chi)
				return rewriteWholeEdits(work, a,
					formatWholeCol(a.wholeAbs1, uint32(n1)),
					formatWholeCol(a.wholeAbs2, uint32(n2)), false, ""), true
			}
			if a.wholeRow {
				if axis != AxisRow {
					return nil, false
				}
				r1, r2 := int64(a.Coord.Row()), int64(a.Coord2.Row())
				rlo, rhi := minMax(r1, r2)
				if rlo >= int64(at) {
					rlo += int64(count)
					rhi += int64(count)
				} else if rhi >= int64(at) {
					rhi += int64(count)
				}
				if rhi >= int64(cell.MaxRows) {
					return wholeRefError(work, a), true
				}
				n1, n2 := orderPair(r1 <= r2, rlo, rhi)
				return rewriteWholeEdits(work, a,
					formatWholeRow(a.wholeAbs1, uint32(n1)),
					formatWholeRow(a.wholeAbs2, uint32(n2)), false, ""), true
			}
			if single {
				absCol, absRow := refAbs(a.Text)
				row, col := int64(a.Coord.Row()), int64(a.Coord.Col())
				if axis == AxisRow {
					if row >= int64(at) {
						row += int64(count)
					}
				} else if col >= int64(at) {
					col += int64(count)
				}
				if row >= int64(cell.MaxRows) || col >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{a.Pos, refEnd(a), formatRefParts(absCol, absRow, row, col)}}, true
			}
			absColA, absRowA := refAbs(a.Text)
			absColB, absRowB := refAbs(b.Text)
			aRow, aCol := int64(a.Coord.Row()), int64(a.Coord.Col())
			bRow, bCol := int64(b.Coord.Row()), int64(b.Coord.Col())
			rlo, rhi := minMax(aRow, bRow)
			clo, chi := minMax(aCol, bCol)
			if axis == AxisRow {
				if rlo >= int64(at) {
					rlo += int64(count)
					rhi += int64(count)
				} else if rhi >= int64(at) {
					rhi += int64(count)
				}
			} else {
				if clo >= int64(at) {
					clo += int64(count)
					chi += int64(count)
				} else if chi >= int64(at) {
					chi += int64(count)
				}
			}
			if rhi >= int64(cell.MaxRows) || chi >= int64(cell.MaxCols) {
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
			}
			aRow2, bRow2 := orderPair(aRow <= bRow, rlo, rhi)
			aCol2, bCol2 := orderPair(aCol <= bCol, clo, chi)
			return []rewriteEdit{
				{a.Pos, refEnd(a), formatRefParts(absColA, absRowA, aRow2, aCol2)},
				{b.Pos, refEnd(b), formatRefParts(absColB, absRowB, bRow2, bCol2)},
			}, true
		})
	})
}

// RewriteDelete rewrites references in text for a deletion of count
// rows/columns starting at position at on targetSheet. References inside the
// deleted span become #REF!; ranges shrink around the deletion.
func RewriteDelete(text string, formulaSheet, targetSheet uint16, sheets SheetResolver, axis Axis, at, count uint32) (string, error) {
	if count == 0 {
		return text, nil
	}
	delLo, delHi := int64(at), int64(at)+int64(count)-1
	return rewriteFormula(text, formulaSheet, sheets, func(work string, toks []Token) ([]rewriteEdit, error) {
		return rewriteRefs(toks, formulaSheet, func(a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if effectiveRefSheet(a, b, single, formulaSheet) != targetSheet {
				return nil, false
			}
			if a.wholeCol {
				if axis != AxisCol {
					return nil, false
				}
				c1, c2 := int64(a.Coord.Col()), int64(a.Coord2.Col())
				clo, chi := minMax(c1, c2)
				nlo, nhi, ok := deleteSpan(clo, chi, delLo, delHi, int64(count))
				if !ok {
					return wholeRefError(work, a), true
				}
				n1, n2 := orderPair(c1 <= c2, nlo, nhi)
				return rewriteWholeEdits(work, a,
					formatWholeCol(a.wholeAbs1, uint32(n1)),
					formatWholeCol(a.wholeAbs2, uint32(n2)), false, ""), true
			}
			if a.wholeRow {
				if axis != AxisRow {
					return nil, false
				}
				r1, r2 := int64(a.Coord.Row()), int64(a.Coord2.Row())
				rlo, rhi := minMax(r1, r2)
				nlo, nhi, ok := deleteSpan(rlo, rhi, delLo, delHi, int64(count))
				if !ok {
					return wholeRefError(work, a), true
				}
				n1, n2 := orderPair(r1 <= r2, nlo, nhi)
				return rewriteWholeEdits(work, a,
					formatWholeRow(a.wholeAbs1, uint32(n1)),
					formatWholeRow(a.wholeAbs2, uint32(n2)), false, ""), true
			}
			if single {
				absCol, absRow := refAbs(a.Text)
				row, col := int64(a.Coord.Row()), int64(a.Coord.Col())
				v := row
				if axis == AxisCol {
					v = col
				}
				if v >= delLo && v <= delHi {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				if v > delHi {
					v -= int64(count)
					if axis == AxisRow {
						row = v
					} else {
						col = v
					}
				}
				return []rewriteEdit{{a.Pos, refEnd(a), formatRefParts(absCol, absRow, row, col)}}, true
			}
			absColA, absRowA := refAbs(a.Text)
			absColB, absRowB := refAbs(b.Text)
			aRow, aCol := int64(a.Coord.Row()), int64(a.Coord.Col())
			bRow, bCol := int64(b.Coord.Row()), int64(b.Coord.Col())
			rlo, rhi := minMax(aRow, bRow)
			clo, chi := minMax(aCol, bCol)
			if axis == AxisRow {
				var ok bool
				rlo, rhi, ok = deleteSpan(rlo, rhi, delLo, delHi, int64(count))
				if !ok {
					return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
				}
			} else {
				var ok bool
				clo, chi, ok = deleteSpan(clo, chi, delLo, delHi, int64(count))
				if !ok {
					return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
				}
			}
			aRow2, bRow2 := orderPair(aRow <= bRow, rlo, rhi)
			aCol2, bCol2 := orderPair(aCol <= bCol, clo, chi)
			return []rewriteEdit{
				{a.Pos, refEnd(a), formatRefParts(absColA, absRowA, aRow2, aCol2)},
				{b.Pos, refEnd(b), formatRefParts(absColB, absRowB, bRow2, bCol2)},
			}, true
		})
	})
}

// RewriteDeleteSheet rewrites references in text that point at deleted sheet
// to #REF!. sheets must still resolve the deleted sheet's name.
func RewriteDeleteSheet(text string, formulaSheet, deleted uint16, sheets SheetResolver) (string, error) {
	return rewriteFormula(text, formulaSheet, sheets, func(work string, toks []Token) ([]rewriteEdit, error) {
		return rewriteRefs(toks, formulaSheet, func(a Token, single bool, b Token) ([]rewriteEdit, bool) {
			sh := effectiveRefSheet(a, b, single, formulaSheet)
			if a.wholeCol || a.wholeRow {
				if sh != deleted {
					return nil, false
				}
				return wholeRefError(work, a), true
			}
			if !single && a.HasSheet && b.HasSheet && a.Sheet != b.Sheet {
				if a.Sheet == deleted || b.Sheet == deleted {
					return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
				}
				return nil, false
			}
			if sh != deleted {
				return nil, false
			}
			if single {
				return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
			}
			return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
		})
	})
}

// RewriteMove rewrites references in text that point inside the source
// rectangle so they point at the moved destination rectangle (dr rows down and
// dc columns right on the same sheet). Absolute references move too, matching
// Excel's cut/paste semantics. Ranges translate only when fully contained in
// the source rectangle.
func RewriteMove(text string, formulaSheet, sheet uint16, sheets SheetResolver, r1, c1, r2, c2 uint32, dr, dc int) (string, error) {
	return rewriteFormula(text, formulaSheet, sheets, func(work string, toks []Token) ([]rewriteEdit, error) {
		return rewriteRefs(toks, formulaSheet, func(a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if effectiveRefSheet(a, b, single, formulaSheet) != sheet {
				return nil, false
			}
			if a.wholeCol || a.wholeRow {
				if a.wholeCol {
					if !wholeInsideCol(a, r1, c1, r2, c2) {
						return nil, false
					}
					c1v := int64(a.Coord.Col()) + int64(dc)
					c2v := int64(a.Coord2.Col()) + int64(dc)
					if c1v < 0 || c1v >= int64(cell.MaxCols) || c2v < 0 || c2v >= int64(cell.MaxCols) {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a,
						formatWholeCol(a.wholeAbs1, uint32(c1v)),
						formatWholeCol(a.wholeAbs2, uint32(c2v)), false, ""), true
				}
				if !wholeInsideRow(a, r1, c1, r2, c2) {
					return nil, false
				}
				r1v := int64(a.Coord.Row()) + int64(dr)
				r2v := int64(a.Coord2.Row()) + int64(dr)
				if r1v < 0 || r1v >= int64(cell.MaxRows) || r2v < 0 || r2v >= int64(cell.MaxRows) {
					return wholeRefError(work, a), true
				}
				return rewriteWholeEdits(work, a,
					formatWholeRow(a.wholeAbs1, uint32(r1v)),
					formatWholeRow(a.wholeAbs2, uint32(r2v)), false, ""), true
			}
			inside := func(t Token) bool {
				return t.Coord.Row() >= r1 && t.Coord.Row() <= r2 && t.Coord.Col() >= c1 && t.Coord.Col() <= c2
			}
			if single {
				if !inside(a) {
					return nil, false
				}
				absCol, absRow := refAbs(a.Text)
				nr := int64(a.Coord.Row()) + int64(dr)
				nc := int64(a.Coord.Col()) + int64(dc)
				if nr < 0 || nr >= int64(cell.MaxRows) || nc < 0 || nc >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{a.Pos, refEnd(a), formatRefParts(absCol, absRow, nr, nc)}}, true
			}
			if !inside(a) || !inside(b) {
				return nil, false
			}
			absColA, absRowA := refAbs(a.Text)
			absColB, absRowB := refAbs(b.Text)
			aRow := int64(a.Coord.Row()) + int64(dr)
			aCol := int64(a.Coord.Col()) + int64(dc)
			bRow := int64(b.Coord.Row()) + int64(dr)
			bCol := int64(b.Coord.Col()) + int64(dc)
			if aRow < 0 || aRow >= int64(cell.MaxRows) || aCol < 0 || aCol >= int64(cell.MaxCols) ||
				bRow < 0 || bRow >= int64(cell.MaxRows) || bCol < 0 || bCol >= int64(cell.MaxCols) {
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
			}
			return []rewriteEdit{
				{a.Pos, refEnd(a), formatRefParts(absColA, absRowA, aRow, aCol)},
				{b.Pos, refEnd(b), formatRefParts(absColB, absRowB, bRow, bCol)},
			}, true
		})
	})
}

// RewriteMoveTo rewrites references in text that point inside the source
// rectangle on srcSheet so they point at the moved destination rectangle on
// dstSheet. References outside the source rectangle are untouched. dstName is
// the display name of dstSheet, used when a qualifier is required.
func RewriteMoveTo(text string, formulaSheet, srcSheet, dstSheet uint16, dstName string, sheets SheetResolver, r1, c1, r2, c2 uint32, dstRow, dstCol uint32) (string, error) {
	if srcSheet == dstSheet {
		dr := int(dstRow) - int(r1)
		dc := int(dstCol) - int(c1)
		return RewriteMove(text, formulaSheet, srcSheet, sheets, r1, c1, r2, c2, dr, dc)
	}
	qual := ""
	if dstSheet != formulaSheet {
		qual = sheetQualifier(dstName)
	}
	return rewriteFormula(text, formulaSheet, sheets, func(work string, toks []Token) ([]rewriteEdit, error) {
		return rewriteRefs(toks, formulaSheet, func(a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if effectiveRefSheet(a, b, single, formulaSheet) != srcSheet {
				return nil, false
			}
			if a.wholeCol || a.wholeRow {
				replaceQual := a.HasSheet || dstSheet != formulaSheet
				if a.wholeCol {
					if !wholeInsideCol(a, r1, c1, r2, c2) {
						return nil, false
					}
					n1 := int64(dstCol) + int64(a.Coord.Col()-c1)
					n2 := int64(dstCol) + int64(a.Coord2.Col()-c1)
					if n1 < 0 || n1 >= int64(cell.MaxCols) || n2 < 0 || n2 >= int64(cell.MaxCols) {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a,
						formatWholeCol(a.wholeAbs1, uint32(n1)),
						formatWholeCol(a.wholeAbs2, uint32(n2)), replaceQual, qual), true
				}
				if !wholeInsideRow(a, r1, c1, r2, c2) {
					return nil, false
				}
				n1 := int64(dstRow) + int64(a.Coord.Row()-r1)
				n2 := int64(dstRow) + int64(a.Coord2.Row()-r1)
				if n1 < 0 || n1 >= int64(cell.MaxRows) || n2 < 0 || n2 >= int64(cell.MaxRows) {
					return wholeRefError(work, a), true
				}
				return rewriteWholeEdits(work, a,
					formatWholeRow(a.wholeAbs1, uint32(n1)),
					formatWholeRow(a.wholeAbs2, uint32(n2)), replaceQual, qual), true
			}
			inside := func(t Token) bool {
				return t.Coord.Row() >= r1 && t.Coord.Row() <= r2 && t.Coord.Col() >= c1 && t.Coord.Col() <= c2
			}
			if single {
				if !inside(a) {
					return nil, false
				}
				absCol, absRow := refAbs(a.Text)
				nr := int64(dstRow) + int64(a.Coord.Row()-r1)
				nc := int64(dstCol) + int64(a.Coord.Col()-c1)
				if nr < 0 || nr >= int64(cell.MaxRows) || nc < 0 || nc >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{fullRefStart(work, a), refEnd(a), qual + formatRefParts(absCol, absRow, nr, nc)}}, true
			}
			if !inside(a) || !inside(b) {
				return nil, false
			}
			absColA, absRowA := refAbs(a.Text)
			absColB, absRowB := refAbs(b.Text)
			aRow := int64(dstRow) + int64(a.Coord.Row()-r1)
			aCol := int64(dstCol) + int64(a.Coord.Col()-c1)
			bRow := int64(dstRow) + int64(b.Coord.Row()-r1)
			bCol := int64(dstCol) + int64(b.Coord.Col()-c1)
			if aRow < 0 || aRow >= int64(cell.MaxRows) || aCol < 0 || aCol >= int64(cell.MaxCols) ||
				bRow < 0 || bRow >= int64(cell.MaxRows) || bCol < 0 || bCol >= int64(cell.MaxCols) {
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
			}
			bStart := b.Pos
			if b.HasSheet {
				bStart = fullRefStart(work, b)
			}
			return []rewriteEdit{
				{fullRefStart(work, a), refEnd(a), qual + formatRefParts(absColA, absRowA, aRow, aCol)},
				{bStart, refEnd(b), formatRefParts(absColB, absRowB, bRow, bCol)},
			}, true
		})
	})
}

// RewriteMovedFormula rewrites a formula that itself moves from srcSheet to
// dstSheet as part of a cut/paste. References inside the moved rectangle are
// translated to the destination coordinates (unqualified for the new sheet);
// unqualified references to other cells that remain on srcSheet gain a srcName
// qualifier so they keep pointing at the source sheet.
func RewriteMovedFormula(text string, srcSheet, dstSheet uint16, srcName, dstName string, sheets SheetResolver, r1, c1, r2, c2 uint32, dstRow, dstCol uint32) (string, error) {
	if srcSheet == dstSheet {
		dr := int(dstRow) - int(r1)
		dc := int(dstCol) - int(c1)
		return RewriteMove(text, srcSheet, srcSheet, sheets, r1, c1, r2, c2, dr, dc)
	}
	srcQual := sheetQualifier(srcName)
	return rewriteFormula(text, srcSheet, sheets, func(work string, toks []Token) ([]rewriteEdit, error) {
		return rewriteRefs(toks, srcSheet, func(a Token, single bool, b Token) ([]rewriteEdit, bool) {
			sh := effectiveRefSheet(a, b, single, srcSheet)
			if sh != srcSheet {
				return nil, false
			}
			if a.wholeCol || a.wholeRow {
				if a.wholeCol {
					if wholeInsideCol(a, r1, c1, r2, c2) {
						n1 := int64(dstCol) + int64(a.Coord.Col()-c1)
						n2 := int64(dstCol) + int64(a.Coord2.Col()-c1)
						if n1 < 0 || n1 >= int64(cell.MaxCols) || n2 < 0 || n2 >= int64(cell.MaxCols) {
							return wholeRefError(work, a), true
						}
						return rewriteWholeEdits(work, a,
							formatWholeCol(a.wholeAbs1, uint32(n1)),
							formatWholeCol(a.wholeAbs2, uint32(n2)), a.HasSheet, ""), true
					}
				} else if wholeInsideRow(a, r1, c1, r2, c2) {
					n1 := int64(dstRow) + int64(a.Coord.Row()-r1)
					n2 := int64(dstRow) + int64(a.Coord2.Row()-r1)
					if n1 < 0 || n1 >= int64(cell.MaxRows) || n2 < 0 || n2 >= int64(cell.MaxRows) {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a,
						formatWholeRow(a.wholeAbs1, uint32(n1)),
						formatWholeRow(a.wholeAbs2, uint32(n2)), a.HasSheet, ""), true
				}
				if a.HasSheet {
					return nil, false
				}
				return []rewriteEdit{{a.Pos, a.Pos, srcQual}}, true
			}
			inside := func(t Token) bool {
				return t.Coord.Row() >= r1 && t.Coord.Row() <= r2 && t.Coord.Col() >= c1 && t.Coord.Col() <= c2
			}
			if single {
				if !inside(a) {
					if a.HasSheet {
						return nil, false
					}
					absCol, absRow := refAbs(a.Text)
					return []rewriteEdit{{a.Pos, refEnd(a), srcQual + formatRefParts(absCol, absRow, int64(a.Coord.Row()), int64(a.Coord.Col()))}}, true
				}
				absCol, absRow := refAbs(a.Text)
				nr := int64(dstRow) + int64(a.Coord.Row()-r1)
				nc := int64(dstCol) + int64(a.Coord.Col()-c1)
				if nr < 0 || nr >= int64(cell.MaxRows) || nc < 0 || nc >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{fullRefStart(work, a), refEnd(a), formatRefParts(absCol, absRow, nr, nc)}}, true
			}
			if inside(a) && inside(b) {
				absColA, absRowA := refAbs(a.Text)
				absColB, absRowB := refAbs(b.Text)
				aRow := int64(dstRow) + int64(a.Coord.Row()-r1)
				aCol := int64(dstCol) + int64(a.Coord.Col()-c1)
				bRow := int64(dstRow) + int64(b.Coord.Row()-r1)
				bCol := int64(dstCol) + int64(b.Coord.Col()-c1)
				if aRow < 0 || aRow >= int64(cell.MaxRows) || aCol < 0 || aCol >= int64(cell.MaxCols) ||
					bRow < 0 || bRow >= int64(cell.MaxRows) || bCol < 0 || bCol >= int64(cell.MaxCols) {
					return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
				}
				bStart := b.Pos
				if b.HasSheet {
					bStart = fullRefStart(work, b)
				}
				return []rewriteEdit{
					{fullRefStart(work, a), refEnd(a), formatRefParts(absColA, absRowA, aRow, aCol)},
					{bStart, refEnd(b), formatRefParts(absColB, absRowB, bRow, bCol)},
				}, true
			}
			if a.HasSheet || b.HasSheet {
				return nil, false
			}
			return []rewriteEdit{{a.Pos, refEnd(a), srcQual + work[a.Pos:refEnd(a)]}}, true
		})
	})
}

func sheetQualifier(name string) string {
	simple := len(name) > 0 && ((name[0] >= 'A' && name[0] <= 'Z') || (name[0] >= 'a' && name[0] <= 'z') || name[0] == '_')
	if simple {
		for i := 0; i < len(name); i++ {
			c := name[i]
			if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.') {
				simple = false
				break
			}
		}
	}
	if simple {
		return name + "!"
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'!"
}

// rewriteFormula parses text into tokens, lets fn compute edits, and applies
// them while preserving the optional leading '=' and all non-reference text.
func rewriteFormula(text string, formulaSheet uint16, sheets SheetResolver, fn func(work string, toks []Token) ([]rewriteEdit, error)) (string, error) {
	prefix := ""
	work := text
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	lex, err := NewLexerWithSheets(work, formulaSheet, sheets)
	if err != nil {
		return "", err
	}
	var toks []Token
	for {
		tok, err := lex.Next()
		if err != nil {
			return "", err
		}
		if tok.Kind == TokEOF {
			break
		}
		toks = append(toks, tok)
	}
	edits, err := fn(work, toks)
	if err != nil {
		return "", err
	}
	if len(edits) == 0 {
		return text, nil
	}
	var b strings.Builder
	b.WriteString(prefix)
	last := 0
	for _, e := range edits {
		if e.start < last || e.end < e.start || e.end > len(work) {
			return "", fmt.Errorf("formula: overlapping reference rewrite")
		}
		b.WriteString(work[last:e.start])
		b.WriteString(e.text)
		last = e.end
	}
	b.WriteString(work[last:])
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: rewritten formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

// rewriteRefs walks the token stream and calls fn for every single reference
// and every reference range (Ref ':' Ref). fn returns the edits to apply;
// handled reports whether the reference was considered (false skips it).
func rewriteRefs(toks []Token, formulaSheet uint16, fn func(a Token, single bool, b Token) ([]rewriteEdit, bool)) ([]rewriteEdit, error) {
	var edits []rewriteEdit
	consumeHash := func(next int, es []rewriteEdit) []rewriteEdit {
		if len(es) == 0 || next >= len(toks) || toks[next].Kind != TokHash {
			return es
		}
		last := &es[len(es)-1]
		if last.text == "#REF!" && last.end == toks[next].Pos {
			last.end = toks[next].Pos + len(toks[next].Text)
		}
		return es
	}
	for i := 0; i < len(toks); {
		if whole, consume, ok := recognizeWholeRef(toks, i, formulaSheet); ok {
			es, _ := fn(whole, false, whole)
			es = consumeHash(i+consume, es)
			edits = append(edits, es...)
			i += consume
			continue
		}
		tok := toks[i]
		if tok.Kind != TokRef {
			i++
			continue
		}
		if i+2 < len(toks) && toks[i+1].Kind == TokColon && toks[i+2].Kind == TokRef {
			es, _ := fn(tok, false, toks[i+2])
			es = consumeHash(i+3, es)
			edits = append(edits, es...)
			i += 3
			continue
		}
		es, _ := fn(tok, true, tok)
		es = consumeHash(i+1, es)
		edits = append(edits, es...)
		i++
	}
	return edits, nil
}

func effectiveRefSheet(a, b Token, single bool, formulaSheet uint16) uint16 {
	if single {
		if a.HasSheet {
			return a.Sheet
		}
		return formulaSheet
	}
	if a.HasSheet {
		return a.Sheet
	}
	if b.HasSheet {
		return b.Sheet
	}
	return formulaSheet
}

func refEnd(tok Token) int { return tok.Pos + len(tok.Text) }

// fullRefStart returns the start of a reference token including any sheet
// qualifier prefix, so replacing it with #REF! removes the qualifier too.
func fullRefStart(work string, tok Token) int {
	if !tok.HasSheet {
		return tok.Pos
	}
	return qualifierStart(work, tok.Pos)
}

func fullRangeStart(work string, a, _ Token) int {
	if a.HasSheet {
		return qualifierStart(work, a.Pos)
	}
	return a.Pos
}

// qualifierStart scans backwards from a reference's A1 text to include
// "Sheet!" or "'My Sheet'!" qualifiers.
func qualifierStart(work string, refPos int) int {
	i := refPos - 1
	for i >= 0 && (work[i] == ' ' || work[i] == '\t') {
		i--
	}
	if i < 0 || work[i] != '!' {
		return refPos
	}
	i--
	for i >= 0 && (work[i] == ' ' || work[i] == '\t') {
		i--
	}
	if i >= 0 && work[i] == '\'' {
		j := i - 1
		for j >= 0 {
			if work[j] == '\'' {
				if j-1 >= 0 && work[j-1] == '\'' {
					j -= 2
					continue
				}
				return j
			}
			j--
		}
		return refPos
	}
	j := i
	for j >= 0 && isSheetNameChar(work[j]) {
		j--
	}
	return j + 1
}

func isSheetNameChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.'
}

func refAbs(text string) (absCol, absRow bool) {
	if strings.HasPrefix(text, "$") {
		absCol = true
		text = text[1:]
	}
	if strings.IndexByte(text, '$') >= 0 {
		absRow = true
	}
	return absCol, absRow
}

func formatRefParts(absCol, absRow bool, row, col int64) string {
	var b strings.Builder
	if absCol {
		b.WriteByte('$')
	}
	b.WriteString(cell.ColumnName(uint32(col)))
	if absRow {
		b.WriteByte('$')
	}
	b.WriteString(strconv.FormatInt(row+1, 10))
	return b.String()
}

func minMax(a, b int64) (int64, int64) {
	if a <= b {
		return a, b
	}
	return b, a
}

func orderPair(forward bool, lo, hi int64) (int64, int64) {
	if forward {
		return lo, hi
	}
	return hi, lo
}

// deleteSpan transforms an inclusive [lo,hi] coordinate span for a deletion of
// [delLo,delHi] of length count. ok is false when the whole span is deleted.
func deleteSpan(lo, hi, delLo, delHi, count int64) (int64, int64, bool) {
	if hi < delLo {
		return lo, hi, true
	}
	if lo > delHi {
		return lo - count, hi - count, true
	}
	if lo >= delLo && hi <= delHi {
		return 0, 0, false
	}
	if lo < delLo && hi > delHi {
		return lo, hi - count, true
	}
	if lo < delLo {
		return lo, delLo - 1, true
	}
	// lo is inside the deleted span and hi lies past it.
	return delLo, hi - count, true
}
