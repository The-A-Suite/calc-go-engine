package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	pathpkg "path"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
	"github.com/The-A-Suite/calc-go-engine/formula"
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
	CalcPr struct {
		Iterate      string `xml:"iterate,attr"`
		IterateCount string `xml:"iterateCount,attr"`
		IterateDelta string `xml:"iterateDelta,attr"`
	} `xml:"calcPr"`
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
	TableParts struct {
		TablePart []xmlTablePart `xml:"tablePart"`
	} `xml:"tableParts"`
}

type xmlTablePart struct {
	RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
}

type xmlTable struct {
	ID             string `xml:"id,attr"`
	Name           string `xml:"name,attr"`
	DisplayName    string `xml:"displayName,attr"`
	Ref            string `xml:"ref,attr"`
	HeaderRowCount string `xml:"headerRowCount,attr"`
	TotalsRowCount string `xml:"totalsRowCount,attr"`
	TotalsRowShown string `xml:"totalsRowShown,attr"`
	TableColumns   struct {
		Column []xmlTableColumn `xml:"tableColumn"`
	} `xml:"tableColumns"`
}

type xmlTableColumn struct {
	Name string `xml:"name,attr"`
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
	Cm string       `xml:"cm,attr"`
	V  string       `xml:"v"`
	F  *xmlFormula  `xml:"f"`
	IS *xmlRichText `xml:"is"`
}

type xmlMetadata struct {
	MetadataTypes struct {
		Types []xmlMetadataType `xml:"metadataType"`
	} `xml:"metadataTypes"`
	FutureMetadata []xmlFutureMetadata `xml:"futureMetadata"`
	CellMetadata   struct {
		Bks []xmlMetadataBk `xml:"bk"`
	} `xml:"cellMetadata"`
}

type xmlMetadataType struct {
	Name string `xml:"name,attr"`
}

type xmlFutureMetadata struct {
	Name string        `xml:"name,attr"`
	Bks  []xmlFutureBk `xml:"bk"`
}

type xmlFutureBk struct {
	ExtLst struct {
		Ext []struct {
			Props xmlDynamicArrayProps `xml:"dynamicArrayProperties"`
		} `xml:"ext"`
	} `xml:"extLst"`
}

type xmlDynamicArrayProps struct {
	FDynamic string `xml:"fDynamic,attr"`
}

type xmlMetadataBk struct {
	Rcs []xmlMetadataRC `xml:"rc"`
}

type xmlMetadataRC struct {
	T string `xml:"t,attr"`
	V string `xml:"v,attr"`
}

// parseDynamicArrayMetadata maps 1-based cellMetadata record indices to whether
// they carry an XLDAPR futureMetadata record with fDynamic="1". The workbook
// reader uses it to restore dynamic spill semantics for formula cells carrying
// a cm attribute.
func parseDynamicArrayMetadata(data []byte) map[int]bool {
	var doc xmlMetadata
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	typeIdx := 0
	for i, mt := range doc.MetadataTypes.Types {
		if strings.EqualFold(mt.Name, "XLDAPR") {
			typeIdx = i + 1
			break
		}
	}
	if typeIdx == 0 {
		return nil
	}
	var future []bool
	for _, fm := range doc.FutureMetadata {
		if !strings.EqualFold(fm.Name, "XLDAPR") {
			continue
		}
		future = make([]bool, len(fm.Bks))
		for i, bk := range fm.Bks {
			for _, ext := range bk.ExtLst.Ext {
				v := strings.TrimSpace(ext.Props.FDynamic)
				if v == "" || v == "1" || strings.EqualFold(v, "true") {
					future[i] = true
				}
			}
		}
		break
	}
	if future == nil {
		return nil
	}
	out := make(map[int]bool, len(doc.CellMetadata.Bks))
	for i, bk := range doc.CellMetadata.Bks {
		for _, rc := range bk.Rcs {
			t, err1 := strconv.Atoi(strings.TrimSpace(rc.T))
			v, err2 := strconv.Atoi(strings.TrimSpace(rc.V))
			if err1 != nil || err2 != nil || t != typeIdx {
				continue
			}
			if v >= 0 && v < len(future) && future[v] {
				out[i+1] = true
			}
		}
	}
	return out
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
	var dynamicMeta map[int]bool
	if _, ok := files["xl/metadata.xml"]; ok {
		if data, err := readPart(files, "xl/metadata.xml"); err == nil {
			dynamicMeta = parseDynamicArrayMetadata(data)
		}
	}

	wb := engine.NewBlank()
	if v := strings.TrimSpace(wbDoc.WorkbookPr.Date1904); v == "1" || strings.EqualFold(v, "true") {
		wb.SetDate1904(true)
	}
	if v := strings.TrimSpace(wbDoc.CalcPr.Iterate); v == "1" || strings.EqualFold(v, "true") {
		count := 0
		if s := strings.TrimSpace(wbDoc.CalcPr.IterateCount); s != "" {
			if n, err := strconv.Atoi(s); err == nil {
				count = n
			}
		}
		delta := 0.0
		if s := strings.TrimSpace(wbDoc.CalcPr.IterateDelta); s != "" {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				delta = f
			}
		}
		wb.SetIterative(true, count, delta)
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

	for i, sheetPath := range sheetPaths {
		data, err := readPart(files, sheetPath)
		if err != nil {
			return nil, fmt.Errorf("xlsx: sheet %q: %w", wbDoc.Sheets.Sheet[i].Name, err)
		}
		if err := loadSheet(wb, uint16(i), data, shared, dynamicMeta); err != nil {
			return nil, fmt.Errorf("xlsx: sheet %q: %w", wbDoc.Sheets.Sheet[i].Name, err)
		}
		if err := loadSheetTables(wb, uint16(i), sheetPath, data, files); err != nil {
			return nil, fmt.Errorf("xlsx: sheet %q: %w", wbDoc.Sheets.Sheet[i].Name, err)
		}
	}

	// Defined names are loaded after the sheets and tables exist so qualified
	// references resolve. Bodies the engine cannot compile (LAMBDA, …) are
	// skipped rather than failing the file, matching formula fallback.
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

func loadSheet(wb *engine.Workbook, sheet uint16, data []byte, shared []string, dynamicMeta map[int]bool) error {
	var doc xmlWorksheet
	if err := xml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse worksheet: %w", err)
	}
	// Dynamic-array formula anchors are identified by their cell metadata
	// (cm -> XLDAPR fDynamic). Their cached ghost values are skipped so the
	// formula can re-spill dynamically after recalculation; legacy CSE array
	// formulas keep their fixed footprint via SetArrayFormula.
	dynamicAnchors := make(map[cell.Coord]bool)
	dynamicGhosts := make(map[cell.Coord]bool)
	if len(dynamicMeta) > 0 {
		for _, row := range doc.Rows {
			for _, c := range row.Cells {
				if c.F == nil || !isArrayFormula(c.F) || strings.TrimSpace(c.Cm) == "" {
					continue
				}
				rec, err := strconv.Atoi(strings.TrimSpace(c.Cm))
				if err != nil || !dynamicMeta[rec] {
					continue
				}
				coord, ok := cell.ParseA1(c.R, sheet)
				if !ok {
					continue
				}
				rows, cols, ok := arrayRefDims(c.F.Ref, coord, sheet)
				if !ok {
					continue
				}
				dynamicAnchors[coord] = true
				for r := 0; r < rows; r++ {
					for cc := 0; cc < cols; cc++ {
						gc := cell.MakeCoord(sheet, coord.Row()+uint32(r), coord.Col()+uint32(cc))
						if gc != coord {
							dynamicGhosts[gc] = true
						}
					}
				}
			}
		}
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

	// Shared formulas carry their text only on the master cell; collect masters
	// first so slaves can be translated even when they precede the master.
	type sharedMaster struct {
		text     string
		row, col uint32
	}
	masters := make(map[string]sharedMaster)
	for _, row := range doc.Rows {
		for _, c := range row.Cells {
			if c.F == nil || !isSharedFormula(c.F) || strings.TrimSpace(c.F.Text) == "" {
				continue
			}
			coord, ok := cell.ParseA1(c.R, sheet)
			if !ok {
				continue
			}
			masters[c.F.SI] = sharedMaster{
				text: c.F.Text,
				row:  coord.Row(),
				col:  coord.Col(),
			}
		}
	}
	lookup := make(sheetLookup)
	for _, sh := range wb.Sheets() {
		lookup[strings.ToLower(sh.Name)] = sh.ID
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
			if dynamicGhosts[coord] {
				continue
			}
			if c.S != 0 {
				// Ignore unknown style indices rather than rejecting the file.
				_ = wb.SetCellStyle(coord, c.S)
			}
			if c.F != nil {
				text := ""
				if strings.TrimSpace(c.F.Text) != "" {
					text = c.F.Text
				} else if isSharedFormula(c.F) {
					if m, ok := masters[c.F.SI]; ok {
						shifted, err := formula.ShiftFormula(
							m.text, sheet, lookup,
							int(coord.Row())-int(m.row),
							int(coord.Col())-int(m.col),
						)
						if err == nil {
							text = shifted
						}
					}
				}
				if text != "" {
					if isArrayFormula(c.F) {
						if dynamicAnchors[coord] {
							if err := wb.SetFormula(coord, text); err == nil {
								continue
							}
						} else if rows, cols, ok := arrayRefDims(c.F.Ref, coord, sheet); ok {
							if err := wb.SetArrayFormula(coord, text, rows, cols); err == nil {
								continue
							}
						}
					}
					if err := wb.SetFormula(coord, text); err == nil {
						continue
					}
					// Unsupported formula: fall through to the cached value.
				}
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

// loadSheetTables reads <tableParts> from a worksheet, follows its
// relationship parts, and registers each table definition with the workbook.
func loadSheetTables(wb *engine.Workbook, sheet uint16, sheetPath string, data []byte, files map[string]*zip.File) error {
	var doc xmlWorksheet
	if err := xml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse worksheet: %w", err)
	}
	if len(doc.TableParts.TablePart) == 0 {
		return nil
	}
	relsPath := pathpkg.Join(pathpkg.Dir(sheetPath), "_rels", pathpkg.Base(sheetPath)+".rels")
	relsData, err := readPart(files, relsPath)
	if err != nil {
		return err
	}
	var rels xmlRelationships
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return fmt.Errorf("parse worksheet rels: %w", err)
	}
	targets := make(map[string]string, len(rels.Relationships))
	for _, rel := range rels.Relationships {
		targets[rel.ID] = rel.Target
	}
	for _, tp := range doc.TableParts.TablePart {
		target, ok := targets[tp.RID]
		if !ok {
			continue
		}
		part := resolveRelTarget(pathpkg.Dir(sheetPath), target)
		raw, err := readPart(files, part)
		if err != nil {
			continue
		}
		var xt xmlTable
		if err := xml.Unmarshal(raw, &xt); err != nil {
			continue
		}
		name := strings.TrimSpace(xt.DisplayName)
		if name == "" {
			name = strings.TrimSpace(xt.Name)
		}
		if name == "" {
			continue
		}
		rect, ok := parseMergeRef(sheet, xt.Ref)
		if !ok {
			continue
		}
		headerRows := uint32(1)
		if v := strings.TrimSpace(xt.HeaderRowCount); v != "" {
			if n, err := strconv.ParseUint(v, 10, 32); err == nil {
				headerRows = uint32(n)
			}
		}
		var totalsRows uint32
		if v := strings.TrimSpace(xt.TotalsRowCount); v != "" {
			if n, err := strconv.ParseUint(v, 10, 32); err == nil && n > 0 {
				totalsRows = 1
			}
		} else if v := strings.TrimSpace(xt.TotalsRowShown); v != "" {
			if v == "1" || strings.EqualFold(v, "true") {
				totalsRows = 1
			}
		}
		cols := make([]string, 0, len(xt.TableColumns.Column))
		for _, c := range xt.TableColumns.Column {
			cols = append(cols, c.Name)
		}
		_ = wb.SetTable(engine.Table{
			Name:       name,
			Sheet:      sheet,
			R1:         rect.R1,
			C1:         rect.C1,
			R2:         rect.R2,
			C2:         rect.C2,
			HeaderRows: headerRows,
			TotalsRows: totalsRows,
			Columns:    cols,
		})
	}
	return nil
}

func resolveRelTarget(baseDir, target string) string {
	t := strings.TrimSpace(target)
	if strings.HasPrefix(t, "/") {
		return strings.TrimPrefix(pathpkg.Clean(t), "/")
	}
	if strings.HasPrefix(t, "xl/") {
		return pathpkg.Clean(t)
	}
	return pathpkg.Clean(pathpkg.Join(baseDir, t))
}

// isArrayFormula reports whether f carries an array-formula ref attribute.
func isArrayFormula(f *xmlFormula) bool {
	return f != nil && strings.EqualFold(f.T, "array") && strings.TrimSpace(f.Ref) != ""
}

// arrayRefDims parses an array formula's ref="A1:C3" footprint into rows/cols
// anchored at coord. It accepts both full and single-cell references.
func arrayRefDims(ref string, coord cell.Coord, sheet uint16) (rows, cols int, ok bool) {
	parts := strings.SplitN(strings.TrimSpace(ref), ":", 2)
	start, ok := cell.ParseA1(parts[0], sheet)
	if !ok {
		return 0, 0, false
	}
	end := start
	if len(parts) == 2 {
		end, ok = cell.ParseA1(parts[1], sheet)
		if !ok {
			return 0, 0, false
		}
	}
	r1, r2 := start.Row(), end.Row()
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := start.Col(), end.Col()
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r1 != coord.Row() || c1 != coord.Col() {
		return 0, 0, false
	}
	return int(r2-r1) + 1, int(c2-c1) + 1, true
}

// isSharedFormula reports whether f is part of a shared-formula group. Excel
// writes t="shared" and si="N"; an omitted type with an si is tolerated.
func isSharedFormula(f *xmlFormula) bool {
	t := strings.TrimSpace(f.T)
	return f.SI != "" && (t == "" || strings.EqualFold(t, "shared"))
}

// sheetLookup resolves sheet names to ids for formula translation.
type sheetLookup map[string]uint16

func (s sheetLookup) SheetID(name string) (uint16, bool) {
	id, ok := s[strings.ToLower(name)]
	return id, ok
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
