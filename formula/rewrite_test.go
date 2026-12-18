package formula

import (
	"testing"
)

func TestRewriteInsertRows(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1}
	cases := []struct {
		src  string
		at   uint32
		n    uint32
		want string
	}{
		{"=A1+$B$2", 1, 2, "=A1+$B$4"},
		{"=SUM(A1:A3)", 1, 1, "=SUM(A1:A4)"},
		{"=SUM(A2:A3)", 1, 1, "=SUM(A3:A4)"},
		{"=SUM(A1:A2)", 2, 1, "=SUM(A1:A2)"},
		{"=SUM(Sheet1!A1:A3)", 0, 1, "=SUM(Sheet1!A2:A4)"},
		{"=Sheet2!A1+A1", 0, 2, "=Sheet2!A1+A3"},
		{`={"A1",A2}`, 0, 1, `={"A1",A3}`},
	}
	for _, tc := range cases {
		got, err := RewriteInsert(tc.src, 0, 0, sheets, AxisRow, tc.at, tc.n)
		if err != nil {
			t.Fatalf("RewriteInsert(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteInsert(%q, at=%d n=%d) = %q, want %q", tc.src, tc.at, tc.n, got, tc.want)
		}
	}
}

func TestRewriteDeleteRowsAndCols(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1}
	rows := []struct {
		src  string
		at   uint32
		n    uint32
		want string
	}{
		{"=A1+A2+A3", 1, 1, "=A1+#REF!+A2"},
		{"=SUM(A1:A5)", 2, 2, "=SUM(A1:A3)"},
		{"=SUM(A2:A5)", 0, 2, "=SUM(A1:A3)"},
		{"=SUM(A1:A2)", 0, 2, "=SUM(#REF!)"},
		{"=SUM(A1:A5)", 3, 2, "=SUM(A1:A3)"},
		{"=Sheet1!A3+Sheet2!A3", 2, 1, "=#REF!+Sheet2!A3"},
		{"=SUM(A1:A5)+B4", 3, 1, "=SUM(A1:A4)+#REF!"},
	}
	for _, tc := range rows {
		got, err := RewriteDelete(tc.src, 0, 0, sheets, AxisRow, tc.at, tc.n)
		if err != nil {
			t.Fatalf("RewriteDelete(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteDelete(%q, at=%d n=%d) = %q, want %q", tc.src, tc.at, tc.n, got, tc.want)
		}
	}
	colCases := []struct {
		src  string
		at   uint32
		n    uint32
		want string
	}{
		{"=B1+D1", 1, 1, "=#REF!+C1"},
		{"=SUM(B1:F1)", 2, 2, "=SUM(B1:D1)"},
		{"=SUM($B$1:$F$1)", 2, 2, "=SUM($B$1:$D$1)"},
	}
	for _, tc := range colCases {
		got, err := RewriteDelete(tc.src, 0, 0, sheets, AxisCol, tc.at, tc.n)
		if err != nil {
			t.Fatalf("RewriteDelete col(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteDelete col(%q, at=%d n=%d) = %q, want %q", tc.src, tc.at, tc.n, got, tc.want)
		}
	}
	got, err := RewriteInsert("=SUM(B1:F1)+$B$1", 0, 0, sheets, AxisCol, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := "=SUM(C1:G1)+$C$1"; got != want {
		t.Errorf("RewriteInsert col = %q, want %q", got, want)
	}
}

func TestRewriteDeleteSheet(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1, "my sheet": 2}
	cases := []struct {
		src     string
		deleted uint16
		want    string
	}{
		{"=Sheet2!A1+5", 1, "=#REF!+5"},
		{"=SUM(Sheet2!A1#)", 1, "=SUM(#REF!)"},
		{"=SUM('my sheet'!A1:B2)", 2, "=SUM(#REF!)"},
		{"=SUM('my sheet'!A1:B2)+Sheet1!A1", 2, "=SUM(#REF!)+Sheet1!A1"},
		{"=Sheet1!A1+Sheet2!B2", 1, "=Sheet1!A1+#REF!"},
		{"=A1+Sheet1!B2", 1, "=A1+Sheet1!B2"},
	}
	for _, tc := range cases {
		got, err := RewriteDeleteSheet(tc.src, 0, tc.deleted, sheets)
		if err != nil {
			t.Fatalf("RewriteDeleteSheet(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteDeleteSheet(%q, del=%d) = %q, want %q", tc.src, tc.deleted, got, tc.want)
		}
	}
}

func TestRewriteMove(t *testing.T) {
	sheets := testSheets{"sheet1": 0}
	cases := []struct {
		src            string
		r1, c1, r2, c2 uint32
		dr, dc         int
		want           string
	}{
		{"=A1+B2", 0, 0, 1, 1, 2, 0, "=A3+B4"},
		{"=SUM(A1:A2)+C1", 0, 0, 1, 0, 0, 2, "=SUM(C1:C2)+C1"},
		{"=SUM(A1:A3)", 0, 0, 1, 0, 0, 1, "=SUM(A1:A3)"},
		{"=Z99+$A$1", 0, 0, 0, 0, 1, 1, "=Z99+$B$2"},
	}
	for _, tc := range cases {
		got, err := RewriteMove(tc.src, 0, 0, sheets, tc.r1, tc.c1, tc.r2, tc.c2, tc.dr, tc.dc)
		if err != nil {
			t.Fatalf("RewriteMove(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RewriteMove(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestRewriteMoveCrossSheet(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "data set": 1, "my sheet": 0}
	// External formula on Sheet1 referencing moved cells.
	got, err := RewriteMoveTo("=A1+A2+Z1", 0, 0, 1, "Data Set", sheets, 0, 0, 0, 0, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "='Data Set'!C3+A2+Z1" {
		t.Errorf("RewriteMoveTo external = %q", got)
	}
	// Formula on destination sheet strips the now-redundant qualifier.
	got, err = RewriteMoveTo("=Sheet1!A1", 1, 0, 1, "Data Set", sheets, 0, 0, 0, 0, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=C3" {
		t.Errorf("RewriteMoveTo destination = %q", got)
	}
	// Moved formula: inside refs become destination, outside src refs gain a
	// qualifier (quoted when the source name has spaces), other-sheet refs stay.
	got, err = RewriteMovedFormula("=A1+$A$1+Z1+'Data Set'!E1", 0, 1, "My Sheet", "Data Set", sheets, 0, 0, 0, 0, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=C3+$C$3+'My Sheet'!Z1+'Data Set'!E1" {
		t.Errorf("RewriteMovedFormula single = %q", got)
	}
	got, err = RewriteMovedFormula("=SUM(A1:B2)+SUM(Z1:Z2)", 0, 1, "My Sheet", "Data Set", sheets, 0, 0, 1, 1, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "=SUM(C3:D4)+SUM('My Sheet'!Z1:Z2)" {
		t.Errorf("RewriteMovedFormula ranges = %q", got)
	}
}

func TestRestoreFuturePrefixes(t *testing.T) {
	sheets := testSheets{"sheet1": 0, "sheet2": 1}
	cases := []struct {
		src  string
		want string
	}{
		{"=XLOOKUP(1,A1:A2,B1:B2)", "=_xlfn.XLOOKUP(1,A1:A2,B1:B2)"},
		{"=FILTER(A1:B2,C1:C2)", "=_xlfn._xlws.FILTER(A1:B2,C1:C2)"},
		{"=LET(x,1,x+1)", "=_xlfn.LET(x,1,x+1)"},
		{"=SUM(A1:A2)", "=SUM(A1:A2)"},
		{"=_xlfn.XLOOKUP(1,A1:A2,B1:B2)", "=_xlfn.XLOOKUP(1,A1:A2,B1:B2)"},
		{"=Sheet2!A1+IFNA(A1,0)", "=Sheet2!A1+_xlfn.IFNA(A1,0)"},
		{"=NORM.DIST(0,0,1,TRUE)", "=_xlfn.NORM.DIST(0,0,1,TRUE)"},
	}
	for _, tc := range cases {
		got, err := RestoreFuturePrefixes(tc.src, 0, sheets)
		if err != nil {
			t.Fatalf("RestoreFuturePrefixes(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("RestoreFuturePrefixes(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestFuncTableMetadata(t *testing.T) {
	if FuncCount() < 200 {
		t.Fatalf("FuncCount() = %d, want >= 200", FuncCount())
	}
	h1 := FuncTableHash()
	h2 := FuncTableHash()
	if h1 == 0 || h1 != h2 {
		t.Fatalf("FuncTableHash unstable: %d %d", h1, h2)
	}
}
