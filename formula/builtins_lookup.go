package formula

import (
	"math"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// intArg evaluates an argument and truncates it toward zero.
func (vm *VM) intArg(v Value) (int, *cell.CellValue) {
	f, errv := vm.numOf(v)
	if errv != nil {
		return 0, errv
	}
	return int(math.Trunc(f)), nil
}

// lookupEqual compares a lookup key to an array element. Text lookups support
// Excel wildcards; everything else follows the equality rules.
func lookupEqual(lookup, v cell.CellValue, res cell.StringResolver) (bool, cell.CellValue, bool) {
	if lookup.Type == cell.TypeString && v.Type == cell.TypeString {
		pat := res(lookup.Handle)
		if containsWildcard(pat) || strings.IndexByte(pat, '~') >= 0 {
			return wildcardMatch(pat, res(v.Handle)), cell.CellValue{}, false
		}
	}
	return cell.Equal(lookup, v, res)
}

// rectValues materializes a single-row or single-column reference. It returns
// false when the reference is 2-D after dereferencing, which MATCH rejects.
func (vm *VM) rectValues(v Value) ([]cell.CellValue, bool) {
	if v.Ref == nil {
		return []cell.CellValue{v.Val}, true
	}
	rect := *v.Ref
	height := int(rect.R2-rect.R1) + 1
	width := int(rect.C2-rect.C1) + 1
	if height != 1 && width != 1 {
		return nil, false
	}
	n := height
	if width > n {
		n = width
	}
	vals := make([]cell.CellValue, 0, n)
	for i := 0; i < n; i++ {
		var c cell.Coord
		if height == 1 {
			c = cell.MakeCoord(rect.Sheet, rect.R1, rect.C1+uint32(i))
		} else {
			c = cell.MakeCoord(rect.Sheet, rect.R1+uint32(i), rect.C1)
		}
		vals = append(vals, vm.src.CellAt(c))
	}
	return vals, true
}

// builtinMatch implements MATCH(lookup, array, [match_type]) for exact and
// approximate ascending/descending searches.
func builtinMatch(vm *VM, args []Value) cell.CellValue {
	lookup := vm.scalar(args[0])
	if lookup.Type == cell.TypeError {
		return lookup
	}

	matchType := 1
	if len(args) >= 3 {
		f, errv := vm.numOf(args[2])
		if errv != nil {
			return *errv
		}
		switch {
		case f > 0:
			matchType = 1
		case f < 0:
			matchType = -1
		default:
			matchType = 0
		}
	}

	vals, ok := vm.rectValues(args[1])
	if !ok {
		return cell.NewError(cell.ErrNA)
	}

	if matchType == 0 {
		for i, v := range vals {
			eq, ev, hasErr := lookupEqual(lookup, v, vm.resolve)
			if hasErr {
				return ev
			}
			if eq {
				return cell.NewNumber(float64(i + 1))
			}
		}
		return cell.NewError(cell.ErrNA)
	}

	best := -1
	for i, v := range vals {
		if v.Type == cell.TypeError {
			return v
		}
		cmp, ev, hasErr := cell.Compare(v, lookup, vm.resolve)
		if hasErr {
			return ev
		}
		if (matchType > 0 && cmp <= 0) || (matchType < 0 && cmp >= 0) {
			best = i
			continue
		}
		break
	}
	if best < 0 {
		return cell.NewError(cell.ErrNA)
	}
	return cell.NewNumber(float64(best + 1))
}

// builtinVLookup implements VLOOKUP(lookup, table, col_index, [range_lookup]).
// Approximate mode assumes the first column is sorted ascending, as Excel does.
func builtinVLookup(vm *VM, args []Value) cell.CellValue {
	lookup := vm.scalar(args[0])
	if lookup.Type == cell.TypeError {
		return lookup
	}

	col, errv := vm.intArg(args[2])
	if errv != nil {
		return *errv
	}
	if col < 1 {
		return cell.NewError(cell.ErrValue)
	}
	if args[1].Ref == nil {
		return cell.NewError(cell.ErrNA)
	}
	rect := *args[1].Ref
	width := int(rect.C2-rect.C1) + 1
	if col > width {
		return cell.NewError(cell.ErrRef)
	}

	approx := true
	if len(args) >= 4 {
		b, ec := cell.ToBool(vm.scalar(args[3]), vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		approx = b
	}

	height := int(rect.R2-rect.R1) + 1
	resultAt := func(i int) cell.CellValue {
		return vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1+uint32(i), rect.C1+uint32(col-1)))
	}

	if !approx {
		for i := 0; i < height; i++ {
			key := vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1+uint32(i), rect.C1))
			eq, _, hasErr := lookupEqual(lookup, key, vm.resolve)
			if hasErr {
				continue
			}
			if eq {
				return resultAt(i)
			}
		}
		return cell.NewError(cell.ErrNA)
	}

	best := -1
	for i := 0; i < height; i++ {
		key := vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1+uint32(i), rect.C1))
		if key.Type == cell.TypeError {
			return key
		}
		cmp, ev, hasErr := cell.Compare(key, lookup, vm.resolve)
		if hasErr {
			return ev
		}
		if cmp <= 0 {
			best = i
			continue
		}
		break
	}
	if best < 0 {
		return cell.NewError(cell.ErrNA)
	}
	return resultAt(best)
}

// builtinIndex implements INDEX(array, row_num, [column_num]) for 1-D and 2-D
// references. Whole-row/column (0 index) forms need dynamic arrays and are
// rejected with #VALUE! until spills land.
func builtinIndex(vm *VM, args []Value) cell.CellValue {
	if args[0].Ref == nil {
		row, errv := vm.intArg(args[1])
		if errv != nil {
			return *errv
		}
		col := 1
		if len(args) >= 3 {
			c, errv := vm.intArg(args[2])
			if errv != nil {
				return *errv
			}
			col = c
		}
		if row != 1 || col != 1 {
			return cell.NewError(cell.ErrRef)
		}
		return vm.scalar(args[0])
	}

	rect := *args[0].Ref
	row, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	if row < 0 {
		return cell.NewError(cell.ErrValue)
	}

	height := int(rect.R2-rect.R1) + 1
	width := int(rect.C2-rect.C1) + 1

	col := 0
	if len(args) >= 3 {
		c, errv := vm.intArg(args[2])
		if errv != nil {
			return *errv
		}
		col = c
		if col < 0 {
			return cell.NewError(cell.ErrValue)
		}
	} else {
		switch {
		case height == 1: // a single row: the index is the column
			col, row = row, 1
		case width == 1:
			col = 1
		default:
			return cell.NewError(cell.ErrValue) // whole-row result needs spills
		}
	}
	if row == 0 || col == 0 {
		return cell.NewError(cell.ErrValue) // whole-row/column result needs spills
	}
	if row > height || col > width {
		return cell.NewError(cell.ErrRef)
	}
	return vm.src.CellAt(cell.MakeCoord(rect.Sheet, rect.R1+uint32(row-1), rect.C1+uint32(col-1)))
}
