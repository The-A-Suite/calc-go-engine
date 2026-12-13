// Package xlsx reads and writes a minimal subset of the OOXML .xlsx format:
// sheet names, cell values (numbers, text, booleans, errors) and formulas.
//
// Scope (v1): multiple sheets, inline/shared strings, formulas with cached
// values. Not yet handled: number formats, styles, shared-formula slaves,
// dates' 1904 flag, charts, pivots, and unknown parts passthrough (later
// versions). Formulas the engine cannot compile fall back to their cached
// value on read rather than failing the whole file.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

const (
	nsSpreadsheetML = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsRelationships = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsPkgRels       = "http://schemas.openxmlformats.org/package/2006/relationships"
	xmlHeader       = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

// esc escapes text for XML content and attribute values.
func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// partPath normalizes a relationship target to a zip entry name.
func partPath(target string) string {
	t := strings.TrimPrefix(target, "/")
	if strings.HasPrefix(t, "xl/") {
		return t
	}
	if strings.HasPrefix(t, "worksheets/") || strings.HasPrefix(t, "styles.xml") || strings.HasPrefix(t, "sharedStrings.xml") {
		return "xl/" + t
	}
	return t
}

func readPart(files map[string]*zip.File, name string) ([]byte, error) {
	f, ok := files[name]
	if !ok {
		return nil, fmt.Errorf("xlsx: missing part %q", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("xlsx: open part %q: %w", name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("xlsx: read part %q: %w", name, err)
	}
	return data, nil
}
