package xlsx

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
)

func coord(sheet uint16, row, col uint32) cell.Coord { return cell.MakeCoord(sheet, row, col) }

func mustCalc(t *testing.T, wb *engine.Workbook) {
	t.Helper()
	if _, err := wb.Calculate(); err != nil {
		t.Fatalf("Calculate: %v", err)
	}
}

func TestRoundTrip(t *testing.T) {
	wb := engine.New()
	setVal := func(c cell.Coord, v cell.CellValue) {
		if err := wb.SetValue(c, v); err != nil {
			t.Fatalf("SetValue: %v", err)
		}
	}
	setF := func(c cell.Coord, f string) {
		if err := wb.SetFormula(c, f); err != nil {
			t.Fatalf("SetFormula(%q): %v", f, err)
		}
	}

	setVal(coord(0, 0, 0), cell.NewNumber(1))
	setVal(coord(0, 1, 0), cell.NewNumber(2))
	setVal(coord(0, 2, 0), cell.NewNumber(3))
	setVal(coord(0, 0, 1), cell.NewString(wb.Intern("hello")))
	setVal(coord(0, 0, 2), cell.NewBool(true))
	setF(coord(0, 0, 3), "=SUM(A1:A3)")
	setF(coord(0, 1, 3), `="a"&"b"`)
	setF(coord(0, 2, 3), "=1/0")
	setF(coord(0, 0, 4), `=IF(D1>5,"big","small")`)
	setF(coord(0, 1, 4), "=IFERROR(1/0,0)")

	if _, err := wb.AddSheet("Data"); err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	setVal(coord(1, 0, 0), cell.NewNumber(9))

	mustCalc(t, wb)

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	mustCalc(t, wb2)

	sheets := wb2.Sheets()
	if len(sheets) != 2 || sheets[0].Name != "Sheet1" || sheets[1].Name != "Data" {
		t.Fatalf("sheets = %+v", sheets)
	}

	if v := wb2.Get(coord(0, 0, 3)); v.Type != cell.TypeNumber || v.Num != 6 {
		t.Errorf("D1 = %+v, want 6", v)
	}
	v := wb2.Get(coord(0, 1, 3))
	if v.Type != cell.TypeString || wb2.String(v.Handle) != "ab" {
		t.Errorf("D2 = %+v, want \"ab\"", v)
	}
	if v := wb2.Get(coord(0, 2, 3)); v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
		t.Errorf("D3 = %+v, want #DIV/0!", v)
	}
	v = wb2.Get(coord(0, 0, 1))
	if v.Type != cell.TypeString || wb2.String(v.Handle) != "hello" {
		t.Errorf("B1 = %+v, want \"hello\"", v)
	}
	if v := wb2.Get(coord(0, 0, 2)); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("C1 = %+v, want TRUE", v)
	}
	if v := wb2.Get(coord(1, 0, 0)); v.Num != 9 {
		t.Errorf("Data!A1 = %+v, want 9", v)
	}
	v = wb2.Get(coord(0, 0, 4))
	if v.Type != cell.TypeString || wb2.String(v.Handle) != "big" {
		t.Errorf("E1 = %+v, want \"big\"", v)
	}
	if v := wb2.Get(coord(0, 1, 4)); v.Type != cell.TypeNumber || v.Num != 0 {
		t.Errorf("E2 = %+v, want 0", v)
	}
	if txt, ok := wb2.FormulaText(coord(0, 0, 3)); !ok || txt != "SUM(A1:A3)" {
		t.Errorf("D1 formula = (%q,%v)", txt, ok)
	}
}

func TestMarshalContainsRequiredParts(t *testing.T) {
	wb := engine.New()
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(1)); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, want := range []string{
		"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml",
		"xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet1.xml",
	} {
		if !have[want] {
			t.Errorf("missing part %q", want)
		}
	}
}

func TestDefinedNamesRoundTrip(t *testing.T) {
	wb := engine.New()
	if _, err := wb.AddSheet("Data"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(1, 0, 0), cell.NewNumber(5)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "Rate", Sheet: -1, Formula: "Data!A1"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetName(engine.DefinedName{Name: "Local", Sheet: 0, Formula: "1+1"}); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 0), "=Rate*2"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 1), "=Local"); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 0)); v.Num != 10 {
		t.Fatalf("A1 = %+v, want 10", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	names := wb2.Names()
	if len(names) != 2 {
		t.Fatalf("Names() = %+v", names)
	}
	if names[0].Name != "RATE" || names[0].Sheet != -1 || names[1].Name != "LOCAL" || names[1].Sheet != 0 {
		t.Errorf("Names() = %+v", names)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 0)); v.Type != cell.TypeNumber || v.Num != 10 {
		t.Errorf("A1 = %+v, want 10", v)
	}
	if v := wb2.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 2 {
		t.Errorf("B1 = %+v, want 2", v)
	}
}

func TestStylesAndNumberFormatsRoundTrip(t *testing.T) {
	styles := xmlHeader + `<styleSheet xmlns="` + nsSpreadsheetML + `">` +
		`<numFmts count="1"><numFmt numFmtId="164" formatCode="0.00%"/></numFmts>` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/></font></fonts>` +
		`<fills count="1"><fill><patternFill patternType="none"/></fill></fills>` +
		`<borders count="1"><border/></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0"/></cellStyleXfs>` +
		`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>` +
		`<xf numFmtId="164" fontId="1" fillId="0" borderId="0" applyNumberFormat="1"/></cellXfs>` +
		`</styleSheet>`

	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/styles.xml": styles,
		"xl/worksheets/sheet1.xml": xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
			`<row r="1"><c r="A1" s="1"><v>0.25</v></c></row>` +
			`<row r="2"><c r="A2" s="1"><f>1+2</f><v>3</v></c></row>` +
			`<row r="3"><c r="A3"><v>7</v></c></row>` +
			`</sheetData></worksheet>`,
	}
	data := zipBytes(t, parts)

	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got := wb.CellStyle(coord(0, 0, 0)); got != 1 {
		t.Errorf("A1 style = %d, want 1", got)
	}
	if got := wb.CellStyle(coord(0, 2, 0)); got != 0 {
		t.Errorf("A3 style = %d, want 0", got)
	}
	if got := wb.NumberFormat(1); got != "0.00%" {
		t.Errorf("NumberFormat(1) = %q, want 0.00%%", got)
	}
	if got := wb.NumberFormat(0); got != "General" {
		t.Errorf("NumberFormat(0) = %q, want General", got)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got := zipPart(t, out, "xl/styles.xml"); got != styles {
		t.Errorf("styles.xml was not preserved verbatim:\n%s", got)
	}
	sheet := zipPart(t, out, "xl/worksheets/sheet1.xml")
	if !strings.Contains(sheet, `<c r="A1" s="1">`) || !strings.Contains(sheet, `<c r="A2" s="1">`) {
		t.Errorf("style attributes missing from output sheet: %s", sheet)
	}

	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatalf("re-Read: %v", err)
	}
	if got := wb2.CellStyle(coord(0, 0, 0)); got != 1 {
		t.Errorf("round-trip A1 style = %d, want 1", got)
	}
	if got := wb2.NumberFormat(1); got != "0.00%" {
		t.Errorf("round-trip NumberFormat(1) = %q", got)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 1, 0)); v.Type != cell.TypeNumber || v.Num != 3 {
		t.Errorf("A2 = %+v, want 3", v)
	}
}

func zipPart(t *testing.T, data []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %q: %v", name, err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read %q: %v", name, err)
		}
		return string(b)
	}
	t.Fatalf("missing part %q", name)
	return ""
}

func TestSheetLayoutRoundTrip(t *testing.T) {
	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/worksheets/sheet1.xml": xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `">` +
			`<sheetViews><sheetView workbookViewId="0">` +
			`<pane xSplit="2" ySplit="1" topLeftCell="C2" activePane="bottomRight" state="frozen"/>` +
			`</sheetView></sheetViews>` +
			`<cols><col min="3" max="3" width="20" customWidth="1"/></cols>` +
			`<sheetData>` +
			`<row r="1"><c r="A1"><v>1</v></c></row>` +
			`<row r="2" ht="30" customHeight="1"><c r="B2"><v>2</v></c></row>` +
			`</sheetData>` +
			`<mergeCells count="1"><mergeCell ref="A1:B2"/></mergeCells>` +
			`</worksheet>`,
	}
	data := zipBytes(t, parts)
	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if rows, cols := wb.Freeze(0); rows != 1 || cols != 2 {
		t.Errorf("Freeze = (%d,%d), want (1,2)", rows, cols)
	}
	if w, ok := wb.ColumnWidth(0, 2); !ok || w != 20 {
		t.Errorf("ColumnWidth = (%v,%v), want (20,true)", w, ok)
	}
	if h, ok := wb.RowHeight(0, 1); !ok || h != 30 {
		t.Errorf("RowHeight = (%v,%v), want (30,true)", h, ok)
	}
	merges := wb.Merges(0)
	if len(merges) != 1 || merges[0] != (engine.MergeRange{R1: 0, C1: 0, R2: 1, C2: 1}) {
		t.Errorf("Merges() = %+v", merges)
	}

	out, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	sheet := zipPart(t, out, "xl/worksheets/sheet1.xml")
	for _, want := range []string{
		`state="frozen"`,
		`xSplit="2"`,
		`ySplit="1"`,
		`<col min="3" max="3" width="20" customWidth="1"/>`,
		`ht="30" customHeight="1"`,
		`<mergeCell ref="A1:B2"/>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("output sheet missing %q:\n%s", want, sheet)
		}
	}

	wb2, err := Read(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatalf("re-Read: %v", err)
	}
	if rows, cols := wb2.Freeze(0); rows != 1 || cols != 2 {
		t.Errorf("round-trip Freeze = (%d,%d)", rows, cols)
	}
	if w, ok := wb2.ColumnWidth(0, 2); !ok || w != 20 {
		t.Errorf("round-trip ColumnWidth = (%v,%v)", w, ok)
	}
	if h, ok := wb2.RowHeight(0, 1); !ok || h != 30 {
		t.Errorf("round-trip RowHeight = (%v,%v)", h, ok)
	}
}

func TestSaveOpen(t *testing.T) {
	wb := engine.New()
	if err := wb.SetFormula(coord(0, 0, 0), "=2+3"); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)

	path := filepath.Join(t.TempDir(), "book.xlsx")
	if err := Save(wb, path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	wb2, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 0)); v.Num != 5 {
		t.Errorf("A1 = %+v, want 5", v)
	}
}

func TestDate1904RoundTrip(t *testing.T) {
	wb := engine.New()
	wb.SetDate1904(true)
	if err := wb.SetValue(coord(0, 0, 0), cell.NewNumber(43830)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 1), "=DATE(2024,1,1)"); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetFormula(coord(0, 0, 2), `=TEXT(A1,"yyyy-mm-dd")`); err != nil {
		t.Fatal(err)
	}
	mustCalc(t, wb)
	if v := wb.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 43830 {
		t.Fatalf("B1 = %+v, want 43830", v)
	}

	data, err := Marshal(wb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	wb2, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !wb2.Date1904() {
		t.Fatal("date1904 flag did not survive the round trip")
	}
	mustCalc(t, wb2)
	if v := wb2.Get(coord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 43830 {
		t.Errorf("B1 = %+v, want 43830", v)
	}
	v := wb2.Get(coord(0, 0, 2))
	if v.Type != cell.TypeString || wb2.String(v.Handle) != "2024-01-01" {
		t.Errorf("C1 = %+v, want \"2024-01-01\"", v)
	}
}

func zipBytes(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestReadSharedStringsAndFallback(t *testing.T) {
	parts := map[string]string{
		"xl/workbook.xml": xmlHeader +
			`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">` +
			`<sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": xmlHeader +
			`<Relationships xmlns="` + nsPkgRels + `">` +
			`<Relationship Id="rId1" Type="` + nsRelationships + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/sharedStrings.xml": xmlHeader + `<sst xmlns="` + nsSpreadsheetML + `">` +
			`<si><t>hello</t></si>` +
			`<si><r><t>ric</t></r><r><t>h</t></r></si>` +
			`</sst>`,
		"xl/worksheets/sheet1.xml": xmlHeader + `<worksheet xmlns="` + nsSpreadsheetML + `"><sheetData>` +
			`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>` +
			`<row r="2">` +
			`<c r="A2"><f>1+2</f><v>3</v></c>` +
			`<c r="B2" t="b"><v>1</v></c>` +
			`<c r="C2" t="e"><v>#DIV/0!</v></c>` +
			`<c r="D2"><v>4.5</v></c>` +
			`<c r="E2"><f>UNSUPPORTEDFN(1)</f><v>42</v></c>` +
			`</row></sheetData></worksheet>`,
	}
	data := zipBytes(t, parts)

	wb, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if sheets := wb.Sheets(); len(sheets) != 1 || sheets[0].Name != "S1" {
		t.Fatalf("sheets = %+v", sheets)
	}

	v := wb.Get(coord(0, 0, 0))
	if v.Type != cell.TypeString || wb.String(v.Handle) != "hello" {
		t.Errorf("A1 = %+v", v)
	}
	v = wb.Get(coord(0, 0, 1))
	if v.Type != cell.TypeString || wb.String(v.Handle) != "rich" {
		t.Errorf("B1 (rich text) = %+v", v)
	}
	if v := wb.Get(coord(0, 1, 1)); v.Type != cell.TypeBool || !v.Bool {
		t.Errorf("B2 = %+v", v)
	}
	if v := wb.Get(coord(0, 1, 2)); v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
		t.Errorf("C2 = %+v", v)
	}
	if v := wb.Get(coord(0, 1, 3)); v.Type != cell.TypeNumber || v.Num != 4.5 {
		t.Errorf("D2 = %+v", v)
	}
	// Unsupported formula falls back to the cached value.
	if v := wb.Get(coord(0, 1, 4)); v.Type != cell.TypeNumber || v.Num != 42 {
		t.Errorf("E2 fallback = %+v, want 42", v)
	}

	mustCalc(t, wb)
	if v := wb.Get(coord(0, 1, 0)); v.Num != 3 {
		t.Errorf("A2 = %+v, want 3", v)
	}
	if txt, ok := wb.FormulaText(coord(0, 1, 0)); !ok || txt != "1+2" {
		t.Errorf("A2 formula = (%q,%v)", txt, ok)
	}
}
