package engine

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
)

// PivotDataField describes one value field exposed by GETPIVOTDATA. Field is
// the source cache field name and Aggregation defaults to "sum".
type PivotDataField struct {
	Name        string
	Field       string
	Aggregation string
}

// PivotRecord is one cached source row keyed by field name.
type PivotRecord map[string]cell.CellValue

// PivotTable is a read-only engine model of an Excel pivot table backed by
// cached records. Records hold the pivot cache rows; DataFields select which
// source field and aggregation GETPIVOTDATA returns.
type PivotTable struct {
	Name       string
	Sheet      uint16
	R1, C1     uint32
	R2, C2     uint32
	Fields     []string
	RowFields  []string
	ColFields  []string
	DataFields []PivotDataField
	Records    []PivotRecord
}

func (p PivotTable) clone() PivotTable {
	out := p
	out.Fields = append([]string(nil), p.Fields...)
	out.RowFields = append([]string(nil), p.RowFields...)
	out.ColFields = append([]string(nil), p.ColFields...)
	out.DataFields = append([]PivotDataField(nil), p.DataFields...)
	if len(p.Records) > 0 {
		out.Records = make([]PivotRecord, len(p.Records))
		for i, rec := range p.Records {
			cp := make(PivotRecord, len(rec))
			for k, v := range rec {
				cp[k] = v
			}
			out.Records[i] = cp
		}
	}
	return out
}

func normalizePivotName(name string) (display, key string, err error) {
	display = strings.TrimSpace(name)
	if display == "" {
		return "", "", fmt.Errorf("engine: pivot table name must not be empty")
	}
	return display, strings.ToLower(display), nil
}

// SetPivotTable defines or replaces a pivot table model.
func (wb *Workbook) SetPivotTable(p PivotTable) error {
	name, key, err := normalizePivotName(p.Name)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(p.Sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: pivot table %q sheet %d does not exist", name, p.Sheet)
	}
	r1, r2 := p.R1, p.R2
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := p.C1, p.C2
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if r2 >= cell.MaxRows || c2 >= cell.MaxCols {
		return fmt.Errorf("engine: pivot table %q range out of bounds", name)
	}
	cp := p.clone()
	cp.Name = name
	cp.R1, cp.C1, cp.R2, cp.C2 = r1, c1, r2, c2
	if len(cp.DataFields) == 0 {
		return fmt.Errorf("engine: pivot table %q has no data fields", name)
	}
	for i := range cp.DataFields {
		df := &cp.DataFields[i]
		df.Field = strings.TrimSpace(df.Field)
		if df.Field == "" {
			return fmt.Errorf("engine: pivot table %q data field %d has no source field", name, i+1)
		}
		if strings.TrimSpace(df.Name) == "" {
			df.Name = df.Field
		}
		if strings.TrimSpace(df.Aggregation) == "" {
			df.Aggregation = "sum"
		}
	}
	for i, rec := range cp.Records {
		for k, v := range rec {
			if strings.TrimSpace(k) == "" {
				return fmt.Errorf("engine: pivot table %q record %d has an empty field name", name, i+1)
			}
			cell.AssertStoredValid(v)
		}
	}
	pre := wb.beginFullEditLocked()
	if wb.pivots == nil {
		wb.pivots = make(map[string]PivotTable)
	}
	wb.pivots[key] = cp
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetPivotTable", pre)
	return nil
}

// DeletePivotTable removes a named pivot table.
func (wb *Workbook) DeletePivotTable(name string) bool {
	key := strings.ToLower(strings.TrimSpace(name))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.pivots[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.pivots, key)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeletePivotTable", pre)
	return true
}

// PivotTable returns a pivot table by case-insensitive name.
func (wb *Workbook) PivotTable(name string) (PivotTable, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	wb.mu.Lock()
	defer wb.mu.Unlock()
	p, ok := wb.pivots[key]
	if !ok {
		return PivotTable{}, false
	}
	return p.clone(), true
}

// PivotTables returns all pivot tables sorted by case-insensitive name.
func (wb *Workbook) PivotTables() []PivotTable {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.pivotsListLocked()
}

func (wb *Workbook) pivotsListLocked() []PivotTable {
	out := make([]PivotTable, 0, len(wb.pivots))
	for _, p := range wb.pivots {
		out = append(out, p.clone())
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

func (wb *Workbook) pivotAtLocked(sheet uint16, row, col uint32) (PivotTable, bool) {
	var best PivotTable
	found := false
	for _, p := range wb.pivots {
		if p.Sheet != sheet || row < p.R1 || row > p.R2 || col < p.C1 || col > p.C2 {
			continue
		}
		if !found || strings.ToLower(p.Name) < strings.ToLower(best.Name) {
			best = p
			found = true
		}
	}
	if !found {
		return PivotTable{}, false
	}
	return best.clone(), true
}

// pivotSource adapts the workbook to formula.PivotResolver.
type pivotSource struct{ wb *Workbook }

func (s pivotSource) ResolvePivot(q formula.PivotQuery) cell.CellValue {
	return s.wb.resolvePivotLocked(q)
}

func (wb *Workbook) resolvePivotLocked(q formula.PivotQuery) cell.CellValue {
	var p PivotTable
	var ok bool
	if q.HasAnchor {
		p, ok = wb.pivotAtLocked(q.Anchor.Sheet(), q.Anchor.Row(), q.Anchor.Col())
	} else {
		var key string
		_, key, _ = normalizePivotName(q.Table)
		p, ok = wb.pivots[key]
		if ok {
			p = p.clone()
		}
	}
	if !ok {
		return cell.NewError(cell.ErrRef)
	}
	df, ok := matchPivotDataField(p.DataFields, q.DataField)
	if !ok {
		return cell.NewError(cell.ErrRef)
	}
	resolve := func(id uint32) string { return wb.in.Get(id) }
	canonicalField := func(name string) (string, bool) {
		want := strings.ToLower(strings.TrimSpace(name))
		for _, f := range p.Fields {
			if strings.ToLower(strings.TrimSpace(f)) == want {
				return f, true
			}
		}
		for _, rec := range p.Records {
			for k := range rec {
				if strings.ToLower(strings.TrimSpace(k)) == want {
					return k, true
				}
			}
		}
		return "", false
	}
	type filterPair struct {
		field string
		item  string
	}
	filters := make([]filterPair, 0, len(q.Filters))
	for _, f := range q.Filters {
		item := strings.TrimSpace(f.Item)
		if strings.EqualFold(item, "(All)") || strings.EqualFold(item, "(Multiple Items)") {
			continue
		}
		canonical, ok := canonicalField(f.Field)
		if !ok {
			return cell.NewError(cell.ErrRef)
		}
		filters = append(filters, filterPair{field: canonical, item: item})
	}
	rowField, ok := pivotRecordField(p.Records, df.Field)
	if !ok && len(p.Records) > 0 {
		return cell.NewError(cell.ErrRef)
	}
	matched := make([]PivotRecord, 0, len(p.Records))
	for _, rec := range p.Records {
		match := true
		for _, f := range filters {
			v, exists := lookupPivotField(rec, f.field)
			if !exists || !pivotItemMatches(v, f.item, resolve) {
				match = false
				break
			}
		}
		if match {
			matched = append(matched, rec)
		}
	}
	if len(filters) > 0 && len(matched) == 0 {
		return cell.NewError(cell.ErrRef)
	}
	vals := make([]cell.CellValue, 0, len(matched))
	for _, rec := range matched {
		v, _ := lookupPivotField(rec, rowField)
		vals = append(vals, v)
	}
	return aggregatePivotValues(df.Aggregation, vals, resolve)
}

func matchPivotDataField(fields []PivotDataField, name string) (PivotDataField, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	for _, f := range fields {
		if strings.ToLower(strings.TrimSpace(f.Name)) == want {
			return f, true
		}
	}
	for _, f := range fields {
		if strings.ToLower(strings.TrimSpace(f.Field)) == want {
			return f, true
		}
	}
	return PivotDataField{}, false
}

func pivotRecordField(records []PivotRecord, field string) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(field))
	for _, rec := range records {
		for k := range rec {
			if strings.ToLower(strings.TrimSpace(k)) == want {
				return k, true
			}
		}
	}
	return field, false
}

func lookupPivotField(rec PivotRecord, field string) (cell.CellValue, bool) {
	if v, ok := rec[field]; ok {
		return v, true
	}
	want := strings.ToLower(strings.TrimSpace(field))
	for k, v := range rec {
		if strings.ToLower(strings.TrimSpace(k)) == want {
			return v, true
		}
	}
	return cell.CellValue{}, false
}

func pivotItemMatches(v cell.CellValue, item string, resolve cell.StringResolver) bool {
	if item == "" {
		return v.Type == cell.TypeEmpty
	}
	switch v.Type {
	case cell.TypeNumber:
		if f, err := strconv.ParseFloat(strings.TrimSpace(item), 64); err == nil {
			return f == v.Num
		}
	}
	s, ec := cell.ToString(v, resolve)
	if ec != cell.ErrNone {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(item))
}

func aggregatePivotValues(agg string, vals []cell.CellValue, resolve cell.StringResolver) cell.CellValue {
	norm := strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(agg)))
	count := 0
	countNums := 0
	var sum, prod float64 = 0, 1
	var minV, maxV float64
	var nums []float64
	for _, v := range vals {
		switch v.Type {
		case cell.TypeEmpty:
			continue
		case cell.TypeError:
			return v
		}
		count++
		if v.Type == cell.TypeNumber {
			f := v.Num
			nums = append(nums, f)
			countNums++
			sum += f
			prod *= f
			if countNums == 1 || f < minV {
				minV = f
			}
			if countNums == 1 || f > maxV {
				maxV = f
			}
			continue
		}
		if f, ec := cell.ToNumber(v, resolve); ec == cell.ErrNone {
			nums = append(nums, f)
			countNums++
			sum += f
			prod *= f
			if countNums == 1 || f < minV {
				minV = f
			}
			if countNums == 1 || f > maxV {
				maxV = f
			}
		}
	}
	finish := func(f float64) cell.CellValue {
		if f == 0 {
			f = 0
		}
		return cell.NewNumber(f)
	}
	switch norm {
	case "", "sum":
		return finish(sum)
	case "count":
		return cell.NewNumber(float64(count))
	case "countnums", "countnumbers":
		return cell.NewNumber(float64(countNums))
	case "average", "avg", "mean":
		if countNums == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		return finish(sum / float64(countNums))
	case "min":
		if countNums == 0 {
			return cell.NewNumber(0)
		}
		return finish(minV)
	case "max":
		if countNums == 0 {
			return cell.NewNumber(0)
		}
		return finish(maxV)
	case "product":
		if countNums == 0 {
			return cell.NewNumber(0)
		}
		return finish(prod)
	case "var", "varp", "stddev", "stddevp":
		if countNums == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		mean := sum / float64(countNums)
		var ss float64
		for _, f := range nums {
			d := f - mean
			ss += d * d
		}
		denom := float64(countNums)
		population := norm == "varp" || norm == "stddevp"
		if population {
			denom = float64(countNums)
		} else {
			denom = float64(countNums - 1)
		}
		if denom <= 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		variance := ss / denom
		if norm == "stddev" || norm == "stddevp" {
			return finish(math.Sqrt(variance))
		}
		return finish(variance)
	default:
		return cell.NewError(cell.ErrRef)
	}
}

// Snapshot pivot helpers.
func (s *Snapshot) PivotTable(name string) (PivotTable, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, p := range s.Pivots {
		if strings.ToLower(p.Name) == key {
			return p.clone(), true
		}
	}
	return PivotTable{}, false
}
