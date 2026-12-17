package engine

import (
	"testing"
	"time"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

func TestDynamicDependencies(t *testing.T) {
	wb := New()
	mustSetValue(t, wb, at(0, 0), cell.NewNumber(10)) // A1
	mustSetFormula(t, wb, at(1, 0), "=3+4")           // A2 = 7
	mustSetFormula(t, wb, at(0, 2), "=1+1")           // C1 = 2
	mustSetFormula(t, wb, at(0, 1), `=INDIRECT("A"&C1)`)
	mustSetFormula(t, wb, at(0, 3), "=OFFSET(A1,1,0)")
	mustSetFormula(t, wb, at(0, 4), "=SUM(OFFSET(A1,1,0,1,1))")

	patch, err := wb.Calculate()
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(1, 0), 7)
	wantNumber(t, wb, at(0, 2), 2)
	wantNumber(t, wb, at(0, 1), 7)
	wantNumber(t, wb, at(0, 3), 7)
	wantNumber(t, wb, at(0, 4), 7)

	seen := make(map[cell.Coord]bool)
	for _, p := range patch.Cells {
		if seen[p.Coord] {
			t.Errorf("duplicate patch entry for %v", p.Coord)
		}
		seen[p.Coord] = true
	}
	for i := 1; i < len(patch.Cells); i++ {
		if patch.Cells[i-1].Coord > patch.Cells[i].Coord {
			t.Fatalf("patch cells are not sorted")
		}
	}
}

func TestDynamicDependencyCycleZeroed(t *testing.T) {
	wb := New()
	mustSetFormula(t, wb, at(0, 0), `=INDIRECT("A1")`)
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	wantNumber(t, wb, at(0, 0), 0)
}

func TestWaveClockFrozen(t *testing.T) {
	wb := New()
	base := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	calls := 0
	wb.SetClock(func() time.Time {
		now := base.Add(time.Duration(calls) * time.Second)
		calls++
		return now
	})
	mustSetFormula(t, wb, at(0, 0), "=NOW()")
	mustSetFormula(t, wb, at(0, 1), "=NOW()")
	mustSetFormula(t, wb, at(1, 0), "=TODAY()")

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	first := wb.Get(at(0, 0))
	second := wb.Get(at(0, 1))
	if first.Type != cell.TypeNumber || second.Type != cell.TypeNumber {
		t.Fatalf("NOW results = %+v / %+v", first, second)
	}
	if first.Num != second.Num {
		t.Errorf("NOW values differ within one wave: %v vs %v", first.Num, second.Num)
	}
	if calls != 1 {
		t.Errorf("clock called %d times in one wave, want 1", calls)
	}
	if v := wb.Get(at(1, 0)); v.Type != cell.TypeNumber {
		t.Errorf("TODAY = %+v, want number", v)
	}

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if calls != 2 {
		t.Errorf("clock called %d times after two waves, want 2", calls)
	}
	next := wb.Get(at(0, 0))
	if next.Type != cell.TypeNumber || next.Num <= first.Num {
		t.Errorf("second wave NOW = %+v, want > %v", next, first.Num)
	}
	if other := wb.Get(at(0, 1)); other.Num != next.Num {
		t.Errorf("second wave NOW values differ: %v vs %v", next.Num, other.Num)
	}
}
