package engine

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

func TestRandomDeterminismAndEpoch(t *testing.T) {
	build := func(seed uint64) *Workbook {
		wb := New()
		wb.SetSeed(seed)
		mustSetFormula(t, wb, at(0, 0), "=RAND()")
		mustSetFormula(t, wb, at(1, 0), "=RAND()")
		mustSetFormula(t, wb, at(0, 1), "=RANDBETWEEN(1,1000)")
		return wb
	}
	wb1 := build(123)
	wb2 := build(123)
	if _, err := wb1.Calculate(); err != nil {
		t.Fatal(err)
	}
	if _, err := wb2.Calculate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []cell.Coord{at(0, 0), at(1, 0), at(0, 1)} {
		if wb1.Get(c) != wb2.Get(c) {
			t.Errorf("same seed produced different values at %v: %+v vs %+v", c, wb1.Get(c), wb2.Get(c))
		}
	}
	if wb1.Get(at(0, 0)) == wb1.Get(at(1, 0)) {
		t.Errorf("different anchors produced equal RAND values")
	}
	firstA := wb1.Get(at(0, 0))
	firstB := wb1.Get(at(0, 1))

	if _, err := wb1.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb1.Epoch() != 2 {
		t.Errorf("Epoch = %d, want 2", wb1.Epoch())
	}
	if wb1.Get(at(0, 0)) == firstA || wb1.Get(at(0, 1)) == firstB {
		t.Errorf("new epoch did not refresh RAND values")
	}

	wb3 := build(999)
	if _, err := wb3.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb3.Get(at(0, 0)) == firstA {
		t.Errorf("different seed produced identical RAND value")
	}
}

func TestRandomStableAcrossDynamicPasses(t *testing.T) {
	wb := New()
	wb.SetSeed(5)
	mustSetFormula(t, wb, at(0, 0), `=INDIRECT("B1")`)
	mustSetFormula(t, wb, at(0, 1), "=RAND()")
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}
	if wb.Epoch() != 1 {
		t.Fatalf("Epoch = %d, want 1", wb.Epoch())
	}
	if wb.Get(at(0, 0)) != wb.Get(at(0, 1)) {
		t.Errorf("RAND changed across convergence passes: %+v vs %+v", wb.Get(at(0, 0)), wb.Get(at(0, 1)))
	}
}
