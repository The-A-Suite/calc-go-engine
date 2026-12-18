package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
)

// Table describes an Excel table (ListObject): a named rectangle with header
// and optional totals rows. R1..R2 and C1..C2 are zero-based inclusive.
type Table struct {
	Name       string
	Sheet      uint16
	R1, C1     uint32
	R2, C2     uint32
	HeaderRows uint32
	TotalsRows uint32
	Columns    []string
}

func (t Table) clone() Table {
	out := t
	out.Columns = append([]string(nil), t.Columns...)
	return out
}

// SetTable defines or replaces a table. The table range includes header and
// totals rows, and Columns must match the range width in left-to-right order.
func (wb *Workbook) SetTable(t Table) error {
	name, key, err := normalizeTableName(t.Name)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(t.Sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: table %q sheet %d does not exist", name, t.Sheet)
	}
	r1, r2 := t.R1, t.R2
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := t.C1, t.C2
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return fmt.Errorf("engine: table %q range out of bounds", name)
	}
	if t.HeaderRows > 1 || t.TotalsRows > 1 {
		return fmt.Errorf("engine: table %q supports at most one header and one totals row", name)
	}
	height := r2 - r1 + 1
	if t.HeaderRows+t.TotalsRows > height {
		return fmt.Errorf("engine: table %q header/totals rows exceed its height", name)
	}
	width := int(c2-c1) + 1
	if len(t.Columns) != width {
		return fmt.Errorf("engine: table %q has %d columns, range has %d", name, len(t.Columns), width)
	}
	cols := make([]string, width)
	seen := make(map[string]bool, width)
	for i, col := range t.Columns {
		if strings.TrimSpace(col) == "" {
			return fmt.Errorf("engine: table %q column %d has an empty name", name, i+1)
		}
		k := strings.ToLower(col)
		if seen[k] {
			return fmt.Errorf("engine: table %q has duplicate column %q", name, col)
		}
		seen[k] = true
		cols[i] = col
	}
	pre := wb.beginFullEditLocked()
	wb.tables[key] = Table{
		Name:       name,
		Sheet:      t.Sheet,
		R1:         r1,
		C1:         c1,
		R2:         r2,
		C2:         c2,
		HeaderRows: t.HeaderRows,
		TotalsRows: t.TotalsRows,
		Columns:    cols,
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetTable", pre)
	return nil
}

// DeleteTable removes a table by case-insensitive name and reports whether it
// existed.
func (wb *Workbook) DeleteTable(name string) bool {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.tables[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.tables, key)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteTable", pre)
	return true
}

// Table returns a copy of a table by case-insensitive name.
func (wb *Workbook) Table(name string) (Table, bool) {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return Table{}, false
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	t, ok := wb.tables[key]
	if !ok {
		return Table{}, false
	}
	return t.clone(), true
}

// Tables returns a copy of all tables sorted by name.
func (wb *Workbook) Tables() []Table {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.tablesListLocked()
}

func (wb *Workbook) tablesListLocked() []Table {
	out := make([]Table, 0, len(wb.tables))
	for _, t := range wb.tables {
		out = append(out, t.clone())
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (wb *Workbook) tableLocked(name string) (Table, bool) {
	t, ok := wb.tables[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Table{}, false
	}
	return t.clone(), true
}

func (wb *Workbook) tableAtLocked(sheet uint16, row, col uint32) (Table, bool) {
	var best Table
	found := false
	for _, t := range wb.tables {
		if t.Sheet != sheet || row < t.R1 || row > t.R2 || col < t.C1 || col > t.C2 {
			continue
		}
		if !found || strings.ToLower(t.Name) < strings.ToLower(best.Name) {
			best = t
			found = true
		}
	}
	if !found {
		return Table{}, false
	}
	return best.clone(), true
}

func tableBinding(t Table) formula.TableBinding {
	return formula.TableBinding{
		Key:        strings.ToLower(t.Name),
		Sheet:      t.Sheet,
		R1:         t.R1,
		C1:         t.C1,
		R2:         t.R2,
		C2:         t.C2,
		HeaderRows: t.HeaderRows,
		TotalsRows: t.TotalsRows,
		Columns:    append([]string(nil), t.Columns...),
	}
}

// tableSource adapts the workbook to formula.TableResolver. Callers already
// hold wb.mu (true during Calculate).
type tableSource struct{ wb *Workbook }

func (s tableSource) ResolveTable(name string) (formula.TableBinding, bool) {
	t, ok := s.wb.tableLocked(name)
	if !ok {
		return formula.TableBinding{}, false
	}
	return tableBinding(t), true
}

func (s tableSource) TableAt(sheet uint16, row, col uint32) (formula.TableBinding, bool) {
	t, ok := s.wb.tableAtLocked(sheet, row, col)
	if !ok {
		return formula.TableBinding{}, false
	}
	return tableBinding(t), true
}

// normalizeTableName validates an Excel table name and returns its trimmed
// display form plus a lowercase lookup key.
func normalizeTableName(s string) (string, string, error) {
	n := strings.TrimSpace(s)
	if n == "" {
		return "", "", fmt.Errorf("engine: table name must not be empty")
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		ok := c == '_' || c == '\\' ||
			(c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if i > 0 {
			ok = ok || c == '.' || (c >= '0' && c <= '9')
		}
		if !ok {
			return "", "", fmt.Errorf("engine: invalid table name %q", s)
		}
	}
	if _, isRef := cell.ParseA1(n, 0); isRef {
		return "", "", fmt.Errorf("engine: table name %q looks like a cell reference", s)
	}
	return n, strings.ToLower(n), nil
}

// Table returns a copy of a snapshot table by case-insensitive name.
func (s *Snapshot) Table(name string) (Table, bool) {
	_, key, err := normalizeTableName(name)
	if err != nil {
		return Table{}, false
	}
	for _, t := range s.Tables {
		if strings.ToLower(t.Name) == key {
			return t.clone(), true
		}
	}
	return Table{}, false
}
