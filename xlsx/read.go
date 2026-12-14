package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
)

type xmlWorkbook struct {
	WorkbookPr struct {
		Date1904 string `xml:"date1904,attr"`
	} `xml:"workbookPr"`
	Sheets struct {
		Sheet []xmlSheetRef `xml:"sheet"`
	} `xml:"sheets"`
	DefinedNames struct {
		Name []xmlDefinedName `xml:"definedName"`
	} `xml:"definedNames"`
}

type xmlDefinedName struct {
	Name         string `xml:"name,attr"`
	LocalSheetID string `xml:"localSheetId,attr"`
	Text         string `xml:",chardata"`
}

type xmlSheetRef struct {
	Name    string `xml:"name,attr"`
	SheetID string `xml:"sheetId,attr"`
	RID     string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
}

type xmlRelationships struct {
	Relationships []struct {
		ID     string `xml:"Id,attr"`
		Type   string `xml:"Type,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

type xmlSST struct {
	SI []xmlRichText `xml:"si"`
}

type xmlRichText struct {
	T []string `xml:"t"`
	R []struct {
		T []string `xml:"t"`
	} `xml:"r"`
}

func (rt xmlRichText) text() string {
	var b strings.Builder
	for _, t := range rt.T {
		b.WriteString(t)
	}
	for _, r := range rt.R {
		for _, t := range r.T {
			b.WriteString(t)
		}
	}
	return b.String()
}

type xmlWorksheet struct {
	SheetViews struct {
		View []xmlSheetView `xml:"sheetView"`
	} `xml:"sheetViews"`
	Cols struct {
		Col []xmlCol `xml:"col"`
	} `xml:"cols"`
	Rows       []xmlRow `xml:"sheetData>row"`
	MergeCells struct {
		Merge []xmlMergeCell `xml:"mergeCell"`
	} `xml:"mergeCells"`
}

type xmlSheetView struct {
	Pane *xmlPane `xml:"pane"`
}

type xmlPane struct {
	XSplit uint32 `xml:"xSplit,attr"`
	YSplit uint32 `xml:"ySplit,attr"`
	State  string `xml:"state,attr"`
}

type xmlCol struct {
	Min   uint32  `xml:"min,attr"`
	Max   uint32  `xml:"max,attr"`
	Width float64 `xml:"width,attr"`
}

type xmlMergeCell struct {
	Ref string `xml:"ref,attr"`
}

type xmlRow struct {
	R            uint32    `xml:"r,attr"`
	HT           float64   `xml:"ht,attr"`
	CustomHeight bool      `xml:"customHeight,attr"`
	Cells        []xmlCell `xml:"c"`
}

type xmlCell struct {
	R  string       `xml:"r,attr"`
	T  string       `xml:"t,attr"`
	S  uint32       `xml:"s,attr"`
	V  string       `xml:"v"`
	F  *xmlFormula  `xml:"f"`
	IS *xmlRichText `xml:"is"`
}

type xmlStyleSheet struct {
	NumFmts struct {
		NumFmt []xmlNumFmt `xml:"numFmt"`
	} `xml:"numFmts"`
	CellXfs struct {
		Xf []xmlXf `xml:"xf"`
	} `xml:"cellXfs"`
}

type xmlNumFmt struct {
	ID   int    `xml:"numFmtId,attr"`
	Code string `xml:"formatCode,attr"`
}

type xmlXf struct {
	NumFmtID int `xml:"numFmtId,attr"`
}

// builtinNumFmt maps Excel's built-in number-format ids to format codes.
var builtinNumFmt = map[int]string{
	0:  "General",
	1:  "0",
	2:  "0.00",
	3:  "#,##0",
	4:  "#,##0.00",
	9:  "0%",
	10: "0.00%",
	11: "0.00E+00",
	12: "# ?/?",
	13: "# ??/??",
	14: "mm-dd-yy",
	15: "d-mmm-yy",
	16: "d-mmm",
	17: "mmm-yy",
	18: "h:mm AM/PM",
	19: "h:mm:ss AM/PM",
	20: "h:mm",
	21: "h:mm:ss",
	22: "m/d/yy h:mm",
	37: "#,##0 ;(#,##0)",
	38: "#,##0 ;[Red](#,##0)",
	39: "#,##0.00;(#,##0.00)",
	40: "#,##0.00;[Red](#,##0.00)",
	45: "mm:ss",
	46: "[h]:mm:ss",
	47: "mmss.0",
	48: "##0.0E+0",
	49: "@",
}

type xmlFormula struct {
	Text string `xml:",chardata"`
	T    string `xml:"t,attr"`
	Ref  string `xml:"ref,attr"`
	SI   string `xml:"si,attr"`
}

// Open reads an .xlsx file from disk.
func Open(path string) (*engine.Workbook, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return Read(f, info.Size())
}

// Read parses an .xlsx archive into a new workbook.
func Read(r io.ReaderAt, size int64) (*engine.Workbook, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("xlsx: open archive: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	wbData, err := readPart(files, "xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	var wbDoc xmlWorkbook
	if err := xml.Unmarshal(wbData, &wbDoc); err != nil {
		return nil, fmt.Errorf("xlsx: parse workbook.xml: %w", err)
	}
	if len(wbDoc.Sheets.Sheet) == 0 {
		return nil, fmt.Errorf("xlsx: workbook has no sheets")
	}

	relsData, err := readPart(files, "xl/_rels/workbook.xml.rels")
	if err != nil {
		return nil, err
	}
	var rels xmlRelationships
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return nil, fmt.Errorf("xlsx: parse workbook rels: %w", err)
	}
	relTarget := make(map[string]string, len(rels.Relationships))
	for _, rel := range rels.Relationships {
		relTarget[rel.ID] = partPath(rel.Target)
	}

	var shared []string
	if _, ok := files["xl/sharedStrings.xml"]; ok {
		sstData, err := readPart(files, "xl/sharedStrings.xml")
		if err != nil {
			return nil, err
		}
		var sst xmlSST
		if err := xml.Unmarshal(sstData, &sst); err != nil {
			return nil, fmt.Errorf("xlsx: parse sharedStrings.xml: %w", err)
		}
		shared = make([]string, len(sst.SI))
		for i, si := range sst.SI {
			shared[i] = si.text()
		}
	}

	wb := engine.NewBlank()
	if v := strings.TrimSpace(wbDoc.WorkbookPr.Date1904); v == "1" || strings.EqualFold(v, "true") {
		wb.SetDate1904(true)
	}
	if _, ok := files["xl/styles.xml"]; ok {
		xmlStyles, err := readPart(files, "xl/styles.xml")
		if err != nil {
			return nil, err
		}
		wb.SetStyles(xmlStyles, styleFormats(xmlStyles))
	}
	sheetPaths := make([]string, 0, len(wbDoc.Sheets.Sheet))
	for _, s := range wbDoc.Sheets.Sheet {
		if _, err := wb.AddSheet(s.Name); err != nil {
			return nil, err
		}
		target, ok := relTarget[s.RID]
		if !ok {
			return nil, fmt.Errorf("xlsx: sheet %q has no relationship", s.Name)
		}
		sheetPaths = append(sheetPaths, target)
	}

	for i, path := range sheetPaths {
		data, err := readPart(files, path)
		if err != nil {
			return nil, fmt.Errorf("xlsx: sheet %q: %w", wbDoc.Sheets.Sheet[i].Name, err)
		}
		if err := loadSheet(wb, uint16(i), data, shared); err != nil {
			return nil, fmt.Errorf("xlsx: sheet %q: %w", wbDoc.Sheets.Sheet[i].Name, err)
		}
	}

	// Defined names are loaded after the sheets exist so qualified references
	// resolve. Bodies the engine cannot compile (LAMBDA, structured refs, …)
	// are skipped rather than failing the file, matching formula fallback.
	for _, n := range wbDoc.DefinedNames.Name {
		sheet := -1
		if v := strings.TrimSpace(n.LocalSheetID); v != "" {
			id, err := strconv.Atoi(v)
			if err != nil || id < 0 {
				continue
			}
			sheet = id
		}
		_ = wb.SetName(engine.DefinedName{
			Name:    n.Name,
			Sheet:   sheet,
			Formula: strings.TrimSpace(n.Text),
		})
	}
	return wb, nil
}

func loadSheet(wb *engine.Workbook, sheet uint16, data []byte, shared []string) error {
	var doc xmlWorksheet
	if err := xml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse worksheet: %w", err)
	}
	meta := engine.SheetMeta{}
	for _, mc := range doc.MergeCells.Merge {
		if m, ok := parseMergeRef(sheet, mc.Ref); ok {
			meta.Merges = append(meta.Merges, m)
		}
	}
	for _, col := range doc.Cols.Col {
		if col.Width <= 0 {
			continue
		}
		if col.Min == 0 {
			col.Min = 1
		}
		if col.Max < col.Min {
			col.Max = col.Min
		}
		for c := col.Min; c <= col.Max && c <= cell.MaxCols; c++ {
			if meta.ColWidths == nil {
				meta.ColWidths = make(map[uint32]float64)
			}
			meta.ColWidths[c-1] = col.Width
		}
	}
	for _, view := range doc.SheetViews.View {
		if view.Pane == nil {
			continue
		}
		if view.Pane.State != "frozen" && view.Pane.State != "frozenSplit" {
			continue
		}
		meta.FreezeRows = view.Pane.YSplit
		meta.FreezeCols = view.Pane.XSplit
		break
	}

	for rowIdx, row := range doc.Rows {
		rowNum := row.R
		if rowNum == 0 {
			rowNum = uint32(rowIdx + 1)
		}
		if row.CustomHeight && row.HT > 0 {
			if meta.RowHeights == nil {
				meta.RowHeights = make(map[uint32]float64)
			}
			meta.RowHeights[rowNum-1] = row.HT
		}
		for _, c := range row.Cells {
			if c.R == "" {
				continue
			}
			coord, ok := cell.ParseA1(c.R, sheet)
			if !ok {
				continue
			}
			if c.S != 0 {
				// Ignore unknown style indices rather than rejecting the file.
				_ = wb.SetCellStyle(coord, c.S)
			}
			if c.F != nil && strings.TrimSpace(c.F.Text) != "" {
				if err := wb.SetFormula(coord, c.F.Text); err == nil {
					continue
				}
				// Unsupported formula: fall through to the cached value.
			}
			if v, ok := cellValueOf(wb, c, shared); ok {
				if err := wb.SetValue(coord, v); err != nil {
					return err
				}
			}
		}
	}
	if err := wb.SetSheetMeta(sheet, meta); err != nil {
		return err
	}
	return nil
}

// parseMergeRef parses a merge rectangle such as "A1:C3" (or a single "A1").
func parseMergeRef(sheet uint16, ref string) (engine.MergeRange, bool) {
	parts := strings.Split(strings.TrimSpace(ref), ":")
	if len(parts) == 0 || len(parts) > 2 {
		return engine.MergeRange{}, false
	}
	a, ok := cell.ParseA1(parts[0], sheet)
	if !ok {
		return engine.MergeRange{}, false
	}
	b := a
	if len(parts) == 2 {
		if b, ok = cell.ParseA1(parts[1], sheet); !ok {
			return engine.MergeRange{}, false
		}
	}
	r1, r2 := a.Row(), b.Row()
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := a.Col(), b.Col()
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	return engine.MergeRange{R1: r1, C1: c1, R2: r2, C2: c2}, true
}

// styleFormats maps each cellXfs index to its number-format code. Unknown
// built-in ids yield an empty code.
func styleFormats(data []byte) []string {
	var ss xmlStyleSheet
	if err := xml.Unmarshal(data, &ss); err != nil {
		return nil
	}
	custom := make(map[int]string, len(ss.NumFmts.NumFmt))
	for _, f := range ss.NumFmts.NumFmt {
		custom[f.ID] = f.Code
	}
	out := make([]string, len(ss.CellXfs.Xf))
	for i, xf := range ss.CellXfs.Xf {
		if code, ok := custom[xf.NumFmtID]; ok {
			out[i] = code
			continue
		}
		out[i] = builtinNumFmt[xf.NumFmtID]
	}
	return out
}

func cellValueOf(wb *engine.Workbook, c xmlCell, shared []string) (cell.CellValue, bool) {
	v := strings.TrimSpace(c.V)
	switch c.T {
	case "s":
		idx, err := strconv.Atoi(v)
		if err != nil || idx < 0 || idx >= len(shared) {
			return cell.CellValue{}, false
		}
		return cell.NewString(wb.Intern(shared[idx])), true
	case "inlineStr":
		if c.IS == nil {
			return cell.CellValue{}, false
		}
		return cell.NewString(wb.Intern(c.IS.text())), true
	case "str":
		return cell.NewString(wb.Intern(v)), true
	case "b":
		return cell.NewBool(v == "1" || strings.EqualFold(v, "true")), true
	case "e":
		code, ok := cell.ErrFromLiteral(v)
		if !ok {
			return cell.CellValue{}, false
		}
		return cell.NewError(code), true
	default: // number
		if v == "" {
			return cell.CellValue{}, false
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return cell.CellValue{}, false
		}
		return cell.NewNumber(f), true
	}
}
