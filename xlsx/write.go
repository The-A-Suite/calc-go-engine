package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
	"github.com/The-A-Suite/calc-go-engine/formula"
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
	relID string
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
	sheetLookup := make(sheetLookup, len(snap.Sheets))
	for _, s := range snap.Sheets {
		sheetLookup[strings.ToLower(s.Name)] = s.ID
	}
	for c, id := range snap.Formulas {
		sh := c.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		oc := perSheet[sh][c]
		oc.coord = c
		raw := snap.In.Get(id)
		if restored, err := formula.RestoreFuturePrefixes(raw, c.Sheet(), sheetLookup); err == nil {
			raw = restored
		}
		oc.formula = strings.TrimPrefix(raw, "=")
		perSheet[sh][c] = oc
	}
	for c, id := range snap.OpaqueFormulas {
		sh := c.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		oc := perSheet[sh][c]
		oc.coord = c
		oc.formula = strings.TrimPrefix(snap.In.Get(id), "=")
		perSheet[sh][c] = oc
	}
	// Styled empty cells have no tile value or formula but still need a <c>
	// element so their style index survives the round-trip.
	for c, style := range snap.CellStyles {
		if style == 0 {
			continue
		}
		sh := c.Sheet()
		if int(sh) >= len(perSheet) {
			continue
		}
		if _, ok := perSheet[sh][c]; !ok {
			perSheet[sh][c] = outCell{coord: c, val: cell.NewEmpty()}
		}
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
	extras := snap.Extras
	sheetPlans := make([][]tablePlan, len(snap.Sheets))
	for i := range plans {
		plans[i].id = i + 1
		plans[i].part = fmt.Sprintf("xl/tables/table%d.xml", i+1)
		sheetPlans[plans[i].sheet] = append(sheetPlans[plans[i].sheet], plans[i])
	}
	for s := range sheetPlans {
		used := make(map[string]bool)
		for _, r := range extras.SheetRels[uint16(s)] {
			used[r.ID] = true
		}
		for j := range sheetPlans[s] {
			sheetPlans[s][j].relID = allocRelID(used)
		}
	}

	usedRoot := make(map[string]bool)
	for _, r := range extras.RootRels {
		usedRoot[r.ID] = true
	}
	officeRelID := allocRelID(usedRoot)

	usedWB := make(map[string]bool)
	for _, r := range extras.WorkbookRels {
		usedWB[r.ID] = true
	}
	sheetRelIDs := make([]string, len(snap.Sheets))
	for i := range snap.Sheets {
		sheetRelIDs[i] = allocRelID(usedWB)
	}
	stylesRelID := allocRelID(usedWB)
	metaRelID := ""
	if hasMeta {
		metaRelID = allocRelID(usedWB)
	}

	stylesDoc := stylesXML
	if len(snap.StylesXML) > 0 {
		stylesDoc = string(snap.StylesXML)
	}
	parts := []struct{ name, content string }{
		{"[Content_Types].xml", contentTypesXML(len(snap.Sheets), len(plans), hasMeta, extras)},
		{"_rels/.rels", rootRelsXML(officeRelID, extras.RootRels)},
		{"xl/workbook.xml", workbookXML(snap, sheetRelIDs, extras.WorkbookElements)},
		{"xl/_rels/workbook.xml.rels", workbookRelsXML(sheetRelIDs, stylesRelID, metaRelID, extras.WorkbookRels)},
		{"xl/styles.xml", stylesDoc},
	}
	if hasMeta {
		parts = append(parts, struct{ name, content string }{
			"xl/metadata.xml", dynamicMetadataXML(len(dynAnchors)),
		})
	}
	generated := make(map[string]bool, len(parts)+4*len(snap.Sheets))
	for _, p := range parts {
		generated[p.name] = true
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
		extraRels := extras.SheetRels[uint16(i)]
		shared := planSharedFormulas(snap, uint16(i), cells, sheetLookup)
		if err := add(name, worksheetXML(snap, uint16(i), cells, shared, sheetPlans[i], cmIndex, extras.SheetElements[uint16(i)], extraRels)); err != nil {
			return nil, err
		}
		generated[name] = true
		if len(sheetPlans[i]) > 0 || len(extraRels) > 0 {
			relsName := fmt.Sprintf("xl/worksheets/_rels/sheet%d.xml.rels", i+1)
			if err := add(relsName, worksheetRelsXML(extraRels, sheetPlans[i])); err != nil {
				return nil, err
			}
			generated[relsName] = true
			for _, p := range sheetPlans[i] {
				rawTable := extras.TableXML[strings.ToLower(p.table.Name)]
				if err := add(p.part, tableXML(p.table, p.id, rawTable)); err != nil {
					return nil, err
				}
				generated[p.part] = true
			}
		}
	}

	// Preserve unknown/auxiliary parts verbatim.
	for _, name := range extras.SortedPartNames() {
		if generated[name] {
			continue
		}
		if err := add(name, string(extras.Parts[name])); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// writeRel emits one preserved relationship, including TargetMode.
func writeRel(b *strings.Builder, r engine.PackageRel) {
	mode := ""
	if r.TargetMode != "" {
		mode = fmt.Sprintf(` TargetMode="%s"`, esc(r.TargetMode))
	}
	fmt.Fprintf(b, `<Relationship Id="%s" Type="%s" Target="%s"%s/>`, esc(r.ID), esc(r.Type), esc(r.Target), mode)
}

// allocRelID returns the next unused rIdN identifier.
func allocRelID(used map[string]bool) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("rId%d", i)
		if !used[id] {
			used[id] = true
			return id
		}
	}
}

func worksheetXML(snap *engine.Snapshot, sheetID uint16, cells []outCell, shared map[cell.Coord]sharedFormulaCell, tables []tablePlan, cmIndex map[cell.Coord]int, extraElements []string, extraRels []engine.PackageRel) string {
	meta := snap.SheetMeta[sheetID]
	var pre, mid, post []string
	for _, raw := range extraElements {
		switch elementLocalName(raw) {
		case "extLst":
			post = append(post, raw)
		case "sheetPr":
			pre = append(pre, raw)
		case "sheetProtection":
			// Emitted from SheetMeta.Protected.
		default:
			mid = append(mid, raw)
		}
	}
	needR := len(tables) > 0 || len(extraRels) > 0
	if !needR {
		for _, raw := range extraElements {
			if strings.Contains(raw, "r:id=") || strings.Contains(raw, "r:embed=") {
				needR = true
				break
			}
		}
	}
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<worksheet xmlns="` + nsSpreadsheetML + `"`)
	if needR {
		b.WriteString(` xmlns:r="` + nsRelationships + `"`)
	}
	b.WriteString(`>`)
	for _, raw := range pre {
		b.WriteString(raw)
	}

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

	if len(meta.ColWidths) > 0 || len(meta.HiddenCols) > 0 {
		colSet := make(map[uint32]bool, len(meta.ColWidths)+len(meta.HiddenCols))
		for c := range meta.ColWidths {
			colSet[c] = true
		}
		for c := range meta.HiddenCols {
			colSet[c] = true
		}
		cols := make([]uint32, 0, len(colSet))
		for c := range colSet {
			cols = append(cols, c)
		}
		sort.Slice(cols, func(i, j int) bool { return cols[i] < cols[j] })
		b.WriteString(`<cols>`)
		for _, c := range cols {
			w, hasW := meta.ColWidths[c]
			hidden := meta.HiddenCols[c]
			switch {
			case hasW && hidden:
				fmt.Fprintf(&b, `<col min="%d" max="%d" width="%s" customWidth="1" hidden="1"/>`,
					c+1, c+1, formatNumber(w))
			case hasW:
				fmt.Fprintf(&b, `<col min="%d" max="%d" width="%s" customWidth="1"/>`,
					c+1, c+1, formatNumber(w))
			default:
				fmt.Fprintf(&b, `<col min="%d" max="%d" hidden="1"/>`, c+1, c+1)
			}
		}
		b.WriteString(`</cols>`)
	}

	b.WriteString(`<sheetData>`)

	rowSet := make(map[uint32]bool, len(meta.HiddenRows))
	for r := range meta.HiddenRows {
		rowSet[r] = true
	}
	for _, oc := range cells {
		rowSet[oc.coord.Row()] = true
	}
	rows := make([]uint32, 0, len(rowSet))
	for r := range rowSet {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i] < rows[j] })
	cellIdx := 0
	for _, r := range rows {
		b.WriteString(`<row r="`)
		b.WriteString(strconv.FormatUint(uint64(r)+1, 10))
		b.WriteString(`"`)
		if h, ok := meta.RowHeights[r]; ok {
			fmt.Fprintf(&b, ` ht="%s" customHeight="1"`, formatNumber(h))
		}
		if meta.HiddenRows[r] {
			b.WriteString(` hidden="1"`)
		}
		b.WriteString(`>`)
		for cellIdx < len(cells) && cells[cellIdx].coord.Row() == r {
			sc, hasShared := shared[cells[cellIdx].coord]
			b.WriteString(cellXML(snap, cells[cellIdx], cmIndex[cells[cellIdx].coord], sc, hasShared))
			cellIdx++
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData>`)

	if meta.Protected {
		b.WriteString(`<sheetProtection sheet="1"/>`)
	}
	if len(meta.Merges) > 0 {
		fmt.Fprintf(&b, `<mergeCells count="%d">`, len(meta.Merges))
		for _, m := range meta.Merges {
			fmt.Fprintf(&b, `<mergeCell ref="%s"/>`, mergeRef(m))
		}
		b.WriteString(`</mergeCells>`)
	}
	for _, raw := range mid {
		b.WriteString(raw)
	}
	if len(tables) > 0 {
		fmt.Fprintf(&b, `<tableParts count="%d">`, len(tables))
		for _, t := range tables {
			fmt.Fprintf(&b, `<tablePart r:id="%s"/>`, esc(t.relID))
		}
		b.WriteString(`</tableParts>`)
	}
	for _, raw := range post {
		b.WriteString(raw)
	}
	b.WriteString(`</worksheet>`)
	return b.String()
}

func worksheetRelsXML(extraRels []engine.PackageRel, tables []tablePlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for _, r := range extraRels {
		writeRel(&b, r)
	}
	for _, t := range tables {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/table" Target="../tables/table%d.xml"/>`,
			esc(t.relID), nsRelationships, t.id)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func tableXML(t engine.Table, id int, raw []byte) string {
	if preserved, ok := preserveTableXML(t, id, raw); ok {
		return preserved
	}
	var b strings.Builder
	b.WriteString(xmlHeader)
	fmt.Fprintf(&b, `<table xmlns="%s" id="%d" name="%s" displayName="%s" ref="%s"`,
		nsSpreadsheetML, id, esc(encodeOOXMLText(t.Name)), esc(encodeOOXMLText(t.Name)), rangeRef(t.R1, t.C1, t.R2, t.C2))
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
		fmt.Fprintf(&b, `<tableColumn id="%d" name="%s"/>`, i+1, esc(encodeOOXMLText(col)))
	}
	b.WriteString(`</tableColumns></table>`)
	return b.String()
}

// preserveTableXML patches the original table part in place (id, range, name,
// header/totals attributes) so table styles, filters, calculated columns, and
// other metadata survive round-trips. ok is false when the raw XML is missing
// or its column model no longer matches the live table.
func preserveTableXML(t engine.Table, id int, raw []byte) (string, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "", false
	}
	var xt xmlTable
	if err := xml.Unmarshal(raw, &xt); err != nil {
		return "", false
	}
	if len(xt.TableColumns.Column) != len(t.Columns) {
		return "", false
	}
	for i := range t.Columns {
		if strings.TrimSpace(xt.TableColumns.Column[i].Name) != strings.TrimSpace(t.Columns[i]) {
			return "", false
		}
	}
	s := string(raw)
	idx := strings.Index(s, "<table")
	if idx < 0 {
		return "", false
	}
	_, end := scanTagEnd([]byte(s), idx)
	if end < 0 {
		return "", false
	}
	tag := s[idx:end]
	tag = patchXMLAttr(tag, "id", strconv.Itoa(id))
	tag = patchXMLAttr(tag, "ref", rangeRef(t.R1, t.C1, t.R2, t.C2))
	encName := esc(encodeOOXMLText(t.Name))
	tag = patchXMLAttr(tag, "name", encName)
	tag = patchXMLAttr(tag, "displayName", encName)
	tag = patchXMLAttr(tag, "headerRowCount", strconv.FormatUint(uint64(t.HeaderRows), 10))
	if t.TotalsRows == 0 {
		tag = removeXMLAttr(tag, "totalsRowCount")
		tag = patchXMLAttr(tag, "totalsRowShown", "0")
	} else {
		tag = patchXMLAttr(tag, "totalsRowCount", strconv.FormatUint(uint64(t.TotalsRows), 10))
		tag = removeXMLAttr(tag, "totalsRowShown")
	}
	return s[:idx] + tag + s[end:], true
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

func cellXML(snap *engine.Snapshot, oc outCell, cm int, shared sharedFormulaCell, hasShared bool) string {
	ref := cell.ColumnName(oc.coord.Col()) + strconv.FormatUint(uint64(oc.coord.Row())+1, 10)
	val := oc.val
	var attr, inner string

	if oc.formula == "" && val.Type == cell.TypeEmpty {
		if s := snap.CellStyles[oc.coord]; s != 0 {
			return `<c r="` + ref + `" s="` + strconv.FormatUint(uint64(s), 10) + `"/>`
		}
		return ""
	}

	if oc.formula != "" {
		encoded := encodeOOXMLText(oc.formula)
		if rect, ok := snap.ArrayRefs[oc.coord]; ok {
			inner = `<f t="array" ref="` + rangeRef(rect.R1, rect.C1, rect.R2, rect.C2) + `">` + esc(encoded) + "</f>"
		} else if hasShared {
			if shared.master {
				inner = `<f t="shared" ref="` + shared.ref + `" si="` + strconv.Itoa(shared.si) + `">` + esc(encoded) + "</f>"
			} else {
				inner = `<f t="shared" si="` + strconv.Itoa(shared.si) + `"/>`
			}
		} else {
			inner = "<f>" + esc(encoded) + "</f>"
		}
		switch val.Type {
		case cell.TypeNumber:
			inner += "<v>" + formatNumber(val.Num) + "</v>"
		case cell.TypeBool:
			attr = ` t="b"`
			inner += "<v>" + boolNumber(val.Bool) + "</v>"
		case cell.TypeString:
			attr = ` t="str"`
			inner += "<v>" + esc(encodeOOXMLText(snap.In.Get(val.Handle))) + "</v>"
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
			if raw := snap.RichText[oc.coord]; len(raw) > 0 {
				inner = `<is>` + string(raw) + `</is>`
			} else {
				inner = `<is><t xml:space="preserve">` + esc(encodeOOXMLText(snap.In.Get(val.Handle))) + `</t></is>`
			}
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

func contentTypesXML(sheetCount, tableCount int, hasMetadata bool, extras engine.PackageExtras) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	for _, d := range extras.ContentTypeDefaults {
		le := strings.ToLower(strings.TrimSpace(d.Extension))
		if le == "" || le == "rels" || le == "xml" {
			continue
		}
		fmt.Fprintf(&b, `<Default Extension="%s" ContentType="%s"/>`, esc(d.Extension), esc(d.ContentType))
	}
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	if hasMetadata {
		b.WriteString(`<Override PartName="/xl/metadata.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheetMetadata+xml"/>`)
	}
	generated := map[string]bool{
		"/xl/workbook.xml": true, "/xl/styles.xml": true, "/xl/metadata.xml": true,
	}
	for i := 1; i <= sheetCount; i++ {
		part := fmt.Sprintf("/xl/worksheets/sheet%d.xml", i)
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, part)
	}
	for i := 1; i <= tableCount; i++ {
		part := fmt.Sprintf("/xl/tables/table%d.xml", i)
		generated[part] = true
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.table+xml"/>`, part)
	}
	for _, o := range extras.ContentTypeOverrides {
		if generated[o.PartName] || isGeneratedPart(o.PartName) {
			continue
		}
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, esc(o.PartName), esc(o.ContentType))
	}
	b.WriteString(`</Types>`)
	return b.String()
}

func rootRelsXML(officeID string, extras []engine.PackageRel) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for _, r := range extras {
		writeRel(&b, r)
	}
	fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/officeDocument" Target="xl/workbook.xml"/>`, esc(officeID), nsRelationships)
	b.WriteString(`</Relationships>`)
	return b.String()
}

func workbookXML(snap *engine.Snapshot, sheetRelIDs []string, extraElements []string) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<workbook xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">`)
	if snap.Date1904 {
		b.WriteString(`<workbookPr date1904="1"/>`)
	}
	if snap.StructureProtected {
		b.WriteString(`<workbookProtection lockStructure="1"/>`)
	}
	var extLst []string
	for _, raw := range extraElements {
		switch elementLocalName(raw) {
		case "extLst":
			extLst = append(extLst, raw)
			continue
		case "workbookProtection":
			// Emitted from Snapshot.StructureProtected.
			continue
		}
		b.WriteString(raw)
	}
	b.WriteString(`<sheets>`)
	for i, s := range snap.Sheets {
		rid := ""
		if i < len(sheetRelIDs) {
			rid = sheetRelIDs[i]
		}
		state := ""
		switch s.Visibility {
		case engine.SheetHidden:
			state = ` state="hidden"`
		case engine.SheetVeryHidden:
			state = ` state="veryHidden"`
		}
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="%s"%s/>`, esc(s.Name), i+1, esc(rid), state)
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
			fmt.Fprintf(&b, `<definedName name="%s"%s>%s</definedName>`, esc(n.Name), attr, esc(encodeOOXMLText(body)))
		}
		b.WriteString(`</definedNames>`)
	}
	var calcAttrs strings.Builder
	calcAttrs.WriteString(`calcId="191029" fullCalcOnLoad="1"`)
	if snap.Iterative {
		fmt.Fprintf(&calcAttrs, ` iterate="1" iterateCount="%d" iterateDelta="%s"`,
			snap.IterateCount, formatNumber(snap.IterateDelta))
	}
	if snap.PrecisionAsDisplayed {
		calcAttrs.WriteString(` precisionAsDisplayed="1"`)
	}
	fmt.Fprintf(&b, `<calcPr %s/>`, calcAttrs.String())
	for _, raw := range extLst {
		b.WriteString(raw)
	}
	b.WriteString(`</workbook>`)
	return b.String()
}

func workbookRelsXML(sheetRelIDs []string, stylesRelID, metaRelID string, extras []engine.PackageRel) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for _, r := range extras {
		writeRel(&b, r)
	}
	for i, rid := range sheetRelIDs {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, esc(rid), nsRelationships, i+1)
	}
	fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/styles" Target="styles.xml"/>`, esc(stylesRelID), nsRelationships)
	if metaRelID != "" {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/metadata" Target="metadata.xml"/>`, esc(metaRelID), nsRelationships)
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
