package formula

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/intern"
)

type testTableMap map[string]TableBinding

func (m testTableMap) ResolveTable(name string) (TableBinding, bool) {
	for k, v := range m {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return TableBinding{}, false
}

func (m testTableMap) TableAt(sheet uint16, row, col uint32) (TableBinding, bool) {
	var best TableBinding
	found := false
	for _, b := range m {
		if b.Sheet != sheet || row < b.R1 || row > b.R2 || col < b.C1 || col > b.C2 {
			continue
		}
		if !found || strings.ToLower(b.Key) < strings.ToLower(best.Key) {
			best, found = b, true
		}
	}
	return best, found
}

func runStructAt(t *testing.T, in *intern.Interner, tables TableResolver, src CellSource, at cell.Coord, f string) cell.CellValue {
	t.Helper()
	n, err := Parse(f, at.Sheet())
	if err != nil {
		t.Fatalf("Parse(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	vm.SetTables(tables)
	vm.SetCurrentCell(at)
	v, err := vm.Run(p)
	if err != nil {
		t.Fatalf("Run(%q): %v", f, err)
	}
	cell.AssertValid(v)
	return v
}

func structuredTestTables() (testTableMap, mapSource, *intern.Interner) {
	in := intern.New()
	src := mapSource{}
	set := func(row, col uint32, v cell.CellValue) {
		src[cell.MakeCoord(0, row, col)] = v
	}
	// Sales: header row 0, data rows 1..3, columns A..C.
	set(0, 0, cell.NewString(in.Intern("Item")))
	set(0, 1, cell.NewString(in.Intern("Qty")))
	set(0, 2, cell.NewString(in.Intern("Price")))
	rows := [][3]float64{{2, 3}, {4, 5}, {6, 7}}
	for i, r := range rows {
		row := uint32(i + 1)
		set(row, 0, cell.NewString(in.Intern("item")))
		set(row, 1, cell.NewNumber(r[0]))
		set(row, 2, cell.NewNumber(r[1]))
	}
	// Totals on sheet 1: header row 0, data rows 1..2, totals row 3.
	setT := func(row, col uint32, v cell.CellValue) {
		src[cell.MakeCoord(1, row, col)] = v
	}
	setT(0, 0, cell.NewString(in.Intern("Qty")))
	setT(0, 1, cell.NewString(in.Intern("Price")))
	setT(1, 0, cell.NewNumber(1))
	setT(1, 1, cell.NewNumber(10))
	setT(2, 0, cell.NewNumber(2))
	setT(2, 1, cell.NewNumber(20))
	setT(3, 0, cell.NewNumber(100))
	setT(3, 1, cell.NewNumber(200))
	// Esc: header row 10, data row 11.
	set(10, 0, cell.NewString(in.Intern("Unit Price")))
	set(10, 1, cell.NewString(in.Intern("#Hash")))
	set(10, 2, cell.NewString(in.Intern("A]B")))
	set(11, 0, cell.NewNumber(1))
	set(11, 1, cell.NewNumber(2))
	set(11, 2, cell.NewNumber(3))

	tables := testTableMap{
		"Sales": {
			Key: "sales", Sheet: 0,
			R1: 0, C1: 0, R2: 3, C2: 2,
			HeaderRows: 1,
			Columns:    []string{"Item", "Qty", "Price"},
		},
		"Totals": {
			Key: "totals", Sheet: 1,
			R1: 0, C1: 0, R2: 3, C2: 1,
			HeaderRows: 1, TotalsRows: 1,
			Columns: []string{"Qty", "Price"},
		},
		"Esc": {
			Key: "esc", Sheet: 0,
			R1: 10, C1: 0, R2: 11, C2: 2,
			HeaderRows: 1,
			Columns:    []string{"Unit Price", "#Hash", "A]B"},
		},
	}
	return tables, src, in
}

func TestStructuredReferences(t *testing.T) {
	tables, src, in := structuredTestTables()
	at := cell.MakeCoord(0, 1, 1) // B2 inside Sales data

	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM(Sales[Qty])"), 12)
	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM(Sales[[Qty]:[Price]])"), 27)
	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM(Sales[[#Data],[Qty]:[Price]])"), 27)
	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM(Sales)"), 27)
	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM(sales[qty])"), 12)
	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM(Sales[[#All],[Qty]])"), 12)
	wantString(t, in, runStructAt(t, in, tables, src, at, "=Sales[[#Headers],[Qty]]"), "Qty")
	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM(Sales[[#Headers]])"), 0)

	// This-row forms, including shorthand and unqualified implicit table refs.
	wantNum(t, runStructAt(t, in, tables, src, at, "=Sales[@Qty]"), 2)
	wantNum(t, runStructAt(t, in, tables, src, at, "=Sales[[#This Row],[Qty]]"), 2)
	wantNum(t, runStructAt(t, in, tables, src, at, "=Sales[@[Qty]]"), 2)
	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM(Sales[@])"), 5)
	wantNum(t, runStructAt(t, in, tables, src, at, "=[@Qty]"), 2)
	wantNum(t, runStructAt(t, in, tables, src, at, "=SUM([Qty])"), 12)
	wantNum(t, runStructAt(t, in, tables, src, cell.MakeCoord(0, 2, 1), "=Sales[@Qty]*2"), 8)

	// Totals row and column ranges on a second-sheet table.
	tat := cell.MakeCoord(1, 1, 0)
	wantNum(t, runStructAt(t, in, tables, src, tat, "=Totals[[#Totals],[Price]]"), 200)
	wantNum(t, runStructAt(t, in, tables, src, tat, "=SUM(Totals[[#Data],[Qty]])"), 3)
	wantNum(t, runStructAt(t, in, tables, src, tat, "=SUM(Totals[[#All],[Qty]])"), 103)
	wantNum(t, runStructAt(t, in, tables, src, tat, "=SUM(Totals)"), 33)
	wantString(t, in, runStructAt(t, in, tables, src, tat, `=Sales[[#Headers],[Item]]&"!"`), "Item!")

	// Escaped column names.
	eat := cell.MakeCoord(0, 11, 0)
	wantNum(t, runStructAt(t, in, tables, src, eat, "=SUM(Esc[Unit Price])"), 1)
	wantNum(t, runStructAt(t, in, tables, src, eat, `=Esc['#Hash]`), 2)
	wantNum(t, runStructAt(t, in, tables, src, eat, "=SUM(Esc[A']B])"), 3)
	wantNum(t, runStructAt(t, in, tables, src, eat, "=ROWS(Esc[A']B])"), 1)

	// Errors: unknown table/column/section and out-of-range this-row context.
	wantErr(t, runStructAt(t, in, tables, src, at, "=SUM(NoTable[Qty])"), cell.ErrName)
	wantErr(t, runStructAt(t, in, tables, src, at, "=SUM(Sales[Nope])"), cell.ErrRef)
	wantErr(t, runStructAt(t, in, tables, src, at, "=Sales[[#Totals],[Qty]]"), cell.ErrRef)
	wantErr(t, runStructAt(t, in, tables, src, cell.MakeCoord(0, 0, 1), "=Sales[@Qty]"), cell.ErrValue)
	wantErr(t, runStructAt(t, in, tables, src, cell.MakeCoord(1, 1, 0), "=Sales[@Qty]"), cell.ErrValue)
	wantErr(t, runStructAt(t, in, tables, src, cell.MakeCoord(0, 1, 4), "=[@Qty]"), cell.ErrName)
}

func TestStructuredReferenceParseErrors(t *testing.T) {
	bad := []string{
		"=Sales[]",
		"=Sales[#Nope]",
		"=Sales[[#Headers]",
		"=Sales[[Qty],[Price]]",
		"=Sales[[#Data],[#Headers],[Qty]]",
	}
	for _, f := range bad {
		if _, err := Parse(f, 0); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", f)
		}
	}
}

func TestStructuredReferenceNode(t *testing.T) {
	cases := []struct {
		src  string
		want StructRefNode
	}{
		{"=Sales[Qty]", StructRefNode{Table: "Sales", Column: "Qty", Item: StructData}},
		{"=Sales[[#Headers],[Qty]]", StructRefNode{Table: "Sales", Column: "Qty", Item: StructHeaders}},
		{"=Sales[[#Totals],[Unit Price]]", StructRefNode{Table: "Sales", Column: "Unit Price", Item: StructTotals}},
		{"=Sales[[#All]]", StructRefNode{Table: "Sales", Item: StructAll}},
		{"=Sales[@Qty]", StructRefNode{Table: "Sales", Column: "Qty", Item: StructThisRow}},
		{"=[@Qty]", StructRefNode{Column: "Qty", Item: StructThisRow}},
		{"=Sales[[Qty]:[Price]]", StructRefNode{Table: "Sales", Column: "Qty", Column2: "Price", Item: StructData}},
	}
	for _, tc := range cases {
		n, err := Parse(tc.src, 0)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.src, err)
		}
		sr, ok := n.(*StructRefNode)
		if !ok {
			t.Fatalf("Parse(%q) = %T, want *StructRefNode", tc.src, n)
		}
		if *sr != tc.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tc.src, *sr, tc.want)
		}
	}
}
