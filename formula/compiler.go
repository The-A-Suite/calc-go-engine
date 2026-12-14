package formula

import (
	"fmt"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

type compiler struct {
	prog *Program
}

// Compile lowers an AST into bytecode, validating built-in arity at compile
// time (dynamic LAMBDA arity is a runtime concern, handled later).
func Compile(n Node) (*Program, error) {
	c := &compiler{prog: &Program{}}
	if err := c.compile(n); err != nil {
		return nil, err
	}
	c.prog.Code = append(c.prog.Code, Instruction{Op: OpHalt})
	return c.prog, nil
}

func (c *compiler) emit(op OpCode, a, b uint32) {
	c.prog.Code = append(c.prog.Code, Instruction{Op: op, A: a, B: b})
}

func (c *compiler) emitConst(k Const) {
	c.prog.Consts = append(c.prog.Consts, k)
	c.emit(OpPushConst, uint32(len(c.prog.Consts)-1), 0)
}

func (c *compiler) compile(n Node) error {
	switch v := n.(type) {
	case *NumberNode:
		c.emitConst(Const{Type: cell.TypeNumber, Num: v.Value})
	case *StringNode:
		c.emitConst(Const{Type: cell.TypeString, Str: v.Value})
	case *BoolNode:
		c.emitConst(Const{Type: cell.TypeBool, Bool: v.Value})
	case *ErrorNode:
		c.emitConst(Const{Type: cell.TypeError, Err: v.Err})
	case *RefNode:
		c.prog.Refs = append(c.prog.Refs, v.Coord)
		c.emit(OpLoadCell, uint32(len(c.prog.Refs)-1), 0)
	case *RangeNode:
		if v.From.Sheet() != v.To.Sheet() {
			return fmt.Errorf("formula: 3D range across sheets is not supported in v1")
		}
		r1, r2 := v.From.Row(), v.To.Row()
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		col1, col2 := v.From.Col(), v.To.Col()
		if col1 > col2 {
			col1, col2 = col2, col1
		}
		c.prog.Ranges = append(c.prog.Ranges, RangeRect{
			Sheet: v.From.Sheet(),
			R1:    r1, C1: col1,
			R2: r2, C2: col2,
		})
		c.emit(OpLoadRange, uint32(len(c.prog.Ranges)-1), 0)
	case *NameNode:
		c.prog.Names = append(c.prog.Names, NameRef{Name: v.Name, Sheet: v.Sheet})
		c.emit(OpLoadName, uint32(len(c.prog.Names)-1), 0)
	case *UnaryNode:
		if err := c.compile(v.X); err != nil {
			return err
		}
		if v.Op == TokMinus {
			c.emit(OpNegate, 0, 0)
		}
	case *PercentNode:
		if err := c.compile(v.X); err != nil {
			return err
		}
		c.emit(OpPercent, 0, 0)
	case *BinaryNode:
		if err := c.compile(v.L); err != nil {
			return err
		}
		if err := c.compile(v.R); err != nil {
			return err
		}
		op, ok := binaryOpcode(v.Op)
		if !ok {
			return fmt.Errorf("formula: unsupported binary operator")
		}
		c.emit(op, 0, 0)
	case *CallNode:
		id, fn, ok := LookupBuiltin(v.Name)
		if !ok {
			return fmt.Errorf("formula: unknown function %q", v.Name)
		}
		if len(v.Args) < fn.MinArgs || (fn.MaxArgs >= 0 && len(v.Args) > fn.MaxArgs) {
			return fmt.Errorf("formula: %s expects %d..%d args, got %d",
				fn.Name, fn.MinArgs, fn.MaxArgs, len(v.Args))
		}
		if fn.Lazy {
			return c.compileLazyCall(uint16(id), v.Args)
		}
		for i, arg := range v.Args {
			if i == 0 && fn.RefArg0 {
				if err := c.compileRefArg(arg); err != nil {
					return err
				}
				continue
			}
			if err := c.compile(arg); err != nil {
				return err
			}
		}
		if fn.RefFn != nil {
			c.emit(OpCallRef, uint32(id), uint32(len(v.Args)))
		} else {
			c.emit(OpCall, uint32(id), uint32(len(v.Args)))
		}
	default:
		return fmt.Errorf("formula: unsupported AST node %T", n)
	}
	return nil
}

// compileRefArg compiles a function's reference argument. A bare cell
// reference stays a reference (as a 1x1 range) so the built-in can inspect its
// coordinates; every other node compiles to a value as usual.
func (c *compiler) compileRefArg(n Node) error {
	if ref, ok := n.(*RefNode); ok {
		c.prog.Ranges = append(c.prog.Ranges, RangeRect{
			Sheet: ref.Coord.Sheet(),
			R1:    ref.Coord.Row(), C1: ref.Coord.Col(),
			R2: ref.Coord.Row(), C2: ref.Coord.Col(),
		})
		c.emit(OpLoadRange, uint32(len(c.prog.Ranges)-1), 0)
		return nil
	}
	return c.compile(n)
}

// compileLazyCall emits a jump over the argument thunk code, compiles each
// argument into its own [Start,End) range, then emits OpCallLazy. Thunk slots
// are reserved up front so the call's thunks stay contiguous even when an
// argument itself contains a nested lazy call.
func (c *compiler) compileLazyCall(id uint16, args []Node) error {
	jumpAt := len(c.prog.Code)
	c.prog.Code = append(c.prog.Code, Instruction{Op: OpJump})

	offset := len(c.prog.Thunks)
	for range args {
		c.prog.Thunks = append(c.prog.Thunks, ArgThunk{})
	}
	for i, arg := range args {
		start := len(c.prog.Code)
		if err := c.compile(arg); err != nil {
			return err
		}
		c.prog.Thunks[offset+i] = ArgThunk{Start: start, End: len(c.prog.Code)}
	}

	c.prog.Code[jumpAt].A = uint32(len(c.prog.Code))
	c.prog.Code = append(c.prog.Code, Instruction{
		Op: OpCallLazy,
		A:  uint32(id),
		B:  uint32(offset),
		C:  uint32(len(args)),
	})
	return nil
}

func binaryOpcode(k TokenKind) (OpCode, bool) {
	switch k {
	case TokPlus:
		return OpAdd, true
	case TokMinus:
		return OpSub, true
	case TokStar:
		return OpMul, true
	case TokSlash:
		return OpDiv, true
	case TokCaret:
		return OpPow, true
	case TokAmp:
		return OpConcat, true
	case TokEq:
		return OpEq, true
	case TokNeq:
		return OpNeq, true
	case TokLt:
		return OpLt, true
	case TokLte:
		return OpLte, true
	case TokGt:
		return OpGt, true
	case TokGte:
		return OpGte, true
	}
	return 0, false
}
