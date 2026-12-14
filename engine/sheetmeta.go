package engine

import (
	"fmt"
	"math"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// MergeRange is an inclusive merged-cell rectangle in zero-based coordinates.
type MergeRange struct {
	R1, C1 uint32
	R2, C2 uint32
}

// SheetMeta holds per-sheet layout metadata that does not affect calculation.
type SheetMeta struct {
	Merges     []MergeRange
	ColWidths  map[uint32]float64 // zero-based column -> width in characters
	RowHeights map[uint32]float64 // zero-based row -> height in points
	FreezeRows uint32             // rows frozen above the view
	FreezeCols uint32             // columns frozen left of the view
}

func (m SheetMeta) clone() SheetMeta {
	out := SheetMeta{
		Merges:     append([]MergeRange(nil), m.Merges...),
		FreezeRows: m.FreezeRows,
		FreezeCols: m.FreezeCols,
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
	return out
}

// SetSheetMeta replaces a sheet's layout metadata, validating coordinates.
func (wb *Workbook) SetSheetMeta(sheet uint16, meta SheetMeta) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	clean := SheetMeta{FreezeRows: meta.FreezeRows, FreezeCols: meta.FreezeCols}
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
	wb.sheetMeta[sheet] = clean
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

// Freeze returns the frozen row/column counts from the snapshot.
func (s *Snapshot) Freeze(sheet uint16) (rows, cols uint32) {
	m := s.SheetMeta[sheet]
	return m.FreezeRows, m.FreezeCols
}
