// Package engine wires the cell/storage model to the formula VM and exposes a
// single-threaded workbook API: set values/formulas, calculate, and read a
// consistent copy-on-write snapshot.
package engine

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
	"github.com/The-A-Suite/calc-go-engine/intern"
	"github.com/The-A-Suite/calc-go-engine/pkg/format"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

// Sheet is sheet-level identity. Rich metadata (visibility, tab color, date
// system) is added in later versions.
type Sheet struct {
	ID   uint16
	Name string
}

// Snapshot is an immutable, copy-on-write view of the workbook. Readers may use
// it without locking while writes proceed against the live workbook.
type Snapshot struct {
	Tiles        map[storage.TileKey]*storage.Tile
	Formulas     map[cell.Coord]uint32
	CellStyles   map[cell.Coord]uint32
	SheetMeta    map[uint16]SheetMeta
	Sheets       []Sheet
	Names        []DefinedName
	Date1904     bool
	StylesXML    []byte
	StyleFormats []string
	In           *intern.Interner
}

// CellAt implements formula.CellSource.
func (s *Snapshot) CellAt(c cell.Coord) cell.CellValue {
	t := s.Tiles[storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())]
	if t == nil {
		return cell.NewEmpty()
	}
	return t.Get(c.Row(), c.Col())
}

// FormulaText returns the source formula text for a cell, if it has one.
func (s *Snapshot) FormulaText(c cell.Coord) (string, bool) {
	id, ok := s.Formulas[c]
	if !ok {
		return "", false
	}
	return s.In.Get(id), true
}

// Workbook is a mutable workbook state that publishes immutable snapshots.
type Workbook struct {
	mu           sync.Mutex
	tiles        map[storage.TileKey]*storage.Tile
	shared       map[storage.TileKey]bool // tiles referenced by the published snapshot
	formulas     map[cell.Coord]uint32    // cell -> interned formula text
	cellStyles   map[cell.Coord]uint32    // cell -> style index (0 = default)
	sheetMeta    map[uint16]SheetMeta     // per-sheet layout metadata
	names        map[string]*nameEntry    // defined names, keyed by scope+name
	stylesXML    []byte                   // imported xl/styles.xml, preserved verbatim
	styleFormats []string                 // style index -> number-format code
	sheets       []Sheet
	in           *intern.Interner
	programs     map[progKey]*formula.Program // (formula text, sheet) -> compiled program
	inputLocale  format.InputLocale
	date1904     bool
	clock        func() time.Time
	snap         atomic.Pointer[Snapshot]
}

// progKey scopes a compiled formula to the sheet whose context it was parsed
// in, so relative references stay correct when the same text appears on
// multiple sheets.
type progKey struct {
	id    uint32
	sheet uint16
}

// New returns a workbook with a single "Sheet1".
func New() *Workbook {
	wb := NewBlank()
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.sheets = append(wb.sheets, Sheet{ID: 0, Name: "Sheet1"})
	wb.publishLocked()
	return wb
}

// NewBlank returns a workbook with no sheets. Importers use it and then add
// sheets from the file contents.
func NewBlank() *Workbook {
	wb := &Workbook{
		tiles:       make(map[storage.TileKey]*storage.Tile),
		shared:      make(map[storage.TileKey]bool),
		formulas:    make(map[cell.Coord]uint32),
		cellStyles:  make(map[cell.Coord]uint32),
		sheetMeta:   make(map[uint16]SheetMeta),
		names:       make(map[string]*nameEntry),
		in:          intern.New(),
		programs:    make(map[progKey]*formula.Program),
		inputLocale: format.InputEN,
		clock:       time.Now,
	}
	wb.publishLocked()
	return wb
}

// SetInputLocale configures the separators VALUE uses in subsequent calculations.
func (wb *Workbook) SetInputLocale(loc format.InputLocale) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.inputLocale = loc
}

// SetClock injects a deterministic clock for TODAY and NOW.
func (wb *Workbook) SetClock(clock func() time.Time) {
	if clock == nil {
		return
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.clock = clock
}

// SetDate1904 selects the legacy 1904 date system for date functions and
// formatting. Cell values are stored in the workbook's own serial epoch.
func (wb *Workbook) SetDate1904(on bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.date1904 = on
}

// Date1904 reports whether the workbook uses the 1904 date system.
func (wb *Workbook) Date1904() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.date1904
}

// dateSystemLocked returns the workbook's date epoch.
func (wb *Workbook) dateSystemLocked() cell.DateSystem {
	if wb.date1904 {
		return cell.Date1904
	}
	return cell.Date1900
}

// Intern returns the stable string ID for s.
func (wb *Workbook) Intern(s string) uint32 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.in.Intern(s)
}

// String resolves an interned string ID.
func (wb *Workbook) String(id uint32) string {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.in.Get(id)
}

// AddSheet appends a sheet with a case-insensitively unique name.
func (wb *Workbook) AddSheet(name string) (uint16, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, fmt.Errorf("engine: sheet name must not be empty")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	for _, s := range wb.sheets {
		if strings.EqualFold(s.Name, name) {
			return 0, fmt.Errorf("engine: sheet %q already exists", name)
		}
	}
	if len(wb.sheets) >= cell.MaxSheets {
		return 0, fmt.Errorf("engine: too many sheets")
	}
	id := uint16(len(wb.sheets))
	wb.sheets = append(wb.sheets, Sheet{ID: id, Name: name})
	wb.publishLocked()
	return id, nil
}

// Sheets returns a copy of the sheet list.
func (wb *Workbook) Sheets() []Sheet {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return append([]Sheet(nil), wb.sheets...)
}

// SetValue stores a value in a cell, clearing any formula there.
func (wb *Workbook) SetValue(c cell.Coord, v cell.CellValue) error {
	cell.AssertStoredValid(v)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheet(c); err != nil {
		return err
	}
	delete(wb.formulas, c)
	wb.tileForWrite(c).Set(c.Row(), c.Col(), v)
	return nil
}

// SetFormula stores a formula in a cell. It is parsed and compiled eagerly so
// syntax/unknown-function errors surface at edit time; the value is cleared
// until the next Calculate.
func (wb *Workbook) SetFormula(c cell.Coord, text string) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheet(c); err != nil {
		return err
	}
	node, err := formula.ParseWithSheets(text, c.Sheet(), wb.sheetResolverLocked())
	if err != nil {
		return err
	}
	prog, err := formula.Compile(node)
	if err != nil {
		return err
	}
	id := wb.in.Intern(text)
	wb.programs[progKey{id: id, sheet: c.Sheet()}] = prog
	wb.formulas[c] = id
	wb.tileForWrite(c).Set(c.Row(), c.Col(), cell.NewEmpty())
	return nil
}

// Clear removes any value and formula from a cell.
func (wb *Workbook) Clear(c cell.Coord) error {
	return wb.SetValue(c, cell.NewEmpty())
}

// Get returns the live value of a cell.
func (wb *Workbook) Get(c cell.Coord) cell.CellValue {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.cellLocked(c)
}

// FormulaText returns the source formula text for a cell, if any.
func (wb *Workbook) FormulaText(c cell.Coord) (string, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	id, ok := wb.formulas[c]
	if !ok {
		return "", false
	}
	return wb.in.Get(id), true
}

// PublishSnapshot refreshes and returns the immutable snapshot.
func (wb *Workbook) PublishSnapshot() *Snapshot {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.publishLocked()
}

func (wb *Workbook) publishLocked() *Snapshot {
	tiles := make(map[storage.TileKey]*storage.Tile, len(wb.tiles))
	for k, t := range wb.tiles {
		tiles[k] = t
		wb.shared[k] = true
	}
	formulas := make(map[cell.Coord]uint32, len(wb.formulas))
	for k, v := range wb.formulas {
		formulas[k] = v
	}
	cellStyles := make(map[cell.Coord]uint32, len(wb.cellStyles))
	for k, v := range wb.cellStyles {
		cellStyles[k] = v
	}
	sheetMeta := make(map[uint16]SheetMeta, len(wb.sheetMeta))
	for k, v := range wb.sheetMeta {
		sheetMeta[k] = v.clone()
	}
	s := &Snapshot{
		Tiles:        tiles,
		Formulas:     formulas,
		CellStyles:   cellStyles,
		SheetMeta:    sheetMeta,
		Sheets:       append([]Sheet(nil), wb.sheets...),
		Names:        wb.namesListLocked(),
		Date1904:     wb.date1904,
		StylesXML:    wb.stylesXML,
		StyleFormats: append([]string(nil), wb.styleFormats...),
		In:           wb.in,
	}
	wb.snap.Store(s)
	return s
}

func (wb *Workbook) checkSheet(c cell.Coord) error {
	if int(c.Sheet()) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", c.Sheet())
	}
	return nil
}

// sheetIDLocked resolves a sheet name case-insensitively. INDIRECT uses it.
func (wb *Workbook) sheetIDLocked(name string) (uint16, bool) {
	for _, s := range wb.sheets {
		if strings.EqualFold(s.Name, name) {
			return s.ID, true
		}
	}
	return 0, false
}

func (wb *Workbook) cellLocked(c cell.Coord) cell.CellValue {
	t := wb.tiles[storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())]
	if t == nil {
		return cell.NewEmpty()
	}
	return t.Get(c.Row(), c.Col())
}

// tileForWrite returns a tile that is safe to mutate: if the tile is shared
// with a published snapshot, it is cloned first (copy-on-write).
func (wb *Workbook) tileForWrite(c cell.Coord) *storage.Tile {
	key := storage.MakeTileKey(c.Sheet(), c.Row(), c.Col())
	t := wb.tiles[key]
	if t == nil {
		t = &storage.Tile{}
		wb.tiles[key] = t
		return t
	}
	if wb.shared[key] {
		clone := *t
		wb.tiles[key] = &clone
		delete(wb.shared, key)
		return &clone
	}
	return t
}

// sortedFormulaCells returns formula cells in deterministic order.
func (wb *Workbook) sortedFormulaCells() []cell.Coord {
	out := make([]cell.Coord, 0, len(wb.formulas))
	for c := range wb.formulas {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
