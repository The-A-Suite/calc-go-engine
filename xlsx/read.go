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
	Sheets struct {
		Sheet []xmlSheetRef `xml:"sheet"`
	} `xml:"sheets"`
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
	Rows []xmlRow `xml:"sheetData>row"`
}

type xmlRow struct {
	Cells []xmlCell `xml:"c"`
}

type xmlCell struct {
	R  string       `xml:"r,attr"`
	T  string       `xml:"t,attr"`
	V  string       `xml:"v"`
	F  *xmlFormula  `xml:"f"`
	IS *xmlRichText `xml:"is"`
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
	return wb, nil
}

func loadSheet(wb *engine.Workbook, sheet uint16, data []byte, shared []string) error {
	var doc xmlWorksheet
	if err := xml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse worksheet: %w", err)
	}
	for _, row := range doc.Rows {
		for _, c := range row.Cells {
			if c.R == "" {
				continue
			}
			coord, ok := cell.ParseA1(c.R, sheet)
			if !ok {
				continue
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
	return nil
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
