package formula

import (
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// criteria is a parsed COUNTIF/SUMIF criterion. Excel criteria are strings with
// an optional comparison prefix ("*", ">", "<=", ...) and optional wildcards.
type criteria struct {
	op   critOp
	kind critKind
	num  float64
	text string // lowercased
	wild bool   // text contains an unescaped * or ?
	b    bool
	err  cell.ErrorCode
}

type critOp uint8

const (
	critEq critOp = iota
	critNe
	critLt
	critLe
	critGt
	critGe
)

type critKind uint8

const (
	critEmptyKind critKind = iota
	critNumberKind
	critTextKind
	critBoolKind
	critErrorKind
)

func parseCriteria(v cell.CellValue, res cell.StringResolver) criteria {
	switch v.Type {
	case cell.TypeNumber:
		return criteria{op: critEq, kind: critNumberKind, num: v.Num}
	case cell.TypeBool:
		return criteria{op: critEq, kind: critBoolKind, b: v.Bool}
	case cell.TypeError:
		return criteria{op: critEq, kind: critErrorKind, err: v.Err}
	case cell.TypeEmpty:
		return criteria{op: critEq, kind: critEmptyKind}
	case cell.TypeString:
		return parseCriteriaText(res(v.Handle))
	}
	return criteria{op: critEq, kind: critEmptyKind}
}

func parseCriteriaText(s string) criteria {
	c := criteria{op: critEq, kind: critTextKind}
	rest := s
	switch {
	case strings.HasPrefix(s, "<="):
		c.op, rest = critLe, s[2:]
	case strings.HasPrefix(s, ">="):
		c.op, rest = critGe, s[2:]
	case strings.HasPrefix(s, "<>"):
		c.op, rest = critNe, s[2:]
	case strings.HasPrefix(s, "<"):
		c.op, rest = critLt, s[1:]
	case strings.HasPrefix(s, ">"):
		c.op, rest = critGt, s[1:]
	case strings.HasPrefix(s, "="):
		c.op, rest = critEq, s[1:]
	}

	if rest == "" {
		c.kind = critEmptyKind
		return c
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(rest), 64); err == nil &&
		!math.IsNaN(f) && !math.IsInf(f, 0) {
		c.kind, c.num = critNumberKind, f
		return c
	}
	if strings.EqualFold(rest, "TRUE") {
		c.kind, c.b = critBoolKind, true
		return c
	}
	if strings.EqualFold(rest, "FALSE") {
		c.kind, c.b = critBoolKind, false
		return c
	}
	c.kind, c.text = critTextKind, strings.ToLower(rest)
	c.wild = containsWildcard(rest) || strings.IndexByte(rest, '~') >= 0
	return c
}

// matches reports whether a cell satisfies the criterion. Type mismatches behave
// as "not equal": text criteria never match numbers and vice versa. Blank cells
// satisfy "<>" criteria for a non-blank operand (Excel's documented quirk) but
// are otherwise skipped.
func (c criteria) matches(v cell.CellValue, res cell.StringResolver) bool {
	switch v.Type {
	case cell.TypeEmpty:
		if c.kind == critEmptyKind {
			return c.op == critEq || c.op == critLe || c.op == critGe
		}
		return c.op == critNe
	case cell.TypeError:
		if c.kind != critErrorKind {
			return false
		}
		eq := v.Err == c.err
		return (c.op == critEq && eq) || (c.op == critNe && !eq)
	case cell.TypeNumber:
		switch c.kind {
		case critNumberKind:
			return c.compareNum(v.Num)
		case critEmptyKind:
			return c.op == critNe
		default:
			return c.op == critNe
		}
	case cell.TypeBool:
		switch c.kind {
		case critBoolKind:
			if c.op == critEq {
				return v.Bool == c.b
			}
			if c.op == critNe {
				return v.Bool != c.b
			}
			return false
		case critEmptyKind:
			return c.op == critNe
		default:
			return c.op == critNe
		}
	case cell.TypeString:
		s := res(v.Handle)
		switch c.kind {
		case critTextKind:
			if c.op == critEq || c.op == critNe {
				eq := strings.EqualFold(s, c.text)
				if c.wild {
					eq = wildcardMatch(c.text, s)
				}
				return (c.op == critEq) == eq
			}
			return c.compareOrder(strings.Compare(strings.ToLower(s), c.text))
		case critEmptyKind:
			if c.op == critEq {
				return s == ""
			}
			if c.op == critNe {
				return s != ""
			}
			return false
		default:
			return c.op == critNe
		}
	}
	return false
}

func (c criteria) compareNum(x float64) bool {
	switch c.op {
	case critEq:
		return x == c.num
	case critNe:
		return x != c.num
	case critLt:
		return x < c.num
	case critLe:
		return x <= c.num
	case critGt:
		return x > c.num
	case critGe:
		return x >= c.num
	}
	return false
}

func (c criteria) compareOrder(cmp int) bool {
	switch c.op {
	case critEq:
		return cmp == 0
	case critNe:
		return cmp != 0
	case critLt:
		return cmp < 0
	case critLe:
		return cmp <= 0
	case critGt:
		return cmp > 0
	case critGe:
		return cmp >= 0
	}
	return false
}

// containsWildcard reports whether s has an unescaped * or ?.
func containsWildcard(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '~':
			i++ // skip the escaped character
		case '*', '?':
			return true
		}
	}
	return false
}

// wildcardMatch implements Excel's * / ? / ~ wildcard matching, case-folded.
func wildcardMatch(pattern, s string) bool {
	type token struct {
		kind byte // '*', '?', or 'c' for a literal
		ch   rune
	}

	p := []rune(strings.ToLower(pattern))
	toks := make([]token, 0, len(p))
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '~':
			if i+1 < len(p) {
				i++
				toks = append(toks, token{kind: 'c', ch: p[i]})
			} else {
				toks = append(toks, token{kind: 'c', ch: '~'})
			}
		case '*':
			toks = append(toks, token{kind: '*'})
		case '?':
			toks = append(toks, token{kind: '?'})
		default:
			toks = append(toks, token{kind: 'c', ch: p[i]})
		}
	}

	str := []rune(strings.ToLower(s))
	prev := make([]bool, len(str)+1)
	prev[0] = true
	for _, tk := range toks {
		cur := make([]bool, len(str)+1)
		switch tk.kind {
		case '*':
			cur[0] = prev[0]
			for j := 1; j <= len(str); j++ {
				cur[j] = prev[j] || cur[j-1]
			}
		case '?':
			for j := 1; j <= len(str); j++ {
				cur[j] = prev[j-1]
			}
		default:
			for j := 1; j <= len(str); j++ {
				cur[j] = prev[j-1] && str[j-1] == tk.ch
			}
		}
		prev = cur
	}
	return prev[len(str)]
}

func builtinCountIf(vm *VM, args []Value) cell.CellValue {
	crit := parseCriteria(vm.scalar(args[1]), vm.resolve)
	n := 0
	vm.eachCell(args[0], func(c cell.CellValue) {
		if crit.matches(c, vm.resolve) {
			n++
		}
	})
	return cell.NewNumber(float64(n))
}

// aggregateIf walks a single-criterion range and accumulates the sum and count
// of numeric values in sumArg whose position matches. sumArg is anchored at its
// top-left and expanded to the criteria range's shape, as Excel does; when
// hasSum is false the criteria range itself supplies the values.
func (vm *VM) aggregateIf(rng, sumArg Value, crit criteria, hasSum bool) (sum float64, count int, errVal cell.CellValue) {
	if rng.Ref == nil {
		if !crit.matches(rng.Val, vm.resolve) {
			return 0, 0, cell.CellValue{}
		}
		v := rng.Val
		if hasSum {
			v = vm.scalar(sumArg)
		}
		switch v.Type {
		case cell.TypeError:
			return 0, 0, v
		case cell.TypeNumber:
			return v.Num, 1, cell.CellValue{}
		}
		return 0, 0, cell.CellValue{}
	}

	r := rng.Ref
	var sumRef *RangeRect
	if hasSum && sumArg.Ref != nil {
		sumRef = sumArg.Ref
	}

	for row := r.R1; row <= r.R2; row++ {
		for col := r.C1; col <= r.C2; col++ {
			cv := vm.src.CellAt(cell.MakeCoord(r.Sheet, row, col))
			if !crit.matches(cv, vm.resolve) {
				continue
			}
			var sv cell.CellValue
			switch {
			case sumRef != nil:
				sr := sumRef.R1 + (row - r.R1)
				sc := sumRef.C1 + (col - r.C1)
				if sr >= cell.MaxRows || sc >= cell.MaxCols {
					continue
				}
				sv = vm.src.CellAt(cell.MakeCoord(sumRef.Sheet, sr, sc))
			case hasSum:
				sv = vm.scalar(sumArg)
			default:
				sv = cv
			}
			if sv.Type == cell.TypeError {
				return 0, 0, sv
			}
			if sv.Type == cell.TypeNumber {
				sum += sv.Num
				count++
			}
		}
	}
	return sum, count, cell.CellValue{}
}

func builtinSumIf(vm *VM, args []Value) cell.CellValue {
	crit := parseCriteria(vm.scalar(args[1]), vm.resolve)
	hasSum := len(args) >= 3
	var sumArg Value
	if hasSum {
		sumArg = args[2]
	}
	sum, _, errVal := vm.aggregateIf(args[0], sumArg, crit, hasSum)
	if errVal.Type == cell.TypeError {
		return errVal
	}
	return cell.NewNumber(sum)
}

func builtinAverageIf(vm *VM, args []Value) cell.CellValue {
	crit := parseCriteria(vm.scalar(args[1]), vm.resolve)
	hasAvg := len(args) >= 3
	var avgArg Value
	if hasAvg {
		avgArg = args[2]
	}
	sum, count, errVal := vm.aggregateIf(args[0], avgArg, crit, hasAvg)
	if errVal.Type == cell.TypeError {
		return errVal
	}
	if count == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(sum / float64(count))
}

// valueShape reports a value's grid shape; a scalar is 1x1.
func (vm *VM) valueShape(v Value) (height, width int) {
	if v.Ref == nil {
		return 1, 1
	}
	return int(v.Ref.R2-v.Ref.R1) + 1, int(v.Ref.C2-v.Ref.C1) + 1
}

// offsetCell reads the cell at (row, col) relative to a value's top-left.
func (vm *VM) offsetCell(v Value, row, col uint32) cell.CellValue {
	if v.Ref == nil {
		return v.Val
	}
	return vm.src.CellAt(cell.MakeCoord(v.Ref.Sheet, v.Ref.R1+row, v.Ref.C1+col))
}

// ifsCriteria pairs a criteria range with its parsed criterion.
type ifsCriteria struct {
	rng  Value
	crit criteria
}

// criteriaPlan validates a variadic criteria list starting at args[start]
// (range, criterion, range, criterion, ...) against the shape of its first
// range. It returns ok=false when a range has a different shape.
func (vm *VM) criteriaPlan(args []Value, start int) (plan []ifsCriteria, height, width int, ok bool) {
	height, width = vm.valueShape(args[start])
	for i := start; i+1 < len(args); i += 2 {
		h, w := vm.valueShape(args[i])
		if h != height || w != width {
			return nil, 0, 0, false
		}
		plan = append(plan, ifsCriteria{
			rng:  args[i],
			crit: parseCriteria(vm.scalar(args[i+1]), vm.resolve),
		})
	}
	return plan, height, width, true
}

func (vm *VM) allMatch(plan []ifsCriteria, row, col uint32) bool {
	for _, ic := range plan {
		if !ic.crit.matches(vm.offsetCell(ic.rng, row, col), vm.resolve) {
			return false
		}
	}
	return true
}

// aggregateIfs sums and counts numeric cells of values where every criteria
// range matches at the same position. All ranges must share one shape.
func (vm *VM) aggregateIfs(values Value, plan []ifsCriteria, height, width int) (sum float64, count int, errVal cell.CellValue) {
	for row := 0; row < height; row++ {
		for col := 0; col < width; col++ {
			if !vm.allMatch(plan, uint32(row), uint32(col)) {
				continue
			}
			sv := vm.offsetCell(values, uint32(row), uint32(col))
			if sv.Type == cell.TypeError {
				return 0, 0, sv
			}
			if sv.Type == cell.TypeNumber {
				sum += sv.Num
				count++
			}
		}
	}
	return sum, count, cell.CellValue{}
}

func builtinCountIfs(vm *VM, args []Value) cell.CellValue {
	if len(args)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	plan, height, width, ok := vm.criteriaPlan(args, 0)
	if !ok {
		return cell.NewError(cell.ErrValue)
	}
	n := 0
	for row := 0; row < height; row++ {
		for col := 0; col < width; col++ {
			if vm.allMatch(plan, uint32(row), uint32(col)) {
				n++
			}
		}
	}
	return cell.NewNumber(float64(n))
}

func builtinSumIfs(vm *VM, args []Value) cell.CellValue {
	if len(args) < 3 || (len(args)-1)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	plan, height, width, ok := vm.criteriaPlan(args, 1)
	if !ok || !vm.sameShape(args[0], height, width) {
		return cell.NewError(cell.ErrValue)
	}
	sum, _, errVal := vm.aggregateIfs(args[0], plan, height, width)
	if errVal.Type == cell.TypeError {
		return errVal
	}
	return cell.NewNumber(sum)
}

func builtinAverageIfs(vm *VM, args []Value) cell.CellValue {
	if len(args) < 3 || (len(args)-1)%2 != 0 {
		return cell.NewError(cell.ErrValue)
	}
	plan, height, width, ok := vm.criteriaPlan(args, 1)
	if !ok || !vm.sameShape(args[0], height, width) {
		return cell.NewError(cell.ErrValue)
	}
	sum, count, errVal := vm.aggregateIfs(args[0], plan, height, width)
	if errVal.Type == cell.TypeError {
		return errVal
	}
	if count == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	return cell.NewNumber(sum / float64(count))
}

func (vm *VM) sameShape(v Value, height, width int) bool {
	h, w := vm.valueShape(v)
	return h == height && w == width
}
