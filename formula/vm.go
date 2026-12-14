package formula

import (
	"fmt"
	"time"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/intern"
	"github.com/The-A-Suite/calc-go-engine/pkg/format"
)

// CellSource resolves cell values for reference operands.
type CellSource interface {
	CellAt(coord cell.Coord) cell.CellValue
}

// SheetResolver is implemented by sources that can map a sheet name to its
// index; INDIRECT uses it for sheet-qualified reference text.
type SheetResolver interface {
	SheetID(name string) (uint16, bool)
}

// NameBinding is a compiled defined-name body. Key identifies the binding
// (scope + name) for cycle detection.
type NameBinding struct {
	Key  string
	Prog *Program
}

// NameResolver resolves defined names visible from a sheet.
type NameResolver interface {
	ResolveName(sheet uint16, name string) (NameBinding, bool)
}

// Value is a runtime operand: either a scalar or a reference to a rectangle.
type Value struct {
	Val cell.CellValue
	Ref *RangeRect
}

// VM executes compiled bytecode against a CellSource.
type VM struct {
	in           *intern.Interner
	src          CellSource
	prog         *Program
	stack        []Value
	inputLocale  format.InputLocale
	dateSystem   cell.DateSystem
	names        NameResolver
	nameStack    map[string]bool
	nameDepth    int
	nameSheet    uint16
	hasNameSheet bool
	now          func() time.Time
	cur          cell.Coord
	hasCur       bool
}

// NewVM returns an execution context.
func NewVM(in *intern.Interner, src CellSource) *VM {
	return &VM{
		in:          in,
		src:         src,
		inputLocale: format.InputEN,
		dateSystem:  cell.Date1900,
		now:         time.Now,
	}
}

// SetDateSystem selects the workbook date epoch used by date functions and
// date formatting.
func (vm *VM) SetDateSystem(sys cell.DateSystem) { vm.dateSystem = sys }

// SetNames installs the defined-name resolver used by OpLoadName.
func (vm *VM) SetNames(nr NameResolver) { vm.names = nr }

// DateSystem reports the active workbook date epoch.
func (vm *VM) DateSystem() cell.DateSystem { return vm.dateSystem }

// formatSys maps the cell date system to pkg/format's equivalent.
func formatSys(sys cell.DateSystem) format.DateSystem {
	if sys == cell.Date1904 {
		return format.Date1904
	}
	return format.Date1900
}

// SetInputLocale configures the separators used by text-to-number parsing.
func (vm *VM) SetInputLocale(loc format.InputLocale) { vm.inputLocale = loc }

// SetClock injects a deterministic clock for TODAY and NOW.
func (vm *VM) SetClock(clock func() time.Time) {
	if clock != nil {
		vm.now = clock
	}
}

// SetCurrentCell records the cell a formula is being evaluated in, enabling
// zero-argument ROW/COLUMN and relative R1C1 references in INDIRECT.
func (vm *VM) SetCurrentCell(c cell.Coord) {
	vm.cur = c
	vm.hasCur = true
}

func (vm *VM) currentCell() (cell.Coord, bool) { return vm.cur, vm.hasCur }

func (vm *VM) resolve(id uint32) string { return vm.in.Get(id) }

func (vm *VM) push(v Value) { vm.stack = append(vm.stack, v) }

func (vm *VM) pop() Value {
	v := vm.stack[len(vm.stack)-1]
	vm.stack = vm.stack[:len(vm.stack)-1]
	return v
}

// scalar dereferences a reference to its top-left cell; scalars pass through.
func (vm *VM) scalar(v Value) cell.CellValue {
	if v.Ref == nil {
		return v.Val
	}
	return vm.src.CellAt(cell.MakeCoord(v.Ref.Sheet, v.Ref.R1, v.Ref.C1))
}

// eachCell invokes fn for every cell of a reference, or once for a scalar.
func (vm *VM) eachCell(v Value, fn func(cell.CellValue)) {
	if v.Ref == nil {
		fn(v.Val)
		return
	}
	for r := v.Ref.R1; r <= v.Ref.R2; r++ {
		for col := v.Ref.C1; col <= v.Ref.C2; col++ {
			fn(vm.src.CellAt(cell.MakeCoord(v.Ref.Sheet, r, col)))
		}
	}
}

func (vm *VM) constValue(k Const) cell.CellValue {
	switch k.Type {
	case cell.TypeNumber:
		return cell.NewNumber(k.Num)
	case cell.TypeBool:
		return cell.NewBool(k.Bool)
	case cell.TypeString:
		return cell.NewString(vm.in.Intern(k.Str))
	case cell.TypeError:
		return cell.NewError(k.Err)
	}
	return cell.NewEmpty()
}

// Run executes the program and returns the final scalar result.
func (vm *VM) Run(p *Program) (cell.CellValue, error) {
	vm.prog = p
	vm.stack = vm.stack[:0]
	if vm.nameStack != nil {
		clear(vm.nameStack)
	}
	vm.nameDepth = 0
	v, err := vm.exec(0, len(p.Code))
	if err != nil {
		return cell.CellValue{}, err
	}
	return vm.scalar(v), nil
}

// evalProgram runs a nested program (a defined-name body) while preserving the
// caller's program pointer.
func (vm *VM) evalProgram(p *Program) (Value, error) {
	saved := vm.prog
	vm.prog = p
	v, err := vm.exec(0, len(p.Code))
	vm.prog = saved
	return v, err
}

// nameLookupSheet is the sheet used to resolve an unqualified name: the
// enclosing name's scope during expansion, otherwise the current cell's sheet.
func (vm *VM) nameLookupSheet() uint16 {
	if vm.hasNameSheet {
		return vm.nameSheet
	}
	if c, ok := vm.currentCell(); ok {
		return c.Sheet()
	}
	return 0
}

// EvalThunk evaluates a compiled argument thunk on demand.
func (vm *VM) EvalThunk(t ArgThunk) (Value, error) {
	return vm.exec(t.Start, t.End)
}

// exec runs [start, end) and returns the single value it leaves, restoring the
// operand stack to its entry depth afterwards (so nested thunk evaluation can
// share the stack safely).
func (vm *VM) exec(start, end int) (Value, error) {
	base := len(vm.stack)
	p := vm.prog

	for ip := start; ip < end; ip++ {
		ins := p.Code[ip]
		switch ins.Op {
		case OpPushConst:
			vm.push(Value{Val: vm.constValue(p.Consts[ins.A])})

		case OpLoadCell:
			vm.push(Value{Val: vm.src.CellAt(p.Refs[ins.A])})

		case OpLoadRange:
			rect := p.Ranges[ins.A]
			vm.push(Value{Ref: &rect})

		case OpAdd, OpSub, OpMul, OpDiv, OpPow:
			b := vm.pop()
			a := vm.pop()
			av, bv := vm.scalar(a), vm.scalar(b)
			var res cell.CellValue
			switch ins.Op {
			case OpAdd:
				res = cell.Add(av, bv, vm.resolve)
			case OpSub:
				res = cell.Sub(av, bv, vm.resolve)
			case OpMul:
				res = cell.Mul(av, bv, vm.resolve)
			case OpDiv:
				res = cell.Div(av, bv, vm.resolve)
			case OpPow:
				res = cell.Pow(av, bv, vm.resolve)
			}
			vm.push(Value{Val: res})

		case OpConcat:
			b := vm.pop()
			a := vm.pop()
			s, ec := cell.ConcatStrings(vm.scalar(a), vm.scalar(b), vm.resolve)
			if ec != cell.ErrNone {
				vm.push(Value{Val: cell.NewError(ec)})
			} else {
				vm.push(Value{Val: cell.NewString(vm.in.Intern(s))})
			}

		case OpEq, OpNeq, OpLt, OpLte, OpGt, OpGte:
			b := vm.pop()
			a := vm.pop()
			cmp, errVal, hasErr := cell.Compare(vm.scalar(a), vm.scalar(b), vm.resolve)
			if hasErr {
				vm.push(Value{Val: errVal})
				continue
			}
			var res bool
			switch ins.Op {
			case OpEq:
				eq, ev, e := cell.Equal(vm.scalar(a), vm.scalar(b), vm.resolve)
				if e {
					vm.push(Value{Val: ev})
					continue
				}
				res = eq
			case OpNeq:
				eq, ev, e := cell.Equal(vm.scalar(a), vm.scalar(b), vm.resolve)
				if e {
					vm.push(Value{Val: ev})
					continue
				}
				res = !eq
			case OpLt:
				res = cmp < 0
			case OpLte:
				res = cmp <= 0
			case OpGt:
				res = cmp > 0
			case OpGte:
				res = cmp >= 0
			}
			vm.push(Value{Val: cell.NewBool(res)})

		case OpNegate:
			a := vm.pop()
			vm.push(Value{Val: cell.Negate(vm.scalar(a), vm.resolve)})

		case OpPercent:
			a := vm.pop()
			vm.push(Value{Val: cell.Percent(vm.scalar(a), vm.resolve)})

		case OpJump:
			ip = int(ins.A) - 1

		case OpCall:
			argc := int(ins.B)
			if argc > len(vm.stack)-base {
				return Value{}, fmt.Errorf("formula: stack underflow on call")
			}
			args := make([]Value, argc)
			copy(args, vm.stack[len(vm.stack)-argc:])
			vm.stack = vm.stack[:len(vm.stack)-argc]
			fn := builtinByID(uint16(ins.A))
			if fn == nil {
				return Value{}, fmt.Errorf("formula: invalid function id %d", ins.A)
			}
			vm.push(Value{Val: fn.Fn(vm, args)})

		case OpCallLazy:
			argc := int(ins.C)
			off := int(ins.B)
			if argc < 0 || off < 0 || off+argc > len(p.Thunks) {
				return Value{}, fmt.Errorf("formula: invalid thunk range")
			}
			fn := builtinByID(uint16(ins.A))
			if fn == nil || fn.LazyFn == nil {
				return Value{}, fmt.Errorf("formula: invalid lazy function id %d", ins.A)
			}
			res, err := fn.LazyFn(vm, p.Thunks[off:off+argc])
			if err != nil {
				return Value{}, err
			}
			vm.push(Value{Val: res})

		case OpCallRef:
			argc := int(ins.B)
			if argc > len(vm.stack)-base {
				return Value{}, fmt.Errorf("formula: stack underflow on call")
			}
			args := make([]Value, argc)
			copy(args, vm.stack[len(vm.stack)-argc:])
			vm.stack = vm.stack[:len(vm.stack)-argc]
			fn := builtinByID(uint16(ins.A))
			if fn == nil || fn.RefFn == nil {
				return Value{}, fmt.Errorf("formula: invalid reference function id %d", ins.A)
			}
			vm.push(fn.RefFn(vm, args))

		case OpLoadName:
			nr := p.Names[ins.A]
			sheet := vm.nameLookupSheet()
			if nr.Sheet >= 0 {
				sheet = uint16(nr.Sheet)
			}
			if vm.names == nil {
				vm.push(Value{Val: cell.NewError(cell.ErrName)})
				continue
			}
			b, ok := vm.names.ResolveName(sheet, nr.Name)
			if !ok {
				vm.push(Value{Val: cell.NewError(cell.ErrName)})
				continue
			}
			if vm.nameStack[b.Key] {
				vm.push(Value{Val: cell.NewError(cell.ErrName)})
				continue
			}
			if vm.nameDepth >= MaxNestingDepth {
				vm.push(Value{Val: cell.NewError(cell.ErrNum)})
				continue
			}
			if vm.nameStack == nil {
				vm.nameStack = make(map[string]bool)
			}
			vm.nameStack[b.Key] = true
			vm.nameDepth++
			savedSheet, savedHas := vm.nameSheet, vm.hasNameSheet
			vm.nameSheet, vm.hasNameSheet = sheet, true
			v, err := vm.evalProgram(b.Prog)
			vm.nameSheet, vm.hasNameSheet = savedSheet, savedHas
			delete(vm.nameStack, b.Key)
			vm.nameDepth--
			if err != nil {
				return Value{}, err
			}
			vm.push(v)

		case OpHalt:
			ip = end

		default:
			return Value{}, fmt.Errorf("formula: unknown opcode %d", ins.Op)
		}
	}

	if len(vm.stack) <= base {
		return Value{}, fmt.Errorf("formula: program produced no result")
	}
	top := vm.stack[len(vm.stack)-1]
	vm.stack = vm.stack[:base]
	return top, nil
}

// Evaluate parses, compiles and runs a formula in one call.
func Evaluate(formula string, sheet uint16, src CellSource, in *intern.Interner) (cell.CellValue, error) {
	n, err := Parse(formula, sheet)
	if err != nil {
		return cell.CellValue{}, err
	}
	p, err := Compile(n)
	if err != nil {
		return cell.CellValue{}, err
	}
	return NewVM(in, src).Run(p)
}
