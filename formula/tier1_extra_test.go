package formula

import (
	"math"
	"runtime"
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/intern"
)

func TestAggregateFunction(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3), // A3
		cell.MakeCoord(0, 3, 0): cell.NewNumber(4), // A4
		cell.MakeCoord(0, 4, 0): cell.NewError(cell.ErrDiv0),
		cell.MakeCoord(0, 0, 2): cell.NewString(in.Intern("x")), // C1
	}

	wantNum(t, run(t, in, src, "=AGGREGATE(9,4,A1:A4)"), 10)
	wantNum(t, run(t, in, src, "=AGGREGATE(1,4,A1:A4)"), 2.5)
	wantNum(t, run(t, in, src, "=AGGREGATE(2,4,A1:A4)"), 4)
	wantNum(t, run(t, in, src, "=AGGREGATE(3,4,A1:A4)"), 4)
	wantNum(t, run(t, in, src, "=AGGREGATE(4,4,A1:A4)"), 4)
	wantNum(t, run(t, in, src, "=AGGREGATE(5,4,A1:A4)"), 1)
	wantNum(t, run(t, in, src, "=AGGREGATE(6,4,A1:A4)"), 24)
	wantApprox(t, run(t, in, src, "=AGGREGATE(7,4,A1:A4)"), math.Sqrt(5.0/3), 1e-12)
	wantApprox(t, run(t, in, src, "=AGGREGATE(8,4,A1:A4)"), math.Sqrt(1.25), 1e-12)
	wantNum(t, run(t, in, src, "=AGGREGATE(10,4,A1:A4)"), 5.0/3)
	wantNum(t, run(t, in, src, "=AGGREGATE(11,4,A1:A4)"), 1.25)
	wantNum(t, run(t, in, src, "=AGGREGATE(12,4,A1:A4)"), 2.5)
	wantNum(t, run(t, in, src, "=AGGREGATE(13,4,{1,2,2,3,3})"), 2)
	wantNum(t, run(t, in, src, "=AGGREGATE(2,4,A1:C1)"), 1)
	wantNum(t, run(t, in, src, "=AGGREGATE(3,4,A1:C1)"), 2)

	// Error handling options.
	wantErr(t, run(t, in, src, "=AGGREGATE(9,4,A1:A5)"), cell.ErrDiv0)
	wantNum(t, run(t, in, src, "=AGGREGATE(9,6,A1:A5)"), 10)
	wantNum(t, run(t, in, src, "=AGGREGATE(9,2,A1:A5)"), 10)

	// Array forms.
	wantNum(t, run(t, in, src, "=AGGREGATE(14,4,{1,2,3,4},2)"), 3)
	wantNum(t, run(t, in, src, "=AGGREGATE(15,4,{1,2,3,4},2)"), 2)
	wantNum(t, run(t, in, src, "=AGGREGATE(16,4,{1,2,3,4},0.5)"), 2.5)
	wantNum(t, run(t, in, src, "=AGGREGATE(17,4,{1,2,3,4},1)"), 1.75)
	wantNum(t, run(t, in, src, "=AGGREGATE(18,4,{1,2,3,4},0.5)"), 2.5)
	wantNum(t, run(t, in, src, "=AGGREGATE(19,4,{1,2,3,4},1)"), 1.25)

	// Validation errors.
	wantErr(t, run(t, in, src, "=AGGREGATE(0,4,A1:A4)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=AGGREGATE(9,8,A1:A4)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=AGGREGATE(14,4,{1,2,3})"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=AGGREGATE(14,4,{1,2,3},5)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=AGGREGATE(16,4,{1,2,3},1.5)"), cell.ErrNum)
}

func TestAggregateSkipsNested(t *testing.T) {
	in := intern.New()
	src := &metaSource{
		cells: mapSource{
			cell.MakeCoord(0, 0, 0): cell.NewNumber(1),  // A1
			cell.MakeCoord(0, 1, 0): cell.NewNumber(2),  // A2
			cell.MakeCoord(0, 2, 0): cell.NewNumber(3),  // A3
			cell.MakeCoord(0, 3, 0): cell.NewNumber(10), // A4
		},
		formulas: map[cell.Coord]string{
			cell.MakeCoord(0, 2, 0): "=SUBTOTAL(9,A1:A2)",
			cell.MakeCoord(0, 3, 0): "=_xlfn.AGGREGATE(9,4,A1:A2)",
		},
	}
	at := cell.MakeCoord(0, 0, 5) // F1

	wantNum(t, runMetaAt(t, in, src, at, "=AGGREGATE(9,0,A1:A4)"), 3)
	wantNum(t, runMetaAt(t, in, src, at, "=AGGREGATE(9,1,A1:A4)"), 3)
	wantNum(t, runMetaAt(t, in, src, at, "=AGGREGATE(9,4,A1:A4)"), 16)
	wantNum(t, runMetaAt(t, in, src, at, "=AGGREGATE(9,5,A1:A4)"), 16)
}

func TestReferenceAndInfoHelpers(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(10), // A1
		cell.MakeCoord(0, 1, 0): cell.NewNumber(20), // A2
		cell.MakeCoord(0, 2, 0): cell.NewNumber(30), // A3
		cell.MakeCoord(0, 1, 1): cell.NewNumber(99), // B2
	}

	wantBool(t, run(t, in, src, "=ISREF(A1)"), true)
	wantBool(t, run(t, in, src, "=ISREF(A1:B2)"), true)
	wantBool(t, run(t, in, src, "=ISREF(OFFSET(A1,0,0))"), true)
	wantBool(t, run(t, in, src, `=ISREF(INDIRECT("A1"))`), true)
	wantBool(t, run(t, in, src, "=ISREF(1)"), false)
	wantBool(t, run(t, in, src, "=ISREF(1+1)"), false)
	wantBool(t, run(t, in, src, `=ISREF("A1")`), false)
	wantBool(t, run(t, in, src, "=ISREF(#N/A)"), false)
	wantBool(t, run(t, in, src, "=ISREF(SUM(A1:A2))"), false)

	wantNum(t, run(t, in, src, "=AREAS(A1:B2)"), 1)
	wantNum(t, run(t, in, src, "=AREAS(A1)"), 1)
	wantNum(t, run(t, in, src, "=AREAS(OFFSET(A1,0,0,2,2))"), 1)
	wantErr(t, run(t, in, src, "=AREAS(1)"), cell.ErrValue)
	wantErr(t, run(t, in, src, "=AREAS(1/0)"), cell.ErrDiv0)

	atB2 := cell.MakeCoord(0, 1, 1)
	atC5 := cell.MakeCoord(0, 4, 2)
	atB1 := cell.MakeCoord(0, 0, 1)
	wantNum(t, runAt(t, in, src, atB2, "=SINGLE(A1:A3)"), 20)
	wantNum(t, runAt(t, in, src, atB1, "=SINGLE(A1:A3)"), 10)
	wantNum(t, runAt(t, in, src, atB2, "=SINGLE(A1:B2)"), 99)
	wantNum(t, runAt(t, in, src, atB2, "=SINGLE(A1)"), 10)
	wantNum(t, runAt(t, in, src, atB2, "=SINGLE(5)"), 5)
	wantString(t, in, runAt(t, in, src, atB2, `=SINGLE("hi")`), "hi")
	wantErr(t, runAt(t, in, src, atC5, "=SINGLE(A1:A3)"), cell.ErrValue)

	wantString(t, in, run(t, in, src, `=HYPERLINK("http://example.com")`), "http://example.com")
	wantString(t, in, run(t, in, src, `=HYPERLINK("http://example.com","Click")`), "Click")
	wantNum(t, run(t, in, src, `=HYPERLINK("http://example.com",A1)`), 10)
	wantErr(t, run(t, in, src, `=HYPERLINK(1/0,"x")`), cell.ErrDiv0)
	wantErr(t, run(t, in, src, `=HYPERLINK("x",1/0)`), cell.ErrDiv0)

	wantString(t, in, run(t, in, src, `=INFO("recalc")`), "Automatic")
	wantString(t, in, run(t, in, src, `=INFO("system")`), "pcdos")
	wantString(t, in, run(t, in, src, `=INFO("release")`), "16.0")
	wantString(t, in, run(t, in, src, `=INFO("origin")`), "$A$1")
	wantString(t, in, run(t, in, src, `=INFO("directory")`), "")
	wantString(t, in, run(t, in, src, `=INFO("osversion")`), runtime.GOOS)
	wantNum(t, run(t, in, src, `=INFO("numfile")`), 1)
	wantErr(t, run(t, in, src, `=INFO("bogus")`), cell.ErrValue)
	for _, kind := range []string{"memavail", "memused", "totmem"} {
		if v := run(t, in, src, `=INFO("`+kind+`")`); v.Type != cell.TypeNumber || v.Num < 0 {
			t.Errorf("INFO(%q) = %+v, want non-negative number", kind, v)
		}
	}

	meta := &metaSource{cells: src, sheetCount: 3}
	wantNum(t, runMetaAt(t, in, meta, atB2, `=INFO("numfile")`), 3)
}
