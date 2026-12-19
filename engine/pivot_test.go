package engine

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

func TestGetPivotDataWorkbook(t *testing.T) {
	wb := New()
	str := func(s string) cell.CellValue { return cell.NewString(wb.Intern(s)) }
	recs := []PivotRecord{
		{"Region": str("East"), "Product": str("Widget"), "Sales": cell.NewNumber(100), "Units": cell.NewNumber(2)},
		{"Region": str("East"), "Product": str("Gadget"), "Sales": cell.NewNumber(50), "Units": cell.NewNumber(1)},
		{"Region": str("West"), "Product": str("Widget"), "Sales": cell.NewNumber(200), "Units": cell.NewNumber(4)},
	}
	if err := wb.SetPivotTable(PivotTable{
		Name:  "Pivot1",
		Sheet: 0,
		R1:    2, C1: 0, R2: 6, C2: 2,
		Fields:    []string{"Region", "Product", "Sales", "Units"},
		RowFields: []string{"Region"},
		ColFields: []string{"Product"},
		DataFields: []PivotDataField{
			{Name: "Sum of Sales", Field: "Sales", Aggregation: "sum"},
			{Name: "Avg Units", Field: "Units", Aggregation: "average"},
			{Name: "Count", Field: "Region", Aggregation: "count"},
			{Name: "Count Units", Field: "Units", Aggregation: "countNums"},
		},
		Records: recs,
	}); err != nil {
		t.Fatal(err)
	}
	formulas := []struct {
		cell cell.Coord
		text string
	}{
		{at(9, 0), `=GETPIVOTDATA("Sum of Sales",$A$3)`},
		{at(9, 1), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","East")`},
		{at(9, 2), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","East","Product","Widget")`},
		{at(9, 3), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","(All)")`},
		{at(9, 4), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","Nope")`},
		{at(9, 5), `=GETPIVOTDATA("Avg Units",$A$3,"Region","West")`},
		{at(9, 6), `=GETPIVOTDATA("Count",$A$3,"Region","East")`},
		{at(9, 7), `=GETPIVOTDATA("Count Units",$A$3,"Region","East")`},
		{at(9, 8), `=GETPIVOTDATA("Unknown",$A$3)`},
		{at(9, 9), `=GETPIVOTDATA("Sum of Sales","Pivot1","Region","West")`},
		{at(9, 10), `=GETPIVOTDATA("Sales",$A$3)`},
	}
	for _, f := range formulas {
		mustSetFormula(t, wb, f.cell, f.text)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(9, 0), 350)
	wantNumber(t, wb, at(9, 1), 150)
	wantNumber(t, wb, at(9, 2), 100)
	wantNumber(t, wb, at(9, 3), 350)
	if v := wb.Get(at(9, 4)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("unknown item = %+v, want #REF!", v)
	}
	wantNumber(t, wb, at(9, 5), 4)
	wantNumber(t, wb, at(9, 6), 2)
	wantNumber(t, wb, at(9, 7), 2)
	if v := wb.Get(at(9, 8)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("unknown data field = %+v, want #REF!", v)
	}
	wantNumber(t, wb, at(9, 9), 200)
	wantNumber(t, wb, at(9, 10), 350) // source field name accepted
	if got := wb.PivotTables(); len(got) != 1 || got[0].Name != "Pivot1" {
		t.Fatalf("PivotTables = %+v", got)
	}
	snap := wb.PublishSnapshot()
	if len(snap.Pivots) != 1 {
		t.Fatalf("snapshot pivots = %+v", snap.Pivots)
	}
	data, err := MarshalCalcBin(wb)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := UnmarshalCalcBin(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, reloaded, at(9, 1), 150)
	if piv, ok := reloaded.PivotTable("pivot1"); !ok || len(piv.Records) != 3 {
		t.Fatalf("calcbin pivot = %+v ok=%v", piv, ok)
	}
	if !wb.DeletePivotTable("pivot1") {
		t.Fatal("DeletePivotTable returned false")
	}
	if _, ok := wb.PivotTable("Pivot1"); ok {
		t.Fatal("pivot table still present after delete")
	}
}
