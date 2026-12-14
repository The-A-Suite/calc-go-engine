package formula

import (
	"math"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// Builtin is a native function implementation. Exactly one of Fn (eager),
// RefFn (returns a reference) or LazyFn (thunk-based) is set.
type Builtin struct {
	Name    string
	MinArgs int
	MaxArgs int // -1 = variadic
	Lazy    bool
	// RefArg0 keeps a bare cell reference in argument 0 as a reference rather
	// than collapsing it to its value, so functions such as ROW can inspect
	// the coordinates.
	RefArg0 bool
	Fn      func(*VM, []Value) cell.CellValue
	RefFn   func(*VM, []Value) Value
	LazyFn  func(*VM, []ArgThunk) (cell.CellValue, error)
}

var (
	funcTable []Builtin
	funcIndex map[string]uint16
)

func init() {
	// Aggregates.
	register("ABS", 1, 1, builtinAbs)
	register("AVERAGE", 1, -1, builtinAverage)
	register("COUNT", 1, -1, builtinCount)
	register("COUNTA", 1, -1, builtinCountA)
	register("COUNTIF", 2, 2, builtinCountIf)
	register("COUNTIFS", 2, -1, builtinCountIfs)
	register("SUMIF", 2, 3, builtinSumIf)
	register("SUMIFS", 3, -1, builtinSumIfs)
	register("AVERAGEIF", 2, 3, builtinAverageIf)
	register("AVERAGEIFS", 3, -1, builtinAverageIfs)
	register("MAX", 1, -1, builtinMax)
	register("MIN", 1, -1, builtinMin)
	register("SUM", 1, -1, builtinSum)
	register("PRODUCT", 0, -1, builtinProduct)
	register("SUMPRODUCT", 1, -1, builtinSumProduct)
	register("SUBTOTAL", 2, -1, builtinSubtotal)

	// Statistics.
	register("MEDIAN", 1, -1, builtinMedian)
	register("MODE.SNGL", 1, -1, builtinModeSingle)
	register("STDEV.S", 1, -1, builtinStdevS)
	register("STDEV.P", 1, -1, builtinStdevP)
	register("VAR.S", 1, -1, builtinVarS)
	register("VAR.P", 1, -1, builtinVarP)
	register("LARGE", 2, 2, builtinLarge)
	register("SMALL", 2, 2, builtinSmall)
	register("RANK.EQ", 2, 3, builtinRankEq)
	register("PERCENTILE.INC", 2, 2, builtinPercentileInc)
	register("QUARTILE.INC", 2, 2, builtinQuartileInc)

	// Text.
	register("LEN", 1, 1, builtinLen)
	register("LEFT", 2, 2, builtinLeft)
	register("RIGHT", 2, 2, builtinRight)
	register("MID", 3, 3, builtinMid)
	register("FIND", 2, 3, builtinFind)
	register("SEARCH", 2, 3, builtinSearch)
	register("SUBSTITUTE", 3, 4, builtinSubstitute)
	register("PROPER", 1, 1, builtinProper)
	register("REPT", 2, 2, builtinRept)
	register("EXACT", 2, 2, builtinExact)
	register("CHAR", 1, 1, builtinChar)
	register("CODE", 1, 1, builtinCode)
	register("TRIM", 1, 1, builtinTrim)
	register("UPPER", 1, 1, builtinUpper)
	register("LOWER", 1, 1, builtinLower)
	register("CONCAT", 1, -1, builtinConcat)
	register("CONCATENATE", 1, -1, builtinConcat)
	register("REPLACE", 4, 4, builtinReplace)
	register("TEXT", 2, 2, builtinText)
	register("TEXTJOIN", 3, -1, builtinTextJoin)
	register("VALUE", 1, 1, builtinValue)
	register("NUMBERVALUE", 1, 3, builtinNumberValue)

	// Logical / information.
	register("AND", 1, -1, builtinAnd)
	register("OR", 1, -1, builtinOr)
	register("XOR", 1, -1, builtinXor)
	register("NOT", 1, 1, builtinNot)
	register("TRUE", 0, 0, builtinTrue)
	register("FALSE", 0, 0, builtinFalse)
	register("ISBLANK", 1, 1, builtinIsBlank)
	register("ISNUMBER", 1, 1, builtinIsNumber)
	register("ISTEXT", 1, 1, builtinIsText)
	register("ISLOGICAL", 1, 1, builtinIsLogical)
	register("ISERROR", 1, 1, builtinIsError)
	register("ISERR", 1, 1, builtinIsErr)
	register("ISNA", 1, 1, builtinIsNA)
	register("ISEVEN", 1, 1, builtinIsEven)
	register("ISODD", 1, 1, builtinIsOdd)
	register("N", 1, 1, builtinN)
	register("NA", 0, 0, builtinNA)
	register("TYPE", 1, 1, builtinType)
	register("ERROR.TYPE", 1, 1, builtinErrorType)

	// Math.
	register("ROUND", 2, 2, builtinRound)
	register("ROUNDUP", 2, 2, builtinRoundUp)
	register("ROUNDDOWN", 2, 2, builtinRoundDown)
	register("TRUNC", 1, 2, builtinTrunc)
	register("INT", 1, 1, builtinInt)
	register("MOD", 2, 2, builtinMod)
	register("POWER", 2, 2, builtinPower)
	register("SQRT", 1, 1, builtinSqrt)
	register("SIGN", 1, 1, builtinSign)
	register("EXP", 1, 1, builtinExp)
	register("LN", 1, 1, builtinLn)
	register("LOG", 1, 2, builtinLog)
	register("LOG10", 1, 1, builtinLog10)
	register("CEILING", 2, 2, builtinCeiling)
	register("CEILING.MATH", 1, 3, builtinCeilingMath)
	register("FLOOR", 2, 2, builtinFloor)
	register("FLOOR.MATH", 1, 3, builtinFloorMath)
	register("MROUND", 2, 2, builtinMRound)
	register("PI", 0, 0, builtinPi)
	register("GCD", 1, -1, builtinGcd)
	register("LCM", 1, -1, builtinLcm)
	register("FACT", 1, 1, builtinFact)

	// Date & time.
	register("DATE", 3, 3, builtinDate)
	register("YEAR", 1, 1, builtinYear)
	register("MONTH", 1, 1, builtinMonth)
	register("DAY", 1, 1, builtinDay)
	register("WEEKDAY", 1, 2, builtinWeekday)
	register("EDATE", 2, 2, builtinEdate)
	register("EOMONTH", 2, 2, builtinEomonth)
	register("DAYS", 2, 2, builtinDays)
	register("NETWORKDAYS", 2, 3, builtinNetworkDays)
	register("WORKDAY", 2, 3, builtinWorkday)
	register("TIME", 3, 3, builtinTime)
	register("HOUR", 1, 1, builtinHour)
	register("MINUTE", 1, 1, builtinMinute)
	register("SECOND", 1, 1, builtinSecond)
	register("TODAY", 0, 0, builtinToday)
	register("NOW", 0, 0, builtinNow)
	register("DATEDIF", 3, 3, builtinDatedif)

	// Lookup.
	register("MATCH", 2, 3, builtinMatch)
	register("VLOOKUP", 3, 4, builtinVLookup)
	register("HLOOKUP", 3, 4, builtinHLookup)
	register("XLOOKUP", 3, 6, builtinXLookup)
	register("INDEX", 2, 3, builtinIndex)

	// Reference.
	register("ROWS", 1, 1, builtinRows)
	register("COLUMNS", 1, 1, builtinColumns)
	registerRef("ROW", 0, 1, builtinRow)
	registerRef("COLUMN", 0, 1, builtinColumn)
	registerRefFn("OFFSET", 3, 5, true, builtinOffset)
	registerRefFn("INDIRECT", 1, 2, false, builtinIndirect)
	register("ADDRESS", 2, 5, builtinAddress)

	// Financial.
	register("PMT", 3, 5, builtinPmt)
	register("FV", 3, 5, builtinFv)
	register("PV", 3, 5, builtinPv)
	register("NPER", 3, 5, builtinNper)
	register("RATE", 3, 6, builtinRate)
	register("NPV", 2, -1, builtinNpv)
	register("IRR", 1, 2, builtinIrr)
	register("IPMT", 4, 6, builtinIpmt)
	register("PPMT", 4, 6, builtinPpmt)

	// Lazy (thunk-based).
	registerLazy("IF", 2, 3, builtinIF)
	registerLazy("IFS", 2, -1, builtinIFS)
	registerLazy("IFERROR", 2, 2, builtinIFError)
	registerLazy("IFNA", 2, 2, builtinIFNA)
	registerLazy("CHOOSE", 2, -1, builtinChoose)
	registerLazy("SWITCH", 3, -1, builtinSwitch)
}

func register(name string, min, max int, fn func(*VM, []Value) cell.CellValue) {
	if funcIndex == nil {
		funcIndex = make(map[string]uint16)
	}
	funcIndex[name] = uint16(len(funcTable))
	funcTable = append(funcTable, Builtin{Name: name, MinArgs: min, MaxArgs: max, Fn: fn})
}

func registerLazy(name string, min, max int, fn func(*VM, []ArgThunk) (cell.CellValue, error)) {
	if funcIndex == nil {
		funcIndex = make(map[string]uint16)
	}
	funcIndex[name] = uint16(len(funcTable))
	funcTable = append(funcTable, Builtin{Name: name, MinArgs: min, MaxArgs: max, Lazy: true, LazyFn: fn})
}

// registerRef registers a function whose first argument must stay a reference.
func registerRef(name string, min, max int, fn func(*VM, []Value) cell.CellValue) {
	register(name, min, max, fn)
	funcTable[len(funcTable)-1].RefArg0 = true
}

// registerRefFn registers a function that returns a reference (OFFSET,
// INDIRECT). arg0Ref keeps argument 0 as a reference instead of a value.
func registerRefFn(name string, min, max int, arg0Ref bool, fn func(*VM, []Value) Value) {
	register(name, min, max, nil)
	funcTable[len(funcTable)-1].RefArg0 = arg0Ref
	funcTable[len(funcTable)-1].RefFn = fn
}

// LookupBuiltin resolves a function name (case-insensitive) to its registry id.
func LookupBuiltin(name string) (uint16, *Builtin, bool) {
	id, ok := funcIndex[strings.ToUpper(name)]
	if !ok {
		return 0, nil, false
	}
	return id, &funcTable[id], true
}

func builtinByID(id uint16) *Builtin {
	if int(id) >= len(funcTable) {
		return nil
	}
	return &funcTable[id]
}

type aggResult struct {
	nums   []float64
	errVal cell.CellValue
	hasErr bool
}

// collectNumbers gathers numeric operands. Inside references, text/bool/empty
// are ignored and errors propagate. Direct scalar arguments are coerced per
// the arithmetic rules (numeric text and booleans become numbers).
func (vm *VM) collectNumbers(args []Value) aggResult {
	var r aggResult
	for _, arg := range args {
		if r.hasErr {
			return r
		}
		if arg.Ref != nil {
			vm.eachCell(arg, func(c cell.CellValue) {
				switch c.Type {
				case cell.TypeError:
					if !r.hasErr {
						r.errVal, r.hasErr = c, true
					}
				case cell.TypeNumber:
					r.nums = append(r.nums, c.Num)
				}
			})
			continue
		}

		switch arg.Val.Type {
		case cell.TypeError:
			r.errVal, r.hasErr = arg.Val, true
		case cell.TypeNumber:
			r.nums = append(r.nums, arg.Val.Num)
		case cell.TypeEmpty:
			// ignored
		case cell.TypeBool, cell.TypeString:
			f, ec := cell.ToNumber(arg.Val, vm.resolve)
			if ec != cell.ErrNone {
				r.errVal, r.hasErr = cell.NewError(ec), true
				return r
			}
			r.nums = append(r.nums, f)
		}
	}
	return r
}

func builtinSum(vm *VM, args []Value) cell.CellValue {
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	sum := 0.0
	for _, x := range r.nums {
		sum += x
	}
	if math.IsInf(sum, 0) || math.IsNaN(sum) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(sum)
}

func builtinMin(vm *VM, args []Value) cell.CellValue {
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	if len(r.nums) == 0 {
		return cell.NewNumber(0)
	}
	m := r.nums[0]
	for _, x := range r.nums[1:] {
		if x < m {
			m = x
		}
	}
	return cell.NewNumber(m)
}

func builtinMax(vm *VM, args []Value) cell.CellValue {
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	if len(r.nums) == 0 {
		return cell.NewNumber(0)
	}
	m := r.nums[0]
	for _, x := range r.nums[1:] {
		if x > m {
			m = x
		}
	}
	return cell.NewNumber(m)
}

func builtinAverage(vm *VM, args []Value) cell.CellValue {
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	if len(r.nums) == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	sum := 0.0
	for _, x := range r.nums {
		sum += x
	}
	return cell.NewNumber(sum / float64(len(r.nums)))
}

func builtinCount(vm *VM, args []Value) cell.CellValue {
	n := 0
	for _, arg := range args {
		if arg.Ref != nil {
			vm.eachCell(arg, func(c cell.CellValue) {
				if c.Type == cell.TypeNumber {
					n++
				}
			})
			continue
		}
		switch arg.Val.Type {
		case cell.TypeNumber, cell.TypeBool:
			n++
		case cell.TypeString:
			if _, ec := cell.ToNumber(arg.Val, vm.resolve); ec == cell.ErrNone {
				n++
			}
		}
	}
	return cell.NewNumber(float64(n))
}

func builtinCountA(vm *VM, args []Value) cell.CellValue {
	n := 0
	for _, arg := range args {
		if arg.Ref != nil {
			vm.eachCell(arg, func(c cell.CellValue) {
				if c.Type != cell.TypeEmpty {
					n++
				}
			})
			continue
		}
		if arg.Val.Type != cell.TypeEmpty {
			n++
		}
	}
	return cell.NewNumber(float64(n))
}

func builtinAbs(vm *VM, args []Value) cell.CellValue {
	v := vm.scalar(args[0])
	if v.Type == cell.TypeError {
		return v
	}
	f, ec := cell.ToNumber(v, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(math.Abs(f))
}
