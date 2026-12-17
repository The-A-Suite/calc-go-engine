package formula

import (
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/pkg/format"
)

// MetaResolver exposes workbook metadata used by CELL, FORMULATEXT, ISFORMULA,
// SHEET, and SHEETS. It is optional on a CellSource.
type MetaResolver interface {
	SheetCount() int
	FormulaText(coord cell.Coord) (string, bool)
	ColumnWidth(sheet uint16, col uint32) (float64, bool)
	CellFormat(coord cell.Coord) string
}

// SetMeta installs the workbook metadata resolver.
func (vm *VM) SetMeta(m MetaResolver) { vm.meta = m }

func builtinSheet(vm *VM, args []Value) cell.CellValue {
	if len(args) == 0 {
		c, ok := vm.currentCell()
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		return cell.NewNumber(float64(c.Sheet()) + 1)
	}
	if args[0].Ref != nil {
		return cell.NewNumber(float64(args[0].Ref.Sheet) + 1)
	}
	v := vm.scalar(args[0])
	if v.Type == cell.TypeError {
		return v
	}
	if v.Type == cell.TypeString {
		if sr, ok := vm.src.(SheetResolver); ok {
			if id, found := sr.SheetID(vm.resolve(v.Handle)); found {
				return cell.NewNumber(float64(id) + 1)
			}
		}
		return cell.NewError(cell.ErrNA)
	}
	return cell.NewError(cell.ErrNA)
}

func builtinSheets(vm *VM, args []Value) cell.CellValue {
	if len(args) == 0 {
		if vm.meta == nil {
			return cell.NewNumber(1)
		}
		return cell.NewNumber(float64(vm.meta.SheetCount()))
	}
	if args[0].Ref != nil || vm.isArrayValue(args[0].Val) {
		return cell.NewNumber(1)
	}
	return cell.NewError(cell.ErrValue)
}

func builtinFormulaText(vm *VM, args []Value) cell.CellValue {
	if args[0].Ref == nil {
		return cell.NewError(cell.ErrValue)
	}
	if vm.meta == nil {
		return cell.NewError(cell.ErrValue)
	}
	ref := *args[0].Ref
	coord := cell.MakeCoord(ref.Sheet, ref.R1, ref.C1)
	text, ok := vm.meta.FormulaText(coord)
	if !ok {
		return cell.NewError(cell.ErrNA)
	}
	if !strings.HasPrefix(text, "=") {
		text = "=" + text
	}
	return vm.strResult(text)
}

func builtinIsFormula(vm *VM, args []Value) cell.CellValue {
	if args[0].Ref == nil {
		return cell.NewError(cell.ErrValue)
	}
	if vm.meta == nil {
		return cell.NewBool(false)
	}
	ref := *args[0].Ref
	_, ok := vm.meta.FormulaText(cell.MakeCoord(ref.Sheet, ref.R1, ref.C1))
	return cell.NewBool(ok)
}

// cellFormatCode maps a number-format code to Excel's CELL("format") summary
// code (G, F0/F2, C0/C2, P0/P2, S0/S2, or D4 for dates/times).
func cellFormatCode(code string) string {
	code = strings.TrimSpace(code)
	if code == "" || strings.EqualFold(code, "General") || code == "@" {
		return "G"
	}
	if format.IsDatePattern(code) {
		return "D4"
	}
	decimals := func(section string) string {
		i := strings.IndexByte(section, '.')
		if i < 0 {
			return "0"
		}
		n := 0
		for j := i + 1; j < len(section); j++ {
			if section[j] == '0' || section[j] == '#' || section[j] == '?' {
				n++
				continue
			}
			break
		}
		return strconv.Itoa(n)
	}
	section := code
	if i := strings.IndexByte(section, ';'); i >= 0 {
		section = section[:i]
	}
	lower := strings.ToLower(section)
	switch {
	case strings.Contains(section, "%"):
		return "P" + decimals(section)
	case strings.Contains(lower, "e+") || strings.Contains(lower, "e-"):
		return "S" + decimals(section)
	case strings.ContainsAny(section, "$€£¥"):
		return "C" + decimals(section)
	default:
		return "F" + decimals(section)
	}
}

func builtinCell(vm *VM, args []Value) cell.CellValue {
	info, errv := vm.textOf(args[0])
	if errv != nil {
		return *errv
	}
	info = strings.ToLower(strings.TrimSpace(info))
	var coord cell.Coord
	if len(args) >= 2 {
		if args[1].Ref == nil {
			return cell.NewError(cell.ErrValue)
		}
		ref := *args[1].Ref
		coord = cell.MakeCoord(ref.Sheet, ref.R1, ref.C1)
	} else {
		c, ok := vm.currentCell()
		if !ok {
			return cell.NewError(cell.ErrValue)
		}
		coord = c
	}
	switch info {
	case "address":
		return vm.strResult("$" + cell.ColumnName(coord.Col()) + "$" + strconv.FormatUint(uint64(coord.Row())+1, 10))
	case "col":
		return cell.NewNumber(float64(coord.Col()) + 1)
	case "row":
		return cell.NewNumber(float64(coord.Row()) + 1)
	case "contents":
		v := vm.src.CellAt(coord)
		if v.Type == cell.TypeEmpty {
			return cell.NewNumber(0)
		}
		return v
	case "type":
		v := vm.src.CellAt(coord)
		switch v.Type {
		case cell.TypeEmpty:
			return vm.strResult("b")
		case cell.TypeString:
			return vm.strResult("l")
		default:
			return vm.strResult("v")
		}
	case "prefix":
		return vm.strResult("")
	case "protect":
		return cell.NewNumber(1)
	case "color":
		return cell.NewNumber(0)
	case "parentheses":
		return cell.NewNumber(0)
	case "width":
		width := 8.43
		if vm.meta != nil {
			if w, ok := vm.meta.ColumnWidth(coord.Sheet(), coord.Col()); ok {
				width = w
			}
		}
		return cell.NewNumber(math.Round(width))
	case "format":
		code := ""
		if vm.meta != nil {
			code = vm.meta.CellFormat(coord)
		}
		return vm.strResult(cellFormatCode(code))
	default:
		return cell.NewError(cell.ErrValue)
	}
}
