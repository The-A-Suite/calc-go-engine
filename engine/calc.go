package engine

import (
	"fmt"
	"sort"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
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

// Calculate recalculates every formula cell, single-threaded, in dependency
// order. Cyclic strongly-connected components are set to 0 (Excel's
// non-iterative mode). It returns the set of changed cells and publishes a
// fresh snapshot.
func (wb *Workbook) Calculate() (Patch, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()

	var patch Patch
	nodes := wb.sortedFormulaCells()
	if len(nodes) == 0 {
		wb.publishLocked()
		return patch, nil
	}

	// Build the precedence adjacency: adj[v] = formula cells v depends on.
	adj := make(map[cell.Coord][]cell.Coord, len(nodes))
	for _, c := range nodes {
		prog := wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}]
		if prog == nil {
			return patch, fmt.Errorf("engine: missing compiled program for formula cell")
		}
		adj[c] = wb.precedentsLocked(c, prog)
	}

	// Tarjan emits SCCs in reverse-topological order of the dependency graph,
	// i.e. dependencies before dependents: exactly evaluation order.
	comps := stronglyConnected(nodes, adj)
	vm := formula.NewVM(wb.in, liveSource{wb})
	vm.SetInputLocale(wb.inputLocale)
	vm.SetDateSystem(wb.dateSystemLocked())
	vm.SetNames(nameSource{wb})
	vm.SetClock(wb.clock)

	for _, comp := range comps {
		cyclic := len(comp) > 1
		if !cyclic {
			for _, w := range adj[comp[0]] {
				if w == comp[0] {
					cyclic = true
					break
				}
			}
		}
		if cyclic {
			for _, c := range comp {
				wb.assignLocked(c, cell.NewNumber(0), &patch)
			}
			continue
		}
		c := comp[0]
		vm.SetCurrentCell(c)
		v, err := vm.Run(wb.programs[progKey{id: wb.formulas[c], sheet: c.Sheet()}])
		if err != nil {
			return patch, err
		}
		wb.assignLocked(c, v, &patch)
	}

	sort.Slice(patch.Cells, func(i, j int) bool {
		return patch.Cells[i].Coord < patch.Cells[j].Coord
	})
	wb.publishLocked()
	return patch, nil
}

// precedentsLocked returns the formula cells that a cell's program depends on,
// expanding defined names recursively.
func (wb *Workbook) precedentsLocked(c cell.Coord, prog *formula.Program) []cell.Coord {
	set := make(map[cell.Coord]struct{})
	visited := make(map[string]bool)
	wb.collectPrecedents(c.Sheet(), prog, set, visited)

	out := make([]cell.Coord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// collectPrecedents adds direct and named precedents to set. sheet is the
// context used to resolve unqualified names inside prog.
func (wb *Workbook) collectPrecedents(sheet uint16, prog *formula.Program, set map[cell.Coord]struct{}, visited map[string]bool) {
	for _, ref := range prog.Refs {
		if _, ok := wb.formulas[ref]; ok {
			set[ref] = struct{}{}
		}
	}
	if len(prog.Ranges) > 0 && len(wb.formulas) > 0 {
		for c := range wb.formulas {
			for _, r := range prog.Ranges {
				if c.Sheet() == r.Sheet &&
					c.Row() >= r.R1 && c.Row() <= r.R2 &&
					c.Col() >= r.C1 && c.Col() <= r.C2 {
					set[c] = struct{}{}
					break
				}
			}
		}
	}
	for _, nr := range prog.Names {
		target := sheet
		if nr.Sheet >= 0 {
			target = uint16(nr.Sheet)
		}
		_, entry, ok := wb.resolveNameLocked(target, nr.Name)
		if !ok || visited[entry.key] {
			continue
		}
		visited[entry.key] = true
		wb.collectPrecedents(entry.contextSheet, entry.prog, set, visited)
	}
}

// assignLocked stores a computed value, normalizing top-level TypeOmitted and
// negative zero, and records a patch entry when the value actually changes.
func (wb *Workbook) assignLocked(c cell.Coord, v cell.CellValue, p *Patch) {
	if v.Type == cell.TypeOmitted {
		v = cell.NewEmpty()
	}
	if v.Type == cell.TypeNumber && v.Num == 0 {
		v.Num = 0 // normalize -0.0
	}
	old := wb.cellLocked(c)
	if old == v {
		return
	}
	wb.tileForWrite(c).Set(c.Row(), c.Col(), v)
	p.Cells = append(p.Cells, PatchCell{Coord: c, Old: old, New: v})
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
