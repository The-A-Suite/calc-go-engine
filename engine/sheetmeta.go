package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// MergeRange is an inclusive merged-cell rectangle in zero-based coordinates.
type MergeRange struct {
	R1, C1 uint32
	R2, C2 uint32
}

// SheetMeta holds per-sheet layout metadata.
type SheetMeta struct {
	Merges            []MergeRange
	ColWidths         map[uint32]float64      // zero-based column -> width in characters
	RowHeights        map[uint32]float64      // zero-based row -> height in points
	HiddenRows        map[uint32]bool         // zero-based row -> hidden
	HiddenCols        map[uint32]bool         // zero-based column -> hidden
	FreezeRows        uint32                  // rows frozen above the view
	FreezeCols        uint32                  // columns frozen left of the view
	Protected         bool                    // sheet protection flag
	ProtectionHash    PasswordHash            // optional sheet protection password hash
	ProtectionOptions *SheetProtectionOptions // optional per-permission OOXML flags
}

func (m SheetMeta) clone() SheetMeta {
	out := SheetMeta{
		Merges:            append([]MergeRange(nil), m.Merges...),
		FreezeRows:        m.FreezeRows,
		FreezeCols:        m.FreezeCols,
		Protected:         m.Protected,
		ProtectionHash:    m.ProtectionHash,
		ProtectionOptions: cloneSheetProtectionOptions(m.ProtectionOptions),
	}
	if len(m.ColWidths) > 0 {
		out.ColWidths = make(map[uint32]float64, len(m.ColWidths))
		for k, v := range m.ColWidths {
			out.ColWidths[k] = v
		}
	}
	if len(m.RowHeights) > 0 {
		out.RowHeights = make(map[uint32]float64, len(m.RowHeights))
		for k, v := range m.RowHeights {
			out.RowHeights[k] = v
		}
	}
	if len(m.HiddenRows) > 0 {
		out.HiddenRows = make(map[uint32]bool, len(m.HiddenRows))
		for k, v := range m.HiddenRows {
			if v {
				out.HiddenRows[k] = true
			}
		}
	}
	if len(m.HiddenCols) > 0 {
		out.HiddenCols = make(map[uint32]bool, len(m.HiddenCols))
		for k, v := range m.HiddenCols {
			if v {
				out.HiddenCols[k] = true
			}
		}
	}
	return out
}

// checkSheetEditableLocked validates the sheet index and rejects edits to a
// protected sheet.
func (wb *Workbook) checkSheetEditableLocked(sheet uint16) error {
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if wb.sheetMeta[sheet].Protected {
		return ErrSheetProtected
	}
	return nil
}

// mergeAnchorLocked returns the top-left anchor of the merged range containing
// c, or c itself when it is not merged.
func (wb *Workbook) mergeAnchorLocked(c cell.Coord) cell.Coord {
	for _, m := range wb.sheetMeta[c.Sheet()].Merges {
		if inRect(c.Sheet(), m.R1, m.C1, m.R2, m.C2, c) {
			return cell.MakeCoord(c.Sheet(), m.R1, m.C1)
		}
	}
	return c
}

// SetSheetMeta replaces a sheet's layout metadata, validating coordinates.
func (wb *Workbook) SetSheetMeta(sheet uint16, meta SheetMeta) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if wb.sheetMeta[sheet].Protected {
		return ErrSheetProtected
	}
	clean := SheetMeta{
		FreezeRows:        meta.FreezeRows,
		FreezeCols:        meta.FreezeCols,
		Protected:         meta.Protected,
		ProtectionHash:    meta.ProtectionHash,
		ProtectionOptions: cloneSheetProtectionOptions(meta.ProtectionOptions),
	}
	if clean.FreezeRows > cell.MaxRows || clean.FreezeCols > cell.MaxCols {
		return fmt.Errorf("engine: freeze pane out of range")
	}
	for _, m := range meta.Merges {
		r1, r2 := m.R1, m.R2
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		c1, c2 := m.C1, m.C2
		if c1 > c2 {
			c1, c2 = c2, c1
		}
		if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			return fmt.Errorf("engine: merge %v out of range", m)
		}
		clean.Merges = append(clean.Merges, MergeRange{R1: r1, C1: c1, R2: r2, C2: c2})
	}
	for col, w := range meta.ColWidths {
		if col >= cell.MaxCols || w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			return fmt.Errorf("engine: invalid column width for column %d", col)
		}
		if clean.ColWidths == nil {
			clean.ColWidths = make(map[uint32]float64, len(meta.ColWidths))
		}
		clean.ColWidths[col] = w
	}
	for row, h := range meta.RowHeights {
		if row >= cell.MaxRows || h <= 0 || math.IsNaN(h) || math.IsInf(h, 0) {
			return fmt.Errorf("engine: invalid row height for row %d", row)
		}
		if clean.RowHeights == nil {
			clean.RowHeights = make(map[uint32]float64, len(meta.RowHeights))
		}
		clean.RowHeights[row] = h
	}
	for row, hidden := range meta.HiddenRows {
		if row >= cell.MaxRows {
			return fmt.Errorf("engine: hidden row %d out of range", row)
		}
		if hidden {
			if clean.HiddenRows == nil {
				clean.HiddenRows = make(map[uint32]bool, len(meta.HiddenRows))
			}
			clean.HiddenRows[row] = true
		}
	}
	for col, hidden := range meta.HiddenCols {
		if col >= cell.MaxCols {
			return fmt.Errorf("engine: hidden column %d out of range", col)
		}
		if hidden {
			if clean.HiddenCols == nil {
				clean.HiddenCols = make(map[uint32]bool, len(meta.HiddenCols))
			}
			clean.HiddenCols[col] = true
		}
	}
	pre := wb.beginFullEditLocked()
	wb.sheetMeta[sheet] = clean
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetSheetMeta", pre)
	return nil
}

// SheetMeta returns a sheet's layout metadata.
func (wb *Workbook) SheetMeta(sheet uint16) SheetMeta {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].clone()
}

// Merges returns a sheet's merged ranges.
func (wb *Workbook) Merges(sheet uint16) []MergeRange {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return append([]MergeRange(nil), wb.sheetMeta[sheet].Merges...)
}

// MergeCells merges (r1,c1)-(r2,c2) into a single cell anchored at its
// top-left corner. Existing merges may not overlap; non-anchor cell contents
// and styles in the rectangle are cleared and the workbook recalculates.
func (wb *Workbook) MergeCells(sheet uint16, r1, c1, r2, c2 uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return err
	}
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	target := MergeRange{R1: r1, C1: c1, R2: r2, C2: c2}
	meta := wb.sheetMeta[sheet]
	for _, m := range meta.Merges {
		rr1, cc1, rr2, cc2 := m.R1, m.C1, m.R2, m.C2
		if r1 <= rr2 && rr1 <= r2 && c1 <= cc2 && cc1 <= c2 {
			return fmt.Errorf("engine: merge range overlaps an existing merge")
		}
	}
	rows, cols := r2-r1+1, c2-c1+1
	if err := wb.checkDestinationGhosts(sheet, r1, c1, rows, cols); err != nil {
		return err
	}
	pre := wb.captureStateLocked()
	meta = meta.clone()
	meta.Merges = append(meta.Merges, target)
	wb.sheetMeta[sheet] = meta
	anchor := cell.MakeCoord(sheet, r1, c1)
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			coord := cell.MakeCoord(sheet, r, c)
			if coord == anchor {
				continue
			}
			v := wb.cellLocked(coord)
			_, hasF := wb.formulas[coord]
			_, hasO := wb.opaqueFormulas[coord]
			_, hasR := wb.richText[coord]
			if v.Type != cell.TypeEmpty || hasF || hasO || hasR {
				wb.setValueLocked(coord, cell.NewEmpty())
			}
			delete(wb.cellStyles, coord)
			delete(wb.richText, coord)
		}
	}
	wb.markAllDirtyLocked()
	wb.invalidateGraphLocked()
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		wb.restoreStateLocked(pre)
		return err
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("Merge", pre)
	}
	return nil
}

// UnmergeCells removes a merged range matching the normalized rectangle.
func (wb *Workbook) UnmergeCells(sheet uint16, r1, c1, r2, c2 uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return err
	}
	r1, c1, r2, c2, err := normalizeRect(r1, c1, r2, c2)
	if err != nil {
		return err
	}
	meta := wb.sheetMeta[sheet]
	found := false
	kept := make([]MergeRange, 0, len(meta.Merges))
	for _, m := range meta.Merges {
		if m.R1 == r1 && m.C1 == c1 && m.R2 == r2 && m.C2 == c2 {
			found = true
			continue
		}
		kept = append(kept, m)
	}
	if !found {
		return fmt.Errorf("engine: no merged range at (%d,%d)-(%d,%d)", r1, c1, r2, c2)
	}
	pre := wb.beginFullEditLocked()
	meta = meta.clone()
	meta.Merges = kept
	wb.sheetMeta[sheet] = meta
	wb.publishLocked()
	wb.commitFullEditLocked("Unmerge", pre)
	return nil
}

// SetRowHidden hides or unhides a row and marks formulas dirty so SUBTOTAL and
// AGGREGATE hidden-row options recalculate.
func (wb *Workbook) SetRowHidden(sheet uint16, row uint32, hidden bool) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return err
	}
	if row >= cell.MaxRows {
		return fmt.Errorf("engine: row %d out of range", row)
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	if hidden {
		if meta.HiddenRows == nil {
			meta.HiddenRows = make(map[uint32]bool)
		}
		meta.HiddenRows[row] = true
	} else {
		delete(meta.HiddenRows, row)
	}
	wb.sheetMeta[sheet] = meta
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetRowHidden", pre)
	return nil
}

// RowHidden reports whether a row is hidden.
func (wb *Workbook) RowHidden(sheet uint16, row uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].HiddenRows[row]
}

// SetColHidden hides or unhides a column.
func (wb *Workbook) SetColHidden(sheet uint16, col uint32, hidden bool) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return err
	}
	if col >= cell.MaxCols {
		return fmt.Errorf("engine: column %d out of range", col)
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	if hidden {
		if meta.HiddenCols == nil {
			meta.HiddenCols = make(map[uint32]bool)
		}
		meta.HiddenCols[col] = true
	} else {
		delete(meta.HiddenCols, col)
	}
	wb.sheetMeta[sheet] = meta
	wb.publishLocked()
	wb.commitFullEditLocked("SetColHidden", pre)
	return nil
}

// ColHidden reports whether a column is hidden.
func (wb *Workbook) ColHidden(sheet uint16, col uint32) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].HiddenCols[col]
}

// SetSheetProtected enables or disables sheet protection enforcement for edits
// on the sheet.
func (wb *Workbook) SetSheetProtected(sheet uint16, on bool) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	meta.Protected = on
	wb.sheetMeta[sheet] = meta
	wb.publishLocked()
	wb.commitFullEditLocked("SetSheetProtected", pre)
	return nil
}

// SheetProtected reports whether a sheet is protected.
func (wb *Workbook) SheetProtected(sheet uint16) bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sheetMeta[sheet].Protected
}

// SetSheetVisibility changes a sheet's visibility. At least one sheet must
// remain visible.
func (wb *Workbook) SetSheetVisibility(sheet uint16, vis SheetVisibility) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	if vis > SheetVeryHidden {
		return fmt.Errorf("engine: invalid sheet visibility %d", vis)
	}
	if vis != SheetVisible {
		otherVisible := false
		for i, s := range wb.sheets {
			if i != int(sheet) && s.Visibility == SheetVisible {
				otherVisible = true
				break
			}
		}
		if !otherVisible {
			return fmt.Errorf("engine: at least one sheet must remain visible")
		}
	}
	pre := wb.beginFullEditLocked()
	wb.sheets[sheet].Visibility = vis
	wb.publishLocked()
	wb.commitFullEditLocked("SetSheetVisibility", pre)
	return nil
}

// SheetVisibility reports a sheet's visibility.
func (wb *Workbook) SheetVisibility(sheet uint16) (SheetVisibility, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return SheetVisible, false
	}
	return wb.sheets[sheet].Visibility, true
}

// SetWorkbookStructureProtected enables or disables workbook structure
// protection (blocks adding or deleting sheets).
func (wb *Workbook) SetWorkbookStructureProtected(on bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.structureProtected = on
	wb.publishLocked()
	wb.commitFullEditLocked("SetWorkbookStructureProtected", pre)
}

// WorkbookStructureProtected reports whether workbook structure protection is
// enabled.
func (wb *Workbook) WorkbookStructureProtected() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.structureProtected
}

// ColumnWidth returns a custom column width, if one is set.
func (wb *Workbook) ColumnWidth(sheet uint16, col uint32) (float64, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	w, ok := wb.sheetMeta[sheet].ColWidths[col]
	return w, ok
}

// RowHeight returns a custom row height, if one is set.
func (wb *Workbook) RowHeight(sheet uint16, row uint32) (float64, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	h, ok := wb.sheetMeta[sheet].RowHeights[row]
	return h, ok
}

// Freeze returns the frozen row/column counts for a sheet.
func (wb *Workbook) Freeze(sheet uint16) (rows, cols uint32) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	m := wb.sheetMeta[sheet]
	return m.FreezeRows, m.FreezeCols
}

// Merges returns a sheet's merged ranges from the snapshot.
func (s *Snapshot) Merges(sheet uint16) []MergeRange {
	return append([]MergeRange(nil), s.SheetMeta[sheet].Merges...)
}

// ColumnWidth returns a custom column width from the snapshot.
func (s *Snapshot) ColumnWidth(sheet uint16, col uint32) (float64, bool) {
	w, ok := s.SheetMeta[sheet].ColWidths[col]
	return w, ok
}

// RowHeight returns a custom row height from the snapshot.
func (s *Snapshot) RowHeight(sheet uint16, row uint32) (float64, bool) {
	h, ok := s.SheetMeta[sheet].RowHeights[row]
	return h, ok
}

// RowHidden reports whether a row is hidden from the snapshot.
func (s *Snapshot) RowHidden(sheet uint16, row uint32) bool {
	return s.SheetMeta[sheet].HiddenRows[row]
}

// ColHidden reports whether a column is hidden from the snapshot.
func (s *Snapshot) ColHidden(sheet uint16, col uint32) bool {
	return s.SheetMeta[sheet].HiddenCols[col]
}

// SheetProtected reports whether a sheet is protected from the snapshot.
func (s *Snapshot) SheetProtected(sheet uint16) bool {
	return s.SheetMeta[sheet].Protected
}

// Freeze returns the frozen row/column counts from the snapshot.
func (s *Snapshot) Freeze(sheet uint16) (rows, cols uint32) {
	m := s.SheetMeta[sheet]
	return m.FreezeRows, m.FreezeCols
}
