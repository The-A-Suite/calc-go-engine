package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
)

// DefinedName is a workbook- or sheet-scoped name. Sheet is -1 for workbook
// scope, otherwise the 0-based sheet index. Formula is the name body exactly
// as supplied (a leading '=' is allowed) and is stored in canonical en-US
// syntax.
type DefinedName struct {
	Name    string
	Sheet   int
	Formula string
}

type nameEntry struct {
	def          DefinedName
	key          string
	contextSheet uint16
	prog         *formula.Program
}

// sheetMap resolves case-insensitive sheet names without taking the workbook
// lock (callers already hold it).
type sheetMap map[string]uint16

func (m sheetMap) SheetID(name string) (uint16, bool) {
	id, ok := m[strings.ToLower(strings.TrimSpace(name))]
	return id, ok
}

// SetName defines or replaces a name. The body is parsed and compiled eagerly;
// unknown-name references inside it are allowed (they resolve at calculation
// time). A name that shadows a cell reference or uses invalid characters is
// rejected.
func (wb *Workbook) SetName(dn DefinedName) error {
	name, err := normalizeName(dn.Name)
	if err != nil {
		return err
	}
	if dn.Sheet < -1 {
		return fmt.Errorf("engine: invalid name sheet %d", dn.Sheet)
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if dn.Sheet >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", dn.Sheet)
	}
	context := uint16(0)
	if dn.Sheet >= 0 {
		context = uint16(dn.Sheet)
	}
	text := strings.TrimSpace(dn.Formula)
	node, err := formula.ParseWithSheets(text, context, wb.sheetResolverLocked())
	if err != nil {
		return err
	}
	prog, err := formula.CompileWithNames(node, func(n string) bool {
		upper := strings.ToUpper(strings.TrimSpace(n))
		return upper == name || wb.callableNameLocked(upper)
	})
	if err != nil {
		return err
	}
	key := name
	if dn.Sheet >= 0 {
		key = fmt.Sprintf("%d!%s", dn.Sheet, name)
	}
	pre := wb.beginFullEditLocked()
	wb.names[key] = &nameEntry{
		def:          DefinedName{Name: name, Sheet: dn.Sheet, Formula: text},
		key:          key,
		contextSheet: context,
		prog:         prog,
	}
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("SetName", pre)
	return nil
}

// DeleteName removes a name from the given scope and reports whether it
// existed.
func (wb *Workbook) DeleteName(name string, sheet int) bool {
	normalized, err := normalizeName(name)
	if err != nil {
		return false
	}
	key := normalized
	if sheet >= 0 {
		key = fmt.Sprintf("%d!%s", sheet, normalized)
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if _, ok := wb.names[key]; !ok {
		return false
	}
	pre := wb.beginFullEditLocked()
	delete(wb.names, key)
	wb.invalidateGraphLocked()
	wb.markAllDirtyLocked()
	wb.publishLocked()
	wb.commitFullEditLocked("DeleteName", pre)
	return true
}

// Names returns a sorted copy of the workbook's defined names.
func (wb *Workbook) Names() []DefinedName {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.namesListLocked()
}

func (wb *Workbook) namesListLocked() []DefinedName {
	out := make([]DefinedName, 0, len(wb.names))
	for _, e := range wb.names {
		out = append(out, e.def)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheet != out[j].Sheet {
			return out[i].Sheet < out[j].Sheet
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// resolveNameLocked applies sheet-local-before-workbook precedence.
func (wb *Workbook) resolveNameLocked(sheet uint16, name string) (formula.NameBinding, *nameEntry, bool) {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if e, ok := wb.names[fmt.Sprintf("%d!%s", sheet, upper)]; ok {
		return formula.NameBinding{Key: e.key, Prog: e.prog}, e, true
	}
	if e, ok := wb.names[upper]; ok {
		return formula.NameBinding{Key: e.key, Prog: e.prog}, e, true
	}
	return formula.NameBinding{}, nil, false
}

// nameSource adapts the workbook to formula.NameResolver. It assumes the
// caller already holds wb.mu (true during Calculate).
type nameSource struct{ wb *Workbook }

func (s nameSource) ResolveName(sheet uint16, name string) (formula.NameBinding, bool) {
	b, _, ok := s.wb.resolveNameLocked(sheet, name)
	return b, ok
}

// sheetResolverLocked builds a case-insensitive sheet-name table.
func (wb *Workbook) sheetResolverLocked() formula.SheetResolver {
	m := make(sheetMap, len(wb.sheets))
	for _, s := range wb.sheets {
		m[strings.ToLower(s.Name)] = s.ID
	}
	return m
}

// normalizeName validates an Excel-style name and returns its canonical
// uppercase form.
func normalizeName(s string) (string, error) {
	n := strings.TrimSpace(s)
	if n == "" {
		return "", fmt.Errorf("engine: name must not be empty")
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		first := c == '_' ||
			(c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		rest := i > 0 && (c == '.' || (c >= '0' && c <= '9'))
		if !first && !rest {
			return "", fmt.Errorf("engine: invalid name %q", s)
		}
	}
	if _, isRef := cell.ParseA1(n, 0); isRef {
		return "", fmt.Errorf("engine: name %q looks like a cell reference", s)
	}
	upper := strings.ToUpper(n)
	switch upper {
	case "R", "C", "TRUE", "FALSE":
		return "", fmt.Errorf("engine: name %q is reserved", s)
	}
	return upper, nil
}
