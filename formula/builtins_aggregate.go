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

// isNestedAggregateCell reports whether the cell's formula is a SUBTOTAL or
// AGGREGATE call, used by AGGREGATE options 0..3 to skip nested aggregates.
func (vm *VM) isNestedAggregateCell(coord cell.Coord) bool {
	if vm.meta == nil {
		return false
	}
	text, ok := vm.meta.FormulaText(coord)
	if !ok {
		return false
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
			goto done
		}
	}
done:
	return strings.HasPrefix(s, "SUBTOTAL(") || strings.HasPrefix(s, "AGGREGATE(")
}

// aggregateItems flattens the reference/array arguments of AGGREGATE,
// applying nested-aggregate and error filtering.
func (vm *VM) aggregateItems(args []Value, ignoreNested, ignoreErrors bool) ([]aggItem, *cell.CellValue) {
	var items []aggItem
	var firstErr *cell.CellValue
	add := func(c cell.CellValue, direct bool) bool {
		if c.Type == cell.TypeError {
			if ignoreErrors {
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
				for col := rect.C1; col <= rect.C2; col++ {
					coord := cell.MakeCoord(rect.Sheet, r, col)
					if ignoreNested && vm.isNestedAggregateCell(coord) {
						continue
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
	// AutoFilter/manual hidden-row metadata is not modeled yet, so options
	// 1/3/5/7 behave like their non-hidden counterparts for now.

	if fn >= 14 {
		if len(args) != 4 {
			return cell.NewError(cell.ErrValue)
		}
		items, errp := vm.aggregateItems(args[2:3], ignoreNested, ignoreErrors)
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

	items, errp := vm.aggregateItems(args[2:], ignoreNested, ignoreErrors)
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
