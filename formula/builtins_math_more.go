package formula

import (
	"math"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// builtinProduct implements PRODUCT(number1, ...). Unlike SUM it multiplies,
// so an empty argument list returns 0 (Excel's behavior) rather than 1.
func builtinProduct(vm *VM, args []Value) cell.CellValue {
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	if len(r.nums) == 0 {
		return cell.NewNumber(0)
	}
	product := 1.0
	for _, x := range r.nums {
		product *= x
	}
	return cell.NewNumber(product)
}

// rectCells materializes an argument as a row-major rectangle. A scalar is a
// 1x1 rectangle so shape checks stay uniform.
func (vm *VM) rectCells(v Value) (rows, cols int, vals []cell.CellValue) {
	if v.Ref == nil {
		if v.Val.Type == cell.TypeArray {
			if arr := vm.arrayOf(v.Val); arr != nil {
				return arr.Rows, arr.Cols, arr.Data
			}
			return 1, 1, []cell.CellValue{cell.NewError(cell.ErrValue)}
		}
		return 1, 1, []cell.CellValue{v.Val}
	}
	rect := *v.Ref
	rows = int(rect.R2-rect.R1) + 1
	cols = int(rect.C2-rect.C1) + 1
	vals = make([]cell.CellValue, 0, rows*cols)
	for r := rect.R1; r <= rect.R2; r++ {
		for c := rect.C1; c <= rect.C2; c++ {
			vals = append(vals, vm.src.CellAt(cell.MakeCoord(rect.Sheet, r, c)))
		}
	}
	return rows, cols, vals
}

// builtinSumProduct implements SUMPRODUCT(array1, ...). Every argument must
// have the same dimensions; non-numeric entries inside references count as 0
// and errors propagate.
func builtinSumProduct(vm *VM, args []Value) cell.CellValue {
	rows, cols, vals := vm.rectCells(args[0])
	acc := make([]float64, len(vals))
	direct := args[0].Ref == nil && !vm.isArrayValue(args[0].Val)
	for i, c := range vals {
		f, ev := sumProductOperand(c, direct, vm.resolve)
		if ev != nil {
			return *ev
		}
		acc[i] = f
	}
	for _, arg := range args[1:] {
		r2, c2, v2 := vm.rectCells(arg)
		if r2 != rows || c2 != cols {
			return cell.NewError(cell.ErrValue)
		}
		direct := arg.Ref == nil && !vm.isArrayValue(arg.Val)
		for i, c := range v2 {
			f, ev := sumProductOperand(c, direct, vm.resolve)
			if ev != nil {
				return *ev
			}
			acc[i] *= f
		}
	}
	sum := 0.0
	for _, x := range acc {
		sum += x
	}
	return cell.NewNumber(sum)
}

// sumProductOperand maps one array entry to a factor. Direct scalar arguments
// are coerced with the normal arithmetic rules; entries read from a reference
// follow SUMPRODUCT's array rules (text and blanks are zero, logicals are 1/0).
func sumProductOperand(c cell.CellValue, direct bool, res cell.StringResolver) (float64, *cell.CellValue) {
	if direct {
		f, ec := cell.ToNumber(c, res)
		if ec != cell.ErrNone {
			e := cell.NewError(ec)
			return 0, &e
		}
		return f, nil
	}
	switch c.Type {
	case cell.TypeError:
		e := c
		return 0, &e
	case cell.TypeNumber:
		return c.Num, nil
	case cell.TypeBool:
		if c.Bool {
			return 1, nil
		}
		return 0, nil
	}
	return 0, nil
}

func builtinPi(vm *VM, args []Value) cell.CellValue {
	return cell.NewNumber(math.Pi)
}

const (
	maxInt64Value = int64(^uint64(0) >> 1)
	maxInt64Float = float64(1 << 63)
)

// integerArgs collects non-negative integer operands (truncated), rejecting
// negatives and values outside int64.
func integerArgs(vm *VM, args []Value) ([]int64, *cell.CellValue) {
	nums, errp := vm.statNumbers(args)
	if errp != nil {
		return nil, errp
	}
	out := make([]int64, 0, len(nums))
	for _, f := range nums {
		if f < 0 || f >= maxInt64Float {
			e := cell.NewError(cell.ErrNum)
			return nil, &e
		}
		out = append(out, int64(math.Trunc(f)))
	}
	return out, nil
}

func gcdInt(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func builtinGcd(vm *VM, args []Value) cell.CellValue {
	vals, errp := integerArgs(vm, args)
	if errp != nil {
		return *errp
	}
	g := int64(0)
	for _, v := range vals {
		g = gcdInt(g, v)
	}
	return cell.NewNumber(float64(g))
}

func builtinLcm(vm *VM, args []Value) cell.CellValue {
	vals, errp := integerArgs(vm, args)
	if errp != nil {
		return *errp
	}
	l := int64(1)
	for _, v := range vals {
		if v == 0 || l == 0 {
			l = 0
			continue
		}
		g := gcdInt(l, v)
		l /= g
		if l > maxInt64Value/v {
			return cell.NewError(cell.ErrNum)
		}
		l *= v
	}
	return cell.NewNumber(float64(l))
}

func builtinFact(vm *VM, args []Value) cell.CellValue {
	f, errv := vm.numOf(args[0])
	if errv != nil {
		return *errv
	}
	n := math.Trunc(f)
	if n < 0 || n > 170 {
		return cell.NewError(cell.ErrNum)
	}
	result := 1.0
	for i := 2.0; i <= n; i++ {
		result *= i
	}
	return cell.NewNumber(result)
}

// builtinSubtotal implements SUBTOTAL(function_num, ref1, ...). Nesting is not
// tracked, so a SUBTOTAL range that contains other SUBTOTAL cells is summed
// like any other value.
func builtinSubtotal(vm *VM, args []Value) cell.CellValue {
	fn, errv := vm.intArg(args[0])
	if errv != nil {
		return *errv
	}
	if fn >= 101 && fn <= 111 {
		fn -= 100
	}
	var impl func(*VM, []Value) cell.CellValue
	switch fn {
	case 1:
		impl = builtinAverage
	case 2:
		impl = builtinCount
	case 3:
		impl = builtinCountA
	case 4:
		impl = builtinMax
	case 5:
		impl = builtinMin
	case 6:
		impl = builtinProduct
	case 7:
		impl = builtinStdevS
	case 8:
		impl = builtinStdevP
	case 9:
		impl = builtinSum
	case 10:
		impl = builtinVarS
	case 11:
		impl = builtinVarP
	default:
		return cell.NewError(cell.ErrValue)
	}
	return impl(vm, args[1:])
}
