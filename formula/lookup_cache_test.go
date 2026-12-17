package formula

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/intern"
)

type versionedSource struct {
	cells   mapSource
	version uint64
}

func (s *versionedSource) CellAt(c cell.Coord) cell.CellValue {
	return s.cells.CellAt(c)
}

func (s *versionedSource) RangeVersion(sheet uint16, r1, c1, r2, c2 uint32) uint64 {
	return s.version
}

func mustProgram(t *testing.T, f string) *Program {
	t.Helper()
	n, err := Parse(f, 0)
	if err != nil {
		t.Fatalf("Parse(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	return p
}

func runProgram(t *testing.T, vm *VM, p *Program) cell.CellValue {
	t.Helper()
	v, err := vm.Run(p)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	cell.AssertValid(v)
	return v
}

func TestLookupHashCache(t *testing.T) {
	in := intern.New()
	cells := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern("a")),
		cell.MakeCoord(0, 0, 1): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewString(in.Intern("b")),
		cell.MakeCoord(0, 1, 1): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 0): cell.NewString(in.Intern("b")),
		cell.MakeCoord(0, 2, 1): cell.NewNumber(3),
		cell.MakeCoord(0, 3, 0): cell.NewString(in.Intern("c")),
		cell.MakeCoord(0, 3, 1): cell.NewNumber(4),

		cell.MakeCoord(0, 0, 3): cell.NewString(in.Intern("x")),
		cell.MakeCoord(0, 0, 4): cell.NewString(in.Intern("y")),
		cell.MakeCoord(0, 0, 5): cell.NewString(in.Intern("z")),
		cell.MakeCoord(0, 1, 3): cell.NewNumber(10),
		cell.MakeCoord(0, 1, 4): cell.NewNumber(20),
		cell.MakeCoord(0, 1, 5): cell.NewNumber(30),
	}
	src := &versionedSource{cells: cells, version: 1}
	vm := NewVM(in, src)

	wantNum(t, runProgram(t, vm, mustProgram(t, `=VLOOKUP("b",A1:B4,2,FALSE)`)), 2)
	if len(vm.lookupCache) != 1 {
		t.Fatalf("lookup cache entries = %d, want 1", len(vm.lookupCache))
	}
	wantNum(t, runProgram(t, vm, mustProgram(t, `=VLOOKUP("B",A1:B4,2,FALSE)`)), 2)
	if len(vm.lookupCache) != 1 {
		t.Errorf("case-insensitive lookup rebuilt cache: %d entries", len(vm.lookupCache))
	}
	wantNum(t, runProgram(t, vm, mustProgram(t, `=MATCH("b",A1:A4,0)`)), 2)
	wantNum(t, runProgram(t, vm, mustProgram(t, `=XLOOKUP("b",A1:A4,B1:B4,0,0,-1)`)), 3)
	wantNum(t, runProgram(t, vm, mustProgram(t, `=HLOOKUP("y",D1:F2,2,FALSE)`)), 20)
	wantNum(t, runProgram(t, vm, mustProgram(t, `=VLOOKUP("b*",A1:B4,2,FALSE)`)), 2)

	// A version bump invalidates cached indices.
	cells[cell.MakeCoord(0, 1, 1)] = cell.NewNumber(20)
	src.version = 2
	wantNum(t, runProgram(t, vm, mustProgram(t, `=VLOOKUP("b",A1:B4,2,FALSE)`)), 20)
	if len(vm.lookupCache) < 2 {
		t.Errorf("version bump did not add a new cache entry: %d", len(vm.lookupCache))
	}
}

func TestLookupCacheFallsBackForErrorsAndEmpty(t *testing.T) {
	in := intern.New()
	cells := mapSource{
		cell.MakeCoord(0, 4, 0): cell.NewError(cell.ErrDiv0),
		cell.MakeCoord(0, 5, 0): cell.NewString(in.Intern("z")),
		cell.MakeCoord(0, 0, 7): cell.NewEmpty(),
		cell.MakeCoord(0, 1, 7): cell.NewNumber(5),
	}
	src := &versionedSource{cells: cells, version: 1}
	vm := NewVM(in, src)

	// MATCH propagates an error key encountered before the match.
	wantErr(t, runProgram(t, vm, mustProgram(t, `=MATCH("z",A5:A6,0)`)), cell.ErrDiv0)
	// Zero matches an empty cell through the non-transitive equality path.
	wantNum(t, runProgram(t, vm, mustProgram(t, `=MATCH(0,H1:H2,0)`)), 1)
	wantNum(t, runProgram(t, vm, mustProgram(t, `=MATCH(5,H1:H2,0)`)), 2)
}

type benchGridSource struct {
	rows    int
	version uint64
}

func (s *benchGridSource) CellAt(c cell.Coord) cell.CellValue {
	if int(c.Row()) >= s.rows {
		return cell.NewEmpty()
	}
	switch c.Col() {
	case 0:
		return cell.NewNumber(float64(c.Row()) + 1)
	case 1:
		return cell.NewNumber(float64(c.Row()+1) * 2)
	}
	return cell.NewEmpty()
}

func (s *benchGridSource) RangeVersion(sheet uint16, r1, c1, r2, c2 uint32) uint64 {
	return s.version
}

func BenchmarkVLookupTable_50k(b *testing.B) {
	const rows = 50000
	src := &benchGridSource{rows: rows, version: 1}
	in := intern.New()
	n, err := Parse("=VLOOKUP(49999,A1:B50000,2,FALSE)", 0)
	if err != nil {
		b.Fatalf("Parse: %v", err)
	}
	p, err := Compile(n)
	if err != nil {
		b.Fatalf("Compile: %v", err)
	}
	vm := NewVM(in, src)
	if v, err := vm.Run(p); err != nil || v.Type != cell.TypeNumber || v.Num != 99998 {
		b.Fatalf("warmup: %+v, %v", v, err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := vm.Run(p)
		if err != nil {
			b.Fatalf("Run: %v", err)
		}
		if v.Type != cell.TypeNumber || v.Num != 99998 {
			b.Fatalf("result = %+v, want 99998", v)
		}
	}
}
