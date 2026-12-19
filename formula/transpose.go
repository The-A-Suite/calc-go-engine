package formula

import (
	"github.com/The-A-Suite/calc-go-engine/cell"
)

// TransposeFormula rewrites relative A1 references in src for a copy-transpose
// from source cell (srcRow, srcCol) to destination cell (dstRow, dstCol).
// Transposing swaps row and column axes: a relative row offset becomes a
// relative column offset (and vice versa), range orientations swap, and whole
// column references become whole row references. Absolute coordinates retain
// their fixed position while their axis role swaps. References that fall
// outside the worksheet become #REF!. The leading '=' is preserved.
func TransposeFormula(src string, sheet uint16, sheets SheetResolver, srcRow, srcCol, dstRow, dstCol int) (string, error) {
	return rewriteFormula(src, sheet, sheets, func(work string, toks []Token) ([]rewriteEdit, error) {
		return rewriteRefs(toks, sheet, func(a Token, single bool, b Token) ([]rewriteEdit, bool) {
			if a.wholeCol || a.wholeRow {
				if a.wholeCol {
					toRow := func(abs bool, col uint32) (string, bool) {
						row := int64(col)
						if !abs {
							row = int64(dstRow) + int64(col) - int64(srcCol)
						}
						if row < 0 || row >= int64(cell.MaxRows) {
							return "", false
						}
						return formatWholeRow(abs, uint32(row)), true
					}
					aText, ok1 := toRow(a.wholeAbs1, a.Coord.Col())
					bText, ok2 := toRow(a.wholeAbs2, a.Coord2.Col())
					if !ok1 || !ok2 {
						return wholeRefError(work, a), true
					}
					return rewriteWholeEdits(work, a, aText, bText, false, ""), true
				}
				toCol := func(abs bool, row uint32) (string, bool) {
					col := int64(row)
					if !abs {
						col = int64(dstCol) + int64(row) - int64(srcRow)
					}
					if col < 0 || col >= int64(cell.MaxCols) {
						return "", false
					}
					return formatWholeCol(abs, uint32(col)), true
				}
				aText, ok1 := toCol(a.wholeAbs1, a.Coord.Row())
				bText, ok2 := toCol(a.wholeAbs2, a.Coord2.Row())
				if !ok1 || !ok2 {
					return wholeRefError(work, a), true
				}
				return rewriteWholeEdits(work, a, aText, bText, false, ""), true
			}

			transposePoint := func(t Token) (row, col int64, absCol, absRow, ok bool) {
				absCol, absRow = refAbs(t.Text)
				oldRow, oldCol := int64(t.Coord.Row()), int64(t.Coord.Col())
				// New row derives from the old column axis and new column from
				// the old row axis; absolute components map their index 1:1.
				if absCol {
					row = oldCol
				} else {
					row = int64(dstRow) + oldCol - int64(srcCol)
				}
				if absRow {
					col = oldRow
				} else {
					col = int64(dstCol) + oldRow - int64(srcRow)
				}
				if row < 0 || row >= int64(cell.MaxRows) || col < 0 || col >= int64(cell.MaxCols) {
					return 0, 0, false, false, false
				}
				return row, col, absRow, absCol, true
			}

			if single {
				row, col, newAbsCol, newAbsRow, ok := transposePoint(a)
				if !ok {
					return []rewriteEdit{{fullRefStart(work, a), refEnd(a), "#REF!"}}, true
				}
				return []rewriteEdit{{a.Pos, refEnd(a), formatRefParts(newAbsCol, newAbsRow, row, col)}}, true
			}
			aRow, aCol, aAbsCol, aAbsRow, okA := transposePoint(a)
			bRow, bCol, bAbsCol, bAbsRow, okB := transposePoint(b)
			if !okA || !okB {
				return []rewriteEdit{{fullRangeStart(work, a, b), refEnd(b), "#REF!"}}, true
			}
			bStart := b.Pos
			if b.HasSheet {
				bStart = fullRefStart(work, b)
			}
			return []rewriteEdit{
				{a.Pos, refEnd(a), formatRefParts(aAbsCol, aAbsRow, aRow, aCol)},
				{bStart, refEnd(b), formatRefParts(bAbsCol, bAbsRow, bRow, bCol)},
			}, true
		})
	})
}
