package engine

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/columnar"
)

func TestSnapshotColumnarTable(t *testing.T) {
	wb := New()
	set := func(c cell.Coord, v cell.CellValue) {
		t.Helper()
		if err := wb.SetValue(c, v); err != nil {
			t.Fatal(err)
		}
	}
	// Columns A: Amount (number + empty), B: Region (string),
	// C: Active (bool), D: Note (mixed error/number/string).
	set(cell.MakeCoord(0, 0, 0), cell.NewNumber(10))
	set(cell.MakeCoord(0, 1, 0), cell.NewNumber(20))
	set(cell.MakeCoord(0, 0, 1), cell.NewString(wb.Intern("East")))
	set(cell.MakeCoord(0, 1, 1), cell.NewString(wb.Intern("West")))
	set(cell.MakeCoord(0, 2, 1), cell.NewString(wb.Intern("East")))
	set(cell.MakeCoord(0, 0, 2), cell.NewBool(true))
	set(cell.MakeCoord(0, 1, 2), cell.NewBool(false))
	set(cell.MakeCoord(0, 2, 2), cell.NewBool(true))
	set(cell.MakeCoord(0, 0, 3), cell.NewError(cell.ErrDiv0))
	set(cell.MakeCoord(0, 1, 3), cell.NewNumber(5))
	if err := wb.SetFormula(cell.MakeCoord(0, 2, 3), `="x"`); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	snap := wb.PublishSnapshot()

	headers := []string{"Amount", "Region", "Active", "Note"}
	tbl, err := snap.ColumnarTable(0, 0, 0, 2, 3, headers)
	if err != nil {
		t.Fatalf("ColumnarTable: %v", err)
	}
	if tbl.Len() != 3 || tbl.NumColumns() != 4 || tbl.Name() != "Sheet1" {
		t.Fatalf("table metadata = %+v", tbl)
	}
	amount, _ := tbl.Column("Amount")
	if amount.Kind() != columnar.KindNumber || amount.Len() != 3 || amount.NullCount() != 1 {
		t.Errorf("Amount column = %+v", amount)
	}
	if v, ok := amount.Number(0); !ok || v != 10 {
		t.Errorf("Amount[0] = %v,%v", v, ok)
	}
	if _, ok := amount.Number(2); ok {
		t.Errorf("Amount[2] should be null")
	}
	region, _ := tbl.Column("Region")
	if region.Kind() != columnar.KindString {
		t.Errorf("Region kind = %v", region.Kind())
	}
	if v, _ := region.String(2); v != "East" {
		t.Errorf("Region[2] = %q", v)
	}
	active, _ := tbl.Column("Active")
	if active.Kind() != columnar.KindBool {
		t.Errorf("Active kind = %v", active.Kind())
	}
	if v, ok := active.Bool(1); !ok || v {
		t.Errorf("Active[1] = %v,%v", v, ok)
	}
	note, _ := tbl.Column("Note")
	if note.Kind() != columnar.KindString {
		t.Errorf("Note kind = %v, want string for mixed column", note.Kind())
	}
	if v, _ := note.String(0); v != "#DIV/0!" {
		t.Errorf("Note[0] = %q", v)
	}
	if v, _ := note.String(1); v != "5" {
		t.Errorf("Note[1] = %q", v)
	}
	if v, _ := note.String(2); v != "x" {
		t.Errorf("Note[2] = %q", v)
	}

	// Default headers use column letters.
	def, err := snap.ColumnarTable(0, 0, 0, 1, 1, nil)
	if err != nil {
		t.Fatalf("default headers: %v", err)
	}
	if got := def.Names(); len(got) != 2 || got[0] != "A" || got[1] != "B" {
		t.Errorf("default names = %v", got)
	}

	if _, err := snap.ColumnarTable(0, 0, 0, 1, 1, []string{"OnlyOne"}); err == nil {
		t.Error("header count mismatch should fail")
	}
	if _, err := snap.ColumnarTable(0, 0, 0, 1, 1, []string{"Dup", "Dup"}); err == nil {
		t.Error("duplicate headers should fail")
	}
	if _, err := snap.ColumnarTable(1, 0, 0, 1, 1, nil); err == nil {
		t.Error("missing sheet should fail")
	}
	if _, err := snap.ColumnarTable(0, 2, 0, 1, 1, nil); err == nil {
		t.Error("inverted range should fail")
	}
}

func TestSnapshotColumnarTableFromTable(t *testing.T) {
	wb := New()
	// Table A1:B5: header row 0, data rows 1..3, totals row 4.
	tbl := Table{
		Name: "Sales", Sheet: 0,
		R1: 0, C1: 0, R2: 4, C2: 1,
		HeaderRows: 1, TotalsRows: 1,
		Columns: []string{"Item", "Value"},
	}
	if err := wb.SetTable(tbl); err != nil {
		t.Fatal(err)
	}
	put := func(r, c uint32, s string) {
		t.Helper()
		if err := wb.SetValue(cell.MakeCoord(0, r, c), cell.NewString(wb.Intern(s))); err != nil {
			t.Fatal(err)
		}
	}
	put(0, 0, "Item")
	put(0, 1, "Value")
	// Data rows: column A strings, column B numbers; use SetValue directly for numbers.
	if err := wb.SetValue(cell.MakeCoord(0, 1, 0), cell.NewString(wb.Intern("Pen"))); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 1, 1), cell.NewNumber(2)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 2, 0), cell.NewString(wb.Intern("Book"))); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 2, 1), cell.NewNumber(5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 3, 0), cell.NewString(wb.Intern("Bag"))); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(cell.MakeCoord(0, 3, 1), cell.NewNumber(3)); err != nil {
		t.Fatal(err)
	}
	put(4, 0, "Total")
	if err := wb.SetValue(cell.MakeCoord(0, 4, 1), cell.NewNumber(10)); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	snap := wb.PublishSnapshot()

	got, err := snap.ColumnarTableFromTable("sales")
	if err != nil {
		t.Fatalf("ColumnarTableFromTable: %v", err)
	}
	if got.Len() != 3 || got.Name() != "Sales" {
		t.Fatalf("table = %+v", got)
	}
	item, _ := got.Column("Item")
	if v, _ := item.String(1); v != "Book" {
		t.Errorf("Item[1] = %q, want Book", v)
	}
	value, _ := got.Column("Value")
	if v, ok := value.Number(2); !ok || v != 3 {
		t.Errorf("Value[2] = %v,%v, want 3", v, ok)
	}

	if _, err := snap.ColumnarTableFromTable("Missing"); err == nil {
		t.Error("missing table should fail")
	}
}
