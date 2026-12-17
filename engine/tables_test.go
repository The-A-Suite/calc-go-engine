package engine

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

func TestTableAPI(t *testing.T) {
	wb := New()
	tbl := Table{
		Name:       "Sales",
		Sheet:      0,
		R1:         0,
		C1:         0,
		R2:         3,
		C2:         1,
		HeaderRows: 1,
		Columns:    []string{"Item", "Amount"},
	}
	if err := wb.SetTable(tbl); err != nil {
		t.Fatalf("SetTable: %v", err)
	}
	got, ok := wb.Table("sales")
	if !ok || got.Name != "Sales" || len(got.Columns) != 2 {
		t.Fatalf("Table(sales) = %+v, %v", got, ok)
	}
	if all := wb.Tables(); len(all) != 1 || all[0].Name != "Sales" {
		t.Errorf("Tables() = %+v", all)
	}
	snap := wb.PublishSnapshot()
	if st, ok := snap.Table("SALES"); !ok || st.R2 != 3 {
		t.Errorf("Snapshot.Table = %+v, %v", st, ok)
	}

	bad := []Table{
		{Name: "A1", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0, Columns: []string{"X"}},
		{Name: "Bad Name", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0, Columns: []string{"X"}},
		{Name: "MissingSheet", Sheet: 4, R1: 0, C1: 0, R2: 1, C2: 0, Columns: []string{"X"}},
		{Name: "Width", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1, Columns: []string{"X"}},
		{Name: "Dup", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 1, Columns: []string{"X", "x"}},
		{Name: "EmptyCol", Sheet: 0, R1: 0, C1: 0, R2: 1, C2: 0, Columns: []string{" "}},
		{Name: "Tall", Sheet: 0, R1: 0, C1: 0, R2: 0, C2: 0, HeaderRows: 1, TotalsRows: 1, Columns: []string{"X"}},
	}
	for _, b := range bad {
		if err := wb.SetTable(b); err == nil {
			t.Errorf("SetTable(%+v) succeeded, want error", b)
		}
	}

	if !wb.DeleteTable("SALES") || wb.DeleteTable("Sales") {
		t.Error("DeleteTable should report existence")
	}
	if _, ok := wb.Table("Sales"); ok {
		t.Error("deleted table still present")
	}
}

func TestStructuredReferencesWorkbook(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewString(wb.Intern("Item")))
	mustSetValue(t, wb, at(0, 1), cell.NewString(wb.Intern("Qty")))
	mustSetValue(t, wb, at(0, 2), cell.NewString(wb.Intern("Price")))
	mustSetValue(t, wb, at(0, 3), cell.NewString(wb.Intern("Total")))

	rows := [][3]float64{{2, 3}, {4, 5}, {6, 7}}
	for i, r := range rows {
		row := uint32(i + 1)
		mustSetValue(t, wb, at(row, 0), cell.NewString(wb.Intern("item")))
		mustSetValue(t, wb, at(row, 1), cell.NewNumber(r[0]))
		mustSetValue(t, wb, at(row, 2), cell.NewNumber(r[1]))
	}
	if err := wb.SetTable(Table{
		Name:       "Sales",
		Sheet:      0,
		R1:         0,
		C1:         0,
		R2:         3,
		C2:         3,
		HeaderRows: 1,
		Columns:    []string{"Item", "Qty", "Price", "Total"},
	}); err != nil {
		t.Fatalf("SetTable: %v", err)
	}

	// Table column formulas use implicit/this-row references to other columns.
	for row := uint32(1); row <= 3; row++ {
		mustSetFormula(t, wb, at(row, 3), "=[@Qty]*[@Price]")
	}
	mustSetFormula(t, wb, at(0, 5), "=SUM(Sales[Total])")
	mustSetFormula(t, wb, at(1, 5), "=Sales[[#Headers],[Price]]")
	mustSetFormula(t, wb, at(2, 5), "=SUM(Sales)")
	mustSetFormula(t, wb, at(3, 5), "=SUM(Sales[[#Data],[Qty]:[Price]])")
	mustSetFormula(t, wb, at(4, 5), "=[@Qty]") // outside any table
	if err := wb.SetName(DefinedName{Name: "Grand", Sheet: -1, Formula: "SUM(Sales[Total])"}); err != nil {
		t.Fatalf("SetName: %v", err)
	}
	mustSetFormula(t, wb, at(5, 5), "=Grand")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 3), 6)
	wantNumber(t, wb, at(2, 3), 20)
	wantNumber(t, wb, at(3, 3), 42)
	wantNumber(t, wb, at(0, 5), 68)
	if v := wb.Get(at(1, 5)); v.Type != cell.TypeString || wb.String(v.Handle) != "Price" {
		t.Errorf("F2 = %+v, want \"Price\"", v)
	}
	wantNumber(t, wb, at(2, 5), 95) // Qty + Price + Total data bodies
	wantNumber(t, wb, at(3, 5), 27)
	if v := wb.Get(at(4, 5)); v.Type != cell.TypeError || v.Err != cell.ErrName {
		t.Errorf("F5 = %+v, want #NAME?", v)
	}
	wantNumber(t, wb, at(5, 5), 68)

	snap := wb.PublishSnapshot()
	if got, ok := snap.Table("Sales"); !ok || got.Name != "Sales" {
		t.Errorf("snapshot table = %+v, %v", got, ok)
	}
	if formula, ok := snap.FormulaText(at(1, 3)); !ok || formula != "=[@Qty]*[@Price]" {
		t.Errorf("table formula round-trip = %q, %v", formula, ok)
	}
}
