package engine

import (
	"strings"
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

func TestInternerEpochSweep(t *testing.T) {
	wb := New()
	wb.SetMaxInternedBytes(120)
	keep := strings.Repeat("a", 40)
	drop := strings.Repeat("b", 40)
	add := strings.Repeat("c", 40)
	idKeep := wb.Intern(keep)
	idDrop := wb.Intern(drop)
	mustSetValue(t, wb, at(0, 0), cell.NewString(idKeep))
	mustSetValue(t, wb, at(1, 0), cell.NewString(idDrop))
	idAdd := wb.Intern(add)
	if idAdd == 0 {
		t.Fatal("Intern(add) failed")
	}
	mustSetValue(t, wb, at(1, 0), cell.NewString(idAdd))
	if got := wb.InternedBytes(); got != 120 {
		t.Fatalf("InternedBytes = %d, want 120", got)
	}

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if got := wb.InternedBytes(); got != 80 {
		t.Fatalf("after sweep InternedBytes = %d, want 80", got)
	}
	if wb.String(idDrop) != "" {
		t.Fatalf("overwritten string still present: %q", wb.String(idDrop))
	}
	if wb.String(idKeep) != keep || wb.String(idAdd) != add {
		t.Fatal("live strings were swept")
	}
}

func TestInternerSweepPinsSnapshots(t *testing.T) {
	wb := New()
	wb.SetMaxInternedBytes(120)
	oldVal := strings.Repeat("x", 40)
	newVal := strings.Repeat("y", 40)
	deadVal := strings.Repeat("z", 40)
	oldID := wb.Intern(oldVal)
	mustSetValue(t, wb, at(0, 0), cell.NewString(oldID))
	snap := wb.PublishSnapshot()

	newID := wb.Intern(newVal)
	mustSetValue(t, wb, at(0, 0), cell.NewString(newID))
	deadID := wb.Intern(deadVal)
	if wb.InternedBytes() != 120 {
		t.Fatalf("InternedBytes = %d, want 120", wb.InternedBytes())
	}

	freed := wb.SweepInterner()
	if freed != 1 {
		t.Fatalf("SweepInterner freed %d, want 1", freed)
	}
	if wb.String(deadID) != "" {
		t.Fatalf("dead string still present: %q", wb.String(deadID))
	}
	if wb.String(newID) != newVal {
		t.Fatal("live current value was swept")
	}
	v := snap.CellAt(at(0, 0))
	if v.Type != cell.TypeString || snap.In.Get(v.Handle) != oldVal {
		t.Fatalf("snapshot value lost after sweep: %+v %q", v, snap.In.Get(v.Handle))
	}
}

func TestInternerCeilingReturnsNumError(t *testing.T) {
	wb := New()
	existing := strings.Repeat("z", 40)
	result := strings.Repeat("q", 40)
	formula := `="` + result + `"`
	id := wb.Intern(existing)
	mustSetValue(t, wb, at(0, 0), cell.NewString(id))
	limit := int64(len(existing) + len(formula) + len(result) - 1)
	wb.SetMaxInternedBytes(limit)
	mustSetFormula(t, wb, at(1, 0), formula)

	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	v := wb.Get(at(1, 0))
	if v.Type != cell.TypeError || v.Err != cell.ErrNum {
		t.Fatalf("over-ceiling formula = %+v, want #NUM!", v)
	}
}
