package engine

import (
	"errors"
	"math"
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

func TestInsertDeleteRows(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetValue(t, wb, at(2, 0), cell.NewNumber(3))
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1:A3)")
	mustSetFormula(t, wb, at(0, 2), "=SUM(A1:A3)+A2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 6)

	if err := wb.InsertRows(0, 1, 2); err != nil {
		t.Fatal(err)
	}
	// Row index 1 was blanked and rows >= 1 shifted down by two.
	if v := wb.Get(at(1, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("inserted row A2 = %+v, want empty", v)
	}
	wantNumber(t, wb, at(3, 0), 2)
	wantNumber(t, wb, at(4, 0), 3)
	wantNumber(t, wb, at(0, 1), 6)
	if txt, _ := wb.FormulaText(at(0, 1)); txt != "=SUM(A1:A5)" {
		t.Fatalf("expanded range formula = %q, want =SUM(A1:A5)", txt)
	}
	// The second formula's range expands and its single ref moves.
	if txt, _ := wb.FormulaText(at(0, 2)); txt != "=SUM(A1:A5)+A4" {
		t.Fatalf("formula after insert = %q, want =SUM(A1:A5)+A4", txt)
	}
	wantNumber(t, wb, at(0, 2), 8)

	if err := wb.DeleteRows(0, 1, 1); err != nil {
		t.Fatal(err)
	}
	if txt, _ := wb.FormulaText(at(0, 2)); txt != "=SUM(A1:A4)+A3" {
		t.Fatalf("formula after delete = %q, want =SUM(A1:A4)+A3", txt)
	}
	wantNumber(t, wb, at(0, 2), 8)
	wantNumber(t, wb, at(0, 1), 6)
	wantNumber(t, wb, at(2, 0), 2)
	wantNumber(t, wb, at(3, 0), 3)
}

func TestDeleteWholeRangeBecomesRef(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	mustSetFormula(t, wb, at(3, 1), "=SUM(A1:A2)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if err := wb.DeleteRows(0, 0, 2); err != nil {
		t.Fatal(err)
	}
	if txt, _ := wb.FormulaText(at(1, 1)); txt != "=SUM(#REF!)" {
		t.Fatalf("formula = %q, want =SUM(#REF!)", txt)
	}
	if v := wb.Get(at(1, 1)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("value = %+v, want #REF!", v)
	}
}

func TestInsertDeleteColsAndMeta(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10))
	mustSetValue(t, wb, at(0, 1), cell.NewNumber(20))
	mustSetFormula(t, wb, at(1, 0), "=A1+B1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetSheetMeta(0, SheetMeta{
		Merges:     []MergeRange{{R1: 0, C1: 0, R2: 0, C2: 1}},
		ColWidths:  map[uint32]float64{1: 15},
		RowHeights: map[uint32]float64{0: 30},
		FreezeCols: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := wb.InsertCols(0, 1, 1); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 10)
	if v := wb.Get(at(0, 1)); v.Type != cell.TypeEmpty {
		t.Fatalf("inserted column B1 = %+v, want empty", v)
	}
	wantNumber(t, wb, at(0, 2), 20)
	if txt, _ := wb.FormulaText(at(1, 0)); txt != "=A1+C1" {
		t.Fatalf("formula = %q, want =A1+C1", txt)
	}
	wantNumber(t, wb, at(1, 0), 30)
	if w, ok := wb.ColumnWidth(0, 2); !ok || w != 15 {
		t.Fatalf("column width after insert = %v/%v, want 15 at col 2", w, ok)
	}
	if merges := wb.Merges(0); len(merges) != 1 || merges[0].C2 != 2 {
		t.Fatalf("merges after insert = %+v", merges)
	}
	if rows, cols := wb.Freeze(0); rows != 0 || cols != 1 {
		t.Fatalf("freeze after insert = (%d,%d), want (0,1)", rows, cols)
	}
	if err := wb.DeleteCols(0, 1, 1); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 20)
	if fits := wb.Merges(0); len(fits) != 1 || fits[0].C2 != 1 {
		t.Fatalf("merges after delete = %+v", fits)
	}
}

func TestSpillReshapesWithStructuralEdit(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(3,1)")
	mustSetFormula(t, wb, at(0, 1), "=SUM(A1#)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 6)
	if err := wb.InsertRows(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("A1 after insert = %+v, want empty", v)
	}
	wantNumber(t, wb, at(1, 0), 1)
	wantNumber(t, wb, at(2, 0), 2)
	wantNumber(t, wb, at(3, 0), 3)
	// The sum formula moved down to B2 and its A1# ref shifted to A2#.
	if txt, _ := wb.FormulaText(at(1, 1)); txt != "=SUM(A2#)" {
		t.Fatalf("spill sum formula after insert = %q", txt)
	}
	wantNumber(t, wb, at(1, 1), 6)
}

func TestDeleteSheetRewritesAndUndo(t *testing.T) {
	wb := New()
	dataID, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, cell.MakeCoord(dataID, 0, 0), cell.NewNumber(5))
	mustSetFormula(t, wb, at(0, 0), "=Data!A1*2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 10)

	if err := wb.DeleteSheet(dataID); err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets()) != 1 {
		t.Fatalf("sheets after delete = %v", wb.Sheets())
	}
	if txt, _ := wb.FormulaText(at(0, 0)); txt != "=#REF!*2" {
		t.Fatalf("formula after sheet delete = %q", txt)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("value after sheet delete = %+v, want #REF!", v)
	}

	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	if len(wb.Sheets()) != 2 {
		t.Fatalf("sheets after undo = %v", wb.Sheets())
	}
	if txt, _ := wb.FormulaText(at(0, 0)); txt != "=Data!A1*2" {
		t.Fatalf("formula after undo = %q", txt)
	}
	wantNumber(t, wb, at(0, 0), 10)
	wantNumber(t, wb, cell.MakeCoord(dataID, 0, 0), 5)

	if !wb.Redo() {
		t.Fatal("Redo returned false")
	}
	if len(wb.Sheets()) != 1 {
		t.Fatalf("sheets after redo = %v", wb.Sheets())
	}
}

func TestUndoDeleteSheetRestoresSpill(t *testing.T) {
	wb := New()
	dataID, err := wb.AddSheet("Data")
	if err != nil {
		t.Fatal(err)
	}
	mustSetFormula(t, wb, cell.MakeCoord(dataID, 0, 0), "=SEQUENCE(2,1)")
	mustSetFormula(t, wb, at(0, 0), "=SUM(Data!A1#)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 0), 3)
	if len(wb.PublishSnapshot().Spills) != 1 {
		t.Fatal("expected spill on Data sheet")
	}
	if err := wb.DeleteSheet(dataID); err != nil {
		t.Fatal(err)
	}
	if len(wb.PublishSnapshot().Spills) != 0 {
		t.Fatal("spill not removed with sheet")
	}
	if !wb.Undo() {
		t.Fatal("Undo failed")
	}
	if len(wb.Sheets()) != 2 {
		t.Fatalf("sheets after undo = %+v", wb.Sheets())
	}
	wantNumber(t, wb, at(0, 0), 3)
	if len(wb.PublishSnapshot().Spills) != 1 {
		t.Fatal("spill not restored by undo")
	}
	if v := wb.Get(cell.MakeCoord(dataID, 1, 0)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Fatalf("restored spill ghost = %+v, want 2", v)
	}
	if txt, _ := wb.FormulaText(at(0, 0)); txt != "=SUM(Data!A1#)" {
		t.Fatalf("restored formula = %q", txt)
	}
	if !wb.Redo() {
		t.Fatal("Redo failed")
	}
	if len(wb.Sheets()) != 1 || len(wb.PublishSnapshot().Spills) != 0 {
		t.Fatal("redo did not re-delete sheet/spill")
	}
}

func TestDeleteFirstSheetRemapsIDs(t *testing.T) {
	wb := New()
	second, err := wb.AddSheet("Second")
	if err != nil {
		t.Fatal(err)
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(7))
	mustSetFormula(t, wb, cell.MakeCoord(second, 0, 1), "=Sheet1!A1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, cell.MakeCoord(second, 0, 1), 8)
	if err := wb.DeleteSheet(0); err != nil {
		t.Fatal(err)
	}
	sheets := wb.Sheets()
	if len(sheets) != 1 || sheets[0].Name != "Second" || sheets[0].ID != 0 {
		t.Fatalf("sheets after deleting first = %+v", sheets)
	}
	v := wb.Get(cell.MakeCoord(0, 0, 1))
	if v.Type != cell.TypeError || v.Err != cell.ErrRef {
		t.Fatalf("value after deleting referenced sheet = %+v, want #REF!", v)
	}
}

func TestCopyRangeTranslationAndGhostGuard(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(20))
	mustSetFormula(t, wb, at(0, 1), "=A1+$A$2")
	wb.SetStyles(nil, []string{"General", "0.00"})
	if err := wb.SetCellStyle(at(0, 1), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 30)

	if err := wb.CopyRange(0, 0, 1, 0, 1, at(0, 2)); err != nil {
		t.Fatal(err)
	}
	if txt, _ := wb.FormulaText(at(0, 2)); txt != "=B1+$A$2" {
		t.Fatalf("copied formula = %q, want =B1+$A$2", txt)
	}
	wantNumber(t, wb, at(0, 2), 50)
	if st := wb.CellStyle(at(0, 2)); st != 1 {
		t.Fatalf("copied style = %d, want 1", st)
	}

	// Spill ghosts reject pastes.
	mustSetFormula(t, wb, at(0, 4), "=SEQUENCE(3,1)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if err := wb.CopyRange(0, 0, 0, 0, 0, at(1, 4)); !errors.Is(err, ErrSpillProtected) {
		t.Fatalf("copy into spill ghost error = %v, want ErrSpillProtected", err)
	}
}

func TestMoveRangeRewritesPrecedents(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetValue(t, wb, at(1, 0), cell.NewNumber(2))
	mustSetFormula(t, wb, at(0, 2), "=$A$1+A2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 2), 3)

	if err := wb.MoveRange(0, 0, 0, 0, 0, at(0, 1)); err != nil {
		t.Fatal(err)
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("source A1 after move = %+v, want empty", v)
	}
	wantNumber(t, wb, at(0, 1), 1)
	if txt, _ := wb.FormulaText(at(0, 2)); txt != "=$B$1+A2" {
		t.Fatalf("precedent formula after move = %q, want =$B$1+A2", txt)
	}
	wantNumber(t, wb, at(0, 2), 3)

	if !wb.Undo() {
		t.Fatal("Undo returned false")
	}
	wantNumber(t, wb, at(0, 0), 1)
	if txt, _ := wb.FormulaText(at(0, 2)); txt != "=$A$1+A2" {
		t.Fatalf("formula after undo = %q", txt)
	}
}

func TestUndoRedoHistory(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=A1*2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(0, 1), 2)
	if u, _ := wb.UndoDepth(); u != 2 {
		t.Fatalf("undo depth = %d, want 2", u)
	}
	if wb.LastCommand() != "SetFormula" {
		t.Fatalf("last command = %q", wb.LastCommand())
	}
	if !wb.Undo() {
		t.Fatal("Undo 1 failed")
	}
	if _, ok := wb.FormulaText(at(0, 1)); ok {
		t.Fatal("formula still present after undo")
	}
	if !wb.Undo() {
		t.Fatal("Undo 2 failed")
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("A1 after second undo = %+v, want empty", v)
	}
	if !wb.Redo() || !wb.Redo() {
		t.Fatal("Redo failed")
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(0, 1), 2)
	// A new edit truncates the redo stack.
	if !wb.Undo() {
		t.Fatal("Undo failed")
	}
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(5))
	if wb.CanRedo() {
		t.Fatal("redo stack should be truncated by a new edit")
	}
	if _, r := wb.UndoDepth(); r != 0 {
		t.Fatalf("redo depth = %d, want 0", r)
	}
}

func TestUndoRedoSpillFootprint(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), "=SEQUENCE(2,1)")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, at(1, 0), 2)
	if len(wb.PublishSnapshot().Spills) != 1 {
		t.Fatal("expected active spill")
	}
	if !wb.Undo() {
		t.Fatal("Undo failed")
	}
	if v := wb.Get(at(0, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("anchor after undo = %+v, want empty", v)
	}
	if v := wb.Get(at(1, 0)); v.Type != cell.TypeEmpty {
		t.Fatalf("ghost after undo = %+v, want empty", v)
	}
	if len(wb.PublishSnapshot().Spills) != 0 {
		t.Fatal("spill still present after undo")
	}
	if !wb.Redo() {
		t.Fatal("Redo failed")
	}
	wantNumber(t, wb, at(0, 0), 1)
	wantNumber(t, wb, at(1, 0), 2)
	if len(wb.PublishSnapshot().Spills) != 1 {
		t.Fatal("spill missing after redo")
	}
}

func TestUndoDisabled(t *testing.T) {
	wb := New()
	wb.SetUndoEnabled(false)
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	if wb.CanUndo() {
		t.Fatal("history recorded with undo disabled")
	}
	wb.SetUndoEnabled(true)
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(2))
	if !wb.Undo() {
		t.Fatal("Undo failed")
	}
	wantNumber(t, wb, at(0, 0), 1)
	wb.ClearHistory()
	if wb.CanUndo() || wb.CanRedo() {
		t.Fatal("history not cleared")
	}
}

func TestGoalSeekConvergesAndRollsBack(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(1))
	mustSetFormula(t, wb, at(0, 1), "=3*A1+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	root, err := wb.GoalSeek(at(0, 1), 10, at(0, 0))
	if err != nil {
		t.Fatalf("GoalSeek: %v", err)
	}
	if math.Abs(root-3) > 1e-5 {
		t.Fatalf("GoalSeek root = %v, want 3", root)
	}
	wantNumber(t, wb, at(0, 0), root)
	wantNumber(t, wb, at(0, 1), 10)

	if !wb.Undo() {
		t.Fatal("Undo after GoalSeek failed")
	}
	wantNumber(t, wb, at(0, 0), 1)

	// Non-linear root: x^2 = 4 starting from 0.
	mustSetFormula(t, wb, at(0, 1), "=A1^2")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.GoalSeek(at(0, 1), 4, at(0, 0)); err != nil {
		t.Fatalf("GoalSeek quadratic: %v", err)
	}
	if got := math.Abs(wb.Get(at(0, 0)).Num); math.Abs(got-2) > 1e-4 {
		t.Fatalf("quadratic root = %v, want +/-2", got)
	}

	// No root: x^2 + 1 = 0 has no real solution; roll back cleanly.
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(0))
	mustSetFormula(t, wb, at(0, 1), "=A1^2+1")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.GoalSeek(at(0, 1), 0, at(0, 0)); !errors.Is(err, ErrGoalSeekNoRoot) {
		t.Fatalf("GoalSeek no-root error = %v, want ErrGoalSeekNoRoot", err)
	}
	wantNumber(t, wb, at(0, 0), 0)
	wantNumber(t, wb, at(0, 1), 1)
}
