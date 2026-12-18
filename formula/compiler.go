package formula

import (
	"fmt"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

type compiler struct {
	prog     *Program
	callable func(string) bool
	locals   []map[string]bool
	tail     bool
	volatile bool
}

// volatileBuiltins are functions whose results can change across calculation
// waves (or whose reference targets are discovered dynamically).
var volatileBuiltins = map[string]bool{
	"RAND": true, "RANDBETWEEN": true, "RANDARRAY": true,
	"NOW": true, "TODAY": true, "OFFSET": true, "INDIRECT": true,
}

// Compile lowers an AST into bytecode, validating built-in arity at compile
// time. Calls to non-built-in names are rejected unless the name is bound by a
// LET/LAMBDA scope; use CompileWithNames to permit defined-name calls.
func Compile(n Node) (*Program, error) {
	return CompileWithNames(n, nil)
}

// CompileWithNames lowers an AST into bytecode. callable reports whether an
// otherwise unknown function name may be a lambda-valued defined name.
func CompileWithNames(n Node, callable func(string) bool) (*Program, error) {
	c := &compiler{prog: &Program{}, callable: callable}
	if err := c.compile(n); err != nil {
		return nil, err
	}
	c.prog.Code = append(c.prog.Code, Instruction{Op: OpHalt})
	c.prog.Volatile = c.volatile
	return c.prog, nil
}

func (c *compiler) emit(op OpCode, a, b uint32) {
	c.prog.Code = append(c.prog.Code, Instruction{Op: op, A: a, B: b})
}

func (c *compiler) emitConst(k Const) {
	c.prog.Consts = append(c.prog.Consts, k)
	c.emit(OpPushConst, uint32(len(c.prog.Consts)-1), 0)
}

func (c *compiler) pushLocals(names ...string) {
	frame := make(map[string]bool, len(names))
	for _, n := range names {
		frame[strings.ToUpper(n)] = true
	}
	c.locals = append(c.locals, frame)
}

func (c *compiler) popLocals() {
	if len(c.locals) > 0 {
		c.locals = c.locals[:len(c.locals)-1]
	}
}

func (c *compiler) addLocal(name string) {
	if len(c.locals) == 0 {
		c.locals = append(c.locals, map[string]bool{})
	}
	c.locals[len(c.locals)-1][strings.ToUpper(name)] = true
}

// isLocalCallable reports whether name is bound by an enclosing LET/LAMBDA.
func (c *compiler) isLocalCallable(name string) bool {
	upper := strings.ToUpper(name)
	for i := len(c.locals) - 1; i >= 0; i-- {
		if c.locals[i][upper] {
			return true
		}
	}
	return false
}

// visibleLocals returns a flattened copy of the enclosing lexical names.
func (c *compiler) visibleLocals() []string {
	seen := make(map[string]bool)
	var out []string
	for _, frame := range c.locals {
		for n := range frame {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

func (c *compiler) emitLoadName(name string) {
	c.prog.Names = append(c.prog.Names, NameRef{Name: strings.ToUpper(name), Sheet: -1})
	c.emit(OpLoadName, uint32(len(c.prog.Names)-1), 0)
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
		var r1, r2, col1, col2 uint32
		switch {
		case v.WholeColumn:
			r1, r2 = 0, cell.MaxRows-1
			col1, col2 = v.From.Col(), v.To.Col()
			if col1 > col2 {
				col1, col2 = col2, col1
			}
		case v.WholeRow:
			r1, r2 = v.From.Row(), v.To.Row()
			if r1 > r2 {
				r1, r2 = r2, r1
			}
			col1, col2 = 0, cell.MaxCols-1
		default:
			r1, r2 = v.From.Row(), v.To.Row()
			if r1 > r2 {
				r1, r2 = r2, r1
			}
			col1, col2 = v.From.Col(), v.To.Col()
			if col1 > col2 {
				col1, col2 = col2, col1
			}
		}
		c.prog.Ranges = append(c.prog.Ranges, RangeRect{
			Sheet: v.From.Sheet(),
			R1:    r1, C1: col1,
			R2: r2, C2: col2,
		})
		c.emit(OpLoadRange, uint32(len(c.prog.Ranges)-1), 0)
	case *UnionNode:
		for _, area := range v.Areas {
			if err := c.compileRefArg(area); err != nil {
				return err
			}
		}
		c.emit(OpMakeUnion, uint32(len(v.Areas)), 0)
	case *NameNode:
		c.prog.Names = append(c.prog.Names, NameRef{Name: strings.ToUpper(v.Name), Sheet: v.Sheet})
		c.emit(OpLoadName, uint32(len(c.prog.Names)-1), 0)
	case *StructRefNode:
		c.prog.StructRefs = append(c.prog.StructRefs, StructRef{
			Table:   v.Table,
			Column:  v.Column,
			Column2: v.Column2,
			Item:    v.Item,
		})
		c.emit(OpLoadStructRef, uint32(len(c.prog.StructRefs)-1), 0)
	case *ArrayNode:
		for _, elem := range v.Elems {
			if err := c.compile(elem); err != nil {
				return err
			}
		}
		c.emit(OpMakeArray, uint32(v.Rows), uint32(v.Cols))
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
	case *ImplicitNode:
		if err := c.compile(v.X); err != nil {
			return err
		}
		c.emit(OpIntersect, 0, 0)
	case *OmittedNode:
		c.emit(OpPushOmitted, 0, 0)
	case *SpillNode:
		// A bare reference keeps its coordinates so the VM can resolve the
		// spill rectangle from the workbook source.
		if ref, ok := v.X.(*RefNode); ok {
			if err := c.compileRefArg(ref); err != nil {
				return err
			}
		} else if err := c.compile(v.X); err != nil {
			return err
		}
		c.emit(OpSpillRef, 0, 0)
	case *InvokeNode:
		if err := c.compile(v.Fn); err != nil {
			return err
		}
		for _, arg := range v.Args {
			if err := c.compile(arg); err != nil {
				return err
			}
		}
		c.emit(OpCallClosure, uint32(len(v.Args)), boolFlag(c.tail))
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
		return c.compileCall(v)
	default:
		return fmt.Errorf("formula: unsupported AST node %T", n)
	}
	return nil
}

func (c *compiler) compileCall(v *CallNode) error {
	switch v.Name {
	case "LET":
		return c.compileLet(v)
	case "LAMBDA":
		return c.compileLambda(v)
	}
	id, fn, ok := LookupBuiltin(v.Name)
	if !ok {
		if c.isLocalCallable(v.Name) || (c.callable != nil && c.callable(v.Name)) {
			c.emitLoadName(v.Name)
			for _, arg := range v.Args {
				if err := c.compile(arg); err != nil {
					return err
				}
			}
			c.emit(OpCallClosure, uint32(len(v.Args)), boolFlag(c.tail))
			return nil
		}
		return fmt.Errorf("formula: unknown function %q", v.Name)
	}
	if len(v.Args) < fn.MinArgs || (fn.MaxArgs >= 0 && len(v.Args) > fn.MaxArgs) {
		return fmt.Errorf("formula: %s expects %d..%d args, got %d",
			fn.Name, fn.MinArgs, fn.MaxArgs, len(v.Args))
	}
	if volatileBuiltins[fn.Name] {
		c.volatile = true
	}
	if fn.Lazy {
		return c.compileLazyCall(uint16(id), v.Name, v.Args)
	}
	for i, arg := range v.Args {
		if (i == 0 && fn.RefArg0) || (i == 1 && fn.RefArg1) {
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
	return nil
}

// compileLet lowers LET(name1, value1, ..., body). Bindings evaluate
// sequentially into a fresh lexical scope; duplicate names shadow earlier ones.
func (c *compiler) compileLet(v *CallNode) error {
	if len(v.Args) < 3 || len(v.Args)%2 == 0 {
		return fmt.Errorf("formula: LET expects name/value pairs followed by a body")
	}
	c.emit(OpEnterScope, 0, 0)
	c.pushLocals()
	tail := c.tail
	for i := 0; i < len(v.Args)-1; i += 2 {
		nameNode, ok := v.Args[i].(*NameNode)
		if !ok || nameNode.Sheet >= 0 {
			return fmt.Errorf("formula: LET binding name must be an identifier")
		}
		c.addLocal(nameNode.Name)
		c.tail = false
		if err := c.compile(v.Args[i+1]); err != nil {
			return err
		}
		c.tail = tail
		c.prog.Locals = append(c.prog.Locals, strings.ToUpper(nameNode.Name))
		c.emit(OpBindLocal, uint32(len(c.prog.Locals)-1), 0)
	}
	c.tail = tail
	if err := c.compile(v.Args[len(v.Args)-1]); err != nil {
		return err
	}
	c.emit(OpLeaveScope, 0, 0)
	c.popLocals()
	return nil
}

// compileLambda lowers LAMBDA(p1, [p2], body) into a closure definition and an
// OpMakeLambda instruction.
func (c *compiler) compileLambda(v *CallNode) error {
	if len(v.Args) < 1 {
		return fmt.Errorf("formula: LAMBDA requires a body")
	}
	params := make([]LambdaParam, 0, len(v.Args)-1)
	seen := make(map[string]bool)
	for _, arg := range v.Args[:len(v.Args)-1] {
		var name string
		optional := false
		switch p := arg.(type) {
		case *NameNode:
			if p.Sheet >= 0 {
				return fmt.Errorf("formula: invalid LAMBDA parameter")
			}
			name = strings.ToUpper(p.Name)
		case *OptionalParamNode:
			name = strings.ToUpper(p.Name)
			optional = true
		default:
			return fmt.Errorf("formula: LAMBDA parameters must be identifiers")
		}
		if name == "" || seen[name] {
			return fmt.Errorf("formula: duplicate or empty LAMBDA parameter %q", name)
		}
		seen[name] = true
		params = append(params, LambdaParam{Name: name, Optional: optional})
	}

	sub := &compiler{prog: &Program{}, callable: c.callable}
	// Capture the enclosing lexical scope for compile-time call checks, then
	// add the parameters; the runtime scope is captured when the closure is
	// created.
	for _, n := range c.visibleLocals() {
		if len(sub.locals) == 0 {
			sub.locals = append(sub.locals, map[string]bool{})
		}
		sub.locals[0][n] = true
	}
	paramNames := make([]string, len(params))
	for i, p := range params {
		paramNames[i] = p.Name
	}
	sub.pushLocals(paramNames...)
	sub.tail = true
	if err := sub.compile(v.Args[len(v.Args)-1]); err != nil {
		return err
	}
	sub.prog.Code = append(sub.prog.Code, Instruction{Op: OpHalt})
	sub.prog.Volatile = sub.volatile
	if sub.prog.Volatile {
		c.volatile = true
	}
	c.prog.Lambdas = append(c.prog.Lambdas, LambdaDef{Params: params, Body: sub.prog})
	c.emit(OpMakeLambda, uint32(len(c.prog.Lambdas)-1), 0)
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
func (c *compiler) compileLazyCall(id uint16, name string, args []Node) error {
	jumpAt := len(c.prog.Code)
	c.prog.Code = append(c.prog.Code, Instruction{Op: OpJump})

	offset := len(c.prog.Thunks)
	for range args {
		c.prog.Thunks = append(c.prog.Thunks, ArgThunk{})
	}
	outerTail := c.tail
	for i, arg := range args {
		c.tail = outerTail && lazyArgInTailPosition(name, i, len(args))
		start := len(c.prog.Code)
		if err := c.compile(arg); err != nil {
			c.tail = outerTail
			return err
		}
		c.prog.Thunks[offset+i] = ArgThunk{Start: start, End: len(c.prog.Code)}
	}
	c.tail = outerTail

	c.prog.Code[jumpAt].A = uint32(len(c.prog.Code))
	c.prog.Code = append(c.prog.Code, Instruction{
		Op: OpCallLazy,
		A:  uint32(id),
		B:  uint32(offset),
		C:  uint32(len(args)),
	})
	return nil
}

func boolFlag(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// lazyArgInTailPosition reports whether argument i of a lazy function is
// evaluated in tail position relative to the enclosing lambda body.
func lazyArgInTailPosition(name string, i, n int) bool {
	switch name {
	case "IF":
		return i == 1 || i == 2
	case "IFS":
		return i%2 == 1
	case "SWITCH":
		if i < 2 {
			return false
		}
		return i%2 == 0 || i == n-1
	case "CHOOSE":
		return i >= 1
	case "IFERROR", "IFNA":
		return i == 0 || i == 1
	}
	return false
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
