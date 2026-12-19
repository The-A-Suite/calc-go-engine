// Package formula implements Excel formula lexing, parsing, bytecode
// compilation, evaluation, reference rewriting, and the built-in function
// library.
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
	// RefArg1 keeps a bare cell reference in argument 1 as a reference (CELL).
	RefArg1 bool
	// ArrayAware functions consume array/reference arguments natively instead
	// of being scalar-lifted element-wise by the VM.
	ArrayAware bool
	// AcceptOmitted keeps TypeOmitted arguments intact (ISOMITTED, REDUCE,
	// SCAN) instead of normalizing them to Empty.
	AcceptOmitted bool
	Fn            func(*VM, []Value) cell.CellValue
	RefFn         func(*VM, []Value) Value
	LazyFn        func(*VM, []ArgThunk) (cell.CellValue, error)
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
	register("COUNTBLANK", 1, 1, builtinCountBlank)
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
	register("AGGREGATE", 3, -1, builtinAggregate)
	register("MMULT", 2, 2, builtinMMult)
	register("TRANSPOSE", 1, 1, builtinTranspose)
	register("MINIFS", 3, -1, builtinMinIfs)
	register("MAXIFS", 3, -1, builtinMaxIfs)
	register("MUNIT", 1, 1, builtinMunit)

	// Statistics.
	register("MEDIAN", 1, -1, builtinMedian)
	register("AVEDEV", 1, -1, builtinAveDev)
	register("DEVSQ", 1, -1, builtinDevSq)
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
	register("MODE.MULT", 1, -1, builtinModeMult)
	register("RANK.AVG", 2, 3, builtinRankAvg)
	register("PERCENTILE.EXC", 2, 2, builtinPercentileExc)
	register("QUARTILE.EXC", 2, 2, builtinQuartileExc)
	register("CORREL", 2, 2, builtinCorrel)
	register("COVARIANCE.P", 2, 2, builtinCovarianceP)
	register("COVARIANCE.S", 2, 2, builtinCovarianceS)
	register("SLOPE", 2, 2, builtinSlope)
	register("INTERCEPT", 2, 2, builtinIntercept)
	register("RSQ", 2, 2, builtinRsq)
	register("FORECAST.LINEAR", 3, 3, builtinForecastLinear)
	register("NORM.DIST", 4, 4, builtinNormDist)
	register("NORM.INV", 3, 3, builtinNormInv)
	register("NORM.S.DIST", 2, 2, builtinNormSDist)
	register("NORM.S.INV", 1, 1, builtinNormSInv)
	register("T.DIST", 3, 3, builtinTDist)
	register("T.INV", 2, 2, builtinTInv)
	register("CHISQ.DIST", 3, 3, builtinChiSqDist)
	register("F.DIST", 4, 4, builtinFDist)

	// Text.
	register("LEN", 1, 1, builtinLen)
	register("LEFT", 1, 2, builtinLeft)
	register("RIGHT", 1, 2, builtinRight)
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
	register("CLEAN", 1, 1, builtinClean)
	register("UNICHAR", 1, 1, builtinUnichar)
	register("UNICODE", 1, 1, builtinUnicode)
	register("TEXTSPLIT", 2, 6, builtinTextSplit)
	register("TEXTBEFORE", 2, 6, builtinTextBefore)
	register("TEXTAFTER", 2, 6, builtinTextAfter)
	register("VALUETOTEXT", 1, 2, builtinValueToText)
	register("ARRAYTOTEXT", 1, 2, builtinArrayToText)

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
	register("ISNONTEXT", 1, 1, builtinIsNonText)
	register("T", 1, 1, builtinT)
	register("N", 1, 1, builtinN)
	register("NA", 0, 0, builtinNA)
	register("TYPE", 1, 1, builtinType)
	register("ERROR.TYPE", 1, 1, builtinErrorType)
	registerRef("ISREF", 1, 1, builtinIsRef)
	register("INFO", 1, 1, builtinInfo)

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
	register("QUOTIENT", 2, 2, builtinQuotient)
	register("EVEN", 1, 1, builtinEven)
	register("ODD", 1, 1, builtinOdd)
	register("PI", 0, 0, builtinPi)
	register("RADIANS", 1, 1, builtinRadians)
	register("DEGREES", 1, 1, builtinDegrees)
	register("SIN", 1, 1, builtinSin)
	register("COS", 1, 1, builtinCos)
	register("TAN", 1, 1, builtinTan)
	register("ASIN", 1, 1, builtinAsin)
	register("ACOS", 1, 1, builtinAcos)
	register("ATAN", 1, 1, builtinAtan)
	register("ATAN2", 2, 2, builtinAtan2)
	register("SINH", 1, 1, builtinSinh)
	register("COSH", 1, 1, builtinCosh)
	register("TANH", 1, 1, builtinTanh)
	register("GCD", 1, -1, builtinGcd)
	register("LCM", 1, -1, builtinLcm)
	register("FACT", 1, 1, builtinFact)
	register("FACTDOUBLE", 1, 1, builtinFactDouble)
	register("COMBIN", 2, 2, builtinCombin)
	register("PERMUT", 2, 2, builtinPermut)
	register("RAND", 0, 0, builtinRand)
	register("RANDBETWEEN", 2, 2, builtinRandBetween)
	register("SEQUENCE", 1, 4, builtinSequence)
	register("RANDARRAY", 0, 5, builtinRandArray)

	// Dynamic array shaping.
	register("FILTER", 2, 3, builtinFilter)
	register("SORT", 1, 4, builtinSort)
	register("SORTBY", 2, -1, builtinSortBy)
	register("UNIQUE", 1, 3, builtinUnique)
	register("HSTACK", 1, -1, builtinHStack)
	register("VSTACK", 1, -1, builtinVStack)
	register("TOCOL", 1, 3, builtinToCol)
	register("TOROW", 1, 3, builtinToRow)
	register("WRAPCOLS", 2, 3, builtinWrapCols)
	register("WRAPROWS", 2, 3, builtinWrapRows)
	register("TAKE", 2, 3, builtinTake)
	register("DROP", 2, 3, builtinDrop)
	register("EXPAND", 2, 4, builtinExpand)
	register("CHOOSECOLS", 2, -1, builtinChooseCols)
	register("CHOOSEROWS", 2, -1, builtinChooseRows)

	// Higher-order combinators and lambda helpers.
	registerAcceptOmitted("ISOMITTED", 1, 1, builtinIsOmitted)
	register("MAP", 2, -1, builtinMap)
	registerAcceptOmitted("REDUCE", 3, 3, builtinReduce)
	registerAcceptOmitted("SCAN", 3, 3, builtinScan)
	register("BYROW", 2, 2, builtinByRow)
	register("BYCOL", 2, 2, builtinByCol)
	register("MAKEARRAY", 3, 3, builtinMakeArray)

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
	register("DAYS360", 2, 3, builtinDays360)
	register("WEEKNUM", 1, 2, builtinWeeknum)
	register("ISOWEEKNUM", 1, 1, builtinIsoWeeknum)
	register("DATEVALUE", 1, 1, builtinDateValue)
	register("TIMEVALUE", 1, 1, builtinTimeValue)
	register("YEARFRAC", 2, 3, builtinYearFrac)
	register("NETWORKDAYS.INTL", 2, 4, builtinNetworkDaysIntl)
	register("WORKDAY.INTL", 2, 4, builtinWorkdayIntl)

	// Lookup.
	register("LOOKUP", 2, 3, builtinLookup)
	register("MATCH", 2, 3, builtinMatch)
	register("VLOOKUP", 3, 4, builtinVLookup)
	register("HLOOKUP", 3, 4, builtinHLookup)
	register("XLOOKUP", 3, 6, builtinXLookup)
	register("XMATCH", 2, 4, builtinXMatch)
	registerRefFn("INDEX", 2, 3, false, builtinIndex)
	register("CELL", 1, 2, builtinCell)
	funcTable[len(funcTable)-1].RefArg1 = true
	register("GETPIVOTDATA", 2, -1, builtinGetPivotData)
	funcTable[len(funcTable)-1].RefArg1 = true
	registerRef("SHEET", 0, 1, builtinSheet)
	registerRef("SHEETS", 0, 1, builtinSheets)
	registerRef("FORMULATEXT", 1, 1, builtinFormulaText)
	registerRef("ISFORMULA", 1, 1, builtinIsFormula)

	// Reference.
	register("ROWS", 1, 1, builtinRows)
	register("COLUMNS", 1, 1, builtinColumns)
	registerRef("ROW", 0, 1, builtinRow)
	registerRef("COLUMN", 0, 1, builtinColumn)
	registerRefFn("OFFSET", 3, 5, true, builtinOffset)
	registerRefFn("INDIRECT", 1, 2, false, builtinIndirect)
	register("ADDRESS", 2, 5, builtinAddress)
	registerRef("AREAS", 1, 1, builtinAreas)
	registerRef("SINGLE", 1, 1, builtinSingle)
	register("HYPERLINK", 1, 2, builtinHyperlink)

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
	register("SLN", 3, 3, builtinSln)
	register("SYD", 4, 4, builtinSyd)
	register("DB", 4, 5, builtinDB)
	register("DDB", 4, 5, builtinDDB)
	register("EFFECT", 2, 2, builtinEffect)
	register("NOMINAL", 2, 2, builtinNominal)
	register("MIRR", 3, 3, builtinMirr)
	register("XNPV", 3, 3, builtinXnpv)
	register("XIRR", 2, 3, builtinXirr)

	// Lazy (thunk-based).
	registerLazy("IF", 2, 3, builtinIF)
	registerLazy("IFS", 2, -1, builtinIFS)
	registerLazy("IFERROR", 2, 2, builtinIFError)
	registerLazy("IFNA", 2, 2, builtinIFNA)
	registerLazy("CHOOSE", 2, -1, builtinChoose)
	registerLazy("SWITCH", 3, -1, builtinSwitch)

	// Array-aware aggregates/logical reducers and reference/lookup functions
	// receive values and references directly rather than being lifted
	// element-wise.
	markArrayAware(
		"AVERAGE", "COUNT", "COUNTA", "COUNTIF", "COUNTIFS", "SUMIF", "SUMIFS",
		"AVERAGEIF", "AVERAGEIFS", "MAX", "MIN", "SUM", "PRODUCT", "SUMPRODUCT",
		"SUBTOTAL", "AGGREGATE", "COUNTBLANK", "MMULT", "TRANSPOSE",
		"MINIFS", "MAXIFS", "MUNIT",
		"MEDIAN", "AVEDEV", "DEVSQ", "MODE.SNGL", "MODE.MULT", "STDEV.S", "STDEV.P", "VAR.S",
		"VAR.P", "LARGE", "SMALL", "RANK.EQ", "RANK.AVG", "PERCENTILE.INC",
		"QUARTILE.INC", "PERCENTILE.EXC", "QUARTILE.EXC", "CORREL",
		"COVARIANCE.P", "COVARIANCE.S", "SLOPE", "INTERCEPT", "RSQ",
		"FORECAST.LINEAR",
		"CONCAT", "CONCATENATE", "TEXTJOIN",
		"AND", "OR", "XOR", "TYPE",
		"GCD", "LCM",
		"MATCH", "LOOKUP", "VLOOKUP", "HLOOKUP", "XLOOKUP", "XMATCH", "INDEX",
		"CELL", "SHEET", "SHEETS", "FORMULATEXT", "ISFORMULA", "GETPIVOTDATA",
		"ISREF", "AREAS", "SINGLE",
		"ROWS", "COLUMNS", "ROW", "COLUMN",
		"NPV", "IRR", "MIRR", "XNPV", "XIRR",
		"SEQUENCE", "RANDARRAY",
		"FILTER", "SORT", "SORTBY", "UNIQUE", "HSTACK", "VSTACK",
		"TOCOL", "TOROW", "WRAPCOLS", "WRAPROWS", "TAKE", "DROP", "EXPAND",
		"CHOOSECOLS", "CHOOSEROWS",
		"TEXTSPLIT", "TEXTBEFORE", "TEXTAFTER", "VALUETOTEXT", "ARRAYTOTEXT",
		"ISOMITTED", "MAP", "REDUCE", "SCAN", "BYROW", "BYCOL", "MAKEARRAY",
	)
}

func markArrayAware(names ...string) {
	for _, name := range names {
		if id, ok := funcIndex[name]; ok {
			funcTable[id].ArrayAware = true
		}
	}
}

func register(name string, min, max int, fn func(*VM, []Value) cell.CellValue) {
	if funcIndex == nil {
		funcIndex = make(map[string]uint16)
	}
	funcIndex[name] = uint16(len(funcTable))
	funcTable = append(funcTable, Builtin{Name: name, MinArgs: min, MaxArgs: max, Fn: fn})
}

func registerAcceptOmitted(name string, min, max int, fn func(*VM, []Value) cell.CellValue) {
	register(name, min, max, fn)
	funcTable[len(funcTable)-1].AcceptOmitted = true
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
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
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

func (vm *VM) rangeStatsArg(args []Value) (RangeStats, bool) {
	if len(args) != 1 || args[0].Ref == nil || len(args[0].Areas) > 0 {
		return RangeStats{}, false
	}
	rs, ok := vm.src.(RangeStatsSource)
	if !ok {
		return RangeStats{}, false
	}
	ref := args[0].Ref
	return rs.RangeStats(ref.Sheet, ref.R1, ref.C1, ref.R2, ref.C2), true
}

func builtinSum(vm *VM, args []Value) cell.CellValue {
	if st, ok := vm.rangeStatsArg(args); ok {
		if st.HasErr {
			return st.Err
		}
		if math.IsInf(st.Sum, 0) || math.IsNaN(st.Sum) {
			return cell.NewError(cell.ErrNum)
		}
		return cell.NewNumber(st.Sum)
	}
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
	if st, ok := vm.rangeStatsArg(args); ok {
		if st.HasErr {
			return st.Err
		}
		if st.Count == 0 {
			return cell.NewNumber(0)
		}
		return cell.NewNumber(st.Min)
	}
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
	if st, ok := vm.rangeStatsArg(args); ok {
		if st.HasErr {
			return st.Err
		}
		if st.Count == 0 {
			return cell.NewNumber(0)
		}
		return cell.NewNumber(st.Max)
	}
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
	if st, ok := vm.rangeStatsArg(args); ok {
		if st.HasErr {
			return st.Err
		}
		if st.Count == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		return cell.NewNumber(st.Sum / float64(st.Count))
	}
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
	if st, ok := vm.rangeStatsArg(args); ok {
		return cell.NewNumber(float64(st.Count))
	}
	n := 0
	for _, arg := range args {
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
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
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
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
