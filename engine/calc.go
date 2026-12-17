package engine

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

// PatchCell records a single cell whose value changed during a recalculation.
type PatchCell struct {
	Coord cell.Coord
	Old   cell.CellValue
	New   cell.CellValue
}

// Patch is a deterministic, coordinate-sorted set of changes.
type Patch struct {
	Cells []PatchCell
}

// liveSource reads the mutable tile grid during a single-threaded calculation.
type liveSource struct{ wb *Workbook }

func (s liveSource) CellAt(c cell.Coord) cell.CellValue { return s.wb.cellLocked(c) }

// SheetID resolves a sheet name for INDIRECT's sheet-qualified text.
func (s liveSource) SheetID(name string) (uint16, bool) { return s.wb.sheetIDLocked(name) }

func (s liveSource) SheetCount() int { return len(s.wb.sheets) }

func (s liveSource) FormulaText(c cell.Coord) (string, bool) {
	id, ok := s.wb.formulas[c]
	if !ok {
		return "", false
	}
	return s.wb.in.Get(id), true
}

func (s liveSource) ColumnWidth(sheet uint16, col uint32) (float64, bool) {
	w, ok := s.wb.sheetMeta[sheet].ColWidths[col]
	return w, ok
}

func (s liveSource) CellFormat(c cell.Coord) string {
	style := s.wb.cellStyles[c]
	if int(style) < len(s.wb.styleFormats) {
		return s.wb.styleFormats[style]
	}
	return ""
}

// RangeVersion combines the mutation versions of all tiles intersecting the
// rectangle so lookup caches invalidate when any key cell changes.
func (s liveSource) RangeVersion(sheet uint16, r1, c1, r2, c2 uint32) uint64 {
	var h uint64 = 14695981039346656037
	for tr := r1 >> 6; tr <= r2>>6; tr++ {
		for tc := c1 >> 6; tc <= c2>>6; tc++ {
			var v uint64
			if t := s.wb.tiles[storage.MakeTileKey(sheet, tr<<6, tc<<6)]; t != nil {
				v = t.MutationVersion
			}
			h ^= v + 0x9e3779b97f4a7c15 + (h << 6) + (h >> 2)
		}
	}
	return h
}

// Calculate recalculates every formula cell in dependency order, publishing a
// fresh snapshot and returning the changed cells.
func (wb *Workbook) Calculate() (Patch, error) {
	return wb.CalculateContext(context.Background())
}

// CalculateContext recalculates every formula cell in dependency order. Cyclic
// strongly-connected components are zeroed in non-iterative mode or solved to
// convergence / #NUM! in iterative mode. Cancellation rolls the live workbook
// state back to the pre-wave values and leaves the published snapshot intact.
func (wb *Workbook) CalculateContext(ctx context.Context) (Patch, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Patch{}, err
	}

	wb.epoch++
	wb.in.SetEpoch(wb.epoch)
	if wb.in.NeedsSweep() {
		wb.sweepInternerLocked(wb.epoch)
	}
	var patch Patch
	var nodes []cell.Coord
	var staticAdj map[cell.Coord][]cell.Coord
	if !wb.graphDirty && wb.staticAdjCache != nil {
		nodes = wb.nodesCache
		staticAdj = wb.staticAdjCache
	} else {
		nodes = wb.sortedFormulaCells()
		// Build the static precedence adjacency: adj[v] = formula cells v
		// depends on. Cached until formulas, names, or tables change.
		staticAdj = make(map[cell.Coord][]cell.Coord, len(nodes))
		for _, c := range nodes {
			prog := wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}]
			if prog == nil {
				return patch, fmt.Errorf("engine: missing compiled program for formula cell")
			}
			staticAdj[c] = wb.precedentsLocked(c, prog)
		}
		if len(nodes) > 0 {
			sched, err := buildPassTasks(nodes, staticAdj, stronglyConnected(nodes, staticAdj))
			if err != nil {
				return patch, err
			}
			wb.staticSchedule = sched
		}
		wb.staticAdjCache = staticAdj
		wb.nodesCache = nodes
		wb.graphDirty = false
	}
	if len(nodes) == 0 {
		wb.publishLocked()
		return patch, nil
	}
	ws := wb.captureWaveStateLocked(nodes)
	initial := ws.initial
	var waveNow time.Time
	if wb.clock != nil {
		waveNow = wb.clock()
	}
	mainVM := wb.newCalcVM(ctx, waveNow)
	mainVM.EnableLocalInterning()

	// Dynamic references (OFFSET/INDIRECT) and dynamic array spill footprints
	// are discovered while evaluating. Repeat passes with the accumulated
	// dynamic edges until values and dependencies stabilize; static-only
	// workbooks complete in one pass.
	dynamicAdj := make(map[cell.Coord][]cell.Coord)
	maxPasses := len(nodes)*2 + 4
	if maxPasses < 8 {
		maxPasses = 8
	}
	for pass := 0; pass < maxPasses; pass++ {
		if err := ctx.Err(); err != nil {
			wb.rollbackWaveStateLocked(ws)
			return Patch{}, err
		}
		adj := mergeAdjacency(staticAdj, dynamicAdj, nodes)
		var comps [][]cell.Coord
		if len(dynamicAdj) > 0 || wb.staticSchedule == nil {
			comps = stronglyConnected(nodes, adj)
		}
		passBefore := initial
		if pass > 0 {
			passBefore = wb.passCellsLocked(nodes)
		}
		nextDynamic := make(map[cell.Coord][]cell.Coord)

		if err := wb.runPassLocked(ctx, nodes, adj, comps, dynamicAdj, nextDynamic, mainVM, waveNow); err != nil {
			wb.rollbackWaveStateLocked(ws)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return Patch{}, ctxErr
			}
			return Patch{}, err
		}

		// Formula cells that read a spill or CSE footprint depend on its anchor
		// so later passes order them after the anchor.
		for anchor, rec := range wb.spills {
			for _, dep := range wb.spillDependentsLocked(anchor, rec.rect, nodes) {
				addDynamicDep(nextDynamic, dep, anchor)
			}
		}
		for anchor, rect := range wb.arrayRects {
			for _, dep := range wb.spillDependentsLocked(anchor, rect, nodes) {
				addDynamicDep(nextDynamic, dep, anchor)
			}
		}

		changed := wb.passChangedLocked(passBefore)
		depsChanged := !dynamicAdjEqual(dynamicAdj, nextDynamic)
		dynamicAdj = nextDynamic
		if len(nextDynamic) == 0 {
			break
		}
		if !changed && !depsChanged {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		wb.rollbackWaveStateLocked(ws)
		return Patch{}, err
	}

	finalCoords := make(map[cell.Coord]struct{}, len(initial))
	for c := range initial {
		finalCoords[c] = struct{}{}
	}
	addFootprint := func(rect formula.RangeRect) {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				finalCoords[cell.MakeCoord(rect.Sheet, r, c)] = struct{}{}
			}
		}
	}
	for _, rec := range wb.spills {
		addFootprint(rec.rect)
	}
	for _, rect := range wb.arrayRects {
		addFootprint(rect)
	}
	for c := range finalCoords {
		final := wb.cellLocked(c)
		old, ok := initial[c]
		if !ok {
			old = cell.NewEmpty()
		}
		if final != old {
			patch.Cells = append(patch.Cells, PatchCell{Coord: c, Old: old, New: final})
		}
	}
	sort.Slice(patch.Cells, func(i, j int) bool {
		return patch.Cells[i].Coord < patch.Cells[j].Coord
	})
	if wb.in.NeedsSweep() {
		wb.sweepInternerLocked(wb.epoch)
	}
	wb.publishLocked()
	return patch, nil
}

// precedentsLocked returns the formula cells that a cell's program depends on,
// expanding defined names recursively.
func (wb *Workbook) precedentsLocked(c cell.Coord, prog *formula.Program) []cell.Coord {
	set := make(map[cell.Coord]struct{})
	visited := make(map[string]bool)
	wb.collectPrecedents(c.Sheet(), c, prog, set, visited)

	out := make([]cell.Coord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// collectPrecedents adds direct, table-structured, and named precedents to set.
// nameSheet is the context used to resolve unqualified names inside prog; at is
// the formula cell whose row/sheet resolves implicit and this-row table refs.
func (wb *Workbook) collectPrecedents(nameSheet uint16, at cell.Coord, prog *formula.Program, set map[cell.Coord]struct{}, visited map[string]bool) {
	for _, ref := range prog.Refs {
		if _, ok := wb.formulas[ref]; ok {
			set[ref] = struct{}{}
		}
	}
	for _, r := range prog.Ranges {
		wb.addRangePrecedentsLocked(r, set)
	}
	for _, sr := range prog.StructRefs {
		if r, ec := formula.ResolveStructRef(tableSource{wb}, sr, at, true); ec == cell.ErrNone {
			wb.addRangePrecedentsLocked(r, set)
		}
	}
	for _, nr := range prog.Names {
		target := nameSheet
		if nr.Sheet >= 0 {
			target = uint16(nr.Sheet)
		}
		_, entry, ok := wb.resolveNameLocked(target, nr.Name)
		if ok {
			if visited[entry.key] {
				continue
			}
			visited[entry.key] = true
			wb.collectPrecedents(entry.contextSheet, at, entry.prog, set, visited)
			continue
		}
		// A bare table name refers to the table's data body.
		if t, ok := wb.tableLocked(nr.Name); ok {
			if r, ok := formula.ResolveTableData(tableBinding(t)); ok {
				wb.addRangePrecedentsLocked(r, set)
			}
		}
	}
	// Closure bodies capture cell references used by LET/LAMBDA formulas.
	for i := range prog.Lambdas {
		if body := prog.Lambdas[i].Body; body != nil {
			wb.collectPrecedents(nameSheet, at, body, set, visited)
		}
	}
}

func (wb *Workbook) addRangePrecedentsLocked(r formula.RangeRect, set map[cell.Coord]struct{}) {
	if len(wb.formulas) == 0 {
		return
	}
	for c := range wb.formulas {
		if c.Sheet() == r.Sheet &&
			c.Row() >= r.R1 && c.Row() <= r.R2 &&
			c.Col() >= r.C1 && c.Col() <= r.C2 {
			set[c] = struct{}{}
		}
	}
}

// setCellValueLocked stores a computed value, normalizing top-level TypeOmitted
// and negative zero, and reports whether the stored value changed.
func (wb *Workbook) setCellValueLocked(c cell.Coord, v cell.CellValue) bool {
	if v.Type == cell.TypeOmitted {
		v = cell.NewEmpty()
	}
	if v.Type == cell.TypeNumber && v.Num == 0 {
		v.Num = 0 // normalize -0.0
	}
	key := storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())
	t := wb.tiles[key]
	var old cell.CellValue
	if t != nil {
		old = t.Get(c.Row(), c.Col())
	}
	if old == v {
		return false
	}
	if t == nil {
		t = &storage.Tile{}
		wb.tiles[key] = t
	} else if wb.shared[key] {
		clone := *t
		wb.tiles[key] = &clone
		delete(wb.shared, key)
		t = &clone
	}
	t.Set(c.Row(), c.Col(), v)
	return true
}

// mergeAdjacency combines static and discovered dynamic precedents for every
// formula cell in sorted order.
func mergeAdjacency(static, dynamic map[cell.Coord][]cell.Coord, nodes []cell.Coord) map[cell.Coord][]cell.Coord {
	out := make(map[cell.Coord][]cell.Coord, len(nodes))
	for _, c := range nodes {
		s := static[c]
		d := dynamic[c]
		if len(d) == 0 {
			out[c] = s
			continue
		}
		set := make(map[cell.Coord]struct{}, len(s)+len(d))
		for _, x := range s {
			set[x] = struct{}{}
		}
		for _, x := range d {
			set[x] = struct{}{}
		}
		merged := make([]cell.Coord, 0, len(set))
		for x := range set {
			merged = append(merged, x)
		}
		sort.Slice(merged, func(i, j int) bool { return merged[i] < merged[j] })
		out[c] = merged
	}
	return out
}

// addDynamicDep inserts dep into the sorted deduplicated dependency list.
func addDynamicDep(m map[cell.Coord][]cell.Coord, cellCoord, dep cell.Coord) {
	deps := m[cellCoord]
	i := sort.Search(len(deps), func(i int) bool { return deps[i] >= dep })
	if i < len(deps) && deps[i] == dep {
		return
	}
	deps = append(deps, 0)
	copy(deps[i+1:], deps[i:])
	deps[i] = dep
	m[cellCoord] = deps
}

// passChangedLocked reports whether any cell writable during the pass changed
// relative to its pre-pass snapshot.
func (wb *Workbook) passChangedLocked(before map[cell.Coord]cell.CellValue) bool {
	for coord, old := range before {
		if wb.cellLocked(coord) != old {
			return true
		}
	}
	checkRect := func(rect formula.RangeRect) bool {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				old, ok := before[coord]
				if !ok {
					old = cell.NewEmpty()
				}
				if wb.cellLocked(coord) != old {
					return true
				}
			}
		}
		return false
	}
	for _, rec := range wb.spills {
		if checkRect(rec.rect) {
			return true
		}
	}
	for _, rect := range wb.arrayRects {
		if checkRect(rect) {
			return true
		}
	}
	return false
}

func dynamicAdjEqual(a, b map[cell.Coord][]cell.Coord) bool {
	if len(a) != len(b) {
		return false
	}
	for c, av := range a {
		bv, ok := b[c]
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if av[i] != bv[i] {
				return false
			}
		}
	}
	return true
}

// rangesToPrecedents maps dynamic rectangles to formula-cell precedents.
func (wb *Workbook) rangesToPrecedents(ranges []formula.RangeRect) []cell.Coord {
	set := make(map[cell.Coord]struct{})
	for _, r := range ranges {
		wb.addRangePrecedentsLocked(r, set)
	}
	if len(set) == 0 {
		return nil
	}
	out := make([]cell.Coord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// stronglyConnected runs an iterative Tarjan SCC over the formula graph and
// returns components in dependency-first (reverse-topological) order.
func stronglyConnected(nodes []cell.Coord, adj map[cell.Coord][]cell.Coord) [][]cell.Coord {
	index := make(map[cell.Coord]int, len(nodes))
	low := make(map[cell.Coord]int, len(nodes))
	onStack := make(map[cell.Coord]bool, len(nodes))
	var stack []cell.Coord
	next := 0
	var comps [][]cell.Coord

	type frame struct {
		v  cell.Coord
		ei int
	}

	for _, root := range nodes {
		if _, seen := index[root]; seen {
			continue
		}
		index[root] = next
		low[root] = next
		next++
		stack = append(stack, root)
		onStack[root] = true

		call := []frame{{v: root}}
		for len(call) > 0 {
			top := &call[len(call)-1]
			v := top.v
			if top.ei < len(adj[v]) {
				w := adj[v][top.ei]
				top.ei++
				if _, seen := index[w]; !seen {
					index[w] = next
					low[w] = next
					next++
					stack = append(stack, w)
					onStack[w] = true
					call = append(call, frame{v: w})
				} else if onStack[w] && index[w] < low[v] {
					low[v] = index[w]
				}
				continue
			}

			call = call[:len(call)-1]
			if len(call) > 0 {
				p := &call[len(call)-1]
				if low[v] < low[p.v] {
					low[p.v] = low[v]
				}
			}
			if low[v] == index[v] {
				var comp []cell.Coord
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[w] = false
					comp = append(comp, w)
					if w == v {
						break
					}
				}
				sort.Slice(comp, func(i, j int) bool { return comp[i] < comp[j] })
				comps = append(comps, comp)
			}
		}
	}
	return comps
}
