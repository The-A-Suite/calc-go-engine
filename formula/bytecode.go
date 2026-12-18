package formula

import "github.com/The-A-Suite/calc-go-engine/cell"

// OpCode is a bytecode opcode.
type OpCode uint8

const (
	OpPushConst OpCode = iota // A = const index
	OpLoadCell                // A = ref index (push scalar cell value)
	OpLoadRange               // A = range index (push TypeReference)
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpPow
	OpConcat
	OpEq
	OpNeq
	OpLt
	OpLte
	OpGt
	OpGte
	OpNegate
	OpPercent
	OpJump          // A = absolute target instruction index
	OpCall          // A = function id, B = arg count
	OpCallLazy      // A = function id, B = thunk table offset, C = arg count
	OpCallRef       // A = function id, B = arg count (result may be a reference)
	OpLoadName      // A = name index (resolve a defined name)
	OpLoadStructRef // A = structured-ref index
	OpMakeArray     // A = rows, B = cols (pops rows*cols element values)
	OpIntersect     // implicit intersection (@)
	OpPushOmitted   // push TypeOmitted (omitted argument)
	OpEnterScope    // push a lexical scope frame (LET)
	OpLeaveScope    // pop the innermost lexical scope frame
	OpBindLocal     // A = local name index; pops a value into the current scope
	OpMakeLambda    // A = lambda definition index
	OpCallClosure   // A = arg count (callee is below the args on the stack)
	OpSpillRef      // A1# spill reference operator
	OpMakeUnion     // A = area count (pops references; pushes a multi-area reference)
	OpHalt
)

// LambdaParam is one LAMBDA parameter. Optional parameters are written in
// brackets and bind TypeOmitted when omitted at the call site.
type LambdaParam struct {
	Name     string
	Optional bool
}

// LambdaDef is a compiled LAMBDA body stored in a Program's lambda table.
type LambdaDef struct {
	Params []LambdaParam
	Body   *Program
}

// Instruction is a single bytecode operation.
type Instruction struct {
	Op OpCode
	A  uint32
	B  uint32
	C  uint32
}

// ArgThunk is a compiled argument range [Start, End) inside Program.Code, used
// by lazy functions to evaluate arguments on demand.
type ArgThunk struct {
	Start int
	End   int
}

// RangeRect is a normalized rectangular reference.
type RangeRect struct {
	Sheet  uint16
	R1, C1 uint32
	R2, C2 uint32
}

// Const is a literal constant. Strings are interned by the VM at load time so
// the compiler stays interner-free.
type Const struct {
	Type cell.ValueType
	Num  float64
	Bool bool
	Err  cell.ErrorCode
	Str  string
}

// NameRef is a compiled defined-name operand. Sheet is -1 for an unqualified
// name, otherwise the explicit sheet index.
type NameRef struct {
	Name  string
	Sheet int
}

// Program is compiled bytecode plus its constant/ref/range pools.
type Program struct {
	Code       []Instruction
	Consts     []Const
	Refs       []cell.Coord
	Ranges     []RangeRect
	Thunks     []ArgThunk
	Names      []NameRef
	StructRefs []StructRef
	Locals     []string
	Lambdas    []LambdaDef
	// Volatile marks programs that call volatile or dynamic-reference
	// functions (RAND, NOW, OFFSET, INDIRECT, ...). Incremental recalculation
	// treats any workbook containing volatile programs as full-recalc only.
	Volatile bool
}
