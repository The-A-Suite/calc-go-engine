package formula

import (
	"math"
	"sort"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

type aggItem struct {
	val    cell.CellValue
	direct bool
}

func (vm *VM) formulaHead(coord cell.Coord) string {
	if vm.meta == nil {
		return ""
	}
	text, ok := vm.meta.FormulaText(coord)
	if !ok {
		return ""
	}
	s := strings.ToUpper(strings.TrimSpace(text))
	s = strings.TrimSpace(strings.TrimPrefix(s, "="))
	for {
		switch {
		case strings.HasPrefix(s, "_XLFN."):
			s = s[len("_XLFN."):]
		case strings.HasPrefix(s, "_XLWS."):
			s = s[len("_XLWS."):]
		default:
			return s
		}
	}
}

// isNestedAggregateCell reports whether the cell's formula is a SUBTOTAL or
// AGGREGATE call, used by AGGREGATE options 0..3 to skip nested aggregates.
func (vm *VM) isNestedAggregateCell(coord cell.Coord) bool {
	s := vm.formulaHead(coord)
	return strings.HasPrefix(s, "SUBTOTAL(") || strings.HasPrefix(s, "AGGREGATE(")
}

// isSubtotalCell reports whether the cell's formula is a SUBTOTAL call, used by
// SUBTOTAL to ignore nested subtotals.
func (vm *VM) isSubtotalCell(coord cell.Coord) bool {
	return strings.HasPrefix(vm.formulaHead(coord), "SUBTOTAL(")
}

type aggFilter struct {
	ignoreNested bool
	subtotalOnly bool
	ignoreHidden bool
	ignoreErrors bool
}

// aggregateItems flattens the reference/array arguments of SUBTOTAL/AGGREGATE,
// applying nested-aggregate, hidden-row, and error filtering.
func (vm *VM) aggregateItems(args []Value, f aggFilter) ([]aggItem, *cell.CellValue) {
	var items []aggItem
	var firstErr *cell.CellValue
	add := func(c cell.CellValue, direct bool) bool {
		if c.Type == cell.TypeError {
			if f.ignoreErrors {
				return true
			}
			if firstErr == nil {
				e := c
				firstErr = &e
			}
			return false
		}
		items = append(items, aggItem{val: c, direct: direct})
		return true
	}
	for _, arg := range args {
		if arg.Ref != nil {
			rect := *arg.Ref
			for r := rect.R1; r <= rect.R2; r++ {
				if f.ignoreHidden && vm.rowHidden(rect.Sheet, r) {
					continue
				}
				for col := rect.C1; col <= rect.C2; col++ {
					coord := cell.MakeCoord(rect.Sheet, r, col)
					if f.ignoreNested {
						if f.subtotalOnly {
							if vm.isSubtotalCell(coord) {
								continue
							}
						} else if vm.isNestedAggregateCell(coord) {
							continue
						}
					}
					if !add(vm.src.CellAt(coord), false) {
						return nil, firstErr
					}
				}
			}
			continue
		}
		if vm.isArrayValue(arg.Val) {
			arr := vm.arrayOf(arg.Val)
			if arr == nil {
				e := cell.NewError(cell.ErrValue)
				return nil, &e
			}
			for _, c := range arr.Data {
				if !add(c, false) {
					return nil, firstErr
				}
			}
			continue
		}
		if !add(arg.Val, true) {
			return nil, firstErr
		}
	}
	return items, nil
}

func aggregateNumbers(vm *VM, items []aggItem) ([]float64, *cell.CellValue) {
	nums := make([]float64, 0, len(items))
	for _, it := range items {
		if it.direct {
			switch it.val.Type {
			case cell.TypeNumber:
				nums = append(nums, it.val.Num)
			case cell.TypeBool, cell.TypeString:
				f, ec := cell.ToNumber(it.val, vm.resolve)
				if ec != cell.ErrNone {
					e := cell.NewError(ec)
					return nil, &e
				}
				nums = append(nums, f)
			}
			continue
		}
		if it.val.Type == cell.TypeNumber {
			nums = append(nums, it.val.Num)
		}
	}
	return nums, nil
}

func sumNumbers(nums []float64) cell.CellValue {
	sum := 0.0
	for _, x := range nums {
		sum += x
	}
	if math.IsInf(sum, 0) || math.IsNaN(sum) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(sum)
}

func medianOf(nums []float64) cell.CellValue {
	if len(nums) == 0 {
		return cell.NewError(cell.ErrNum)
	}
	sort.Float64s(nums)
	n := len(nums)
	if n%2 == 1 {
		return cell.NewNumber(nums[n/2])
	}
	return cell.NewNumber((nums[n/2-1] + nums[n/2]) / 2)
}

// builtinAggregate implements AGGREGATE(function_num, options, ref1, ...).
func builtinAggregate(vm *VM, args []Value) cell.CellValue {
	fn, errv := vm.intArg(args[0])
	if errv != nil {
		return *errv
	}
	opt, errv := vm.intArg(args[1])
	if errv != nil {
		return *errv
	}
	if fn < 1 || fn > 19 || opt < 0 || opt > 7 {
		return cell.NewError(cell.ErrValue)
	}
	ignoreErrors := opt == 2 || opt == 3 || opt == 6 || opt == 7
	ignoreNested := opt <= 3
	ignoreHidden := opt == 1 || opt == 3 || opt == 5 || opt == 7
	filter := aggFilter{ignoreNested: ignoreNested, ignoreHidden: ignoreHidden, ignoreErrors: ignoreErrors}

	if fn >= 14 {
		if len(args) != 4 {
			return cell.NewError(cell.ErrValue)
		}
		items, errp := vm.aggregateItems(args[2:3], filter)
		if errp != nil {
			return *errp
		}
		nums, errp := aggregateNumbers(vm, items)
		if errp != nil {
			return *errp
		}
		k, errv := vm.numOf(args[3])
		if errv != nil {
			return *errv
		}
		switch fn {
		case 14, 15:
			ki := int(math.Trunc(k))
			if ki < 1 || ki > len(nums) {
				return cell.NewError(cell.ErrNum)
			}
			sort.Float64s(nums)
			if fn == 14 {
				return cell.NewNumber(nums[len(nums)-ki])
			}
			return cell.NewNumber(nums[ki-1])
		case 16:
			return percentileInc(nums, k)
		case 17:
			q := int(math.Trunc(k))
			if q < 0 || q > 4 {
				return cell.NewError(cell.ErrNum)
			}
			return percentileInc(nums, float64(q)/4)
		case 18:
			return percentileExc(nums, k)
		default:
			q := int(math.Trunc(k))
			if q < 1 || q > 3 {
				return cell.NewError(cell.ErrNum)
			}
			return percentileExc(nums, float64(q)/4)
		}
	}

	items, errp := vm.aggregateItems(args[2:], filter)
	if errp != nil {
		return *errp
	}
	switch fn {
	case 2: // COUNT
		n := 0
		for _, it := range items {
			if it.direct {
				switch it.val.Type {
				case cell.TypeNumber, cell.TypeBool:
					n++
				case cell.TypeString:
					if _, ec := cell.ToNumber(it.val, vm.resolve); ec == cell.ErrNone {
						n++
					}
				}
			} else if it.val.Type == cell.TypeNumber {
				n++
			}
		}
		return cell.NewNumber(float64(n))
	case 3: // COUNTA
		n := 0
		for _, it := range items {
			if it.val.Type != cell.TypeEmpty {
				n++
			}
		}
		return cell.NewNumber(float64(n))
	}

	nums, errp := aggregateNumbers(vm, items)
	if errp != nil {
		return *errp
	}
	switch fn {
	case 1: // AVERAGE
		if len(nums) == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		sum := 0.0
		for _, x := range nums {
			sum += x
		}
		return cell.NewNumber(sum / float64(len(nums)))
	case 4: // MAX
		if len(nums) == 0 {
			return cell.NewNumber(0)
		}
		m := nums[0]
		for _, x := range nums[1:] {
			if x > m {
				m = x
			}
		}
		return cell.NewNumber(m)
	case 5: // MIN
		if len(nums) == 0 {
			return cell.NewNumber(0)
		}
		m := nums[0]
		for _, x := range nums[1:] {
			if x < m {
				m = x
			}
		}
		return cell.NewNumber(m)
	case 6: // PRODUCT
		if len(nums) == 0 {
			return cell.NewNumber(0)
		}
		p := 1.0
		for _, x := range nums {
			p *= x
		}
		return cell.NewNumber(p)
	case 7, 8: // STDEV.S / STDEV.P
		v, ec := varianceOf(nums, fn == 7)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		return cell.NewNumber(math.Sqrt(v))
	case 9: // SUM
		return sumNumbers(nums)
	case 10, 11: // VAR.S / VAR.P
		v, ec := varianceOf(nums, fn == 10)
		if ec != cell.ErrNone {
			return cell.NewError(ec)
		}
		return cell.NewNumber(v)
	case 12: // MEDIAN
		return medianOf(nums)
	case 13: // MODE.SNGL
		return modeSingleOf(nums)
	}
	return cell.NewError(cell.ErrValue)
}
