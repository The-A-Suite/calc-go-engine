package xlsx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

type outCell struct {
	coord   cell.Coord
	val     cell.CellValue
	formula string
}

type tablePlan struct {
	table engine.Table
	id    int
	part  string
	relID int
	sheet uint16
}

// Save writes wb to path as .xlsx.
func Save(wb *engine.Workbook, path string) error {
	data, err := Marshal(wb)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Write writes wb as .xlsx to w.
func Write(wb *engine.Workbook, w io.Writer) error {
	data, err := Marshal(wb)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// Marshal serializes wb to .xlsx bytes.
func Marshal(wb *engine.Workbook) ([]byte, error) {
	snap := wb.PublishSnapshot()
	if len(snap.Sheets) == 0 {
		return nil, fmt.Errorf("xlsx: cannot write a workbook with no sheets")
	}

	perSheet := make([]map[cell.Coord]outCell, len(snap.Sheets))
	for i := range perSheet {
		perSheet[i] = make(map[cell.Coord]outCell)
	}

	for key, tile := range snap.Tiles {
		sh := key.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		baseRow := key.TileRow() * storage.TileSize
		baseCol := key.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if tile.PopulatedMask[idx>>6]&(uint64(1)<<(uint(idx)&63)) == 0 {
				continue
			}
			c := cell.MakeCoord(sh, baseRow+uint32(idx/storage.TileSize), baseCol+uint32(idx%storage.TileSize))
			perSheet[sh][c] = outCell{coord: c, val: tile.Cells[idx]}
		}
	}
	for c, id := range snap.Formulas {
		sh := c.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		oc := perSheet[sh][c]
		oc.coord = c
		oc.formula = strings.TrimPrefix(snap.In.Get(id), "=")
		perSheet[sh][c] = oc
	}

	// Dynamic-array spill anchors get XLDAPR metadata records and a cm index so
	// a reload can restore dynamic spill semantics instead of a fixed CSE range.
	dynAnchors := make([]cell.Coord, 0, len(snap.Spills))
	for c := range snap.Spills {
		if _, ok := snap.Formulas[c]; ok {
			dynAnchors = append(dynAnchors, c)
		}
	}
	sort.Slice(dynAnchors, func(i, j int) bool { return dynAnchors[i] < dynAnchors[j] })
	cmIndex := make(map[cell.Coord]int, len(dynAnchors))
	for i, c := range dynAnchors {
		cmIndex[c] = i + 1
	}
	hasMeta := len(dynAnchors) > 0

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, content)
		return err
	}

	tables := append([]engine.Table(nil), snap.Tables...)
	sort.Slice(tables, func(i, j int) bool {
		if tables[i].Sheet != tables[j].Sheet {
			return tables[i].Sheet < tables[j].Sheet
		}
		li, lj := strings.ToLower(tables[i].Name), strings.ToLower(tables[j].Name)
		if li != lj {
			return li < lj
		}
		return tables[i].Name < tables[j].Name
	})
	var plans []tablePlan
	for _, t := range tables {
		if int(t.Sheet) < len(snap.Sheets) {
			plans = append(plans, tablePlan{table: t, sheet: t.Sheet})
		}
	}
	sheetPlans := make([][]tablePlan, len(snap.Sheets))
	for i := range plans {
		plans[i].id = i + 1
		plans[i].part = fmt.Sprintf("xl/tables/table%d.xml", i+1)
		plans[i].relID = len(sheetPlans[plans[i].sheet]) + 1
		sheetPlans[plans[i].sheet] = append(sheetPlans[plans[i].sheet], plans[i])
	}

	stylesDoc := stylesXML
	if len(snap.StylesXML) > 0 {
		stylesDoc = string(snap.StylesXML)
	}
	parts := []struct{ name, content string }{
		{"[Content_Types].xml", contentTypesXML(len(snap.Sheets), len(plans), hasMeta)},
		{"_rels/.rels", rootRelsXML()},
		{"xl/workbook.xml", workbookXML(snap)},
		{"xl/_rels/workbook.xml.rels", workbookRelsXML(len(snap.Sheets), hasMeta)},
		{"xl/styles.xml", stylesDoc},
	}
	if hasMeta {
		parts = append(parts, struct{ name, content string }{
			"xl/metadata.xml", dynamicMetadataXML(len(dynAnchors)),
		})
	}
	for _, p := range parts {
		if err := add(p.name, p.content); err != nil {
			return nil, err
		}
	}

	for i := range snap.Sheets {
		coords := make([]cell.Coord, 0, len(perSheet[i]))
		for c := range perSheet[i] {
			coords = append(coords, c)
		}
		sort.Slice(coords, func(a, b int) bool { return coords[a] < coords[b] })
		cells := make([]outCell, 0, len(coords))
		for _, c := range coords {
			cells = append(cells, perSheet[i][c])
		}
		name := fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		if err := add(name, worksheetXML(snap, uint16(i), cells, sheetPlans[i], cmIndex)); err != nil {
			return nil, err
		}
		if len(sheetPlans[i]) > 0 {
			relsName := fmt.Sprintf("xl/worksheets/_rels/sheet%d.xml.rels", i+1)
			if err := add(relsName, worksheetRelsXML(sheetPlans[i])); err != nil {
				return nil, err
			}
			for _, p := range sheetPlans[i] {
				if err := add(p.part, tableXML(p.table, p.id)); err != nil {
					return nil, err
				}
			}
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func worksheetXML(snap *engine.Snapshot, sheetID uint16, cells []outCell, tables []tablePlan, cmIndex map[cell.Coord]int) string {
	meta := snap.SheetMeta[sheetID]
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<worksheet xmlns="` + nsSpreadsheetML + `"`)
	if len(tables) > 0 {
		b.WriteString(` xmlns:r="` + nsRelationships + `"`)
	}
	b.WriteString(`>`)

	if meta.FreezeRows > 0 || meta.FreezeCols > 0 {
		topLeft := cell.ColumnName(meta.FreezeCols) + strconv.FormatUint(uint64(meta.FreezeRows)+1, 10)
		active := "bottomRight"
		switch {
		case meta.FreezeRows == 0:
			active = "topRight"
		case meta.FreezeCols == 0:
			active = "bottomLeft"
		}
		b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane`)
		if meta.FreezeCols > 0 {
			fmt.Fprintf(&b, ` xSplit="%d"`, meta.FreezeCols)
		}
		if meta.FreezeRows > 0 {
			fmt.Fprintf(&b, ` ySplit="%d"`, meta.FreezeRows)
		}
		fmt.Fprintf(&b, ` topLeftCell="%s" activePane="%s" state="frozen"/>`, topLeft, active)
		b.WriteString(`</sheetView></sheetViews>`)
	}

	if len(meta.ColWidths) > 0 {
		cols := make([]uint32, 0, len(meta.ColWidths))
		for c := range meta.ColWidths {
			cols = append(cols, c)
		}
		sort.Slice(cols, func(i, j int) bool { return cols[i] < cols[j] })
		b.WriteString(`<cols>`)
		for _, c := range cols {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%s" customWidth="1"/>`,
				c+1, c+1, formatNumber(meta.ColWidths[c]))
		}
		b.WriteString(`</cols>`)
	}

	b.WriteString(`<sheetData>`)

	var curRow uint32
	rowOpen := false
	for _, oc := range cells {
		r := oc.coord.Row()
		if !rowOpen || r != curRow {
			if rowOpen {
				b.WriteString(`</row>`)
			}
			if h, ok := meta.RowHeights[r]; ok {
				fmt.Fprintf(&b, `<row r="%d" ht="%s" customHeight="1">`, r+1, formatNumber(h))
			} else {
				fmt.Fprintf(&b, `<row r="%d">`, r+1)
			}
			curRow = r
			rowOpen = true
		}
		b.WriteString(cellXML(snap, oc, cmIndex[oc.coord]))
	}
	if rowOpen {
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData>`)

	if len(meta.Merges) > 0 {
		fmt.Fprintf(&b, `<mergeCells count="%d">`, len(meta.Merges))
		for _, m := range meta.Merges {
			fmt.Fprintf(&b, `<mergeCell ref="%s"/>`, mergeRef(m))
		}
		b.WriteString(`</mergeCells>`)
	}
	if len(tables) > 0 {
		fmt.Fprintf(&b, `<tableParts count="%d">`, len(tables))
		for _, t := range tables {
			fmt.Fprintf(&b, `<tablePart r:id="rId%d"/>`, t.relID)
		}
		b.WriteString(`</tableParts>`)
	}
	b.WriteString(`</worksheet>`)
	return b.String()
}

func worksheetRelsXML(tables []tablePlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for _, t := range tables {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s/table" Target="../tables/table%d.xml"/>`,
			t.relID, nsRelationships, t.id)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func tableXML(t engine.Table, id int) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	fmt.Fprintf(&b, `<table xmlns="%s" id="%d" name="%s" displayName="%s" ref="%s"`,
		nsSpreadsheetML, id, esc(t.Name), esc(t.Name), rangeRef(t.R1, t.C1, t.R2, t.C2))
	if t.HeaderRows == 0 {
		b.WriteString(` headerRowCount="0"`)
	}
	if t.TotalsRows == 0 {
		b.WriteString(` totalsRowShown="0"`)
	} else {
		fmt.Fprintf(&b, ` totalsRowCount="%d"`, t.TotalsRows)
	}
	b.WriteString(`>`)
	filterEnd := t.R2 - t.TotalsRows
	if t.HeaderRows > 0 && filterEnd >= t.R1 {
		fmt.Fprintf(&b, `<autoFilter ref="%s"/>`, rangeRef(t.R1, t.C1, filterEnd, t.C2))
	}
	fmt.Fprintf(&b, `<tableColumns count="%d">`, len(t.Columns))
	for i, col := range t.Columns {
		fmt.Fprintf(&b, `<tableColumn id="%d" name="%s"/>`, i+1, esc(col))
	}
	b.WriteString(`</tableColumns></table>`)
	return b.String()
}

func rangeRef(r1, c1, r2, c2 uint32) string {
	first := cell.ColumnName(c1) + strconv.FormatUint(uint64(r1)+1, 10)
	last := cell.ColumnName(c2) + strconv.FormatUint(uint64(r2)+1, 10)
	return first + ":" + last
}

func mergeRef(m engine.MergeRange) string {
	first := cell.ColumnName(m.C1) + strconv.FormatUint(uint64(m.R1)+1, 10)
	last := cell.ColumnName(m.C2) + strconv.FormatUint(uint64(m.R2)+1, 10)
	return first + ":" + last
}

func cellXML(snap *engine.Snapshot, oc outCell, cm int) string {
	ref := cell.ColumnName(oc.coord.Col()) + strconv.FormatUint(uint64(oc.coord.Row())+1, 10)
	val := oc.val
	var attr, inner string

	if oc.formula != "" {
		if rect, ok := snap.ArrayRefs[oc.coord]; ok {
			inner = `<f t="array" ref="` + rangeRef(rect.R1, rect.C1, rect.R2, rect.C2) + `">` + esc(oc.formula) + "</f>"
		} else {
			inner = "<f>" + esc(oc.formula) + "</f>"
		}
		switch val.Type {
		case cell.TypeNumber:
			inner += "<v>" + formatNumber(val.Num) + "</v>"
		case cell.TypeBool:
			attr = ` t="b"`
			inner += "<v>" + boolNumber(val.Bool) + "</v>"
		case cell.TypeString:
			attr = ` t="str"`
			inner += "<v>" + esc(snap.In.Get(val.Handle)) + "</v>"
		case cell.TypeError:
			attr = ` t="e"`
			inner += "<v>" + esc(val.Err.Literal()) + "</v>"
		}
	} else {
		switch val.Type {
		case cell.TypeNumber:
			inner = "<v>" + formatNumber(val.Num) + "</v>"
		case cell.TypeBool:
			attr = ` t="b"`
			inner = "<v>" + boolNumber(val.Bool) + "</v>"
		case cell.TypeString:
			attr = ` t="inlineStr"`
			inner = `<is><t xml:space="preserve">` + esc(snap.In.Get(val.Handle)) + `</t></is>`
		case cell.TypeError:
			attr = ` t="e"`
			inner = "<v>" + esc(val.Err.Literal()) + "</v>"
		default:
			return ""
		}
	}
	styleAttr := ""
	if s := snap.CellStyles[oc.coord]; s != 0 {
		styleAttr = fmt.Sprintf(` s="%d"`, s)
	}
	cmAttr := ""
	if cm > 0 {
		cmAttr = fmt.Sprintf(` cm="%d"`, cm)
	}
	return `<c r="` + ref + `"` + styleAttr + cmAttr + attr + `>` + inner + `</c>`
}

func formatNumber(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

func boolNumber(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func contentTypesXML(sheetCount, tableCount int, hasMetadata bool) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	if hasMetadata {
		b.WriteString(`<Override PartName="/xl/metadata.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheetMetadata+xml"/>`)
	}
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	for i := 1; i <= tableCount; i++ {
		fmt.Fprintf(&b, `<Override PartName="/xl/tables/table%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.table+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return b.String()
}

func rootRelsXML() string {
	return xmlHeader +
		`<Relationships xmlns="` + nsPkgRels + `">` +
		`<Relationship Id="rId1" Type="` + nsRelationships + `/officeDocument" Target="xl/workbook.xml"/>` +
		`</Relationships>`
}

func workbookXML(snap *engine.Snapshot) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">`)
	if snap.Date1904 {
		b.WriteString(`<workbookPr date1904="1"/>`)
	}
	b.WriteString(`<sheets>`)
	for i, s := range snap.Sheets {
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, esc(s.Name), i+1, i+1)
	}
	b.WriteString(`</sheets>`)
	if len(snap.Names) > 0 {
		b.WriteString(`<definedNames>`)
		for _, n := range snap.Names {
			attr := ""
			if n.Sheet >= 0 {
				attr = fmt.Sprintf(` localSheetId="%d"`, n.Sheet)
			}
			body := strings.TrimPrefix(strings.TrimSpace(n.Formula), "=")
			fmt.Fprintf(&b, `<definedName name="%s"%s>%s</definedName>`, esc(n.Name), attr, esc(body))
		}
		b.WriteString(`</definedNames>`)
	}
	if snap.Iterative {
		fmt.Fprintf(&b, `<calcPr calcId="191029" fullCalcOnLoad="1" iterate="1" iterateCount="%d" iterateDelta="%s"/>`,
			snap.IterateCount, formatNumber(snap.IterateDelta))
	} else {
		b.WriteString(`<calcPr calcId="191029" fullCalcOnLoad="1"/>`)
	}
	b.WriteString(`</workbook>`)
	return b.String()
}

func workbookRelsXML(sheetCount int, hasMetadata bool) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, i, nsRelationships, i)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s/styles" Target="styles.xml"/>`, sheetCount+1, nsRelationships)
	if hasMetadata {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s/metadata" Target="metadata.xml"/>`, sheetCount+2, nsRelationships)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

// dynamicMetadataXML emits the XLDAPR cell metadata records referenced by
// dynamic-array anchor cm indices. Every record points at the single dynamic
// array property entry with fDynamic="1".
func dynamicMetadataXML(count int) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<metadata xmlns="` + nsSpreadsheetML + `" xmlns:xda="http://schemas.microsoft.com/office/spreadsheetml/2017/dynamicarray">`)
	b.WriteString(`<metadataTypes count="1"><metadataType name="XLDAPR" minSupportedVersion="120000" copy="1" pasteAll="1" pasteValues="1" merge="1" splitFirst="1" rowColShift="1" clearFormats="1" clearComments="1" assign="1" coerce="1"/></metadataTypes>`)
	b.WriteString(`<futureMetadata name="XLDAPR" count="1"><bk><extLst><ext uri="{bdbb8cdc-fa1e-496e-a857-3c3f30c029c3}"><xda:dynamicArrayProperties fDynamic="1" fCollapsed="0"/></ext></extLst></bk></futureMetadata>`)
	fmt.Fprintf(&b, `<cellMetadata count="%d">`, count)
	for i := 0; i < count; i++ {
		b.WriteString(`<bk><rc t="1" v="0"/></bk>`)
	}
	b.WriteString(`</cellMetadata></metadata>`)
	return b.String()
}

const stylesXML = xmlHeader +
	`<styleSheet xmlns="` + nsSpreadsheetML + `">` +
	`<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`
