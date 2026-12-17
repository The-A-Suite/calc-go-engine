package engine

import (
	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

// SpillRange implements formula.SpillResolver for the live workbook source.
// CSE array formulas also expose their fixed footprint to the `#` operator.
func (s liveSource) SpillRange(c cell.Coord) (formula.RangeRect, bool) {
	if rec, ok := s.wb.spills[c]; ok {
		return rec.rect, true
	}
	if rect, ok := s.wb.arrayRects[c]; ok {
		return rect, true
	}
	return formula.RangeRect{}, false
}

func rectsIntersect(a, b formula.RangeRect) bool {
	if a.Sheet != b.Sheet {
		return false
	}
	return a.R1 <= b.R2 && b.R1 <= a.R2 && a.C1 <= b.C2 && b.C1 <= a.C2
}

func coordInRect(c cell.Coord, r formula.RangeRect) bool {
	return c.Sheet() == r.Sheet && c.Row() >= r.R1 && c.Row() <= r.R2 && c.Col() >= r.C1 && c.Col() <= r.C2
}

// isGhostLocked reports whether c is an active spill ghost cell.
func (wb *Workbook) isGhostLocked(c cell.Coord) bool {
	t := wb.tiles[storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())]
	return t != nil && t.IsGhost(c.Row(), c.Col())
}

// clearSpillLocked removes the spill owned by anchor and clears its ghost
// cells back to Empty.
func (wb *Workbook) clearSpillLocked(anchor cell.Coord) {
	rec, ok := wb.spills[anchor]
	if !ok {
		return
	}
	delete(wb.spills, anchor)
	rect := rec.rect
	for r := rect.R1; r <= rect.R2; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			coord := cell.MakeCoord(rect.Sheet, r, c)
			if coord == anchor {
				continue
			}
			key := storage.MakeTileKey(coord.Sheet(), coord.Row(), coord.Col())
			if wb.tiles[key] == nil {
				continue
			}
			tw := wb.tileForWrite(coord)
			if tw.IsGhost(coord.Row(), coord.Col()) {
				tw.ClearGhost(coord.Row(), coord.Col())
				tw.Set(coord.Row(), coord.Col(), cell.NewEmpty())
			}
		}
	}
}

// writeGhostLocked writes a ghost cell value and marks it as spill-owned.
func (wb *Workbook) writeGhostLocked(coord cell.Coord, v cell.CellValue) {
	tw := wb.tileForWrite(coord)
	tw.Set(coord.Row(), coord.Col(), v)
	tw.SetGhost(coord.Row(), coord.Col())
}

func normalizeStored(v cell.CellValue) cell.CellValue {
	if v.Type == cell.TypeOmitted {
		return cell.NewEmpty()
	}
	if v.Type == cell.TypeNumber && v.Num == 0 {
		v.Num = 0
	}
	return v
}

// commitScalarLocked stores a scalar formula result at anchor, clearing any
// previous spill footprint.
func (wb *Workbook) commitScalarLocked(anchor cell.Coord, v cell.CellValue) {
	wb.clearSpillLocked(anchor)
	switch v.Type {
	case cell.TypeLambda:
		v = cell.NewError(cell.ErrValue)
	case cell.TypeArray, cell.TypeReference:
		v = cell.NewError(cell.ErrValue)
	}
	wb.setCellValueLocked(anchor, normalizeStored(v))
}

// commitArrayLocked commits a dynamic array result at anchor. Overlapping
// anchors resolve upper-left-first; a blocked anchor receives #SPILL! and
// creates no ghost cells.
func (wb *Workbook) commitArrayLocked(anchor cell.Coord, rows, cols int, data []cell.CellValue) {
	wb.clearSpillLocked(anchor)
	if rows <= 0 || cols <= 0 {
		wb.setCellValueLocked(anchor, cell.NewError(cell.ErrCalc))
		return
	}
	for _, el := range data {
		if el.Type == cell.TypeArray {
			wb.setCellValueLocked(anchor, cell.NewError(cell.ErrCalc))
			return
		}
		if el.Type == cell.TypeLambda {
			wb.setCellValueLocked(anchor, cell.NewError(cell.ErrValue))
			return
		}
	}
	r2 := int64(anchor.Row()) + int64(rows) - 1
	c2 := int64(anchor.Col()) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		wb.setCellValueLocked(anchor, cell.NewError(cell.ErrSpill))
		return
	}
	rect := formula.RangeRect{
		Sheet: anchor.Sheet(),
		R1:    anchor.Row(), C1: anchor.Col(),
		R2: uint32(r2), C2: uint32(c2),
	}

	blocked := false
	var evict []cell.Coord
	for other, rec := range wb.spills {
		if other == anchor || !rectsIntersect(rect, rec.rect) {
			continue
		}
		if other < anchor {
			blocked = true
			break
		}
		evict = append(evict, other)
	}
	if blocked {
		wb.setCellValueLocked(anchor, cell.NewError(cell.ErrSpill))
		return
	}

	// Blockers: formula cells anywhere in the target rect and non-empty cells
	// not owned by spill records we are about to evict.
	for r := rect.R1; r <= rect.R2 && !blocked; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			coord := cell.MakeCoord(rect.Sheet, r, c)
			if coord == anchor {
				continue
			}
			if _, isFormula := wb.formulas[coord]; isFormula {
				blocked = true
				break
			}
			if v := wb.cellLocked(coord); v.Type != cell.TypeEmpty {
				ownedByEvict := false
				for _, o := range evict {
					if coordInRect(coord, wb.spills[o].rect) {
						ownedByEvict = true
						break
					}
				}
				if !ownedByEvict {
					blocked = true
					break
				}
			}
		}
	}
	if blocked {
		wb.setCellValueLocked(anchor, cell.NewError(cell.ErrSpill))
		return
	}

	for _, o := range evict {
		wb.clearSpillLocked(o)
		wb.setCellValueLocked(o, cell.NewError(cell.ErrSpill))
	}

	for i, val := range data {
		val = normalizeStored(val)
		r := anchor.Row() + uint32(i/cols)
		c := anchor.Col() + uint32(i%cols)
		coord := cell.MakeCoord(anchor.Sheet(), r, c)
		if i == 0 {
			wb.setCellValueLocked(coord, val)
			continue
		}
		wb.writeGhostLocked(coord, val)
	}
	wb.spills[anchor] = &spillRecord{rect: rect}
}

// passCellsLocked lists every cell whose value a recalculation pass can write:
// formula cells, spill ghosts, and CSE array footprints.
func (wb *Workbook) passCellsLocked(nodes []cell.Coord) map[cell.Coord]cell.CellValue {
	out := make(map[cell.Coord]cell.CellValue, len(nodes))
	addRect := func(rect formula.RangeRect) {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				if _, ok := out[coord]; !ok {
					out[coord] = wb.cellLocked(coord)
				}
			}
		}
	}
	for _, c := range nodes {
		out[c] = wb.cellLocked(c)
	}
	for _, rec := range wb.spills {
		addRect(rec.rect)
	}
	for _, rect := range wb.arrayRects {
		addRect(rect)
	}
	return out
}

// programReadsRect reports whether prog (including closure bodies) directly
// references any cell inside r.
func (wb *Workbook) programReadsRect(prog *formula.Program, at cell.Coord, r formula.RangeRect) bool {
	for _, ref := range prog.Refs {
		if coordInRect(ref, r) {
			return true
		}
	}
	for _, rr := range prog.Ranges {
		if rectsIntersect(rr, r) {
			return true
		}
	}
	for _, sr := range prog.StructRefs {
		rect, ec := formula.ResolveStructRef(tableSource{wb}, sr, at, true)
		if ec == cell.ErrNone && rectsIntersect(rect, r) {
			return true
		}
	}
	for i := range prog.Lambdas {
		if body := prog.Lambdas[i].Body; body != nil && wb.programReadsRect(body, at, r) {
			return true
		}
	}
	return false
}

// spillDependentsLocked returns formula cells whose programs read any cell in
// the spill rectangle.
func (wb *Workbook) spillDependentsLocked(anchor cell.Coord, rect formula.RangeRect, nodes []cell.Coord) []cell.Coord {
	var out []cell.Coord
	for _, f := range nodes {
		if f == anchor {
			continue
		}
		prog := wb.programs[progKey{id: wb.formulas[f], sheet: f.Sheet()}]
		if prog == nil {
			continue
		}
		if wb.programReadsRect(prog, f, rect) {
			out = append(out, f)
		}
	}
	return out
}

// clearArrayRectsLocked removes a CSE array formula ownership record and
// clears its non-anchor footprint cells.
func (wb *Workbook) clearArrayRectsLocked(anchor cell.Coord) {
	rect, ok := wb.arrayRects[anchor]
	if !ok {
		return
	}
	delete(wb.arrayRects, anchor)
	for r := rect.R1; r <= rect.R2; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			coord := cell.MakeCoord(rect.Sheet, r, c)
			if coord == anchor {
				continue
			}
			if _, isFormula := wb.formulas[coord]; isFormula {
				continue
			}
			wb.setCellValueLocked(coord, cell.NewEmpty())
		}
	}
}

// commitCSEArrayLocked distributes a CSE array result into its fixed footprint.
// Unfilled cells receive #N/A and the anchor never spills.
func (wb *Workbook) commitCSEArrayLocked(anchor cell.Coord, rect formula.RangeRect, raw formula.Value, vm *formula.VM) {
	rows, cols := 1, 1
	var data []cell.CellValue
	if raw.Ref == nil && raw.Val.Type == cell.TypeArray {
		if arr := vm.ArrayMatrixOf(raw.Val); arr != nil {
			rows, cols, data = arr.Rows, arr.Cols, arr.Data
		} else {
			data = []cell.CellValue{cell.NewError(cell.ErrValue)}
		}
	} else {
		data = []cell.CellValue{vm.Resolve(raw)}
	}
	wb.commitCSEArrayDataLocked(anchor, rect, rows, cols, data)
}

// commitCSEArrayDataLocked writes an already-materialized result into a CSE
// footprint, filling unfilled cells with #N/A and rejecting nested arrays.
func (wb *Workbook) commitCSEArrayDataLocked(anchor cell.Coord, rect formula.RangeRect, rows, cols int, data []cell.CellValue) {
	wb.clearSpillLocked(anchor)
	rectRows := int(rect.R2-rect.R1) + 1
	rectCols := int(rect.C2-rect.C1) + 1
	var nestedErr cell.CellValue
	hasNestedErr := false
	for _, el := range data {
		if el.Type == cell.TypeArray {
			nestedErr, hasNestedErr = cell.NewError(cell.ErrCalc), true
			break
		}
		if el.Type == cell.TypeLambda {
			nestedErr, hasNestedErr = cell.NewError(cell.ErrValue), true
			break
		}
	}
	for r := 0; r < rectRows; r++ {
		for c := 0; c < rectCols; c++ {
			coord := cell.MakeCoord(rect.Sheet, rect.R1+uint32(r), rect.C1+uint32(c))
			var v cell.CellValue
			switch {
			case hasNestedErr:
				if r == 0 && c == 0 {
					v = nestedErr
				} else {
					v = cell.NewError(cell.ErrNA)
				}
			case r < rows && c < cols:
				v = data[r*cols+c]
			default:
				v = cell.NewError(cell.ErrNA)
			}
			wb.setCellValueLocked(coord, normalizeStored(v))
		}
	}
}

// applyResultLocked commits a top-level formula evaluation result to the
// workbook, spilling array results (or distributing into a CSE footprint).
func (wb *Workbook) applyResultLocked(anchor cell.Coord, raw formula.Value, vm *formula.VM) {
	if rect, ok := wb.arrayRects[anchor]; ok {
		wb.commitCSEArrayLocked(anchor, rect, raw, vm)
		return
	}
	if raw.Ref != nil {
		wb.commitScalarLocked(anchor, vm.Resolve(raw))
		return
	}
	switch raw.Val.Type {
	case cell.TypeArray:
		arr := vm.ArrayMatrixOf(raw.Val)
		if arr == nil {
			wb.commitScalarLocked(anchor, cell.NewError(cell.ErrValue))
			return
		}
		if arr.Rows == 1 && arr.Cols == 1 && len(arr.Data) == 1 && arr.Data[0].Type == cell.TypeArray {
			wb.commitScalarLocked(anchor, cell.NewError(cell.ErrCalc))
			return
		}
		wb.commitArrayLocked(anchor, arr.Rows, arr.Cols, arr.Data)
	case cell.TypeLambda:
		wb.commitScalarLocked(anchor, cell.NewError(cell.ErrValue))
	case cell.TypeOmitted:
		wb.commitScalarLocked(anchor, cell.NewEmpty())
	default:
		wb.commitScalarLocked(anchor, raw.Val)
	}
}
