package engine

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/pkg/format"
)

func TestLocalizedFormulaInput(t *testing.T) {
	wb := New()
	wb.SetInputLocale(format.InputDE)
	if err := wb.SetLocalizedFormula(at(0, 0), "=SUMME(1,5;2)"); err != nil {
		t.Fatalf("SetLocalizedFormula: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(1, 0), `=SUMME({1\2;3\4})`); err != nil {
		t.Fatalf("SetLocalizedFormula array: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(2, 0), "=WENN(WAHR;1,5;0)"); err != nil {
		t.Fatalf("SetLocalizedFormula IF: %v", err)
	}
	if err := wb.SetLocalizedFormula(at(3, 0), `=ZAHLENWERT("1.234,5")`); err != nil {
		t.Fatalf("SetLocalizedFormula NUMBERVALUE: %v", err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 3.5)
	wantNumber(t, wb, at(1, 0), 10)
	wantNumber(t, wb, at(2, 0), 1.5)
	wantNumber(t, wb, at(3, 0), 1234.5)

	if text, ok := wb.FormulaText(at(0, 0)); !ok || text != "=SUM(1.5,2)" {
		t.Errorf("canonical formula text = %q, %v; want =SUM(1.5,2)", text, ok)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeNumber || v.Num != 3.5 {
		t.Errorf("A1 = %+v", v)
	}
}
