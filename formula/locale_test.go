package formula

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/intern"
	"github.com/The-A-Suite/calc-go-engine/pkg/format"
)

func TestTranslateLocalized(t *testing.T) {
	cases := []struct {
		src  string
		loc  format.InputLocale
		want string
	}{
		{"=SUMME(1,5;2)", format.InputDE, "=SUM(1.5,2)"},
		{"=SUMME(1.234,5;2)", format.InputDE, "=SUM(1234.5,2)"},
		{"=WENN(WAHR;1,5;0)", format.InputDE, "=IF(TRUE,1.5,0)"},
		{`=SUMME({1\2;3\4})`, format.InputDE, "=SUM({1,2;3,4})"},
		{`=SUMME("1,5";1,5)`, format.InputDE, `=SUM("1,5",1.5)`},
		{"=SUMME(Blatt2!A1;1,5)", format.InputDE, "=SUM(Blatt2!A1,1.5)"},
		{"=SUMME(Tabelle1[Umsatz];1,5)", format.InputDE, "=SUM(Tabelle1[Umsatz],1.5)"},
		{"=1,5e-2", format.InputDE, "=1.5e-2"},
		{"=SOMME(1,5;2)", format.InputFR, "=SUM(1.5,2)"},
		{"=SOMME(1 234,5;2)", format.InputFR, "=SUM(1234.5,2)"},
		{"=SI(VRAI;1,5;0)", format.InputFR, "=IF(TRUE,1.5,0)"},
		{"=SUM(1.5,2)", format.InputEN, "=SUM(1.5,2)"},
		{"=SUM({1,2;3,4})", format.InputEN, "=SUM({1,2;3,4})"},
	}
	for _, tc := range cases {
		got, err := TranslateLocalized(tc.src, tc.loc)
		if err != nil {
			t.Fatalf("TranslateLocalized(%q): %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("TranslateLocalized(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}

	if _, err := TranslateLocalized("=1,2,3", format.InputDE); err == nil {
		t.Error("expected error for malformed localized number")
	}
	if _, err := TranslateLocalized(`="unterminated`, format.InputDE); err == nil {
		t.Error("expected error for unterminated string")
	}

	node, err := ParseLocalized("=SUMME(1,5;2)", 0, nil, format.InputDE)
	if err != nil {
		t.Fatalf("ParseLocalized: %v", err)
	}
	prog, err := Compile(node)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	in := intern.New()
	vm := NewVM(in, mapSource{})
	vm.SetInputLocale(format.InputDE)
	v, err := vm.Run(prog)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantNum(t, v, 3.5)
}

func TestLocalizedRoundTrip(t *testing.T) {
	sheets := testSheets{"sheet2": 1}
	formulas := []string{
		"=SUM(1.5,2)",
		"=IF(TRUE,1.5,0)",
		"=SUM({1,2;3,4})",
		"=SUM(Sheet2!A1,1.5)",
		`=CONCAT("a,b","c;d")`,
		"=SUM(Table1[Amount],Table1[@Qty])",
	}
	for _, loc := range []format.InputLocale{format.InputDE, format.InputFR} {
		for _, f := range formulas {
			locText, err := ToLocalized(f, 0, sheets, loc)
			if err != nil {
				t.Fatalf("ToLocalized(%q): %v", f, err)
			}
			back, err := TranslateLocalized(locText, loc)
			if err != nil {
				t.Fatalf("TranslateLocalized(%q): %v", locText, err)
			}
			if back != f {
				t.Errorf("round trip %q -> %q -> %q", f, locText, back)
			}
		}
	}

	got, err := ToLocalized("=IF(TRUE,1.5,0)", 0, nil, format.InputDE)
	if err != nil {
		t.Fatalf("ToLocalized: %v", err)
	}
	if got != "=WENN(WAHR;1,5;0)" {
		t.Errorf("ToLocalized DE = %q", got)
	}
}

func runLocaleFormula(t *testing.T, in *intern.Interner, src CellSource, loc format.InputLocale, f string) cell.CellValue {
	t.Helper()
	n, err := Parse(f, 0)
	if err != nil {
		t.Fatalf("Parse(%q): %v", f, err)
	}
	p, err := Compile(n)
	if err != nil {
		t.Fatalf("Compile(%q): %v", f, err)
	}
	vm := NewVM(in, src)
	vm.SetInputLocale(loc)
	v, err := vm.Run(p)
	if err != nil {
		t.Fatalf("Run(%q): %v", f, err)
	}
	return v
}

func TestLocaleNumberValueAndCase(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantNum(t, runLocaleFormula(t, in, src, format.InputDE, `=NUMBERVALUE("1.234,5")`), 1234.5)
	wantNum(t, runLocaleFormula(t, in, src, format.InputDE, `=NUMBERVALUE("1.234,5",",",".")`), 1234.5)
	wantNum(t, runLocaleFormula(t, in, src, format.InputDE, `=VALUE("€1.234,5")`), 1234.5)
	wantNum(t, runLocaleFormula(t, in, src, format.InputFR, `=NUMBERVALUE("1 234,5")`), 1234.5)
	wantNum(t, runLocaleFormula(t, in, src, format.InputEN, `=NUMBERVALUE("1,234.5")`), 1234.5)

	wantString(t, in, runLocaleFormula(t, in, src, format.InputEN, `=UPPER("istanbul")`), "ISTANBUL")
	turkish := format.InputLocale{CaseLocale: "tr-TR"}
	wantString(t, in, runLocaleFormula(t, in, src, turkish, `=UPPER("istanbul")`), "İSTANBUL")
	wantString(t, in, runLocaleFormula(t, in, src, turkish, `=LOWER("Iİ")`), "ıi")
}
