package formula

import (
	"math"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// lazyScalar evaluates a thunk on demand and dereferences it to a scalar.
func (vm *VM) lazyScalar(t ArgThunk) (cell.CellValue, error) {
	v, err := vm.EvalThunk(t)
	if err != nil {
		return cell.CellValue{}, err
	}
	return vm.scalar(v), nil
}

func builtinIF(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	cond, err := vm.lazyScalar(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if cond.Type == cell.TypeError {
		return cond, nil
	}
	b, ec := cell.ToBool(cond, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec), nil
	}
	if b {
		return vm.lazyScalar(th[1])
	}
	if len(th) >= 3 {
		return vm.lazyScalar(th[2])
	}
	return cell.NewBool(false), nil
}

func builtinIFS(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	if len(th)%2 != 0 {
		return cell.NewError(cell.ErrValue), nil
	}
	for i := 0; i < len(th); i += 2 {
		cond, err := vm.lazyScalar(th[i])
		if err != nil {
			return cell.CellValue{}, err
		}
		if cond.Type == cell.TypeError {
			return cond, nil
		}
		b, ec := cell.ToBool(cond, vm.resolve)
		if ec != cell.ErrNone {
			return cell.NewError(ec), nil
		}
		if b {
			return vm.lazyScalar(th[i+1])
		}
	}
	return cell.NewError(cell.ErrNA), nil
}

func builtinIFError(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	v, err := vm.lazyScalar(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if v.Type != cell.TypeError {
		return v, nil
	}
	return vm.lazyScalar(th[1])
}

func builtinIFNA(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	v, err := vm.lazyScalar(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if v.Type != cell.TypeError || v.Err != cell.ErrNA {
		return v, nil
	}
	return vm.lazyScalar(th[1])
}

func builtinChoose(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	iv, err := vm.lazyScalar(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if iv.Type == cell.TypeError {
		return iv, nil
	}
	n, ec := cell.ToNumber(iv, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec), nil
	}
	idx := int(math.Trunc(n))
	if idx < 1 || idx >= len(th) {
		return cell.NewError(cell.ErrValue), nil
	}
	return vm.lazyScalar(th[idx])
}

func builtinSwitch(vm *VM, th []ArgThunk) (cell.CellValue, error) {
	expr, err := vm.lazyScalar(th[0])
	if err != nil {
		return cell.CellValue{}, err
	}
	if expr.Type == cell.TypeError {
		return expr, nil
	}
	i := 1
	for ; i+1 < len(th); i += 2 {
		cv, err := vm.lazyScalar(th[i])
		if err != nil {
			return cell.CellValue{}, err
		}
		eq, ev, hasErr := cell.Equal(expr, cv, vm.resolve)
		if hasErr {
			return ev, nil
		}
		if eq {
			return vm.lazyScalar(th[i+1])
		}
	}
	if i < len(th) {
		return vm.lazyScalar(th[i])
	}
	return cell.NewError(cell.ErrNA), nil
}
