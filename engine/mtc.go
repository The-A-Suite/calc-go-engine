package engine

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

// parallelLayerThreshold is the minimum ready-layer size before worker
// goroutines are used.
const parallelLayerThreshold = 32

// waveState captures the mutable calculation state needed to roll back a
// cancelled or failed wave to its consistent pre-wave state.
type waveState struct {
	initial    map[cell.Coord]cell.CellValue
	ghosts     map[cell.Coord]bool
	spills     map[cell.Coord]*spillRecord
	arrayRects map[cell.Coord]formula.RangeRect
}

func (wb *Workbook) captureWaveStateLocked(nodes []cell.Coord) waveState {
	ws := waveState{
		initial:    wb.passCellsLocked(nodes),
		ghosts:     make(map[cell.Coord]bool),
		spills:     make(map[cell.Coord]*spillRecord, len(wb.spills)),
		arrayRects: make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects)),
	}
	for k, rec := range wb.spills {
		cp := *rec
		ws.spills[k] = &cp
		rect := rec.rect
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, r, c)
				ws.ghosts[coord] = coord != k
				if _, ok := ws.initial[coord]; !ok {
					ws.initial[coord] = wb.cellLocked(coord)
				}
			}
		}
	}
	for k, r := range wb.arrayRects {
		ws.arrayRects[k] = r
		rect := r
		for rr := rect.R1; rr <= rect.R2; rr++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coord := cell.MakeCoord(rect.Sheet, rr, c)
				if _, ok := ws.initial[coord]; !ok {
					ws.initial[coord] = wb.cellLocked(coord)
				}
			}
		}
	}
	return ws
}

func (wb *Workbook) rollbackWaveStateLocked(ws waveState) {
	coords := make(map[cell.Coord]struct{}, len(ws.initial))
	for c := range ws.initial {
		coords[c] = struct{}{}
	}
	addRect := func(rect formula.RangeRect) {
		for r := rect.R1; r <= rect.R2; r++ {
			for c := rect.C1; c <= rect.C2; c++ {
				coords[cell.MakeCoord(rect.Sheet, r, c)] = struct{}{}
			}
		}
	}
	for _, rec := range ws.spills {
		addRect(rec.rect)
	}
	for _, rect := range ws.arrayRects {
		addRect(rect)
	}
	for _, rec := range wb.spills {
		addRect(rec.rect)
	}
	for _, rect := range wb.arrayRects {
		addRect(rect)
	}
	for c := range coords {
		val, ok := ws.initial[c]
		if !ok {
			val = cell.NewEmpty()
		}
		wb.setCellValueLocked(c, val)
		key := storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())
		if ws.ghosts[c] {
			tw := wb.tileForWrite(c)
			tw.SetGhost(c.Row(), c.Col())
		} else if wb.tiles[key] != nil {
			tw := wb.tileForWrite(c)
			tw.ClearGhost(c.Row(), c.Col())
		}
	}
	spills := make(map[cell.Coord]*spillRecord, len(ws.spills))
	for k, rec := range ws.spills {
		cp := *rec
		spills[k] = &cp
	}
	wb.spills = spills
	ar := make(map[cell.Coord]formula.RangeRect, len(ws.arrayRects))
	for k, r := range ws.arrayRects {
		ar[k] = r
	}
	wb.arrayRects = ar
}

// newCalcVM creates a VM configured for a calculation wave.
func (wb *Workbook) newCalcVM(ctx context.Context, waveNow time.Time) *formula.VM {
	vm := formula.NewVM(wb.in, liveSource{wb})
	vm.SetInputLocale(wb.inputLocale)
	vm.SetDateSystem(wb.dateSystemLocked())
	vm.SetNames(nameSource{wb})
	vm.SetTables(tableSource{wb})
	vm.SetMeta(liveSource{wb})
	vm.SetRandomSeed(wb.randomSeed, wb.epoch)
	vm.SetClock(wb.clock)
	if !waveNow.IsZero() {
		vm.SetWaveNow(waveNow)
	}
	if ctx != nil {
		vm.SetContext(ctx)
	}
	return vm
}

// stagedResult is the worker-independent result of one formula evaluation.
type stagedResult struct {
	scalar  cell.CellValue
	isArray bool
	rows    int
	cols    int
	data    []cell.CellValue
}

func stageResult(vm *formula.VM, raw formula.Value) stagedResult {
	if raw.Ref != nil {
		return stagedResult{scalar: vm.Resolve(raw)}
	}
	switch raw.Val.Type {
	case cell.TypeArray:
		arr := vm.ArrayMatrixOf(raw.Val)
		if arr == nil {
			return stagedResult{scalar: cell.NewError(cell.ErrValue)}
		}
		for _, el := range arr.Data {
			if el.Type == cell.TypeArray {
				return stagedResult{scalar: cell.NewError(cell.ErrCalc)}
			}
			if el.Type == cell.TypeLambda {
				return stagedResult{scalar: cell.NewError(cell.ErrValue)}
			}
		}
		data := make([]cell.CellValue, len(arr.Data))
		copy(data, arr.Data)
		return stagedResult{isArray: true, rows: arr.Rows, cols: arr.Cols, data: data}
	case cell.TypeLambda:
		return stagedResult{scalar: cell.NewError(cell.ErrValue)}
	case cell.TypeOmitted:
		return stagedResult{scalar: cell.NewEmpty()}
	default:
		return stagedResult{scalar: raw.Val}
	}
}

// canonicalizeStagedLocked translates worker-local string handles into shared
// interner handles in deterministic coordinator order.
func (wb *Workbook) canonicalizeStagedLocked(s *stagedResult, local []string) {
	if len(local) == 0 {
		return
	}
	intern := wb.in.TryIntern
	s.scalar = formula.CanonicalizeString(s.scalar, local, intern)
	for i := range s.data {
		s.data[i] = formula.CanonicalizeString(s.data[i], local, intern)
	}
}

// applyStagedLocked commits a staged result to the workbook.
func (wb *Workbook) applyStagedLocked(anchor cell.Coord, s stagedResult) {
	if rect, ok := wb.arrayRects[anchor]; ok {
		if s.isArray {
			wb.commitCSEArrayDataLocked(anchor, rect, s.rows, s.cols, s.data)
		} else {
			wb.commitCSEArrayDataLocked(anchor, rect, 1, 1, []cell.CellValue{s.scalar})
		}
		return
	}
	if s.isArray {
		wb.commitArrayLocked(anchor, s.rows, s.cols, s.data)
		return
	}
	wb.commitScalarLocked(anchor, s.scalar)
}

// passTask is one deterministic scheduling step: either an independent
// acyclic layer evaluated together, or a cyclic SCC solved as a unit.
type passTask struct {
	layer  []cell.Coord
	cyclic []cell.Coord
}

// buildPassTasks turns an SCC decomposition into ordered evaluation tasks.
func buildPassTasks(nodes []cell.Coord, adj map[cell.Coord][]cell.Coord, comps [][]cell.Coord) ([]passTask, error) {
	compID := make(map[cell.Coord]int, len(nodes))
	for i, comp := range comps {
		for _, c := range comp {
			compID[c] = i
		}
	}
	cyclic := make([]bool, len(comps))
	for i, comp := range comps {
		if len(comp) > 1 {
			cyclic[i] = true
			continue
		}
		for _, w := range adj[comp[0]] {
			if w == comp[0] {
				cyclic[i] = true
				break
			}
		}
	}
	indeg := make([]int, len(comps))
	dependents := make([][]int, len(comps))
	for i, comp := range comps {
		seen := make(map[int]bool, len(comp))
		for _, c := range comp {
			for _, w := range adj[c] {
				j, ok := compID[w]
				if !ok || j == i || seen[j] {
					continue
				}
				seen[j] = true
				indeg[i]++
				dependents[j] = append(dependents[j], i)
			}
		}
	}
	readyAcyc := make([]cell.Coord, 0)
	readyCyc := make([]int, 0)
	addReady := func(i int) {
		if cyclic[i] {
			readyCyc = append(readyCyc, i)
		} else {
			readyAcyc = append(readyAcyc, comps[i][0])
		}
	}
	for i := range comps {
		if indeg[i] == 0 {
			addReady(i)
		}
	}
	processed := 0
	var tasks []passTask
	for len(readyAcyc) > 0 || len(readyCyc) > 0 {
		if len(readyAcyc) > 0 {
			layer := readyAcyc
			readyAcyc = nil
			if len(layer) > 1 {
				sort.Slice(layer, func(i, j int) bool { return layer[i] < layer[j] })
			}
			tasks = append(tasks, passTask{layer: layer})
			for _, c := range layer {
				i := compID[c]
				processed++
				for _, dep := range dependents[i] {
					indeg[dep]--
					if indeg[dep] == 0 {
						addReady(dep)
					}
				}
			}
		}
		if len(readyCyc) > 0 {
			if len(readyCyc) > 1 {
				sort.Slice(readyCyc, func(a, b int) bool {
					return comps[readyCyc[a]][0] < comps[readyCyc[b]][0]
				})
			}
			i := readyCyc[0]
			readyCyc = readyCyc[1:]
			tasks = append(tasks, passTask{cyclic: comps[i]})
			processed++
			for _, dep := range dependents[i] {
				indeg[dep]--
				if indeg[dep] == 0 {
					addReady(dep)
				}
			}
		}
	}
	if processed != len(comps) {
		return nil, fmt.Errorf("engine: dependency scheduling stalled (%d/%d components)", processed, len(comps))
	}
	return tasks, nil
}

// runPassLocked executes one evaluation pass over the condensed component DAG.
// Uses the cached static schedule when no dynamic edges are merged.
func (wb *Workbook) runPassLocked(ctx context.Context, nodes []cell.Coord, adj map[cell.Coord][]cell.Coord, comps [][]cell.Coord, dynamicAdj map[cell.Coord][]cell.Coord, nextDynamic map[cell.Coord][]cell.Coord, mainVM *formula.VM, waveNow time.Time) error {
	tasks := wb.staticSchedule
	if len(dynamicAdj) > 0 || tasks == nil {
		var err error
		tasks, err = buildPassTasks(nodes, adj, comps)
		if err != nil {
			return err
		}
	}
	for _, task := range tasks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if task.layer != nil {
			if err := wb.evalLayerLocked(ctx, task.layer, nextDynamic, mainVM, waveNow); err != nil {
				return err
			}
			continue
		}
		if err := wb.solveCyclicCompLocked(ctx, task.cyclic, mainVM, dynamicAdj, nextDynamic); err != nil {
			return err
		}
	}
	return nil
}

// evalLayerLocked evaluates an independent set of formula cells. Large layers
// run on worker VMs with local interning and deterministic coordinator commit.
func (wb *Workbook) evalLayerLocked(ctx context.Context, layer []cell.Coord, nextDynamic map[cell.Coord][]cell.Coord, mainVM *formula.VM, waveNow time.Time) error {
	workers := wb.workers
	if workers < 1 {
		workers = 1
	}
	sequential := len(layer) < parallelLayerThreshold || workers == 1
	if sequential {
		for _, c := range layer {
			if err := ctx.Err(); err != nil {
				return err
			}
			mainVM.ResetLocalStrings()
			mainVM.SetCurrentCell(c)
			raw, err := mainVM.RunRaw(wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}])
			if err != nil {
				return err
			}
			staged := stageResult(mainVM, raw)
			deps := mainVM.DynamicDeps()
			wb.canonicalizeStagedLocked(&staged, mainVM.LocalStrings())
			mainVM.ResetLocalStrings()
			wb.applyStagedLocked(c, staged)
			if len(deps) > 0 {
				if prec := wb.rangesToPrecedents(deps); len(prec) > 0 {
					for _, d := range prec {
						addDynamicDep(nextDynamic, c, d)
					}
				}
			}
		}
		return nil
	}

	progs := make([]*formula.Program, len(layer))
	for i, c := range layer {
		progs[i] = wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}]
	}
	type taskResult struct {
		staged stagedResult
		deps   []formula.RangeRect
		local  []string
		err    error
	}
	results := make([]taskResult, len(layer))
	var nextIdx atomic.Int64
	nWorkers := workers
	if nWorkers > len(layer) {
		nWorkers = len(layer)
	}
	const taskChunk = 64
	type indexedResult struct {
		idx int
		res taskResult
	}
	shards := make([][]indexedResult, nWorkers)
	var wg sync.WaitGroup
	for w := 0; w < nWorkers; w++ {
		wg.Add(1)
		go func(wi int) {
			defer wg.Done()
			vm := wb.newCalcVM(ctx, waveNow)
			vm.EnableLocalInterning()
			out := make([]indexedResult, 0, len(layer)/nWorkers+taskChunk)
			for {
				start := int(nextIdx.Add(taskChunk)) - taskChunk
				if start >= len(layer) {
					break
				}
				end := start + taskChunk
				if end > len(layer) {
					end = len(layer)
				}
				for idx := start; idx < end; idx++ {
					if err := ctx.Err(); err != nil {
						out = append(out, indexedResult{idx: idx, res: taskResult{err: err}})
						continue
					}
					c := layer[idx]
					vm.SetCurrentCell(c)
					raw, err := vm.RunRaw(progs[idx])
					if err != nil {
						out = append(out, indexedResult{idx: idx, res: taskResult{err: err}})
						continue
					}
					staged := stageResult(vm, raw)
					deps := vm.DynamicDeps()
					local := vm.LocalStrings()
					out = append(out, indexedResult{idx: idx, res: taskResult{staged: staged, deps: deps, local: local}})
				}
			}
			shards[wi] = out
		}(w)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, sh := range shards {
		for _, item := range sh {
			results[item.idx] = item.res
		}
	}
	for i := range results {
		if results[i].err != nil {
			return results[i].err
		}
	}
	for i := range results {
		res := &results[i]
		wb.canonicalizeStagedLocked(&res.staged, res.local)
		wb.applyStagedLocked(layer[i], res.staged)
		if len(res.deps) > 0 {
			if prec := wb.rangesToPrecedents(res.deps); len(prec) > 0 {
				for _, d := range prec {
					addDynamicDep(nextDynamic, layer[i], d)
				}
			}
		}
	}
	return nil
}

// solveCyclicCompLocked handles one cyclic SCC: zeroed in non-iterative mode,
// or iterated in deterministic sorted coordinate order until convergence.
func (wb *Workbook) solveCyclicCompLocked(ctx context.Context, comp []cell.Coord, vm *formula.VM, dynamicAdj map[cell.Coord][]cell.Coord, nextDynamic map[cell.Coord][]cell.Coord) error {
	if !wb.iterate {
		for _, c := range comp {
			wb.commitScalarLocked(c, cell.NewNumber(0))
			if deps := dynamicAdj[c]; len(deps) > 0 {
				for _, d := range deps {
					addDynamicDep(nextDynamic, c, d)
				}
			}
		}
		return nil
	}
	maxIter := wb.iterateCount
	if maxIter <= 0 {
		maxIter = defaultIterateCount
	}
	tol := wb.iterateDelta
	if tol < 0 {
		tol = defaultIterateDelta
	}
	coords := append([]cell.Coord(nil), comp...)
	sort.Slice(coords, func(i, j int) bool { return coords[i] < coords[j] })
	converged := false
	lastDeps := make(map[cell.Coord][]cell.Coord, len(coords))
	for iter := 0; iter < maxIter; iter++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		convergedThis := true
		for _, c := range coords {
			old := wb.cellLocked(c)
			vm.ResetLocalStrings()
			vm.SetCurrentCell(c)
			raw, err := vm.RunRaw(wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}])
			if err != nil {
				return err
			}
			val := formula.CanonicalizeString(vm.Resolve(raw), vm.LocalStrings(), wb.in.TryIntern)
			vm.ResetLocalStrings()
			if deps := vm.DynamicDeps(); len(deps) > 0 {
				if prec := wb.rangesToPrecedents(deps); len(prec) > 0 {
					lastDeps[c] = prec
				}
			}
			wb.commitScalarLocked(c, val)
			cur := wb.cellLocked(c)
			if cur == old {
				continue
			}
			if cur.Type == cell.TypeNumber && (old.Type == cell.TypeNumber || old.Type == cell.TypeEmpty) {
				oldNum := 0.0
				if old.Type == cell.TypeNumber {
					oldNum = old.Num
				}
				if math.Abs(cur.Num-oldNum) > tol {
					convergedThis = false
				}
				continue
			}
			convergedThis = false
		}
		if convergedThis {
			converged = true
			break
		}
	}
	if !converged {
		for _, c := range coords {
			wb.commitScalarLocked(c, cell.NewError(cell.ErrNum))
		}
	}
	for _, c := range coords {
		for _, d := range lastDeps[c] {
			addDynamicDep(nextDynamic, c, d)
		}
	}
	return nil
}
