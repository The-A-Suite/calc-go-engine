package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/columnar"
	"github.com/The-A-Suite/calc-go-engine/intern"
)

// ColumnarTable converts a rectangular range into a columnar.Table for
// structured analytics. headers names each column (left to right); a nil
// headers slice uses spreadsheet column letters. The whole range is data; no
// header row is skipped.
//
// Column types are inferred per column: a column containing only numbers
// (plus empty cells) becomes KindNumber, only booleans becomes KindBool, and
// everything else becomes KindString (numbers rendered with General format,
// booleans as TRUE/FALSE, errors as their Excel literal). Empty cells become
// nulls.
func (s *Snapshot) ColumnarTable(sheet uint16, r1, c1, r2, c2 uint32, headers []string) (*columnar.Table, error) {
	if err := validateRange(len(s.Sheets), sheet, r1, c1, r2, c2); err != nil {
		return nil, err
	}
	ncols := int(c2-c1) + 1
	if headers != nil && len(headers) != ncols {
		return nil, fmt.Errorf("engine: headers count %d does not match range columns %d", len(headers), ncols)
	}
	cols := make([]*columnar.Column, ncols)
	for j := 0; j < ncols; j++ {
		col := c1 + uint32(j)
		name := cell.ColumnName(col)
		if headers != nil {
			name = headers[j]
		}
		kind := inferColumnKind(s, sheet, r1, r2, col)
		b := newColumnBuilder(name, kind)
		for r := r1; r <= r2; r++ {
			v := s.CellAt(cell.MakeCoord(sheet, r, col))
			appendCellValue(b, v, kind, s.In)
		}
		cols[j] = b.Build()
	}
	return columnar.NewTable(s.SheetName(sheet), cols...)
}

// ColumnarTableFromTable converts a named workbook table into a
// columnar.Table using its data rows (excluding header and totals rows) and
// table column names.
func (s *Snapshot) ColumnarTableFromTable(name string) (*columnar.Table, error) {
	var found *Table
	for i := range s.Tables {
		if strings.EqualFold(s.Tables[i].Name, name) {
			found = &s.Tables[i]
			break
		}
	}
	if found == nil {
		return nil, fmt.Errorf("engine: table %q not found", name)
	}
	dataStart := found.R1 + found.HeaderRows
	dataEnd := found.R2
	if found.TotalsRows > 0 && dataEnd >= found.TotalsRows {
		dataEnd -= found.TotalsRows
	}
	if dataStart > dataEnd {
		// Header-only/empty table: create empty columns from the schema.
		cols := make([]*columnar.Column, len(found.Columns))
		for i, colName := range found.Columns {
			cols[i] = columnar.NewStringBuilder(colName).Build()
		}
		return columnar.NewTable(found.Name, cols...)
	}
	tbl, err := s.ColumnarTable(found.Sheet, dataStart, found.C1, dataEnd, found.C2, found.Columns)
	if err != nil {
		return nil, err
	}
	return tbl.WithName(found.Name), nil
}

func inferColumnKind(s *Snapshot, sheet uint16, r1, r2, col uint32) columnar.Kind {
	kind := columnar.KindNumber
	seen := false
	for r := r1; r <= r2; r++ {
		v := s.CellAt(cell.MakeCoord(sheet, r, col))
		switch v.Type {
		case cell.TypeEmpty:
			continue
		case cell.TypeNumber:
			if seen && kind != columnar.KindNumber {
				return columnar.KindString
			}
			seen = true
		case cell.TypeBool:
			if !seen {
				kind = columnar.KindBool
				seen = true
			} else if kind != columnar.KindBool {
				return columnar.KindString
			}
		default:
			return columnar.KindString
		}
	}
	if !seen {
		return columnar.KindString
	}
	return kind
}

func newColumnBuilder(name string, kind columnar.Kind) *columnar.Builder {
	switch kind {
	case columnar.KindBool:
		return columnar.NewBoolBuilder(name)
	case columnar.KindString:
		return columnar.NewStringBuilder(name)
	default:
		return columnar.NewNumberBuilder(name)
	}
}

func appendCellValue(b *columnar.Builder, v cell.CellValue, kind columnar.Kind, in *intern.Interner) {
	if v.Type == cell.TypeEmpty {
		b.AppendNull()
		return
	}
	switch kind {
	case columnar.KindNumber:
		b.AppendNumber(v.Num)
	case columnar.KindBool:
		b.AppendBool(v.Bool)
	default:
		switch v.Type {
		case cell.TypeString:
			if in != nil {
				b.AppendString(in.Get(v.Handle))
			} else {
				b.AppendString("")
			}
		case cell.TypeNumber:
			b.AppendString(strconv.FormatFloat(v.Num, 'g', -1, 64))
		case cell.TypeBool:
			if v.Bool {
				b.AppendString("TRUE")
			} else {
				b.AppendString("FALSE")
			}
		case cell.TypeError:
			b.AppendString(v.Err.Literal())
		default:
			b.AppendString(v.Type.String())
		}
	}
}
