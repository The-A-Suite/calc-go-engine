package engine

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

func TestMetaFunctionsInWorkbook(t *testing.T) {
	wb := New()
	if _, err := wb.AddSheet("Data"); err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, at(0, 0), "=1+2")
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(7))
	mustSetFormula(t, wb, at(0, 1), "=FORMULATEXT(A1)")
	mustSetFormula(t, wb, at(1, 1), "=ISFORMULA(A1)")
	mustSetFormula(t, wb, at(2, 1), "=SHEET()")
	mustSetFormula(t, wb, at(3, 1), "=SHEETS()")
	mustSetFormula(t, wb, at(4, 1), `=CELL("address",A1)`)
	mustSetFormula(t, wb, at(5, 1), `=CELL("width",A1)`)
	if err := wb.SetSheetMeta(0, SheetMeta{ColWidths: map[uint32]float64{0: 20}}); err != nil {
		t.Fatal(err)
	}

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 3)
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeString || wb.String(v.Handle) != "=1+2" {
		t.Errorf("FORMULATEXT(A1) = %+v", v)
	}
	if v := wb.Get(at(1, 1)); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("ISFORMULA(A1) = %+v, want TRUE", v)
	}
	wantNumber(t, wb, at(2, 1), 1)
	wantNumber(t, wb, at(3, 1), 2)
	if v := wb.Get(at(4, 1)); v.Type != cell.TypeString || wb.String(v.Handle) != "$A$1" {
		t.Errorf(`CELL("address",A1) = %+v`, v)
	}
	wantNumber(t, wb, at(5, 1), 20)
}
