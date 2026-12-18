package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

// InsertRows inserts count blank rows at zero-based row at on sheet. Cell
// values, formulas, styles, layout metadata, tables, and references in every
// formula and defined name are shifted or expanded; spill footprints are
// recalculated.
func (wb *Workbook) InsertRows(sheet uint16, at, count uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reshapeLocked("InsertRows", sheet, formula.AxisRow, at, count, true)
}

// DeleteRows deletes count rows starting at zero-based row at on sheet.
// References into deleted cells become #REF!; ranges shrink around them.
func (wb *Workbook) DeleteRows(sheet uint16, at, count uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reshapeLocked("DeleteRows", sheet, formula.AxisRow, at, count, false)
}

// InsertCols inserts count blank columns at zero-based column at on sheet.
func (wb *Workbook) InsertCols(sheet uint16, at, count uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reshapeLocked("InsertCols", sheet, formula.AxisCol, at, count, true)
}

// DeleteCols deletes count columns starting at zero-based column at on sheet.
func (wb *Workbook) DeleteCols(sheet uint16, at, count uint32) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.reshapeLocked("DeleteCols", sheet, formula.AxisCol, at, count, false)
}

func axisLimit(axis formula.Axis) uint32 {
	if axis == formula.AxisRow {
		return cell.MaxRows
	}
	return cell.MaxCols
}

func (wb *Workbook) reshapeLocked(name string, sheet uint16, axis formula.Axis, at, count uint32, insert bool) error {
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("engine: %s count must be positive", name)
	}
	limit := axisLimit(axis)
	if at >= limit || count > limit-at {
		return fmt.Errorf("engine: %s range out of bounds", name)
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	oldResolver := wb.sheetResolverLocked()
	rewrite := func(text string, ctxSheet uint16) (string, error) {
		if insert {
			return formula.RewriteInsert(text, ctxSheet, sheet, oldResolver, axis, at, count)
		}
		return formula.RewriteDelete(text, ctxSheet, sheet, oldResolver, axis, at, count)
	}
	if err := wb.rewriteAllTextsLocked(rewrite); err != nil {
		return rollback(err)
	}
	if err := wb.transformSheetDataLocked(sheet, axis, at, count, insert); err != nil {
		return rollback(err)
	}
	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked(name, pre)
	}
	return nil
}

// rewriteAllTextsLocked rewrites every stored formula and defined-name body.
// Formula text IDs are re-interned when the text changes; defined names are
// replaced with fresh entries so prior undo snapshots keep their old bodies.
func (wb *Workbook) rewriteAllTextsLocked(rewrite func(text string, ctxSheet uint16) (string, error)) error {
	newFormulas := make(map[cell.Coord]uint32, len(wb.formulas))
	for c, id := range wb.formulas {
		text := wb.in.Get(id)
		out, err := rewrite(text, c.Sheet())
		if err != nil {
			return err
		}
		if out != text {
			id2, ok := wb.in.TryIntern(out)
			if !ok {
				return fmt.Errorf("engine: string interner ceiling exceeded")
			}
			id = id2
		}
		newFormulas[c] = id
	}
	wb.formulas = newFormulas
	newOpaque := make(map[cell.Coord]uint32, len(wb.opaqueFormulas))
	for c, id := range wb.opaqueFormulas {
		text := wb.in.Get(id)
		out, err := rewrite(text, c.Sheet())
		if err == nil && out != text {
			if id2, ok := wb.in.TryIntern(out); ok {
				id = id2
			}
		}
		newOpaque[c] = id
	}
	wb.opaqueFormulas = newOpaque
	newNames := make(map[string]*nameEntry, len(wb.names))
	for key, e := range wb.names {
		out, err := rewrite(e.def.Formula, e.contextSheet)
		if err != nil {
			return err
		}
		if out == e.def.Formula {
			newNames[key] = e
			continue
		}
		cp := *e
		cp.def.Formula = out
		newNames[key] = &cp
	}
	wb.names = newNames
	return nil
}

// recompileProgramsLocked rebuilds every compiled formula/name program after
// formula text, coordinates, or sheet indices change.
func (wb *Workbook) recompileProgramsLocked() error {
	resolver := wb.sheetResolverLocked()
	newPrograms := make(map[progKey]*formula.Program, len(wb.formulas))
	for c, id := range wb.formulas {
		text := wb.in.Get(id)
		node, err := formula.ParseWithSheets(text, c.Sheet(), resolver)
		if err != nil {
			return fmt.Errorf("engine: recompile formula at %v: %w", c, err)
		}
		prog, err := formula.CompileWithNames(node, wb.callableNameLocked)
		if err != nil {
			return fmt.Errorf("engine: recompile formula at %v: %w", c, err)
		}
		newPrograms[progKey{id: id, sheet: c.Sheet()}] = prog
	}
	wb.programs = newPrograms
	newNames := make(map[string]*nameEntry, len(wb.names))
	for key, e := range wb.names {
		cp := *e
		node, err := formula.ParseWithSheets(cp.def.Formula, cp.contextSheet, resolver)
		if err != nil {
			return fmt.Errorf("engine: recompile name %q: %w", cp.def.Name, err)
		}
		name := cp.def.Name
		prog, err := formula.CompileWithNames(node, func(n string) bool {
			upper := strings.ToUpper(strings.TrimSpace(n))
			return upper == name || wb.callableNameLocked(upper)
		})
		if err != nil {
			return fmt.Errorf("engine: recompile name %q: %w", cp.def.Name, err)
		}
		cp.prog = prog
		newNames[key] = &cp
	}
	wb.names = newNames
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	return nil
}

func transformCoordInsert(row, col uint32, axis formula.Axis, at, count uint32) (uint32, uint32) {
	if axis == formula.AxisRow {
		if row >= at {
			row += count
		}
	} else if col >= at {
		col += count
	}
	return row, col
}

func transformCoordDelete(row, col uint32, axis formula.Axis, at, count uint32) (uint32, uint32, bool) {
	delHi := at + count - 1
	v := row
	if axis == formula.AxisCol {
		v = col
	}
	if v >= at && v <= delHi {
		return 0, 0, false
	}
	if v > delHi {
		if axis == formula.AxisRow {
			row -= count
		} else {
			col -= count
		}
	}
	return row, col, true
}

func insertSpan64(lo, hi, at, count int64) (int64, int64) {
	if lo >= at {
		return lo + count, hi + count
	}
	if hi >= at {
		return lo, hi + count
	}
	return lo, hi
}

func deleteSpan64(lo, hi, delLo, delHi, count int64) (int64, int64, bool) {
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
	return delLo, hi - count, true
}

func transformRectInsert(r1, c1, r2, c2 uint32, axis formula.Axis, at, count uint32) (uint32, uint32, uint32, uint32) {
	if axis == formula.AxisRow {
		nr1, nr2 := insertSpan64(int64(r1), int64(r2), int64(at), int64(count))
		return uint32(nr1), c1, uint32(nr2), c2
	}
	nc1, nc2 := insertSpan64(int64(c1), int64(c2), int64(at), int64(count))
	return r1, uint32(nc1), r2, uint32(nc2)
}

func transformRectDelete(r1, c1, r2, c2 uint32, axis formula.Axis, at, count uint32) (uint32, uint32, uint32, uint32, bool) {
	delLo, delHi := int64(at), int64(at)+int64(count)-1
	if axis == formula.AxisRow {
		nr1, nr2, ok := deleteSpan64(int64(r1), int64(r2), delLo, delHi, int64(count))
		if !ok {
			return 0, 0, 0, 0, false
		}
		return uint32(nr1), c1, uint32(nr2), c2, true
	}
	nc1, nc2, ok := deleteSpan64(int64(c1), int64(c2), delLo, delHi, int64(count))
	if !ok {
		return 0, 0, 0, 0, false
	}
	return r1, uint32(nc1), r2, uint32(nc2), true
}

func (wb *Workbook) transformSheetDataLocked(sheet uint16, axis formula.Axis, at, count uint32, insert bool) error {
	transformCoord := func(row, col uint32) (uint32, uint32, bool) {
		if insert {
			nr, nc := transformCoordInsert(row, col, axis, at, count)
			return nr, nc, true
		}
		return transformCoordDelete(row, col, axis, at, count)
	}

	// Rebuild the target sheet's tiles, moving non-ghost cells and dropping
	// spill ghosts (which are recreated by recalculation).
	newTiles := make(map[storage.TileKey]*storage.Tile, len(wb.tiles))
	for k, t := range wb.tiles {
		if k.Sheet() != sheet {
			newTiles[k] = t
			continue
		}
		baseRow := k.TileRow() * storage.TileSize
		baseCol := k.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if t.PopulatedMask[idx>>6]&(uint64(1)<<(uint(idx)&63)) == 0 {
				continue
			}
			row := baseRow + uint32(idx/storage.TileSize)
			col := baseCol + uint32(idx%storage.TileSize)
			if t.IsGhost(row, col) {
				continue
			}
			val := t.Cells[idx]
			if val.Type == cell.TypeEmpty {
				continue
			}
			nr, nc, keep := transformCoord(row, col)
			if !keep {
				continue
			}
			if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
				return fmt.Errorf("engine: structural edit pushes cells outside sheet bounds")
			}
			nk := storage.MakeTileKey(sheet, nr, nc)
			nt := newTiles[nk]
			if nt == nil {
				nt = &storage.Tile{}
				newTiles[nk] = nt
			}
			nt.Set(nr, nc, val)
		}
	}
	for k := range wb.shared {
		if k.Sheet() == sheet {
			delete(wb.shared, k)
		}
	}
	wb.replaceTilesLocked(newTiles)

	// Formulas and styles.
	newFormulas := make(map[cell.Coord]uint32, len(wb.formulas))
	for c, id := range wb.formulas {
		if c.Sheet() != sheet {
			newFormulas[c] = id
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes formula outside sheet bounds")
		}
		newFormulas[cell.MakeCoord(sheet, nr, nc)] = id
	}
	wb.formulas = newFormulas

	newOpaque := make(map[cell.Coord]uint32, len(wb.opaqueFormulas))
	for c, id := range wb.opaqueFormulas {
		if c.Sheet() != sheet {
			newOpaque[c] = id
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes formula outside sheet bounds")
		}
		newOpaque[cell.MakeCoord(sheet, nr, nc)] = id
	}
	wb.opaqueFormulas = newOpaque

	newRich := make(map[cell.Coord][]byte, len(wb.richText))
	for c, raw := range wb.richText {
		if c.Sheet() != sheet {
			newRich[c] = raw
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes rich text outside sheet bounds")
		}
		newRich[cell.MakeCoord(sheet, nr, nc)] = raw
	}
	wb.richText = newRich

	newStyles := make(map[cell.Coord]uint32, len(wb.cellStyles))
	for c, s := range wb.cellStyles {
		if c.Sheet() != sheet {
			newStyles[c] = s
			continue
		}
		nr, nc, keep := transformCoord(c.Row(), c.Col())
		if !keep {
			continue
		}
		if insert && (nr >= cell.MaxRows || nc >= cell.MaxCols) {
			return fmt.Errorf("engine: structural edit pushes style outside sheet bounds")
		}
		newStyles[cell.MakeCoord(sheet, nr, nc)] = s
	}
	wb.cellStyles = newStyles

	// Spill anchors on the edited sheet drop their footprints; recalculation
	// re-spills into the shifted coordinates.
	for anchor := range wb.spills {
		if anchor.Sheet() == sheet {
			delete(wb.spills, anchor)
		}
	}

	// CSE array footprints transform with their anchors.
	newArrays := make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects))
	for anchor, rect := range wb.arrayRects {
		if anchor.Sheet() != sheet {
			newArrays[anchor] = rect
			continue
		}
		nr, nc, keepAnchor := transformCoord(anchor.Row(), anchor.Col())
		if !keepAnchor {
			continue
		}
		var r1, c1, r2, c2 uint32
		var ok bool
		if insert {
			r1, c1, r2, c2 = transformRectInsert(rect.R1, rect.C1, rect.R2, rect.C2, axis, at, count)
			ok = true
		} else {
			r1, c1, r2, c2, ok = transformRectDelete(rect.R1, rect.C1, rect.R2, rect.C2, axis, at, count)
		}
		if !ok || r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			if insert {
				return fmt.Errorf("engine: structural edit pushes array footprint outside sheet bounds")
			}
			continue
		}
		newAnchor := cell.MakeCoord(sheet, nr, nc)
		newArrays[newAnchor] = formula.RangeRect{Sheet: sheet, R1: r1, C1: c1, R2: r2, C2: c2}
	}
	wb.arrayRects = newArrays

	// Data tables shift with their formula/body/input cells; tables whose
	// geometry becomes invalid are dropped.
	newDataTables := make(map[cell.Coord]DataTable, len(wb.dataTables))
	for _, dt := range wb.dataTables {
		if dt.Formula.Sheet() == sheet {
			nr, nc, keep := transformCoord(dt.Formula.Row(), dt.Formula.Col())
			if !keep {
				continue
			}
			var r1, c1, r2, c2 uint32
			var ok bool
			if insert {
				r1, c1, r2, c2 = transformRectInsert(dt.R1, dt.C1, dt.R2, dt.C2, axis, at, count)
				ok = true
			} else {
				r1, c1, r2, c2, ok = transformRectDelete(dt.R1, dt.C1, dt.R2, dt.C2, axis, at, count)
			}
			if !ok || r2 >= cell.MaxRows || c2 >= cell.MaxCols {
				continue
			}
			dt.Formula = cell.MakeCoord(sheet, nr, nc)
			dt.R1, dt.C1, dt.R2, dt.C2 = r1, c1, r2, c2
		}
		if dt.HasRowInput && dt.RowInput.Sheet() == sheet {
			nr, nc, keep := transformCoord(dt.RowInput.Row(), dt.RowInput.Col())
			if !keep {
				continue
			}
			dt.RowInput = cell.MakeCoord(sheet, nr, nc)
		}
		if dt.HasColInput && dt.ColInput.Sheet() == sheet {
			nr, nc, keep := transformCoord(dt.ColInput.Row(), dt.ColInput.Col())
			if !keep {
				continue
			}
			dt.ColInput = cell.MakeCoord(sheet, nr, nc)
		}
		if err := wb.validateDataTableGeometryLocked(dt); err != nil {
			continue
		}
		newDataTables[dt.Formula] = dt
	}
	wb.dataTables = newDataTables

	// Sheet layout metadata.
	if meta, ok := wb.sheetMeta[sheet]; ok {
		transformed, err := transformSheetMeta(meta, axis, at, count, insert)
		if err != nil {
			return err
		}
		wb.sheetMeta[sheet] = transformed
	}

	// Tables on the edited sheet move/shrink; fully deleted tables are removed.
	for key, t := range wb.tables {
		if t.Sheet != sheet {
			continue
		}
		var r1, c1, r2, c2 uint32
		var ok bool
		if insert {
			r1, c1, r2, c2 = transformRectInsert(t.R1, t.C1, t.R2, t.C2, axis, at, count)
			ok = true
		} else {
			r1, c1, r2, c2, ok = transformRectDelete(t.R1, t.C1, t.R2, t.C2, axis, at, count)
		}
		if !ok {
			delete(wb.tables, key)
			continue
		}
		if r2 >= cell.MaxRows || c2 >= cell.MaxCols || r2-r1+1 < t.HeaderRows+t.TotalsRows {
			if insert {
				return fmt.Errorf("engine: structural edit pushes table outside sheet bounds")
			}
			delete(wb.tables, key)
			continue
		}
		t.R1, t.C1, t.R2, t.C2 = r1, c1, r2, c2
		wb.tables[key] = t
	}
	wb.reindexSegmentsForEditLocked(sheet, axis, at, count, insert)
	return nil
}

func adjustFreeze(freeze, at, count uint32, insert bool) uint32 {
	if insert {
		if at < freeze {
			return freeze + count
		}
		return freeze
	}
	delHi := at + count - 1
	if at >= freeze {
		return freeze
	}
	if delHi < freeze {
		return freeze - count
	}
	return at
}

func transformSheetMeta(meta SheetMeta, axis formula.Axis, at, count uint32, insert bool) (SheetMeta, error) {
	out := SheetMeta{FreezeRows: meta.FreezeRows, FreezeCols: meta.FreezeCols, Protected: meta.Protected}
	for _, m := range meta.Merges {
		var r1, c1, r2, c2 uint32
		var ok bool
		if insert {
			r1, c1, r2, c2 = transformRectInsert(m.R1, m.C1, m.R2, m.C2, axis, at, count)
			ok = true
		} else {
			r1, c1, r2, c2, ok = transformRectDelete(m.R1, m.C1, m.R2, m.C2, axis, at, count)
		}
		if !ok {
			continue
		}
		if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
			if insert {
				return SheetMeta{}, fmt.Errorf("engine: structural edit pushes merge outside sheet bounds")
			}
			continue
		}
		out.Merges = append(out.Merges, MergeRange{R1: r1, C1: c1, R2: r2, C2: c2})
	}
	if len(meta.ColWidths) > 0 {
		out.ColWidths = make(map[uint32]float64, len(meta.ColWidths))
		for col, w := range meta.ColWidths {
			nc := col
			if axis == formula.AxisCol {
				if insert {
					if col >= at {
						nc = col + count
					}
				} else {
					delHi := at + count - 1
					if col >= at && col <= delHi {
						continue
					}
					if col > delHi {
						nc = col - count
					}
				}
			}
			if nc >= cell.MaxCols {
				if insert {
					return SheetMeta{}, fmt.Errorf("engine: structural edit pushes column width outside bounds")
				}
				continue
			}
			out.ColWidths[nc] = w
		}
	}
	if len(meta.RowHeights) > 0 {
		out.RowHeights = make(map[uint32]float64, len(meta.RowHeights))
		for row, h := range meta.RowHeights {
			nr := row
			if axis == formula.AxisRow {
				if insert {
					if row >= at {
						nr = row + count
					}
				} else {
					delHi := at + count - 1
					if row >= at && row <= delHi {
						continue
					}
					if row > delHi {
						nr = row - count
					}
				}
			}
			if nr >= cell.MaxRows {
				if insert {
					return SheetMeta{}, fmt.Errorf("engine: structural edit pushes row height outside bounds")
				}
				continue
			}
			out.RowHeights[nr] = h
		}
	}
	if len(meta.HiddenRows) > 0 {
		out.HiddenRows = make(map[uint32]bool, len(meta.HiddenRows))
		for row := range meta.HiddenRows {
			nr := row
			if axis == formula.AxisRow {
				if insert {
					if row >= at {
						nr = row + count
					}
				} else {
					delHi := at + count - 1
					if row >= at && row <= delHi {
						continue
					}
					if row > delHi {
						nr = row - count
					}
				}
			}
			if nr >= cell.MaxRows {
				if insert {
					return SheetMeta{}, fmt.Errorf("engine: structural edit pushes hidden row outside bounds")
				}
				continue
			}
			out.HiddenRows[nr] = true
		}
	}
	if len(meta.HiddenCols) > 0 {
		out.HiddenCols = make(map[uint32]bool, len(meta.HiddenCols))
		for col := range meta.HiddenCols {
			nc := col
			if axis == formula.AxisCol {
				if insert {
					if col >= at {
						nc = col + count
					}
				} else {
					delHi := at + count - 1
					if col >= at && col <= delHi {
						continue
					}
					if col > delHi {
						nc = col - count
					}
				}
			}
			if nc >= cell.MaxCols {
				if insert {
					return SheetMeta{}, fmt.Errorf("engine: structural edit pushes hidden column outside bounds")
				}
				continue
			}
			out.HiddenCols[nc] = true
		}
	}
	if axis == formula.AxisRow {
		out.FreezeRows = adjustFreeze(meta.FreezeRows, at, count, insert)
	} else {
		out.FreezeCols = adjustFreeze(meta.FreezeCols, at, count, insert)
	}
	return out, nil
}

// DeleteSheet removes a sheet, re-indexes later sheets, rewrites references to
// the deleted sheet to #REF!, and recalculates the remaining workbook.
func (wb *Workbook) DeleteSheet(sheet uint16) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheetEditableLocked(sheet); err != nil {
		return err
	}
	if wb.structureProtected {
		return ErrWorkbookProtected
	}
	if len(wb.sheets) <= 1 {
		return fmt.Errorf("engine: cannot delete the only sheet")
	}
	pre := wb.captureStateLocked()
	rollback := func(err error) error {
		wb.restoreStateLocked(pre)
		return err
	}
	oldResolver := wb.sheetResolverLocked()

	// Formulas on remaining sheets: rewrite references to the deleted sheet
	// and shift sheet IDs above it.
	newFormulas := make(map[cell.Coord]uint32, len(wb.formulas))
	for c, id := range wb.formulas {
		if c.Sheet() == sheet {
			continue
		}
		text := wb.in.Get(id)
		out, err := formula.RewriteDeleteSheet(text, c.Sheet(), sheet, oldResolver)
		if err != nil {
			return rollback(err)
		}
		if out != text {
			id2, ok := wb.in.TryIntern(out)
			if !ok {
				return rollback(fmt.Errorf("engine: string interner ceiling exceeded"))
			}
			id = id2
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		newFormulas[cell.MakeCoord(ns, c.Row(), c.Col())] = id
	}
	wb.formulas = newFormulas

	newOpaque := make(map[cell.Coord]uint32, len(wb.opaqueFormulas))
	for c, id := range wb.opaqueFormulas {
		if c.Sheet() == sheet {
			continue
		}
		text := wb.in.Get(id)
		if out, err := formula.RewriteDeleteSheet(text, c.Sheet(), sheet, oldResolver); err == nil && out != text {
			if id2, ok := wb.in.TryIntern(out); ok {
				id = id2
			}
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		newOpaque[cell.MakeCoord(ns, c.Row(), c.Col())] = id
	}
	wb.opaqueFormulas = newOpaque

	newRich := make(map[cell.Coord][]byte, len(wb.richText))
	for c, raw := range wb.richText {
		if c.Sheet() == sheet {
			continue
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		newRich[cell.MakeCoord(ns, c.Row(), c.Col())] = raw
	}
	wb.richText = newRich

	// Defined names: drop sheet-local names of the deleted sheet, remap local
	// sheet indices above it, and rewrite bodies.
	newNames := make(map[string]*nameEntry, len(wb.names))
	for _, e := range wb.names {
		if e.def.Sheet == int(sheet) {
			continue
		}
		def := e.def
		out, err := formula.RewriteDeleteSheet(def.Formula, e.contextSheet, sheet, oldResolver)
		if err != nil {
			return rollback(err)
		}
		def.Formula = out
		nsheet := def.Sheet
		if nsheet > int(sheet) {
			nsheet--
		}
		def.Sheet = nsheet
		ctx := e.contextSheet
		if ctx > sheet {
			ctx--
		}
		key := def.Name
		if nsheet >= 0 {
			key = fmt.Sprintf("%d!%s", nsheet, def.Name)
		}
		newNames[key] = &nameEntry{def: def, key: key, contextSheet: ctx}
	}
	wb.names = newNames

	// Cell styles.
	newStyles := make(map[cell.Coord]uint32, len(wb.cellStyles))
	for c, s := range wb.cellStyles {
		if c.Sheet() == sheet {
			continue
		}
		ns := c.Sheet()
		if ns > sheet {
			ns--
		}
		newStyles[cell.MakeCoord(ns, c.Row(), c.Col())] = s
	}
	wb.cellStyles = newStyles

	// Tiles.
	newTiles := make(map[storage.TileKey]*storage.Tile, len(wb.tiles))
	newShared := make(map[storage.TileKey]bool, len(wb.tiles))
	for k, t := range wb.tiles {
		if k.Sheet() == sheet {
			continue
		}
		ns := k.Sheet()
		if ns > sheet {
			ns--
		}
		nk := storage.MakeTileKey(ns, k.TileRow()*storage.TileSize, k.TileCol()*storage.TileSize)
		newTiles[nk] = t
		// Keep every surviving tile copy-on-write safe for undo snapshots.
		newShared[nk] = true
	}
	wb.replaceTilesLocked(newTiles)
	wb.shared = newShared

	// Column segments on the deleted sheet are dropped; higher sheet ids shift.
	if len(wb.segments) > 0 {
		newSegs := make(map[storage.ColumnKey][]*storage.ColumnSegment, len(wb.segments))
		for k, list := range wb.segments {
			if k.Sheet == sheet {
				continue
			}
			ns := k.Sheet
			if ns > sheet {
				ns--
			}
			newSegs[storage.ColumnKey{Sheet: ns, Col: k.Col}] = list
		}
		wb.segments = newSegs
		wb.segDirtyCols = nil
		wb.segGen++
	}

	// Spills.
	newSpills := make(map[cell.Coord]*spillRecord, len(wb.spills))
	for anchor, rec := range wb.spills {
		if anchor.Sheet() == sheet {
			continue
		}
		ns := anchor.Sheet()
		if ns > sheet {
			ns--
		}
		cp := *rec
		cp.rect.Sheet = ns
		newSpills[cell.MakeCoord(ns, anchor.Row(), anchor.Col())] = &cp
	}
	wb.spills = newSpills

	// CSE footprints.
	newArrays := make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects))
	for anchor, rect := range wb.arrayRects {
		if anchor.Sheet() == sheet {
			continue
		}
		ns := anchor.Sheet()
		if ns > sheet {
			ns--
		}
		rect.Sheet = ns
		newArrays[cell.MakeCoord(ns, anchor.Row(), anchor.Col())] = rect
	}
	wb.arrayRects = newArrays

	// Data tables: drop tables on the deleted sheet or referencing deleted
	// input sheets; remap sheet IDs on remaining tables.
	newDataTables := make(map[cell.Coord]DataTable, len(wb.dataTables))
	for _, dt := range wb.dataTables {
		if dt.Formula.Sheet() == sheet {
			continue
		}
		if dt.HasRowInput && dt.RowInput.Sheet() == sheet {
			continue
		}
		if dt.HasColInput && dt.ColInput.Sheet() == sheet {
			continue
		}
		remap := func(c cell.Coord) cell.Coord {
			ns := c.Sheet()
			if ns > sheet {
				ns--
			}
			return cell.MakeCoord(ns, c.Row(), c.Col())
		}
		dt.Formula = remap(dt.Formula)
		if dt.HasRowInput {
			dt.RowInput = remap(dt.RowInput)
		}
		if dt.HasColInput {
			dt.ColInput = remap(dt.ColInput)
		}
		newDataTables[dt.Formula] = dt
	}
	wb.dataTables = newDataTables

	// Tables.
	for key, t := range wb.tables {
		if t.Sheet == sheet {
			delete(wb.tables, key)
			continue
		}
		if t.Sheet > sheet {
			t.Sheet--
			wb.tables[key] = t
		}
	}

	// Sheet metadata.
	newMeta := make(map[uint16]SheetMeta, len(wb.sheetMeta))
	for s, meta := range wb.sheetMeta {
		if s == sheet {
			continue
		}
		ns := s
		if ns > sheet {
			ns--
		}
		newMeta[ns] = meta
	}
	wb.sheetMeta = newMeta

	// Extras keyed by sheet index.
	if len(wb.extras.SheetRels) > 0 || len(wb.extras.SheetElements) > 0 {
		rerels := make(map[uint16][]PackageRel, len(wb.extras.SheetRels))
		for s, rels := range wb.extras.SheetRels {
			if s == sheet {
				continue
			}
			ns := s
			if ns > sheet {
				ns--
			}
			rerels[ns] = rels
		}
		wb.extras.SheetRels = rerels
		reels := make(map[uint16][]string, len(wb.extras.SheetElements))
		for s, els := range wb.extras.SheetElements {
			if s == sheet {
				continue
			}
			ns := s
			if ns > sheet {
				ns--
			}
			reels[ns] = els
		}
		wb.extras.SheetElements = reels
	}

	// Sheet list and IDs.
	wb.sheets = append(wb.sheets[:sheet], wb.sheets[sheet+1:]...)
	for i := range wb.sheets {
		wb.sheets[i].ID = uint16(i)
	}

	if err := wb.recompileProgramsLocked(); err != nil {
		return rollback(err)
	}
	if _, err := wb.calculateLocked(context.Background()); err != nil {
		return rollback(err)
	}
	if wb.undoEnabled {
		wb.commitFullEditLocked("DeleteSheet", pre)
	}
	return nil
}
