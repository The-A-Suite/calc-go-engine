// Package engine wires the cell/storage model to the formula VM and exposes a
// single-threaded workbook API: set values/formulas, calculate, and read a
// consistent copy-on-write snapshot.
package engine

import (
	"errors"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
	"github.com/The-A-Suite/calc-go-engine/intern"
	"github.com/The-A-Suite/calc-go-engine/pkg/format"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

// ErrSpillProtected is returned when a write targets a cell occupied by an
// active dynamic-array spill ghost.
var ErrSpillProtected = errors.New("engine: cell is part of an active spill range")

const (
	defaultIterateCount = 100
	defaultIterateDelta = 0.001
)

// defaultWorkers returns the default MTC worker count.
func defaultWorkers() int {
	if n := runtime.GOMAXPROCS(0); n > 1 {
		return n
	}
	return 1
}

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
	Tables       []Table
	Date1904     bool
	StylesXML    []byte
	StyleFormats []string
	Spills       map[cell.Coord]formula.RangeRect
	ArrayRefs    map[cell.Coord]formula.RangeRect
	Iterative    bool
	IterateCount int
	IterateDelta float64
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

// SheetCount implements formula.MetaResolver.
func (s *Snapshot) SheetCount() int { return len(s.Sheets) }

// CellFormat implements formula.MetaResolver.
func (s *Snapshot) CellFormat(c cell.Coord) string {
	style := s.CellStyles[c]
	if int(style) < len(s.StyleFormats) {
		return s.StyleFormats[style]
	}
	return ""
}

// SpillRange implements formula.SpillResolver for the `#` operator.
func (s *Snapshot) SpillRange(c cell.Coord) (formula.RangeRect, bool) {
	if r, ok := s.Spills[c]; ok {
		return r, true
	}
	if r, ok := s.ArrayRefs[c]; ok {
		return r, true
	}
	return formula.RangeRect{}, false
}

// Workbook is a mutable workbook state that publishes immutable snapshots.
type Workbook struct {
	mu             sync.Mutex
	tiles          map[storage.TileKey]*storage.Tile
	shared         map[storage.TileKey]bool // tiles referenced by the published snapshot
	formulas       map[cell.Coord]uint32    // cell -> interned formula text
	cellStyles     map[cell.Coord]uint32    // cell -> style index (0 = default)
	sheetMeta      map[uint16]SheetMeta     // per-sheet layout metadata
	names          map[string]*nameEntry    // defined names, keyed by scope+name
	tables         map[string]Table         // tables, keyed by lowercase name
	stylesXML      []byte                   // imported xl/styles.xml, preserved verbatim
	styleFormats   []string                 // style index -> number-format code
	sheets         []Sheet
	in             *intern.Interner
	programs       map[progKey]*formula.Program // (formula text, sheet) -> compiled program
	inputLocale    format.InputLocale
	date1904       bool
	clock          func() time.Time
	randomSeed     uint64
	epoch          uint64
	spills         map[cell.Coord]*spillRecord
	arrayRects     map[cell.Coord]formula.RangeRect // CSE array-formula footprints
	iterate        bool
	iterateCount   int
	iterateDelta   float64
	workers        int
	graphDirty     bool
	staticAdjCache map[cell.Coord][]cell.Coord
	nodesCache     []cell.Coord
	staticSchedule []passTask
	snap           atomic.Pointer[Snapshot]
	snaps          []weak.Pointer[Snapshot]
}

// spillRecord tracks the rectangle claimed by a dynamic-array formula anchor.
type spillRecord struct {
	rect formula.RangeRect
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
		tiles:        make(map[storage.TileKey]*storage.Tile),
		shared:       make(map[storage.TileKey]bool),
		formulas:     make(map[cell.Coord]uint32),
		cellStyles:   make(map[cell.Coord]uint32),
		sheetMeta:    make(map[uint16]SheetMeta),
		names:        make(map[string]*nameEntry),
		tables:       make(map[string]Table),
		spills:       make(map[cell.Coord]*spillRecord),
		arrayRects:   make(map[cell.Coord]formula.RangeRect),
		iterateCount: defaultIterateCount,
		iterateDelta: defaultIterateDelta,
		workers:      defaultWorkers(),
		graphDirty:   true,
		in:           intern.New(),
		programs:     make(map[progKey]*formula.Program),
		inputLocale:  format.InputEN,
		clock:        time.Now,
	}
	wb.publishLocked()
	return wb
}

// SetInputLocale configures the localized number parsing (VALUE, NUMBERVALUE),
// locale-aware case conversion (UPPER/LOWER), and SetLocalizedFormula
// translation for subsequent operations.
func (wb *Workbook) SetInputLocale(loc format.InputLocale) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.inputLocale = loc
}

// SetIterative enables or disables iterative circular-reference calculation.
// maxIterations defaults to 100 and maxChange (the convergence delta) defaults
// to 0.001 when non-positive.
func (wb *Workbook) SetIterative(enabled bool, maxIterations int, maxChange float64) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.iterate = enabled
	if maxIterations > 0 {
		wb.iterateCount = maxIterations
	} else {
		wb.iterateCount = defaultIterateCount
	}
	if maxChange > 0 {
		wb.iterateDelta = maxChange
	} else {
		wb.iterateDelta = defaultIterateDelta
	}
}

// Iterative reports the active iterative-calculation settings.
func (wb *Workbook) Iterative() (enabled bool, maxIterations int, maxChange float64) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.iterate, wb.iterateCount, wb.iterateDelta
}

// SetWorkers configures the maximum worker goroutines used by multi-threaded
// layer evaluation. Non-positive values restore GOMAXPROCS(0).
func (wb *Workbook) SetWorkers(n int) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if n <= 0 {
		wb.workers = defaultWorkers()
		return
	}
	wb.workers = n
}

// Workers reports the configured MTC worker count.
func (wb *Workbook) Workers() int {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.workers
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

// SetSeed configures the deterministic PRNG seed used by RAND/RANDBETWEEN.
// Each Calculate increments the wave epoch, giving reproducible refresh per
// wave for a fixed seed and anchor coordinate.
func (wb *Workbook) SetSeed(seed uint64) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.randomSeed = seed
}

// Epoch reports the current recalculation wave number.
func (wb *Workbook) Epoch() uint64 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.epoch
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

// Intern returns the stable string ID for s, or 0 if the interner ceiling is
// exceeded when allocating a new string.
func (wb *Workbook) Intern(s string) uint32 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	id, _ := wb.in.TryIntern(s)
	return id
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

// SetValue stores a value in a cell, clearing any formula there. Writing to an
// active spill ghost cell is rejected with ErrSpillProtected; writing to a
// spill anchor clears the previous spill footprint.
func (wb *Workbook) SetValue(c cell.Coord, v cell.CellValue) error {
	cell.AssertStoredValid(v)
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheet(c); err != nil {
		return err
	}
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	if _, ok := wb.spills[c]; ok {
		wb.clearSpillLocked(c)
	}
	if _, ok := wb.arrayRects[c]; ok {
		wb.clearArrayRectsLocked(c)
	}
	if _, hadFormula := wb.formulas[c]; hadFormula {
		delete(wb.formulas, c)
		wb.invalidateGraphLocked()
	}
	wb.tileForWrite(c).Set(c.Row(), c.Col(), v)
	return nil
}

// invalidateGraphLocked marks cached formula precedents stale.
func (wb *Workbook) invalidateGraphLocked() {
	wb.graphDirty = true
	wb.staticAdjCache = nil
	wb.nodesCache = nil
	wb.staticSchedule = nil
}

// SetFormula stores a canonical en-US formula in a cell. It is parsed and
// compiled eagerly so syntax/unknown-function errors surface at edit time; the
// value is cleared until the next Calculate.
func (wb *Workbook) SetFormula(c cell.Coord, text string) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheet(c); err != nil {
		return err
	}
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	return wb.setFormulaLocked(c, text)
}

// SetLocalizedFormula translates text from the workbook's current input locale
// into canonical en-US and stores the resulting formula in a cell.
func (wb *Workbook) SetLocalizedFormula(c cell.Coord, text string) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheet(c); err != nil {
		return err
	}
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	canonical, err := formula.TranslateLocalized(text, wb.inputLocale)
	if err != nil {
		return err
	}
	return wb.setFormulaLocked(c, canonical)
}

func (wb *Workbook) setFormulaLocked(c cell.Coord, text string) error {
	node, err := formula.ParseWithSheets(text, c.Sheet(), wb.sheetResolverLocked())
	if err != nil {
		return err
	}
	prog, err := formula.CompileWithNames(node, wb.callableNameLocked)
	if err != nil {
		return err
	}
	if _, ok := wb.spills[c]; ok {
		wb.clearSpillLocked(c)
	}
	if _, ok := wb.arrayRects[c]; ok {
		wb.clearArrayRectsLocked(c)
	}
	id, ok := wb.in.TryIntern(text)
	if !ok {
		return fmt.Errorf("engine: string interner ceiling exceeded")
	}
	wb.programs[progKey{id: id, sheet: c.Sheet()}] = prog
	wb.formulas[c] = id
	wb.invalidateGraphLocked()
	wb.tileForWrite(c).Set(c.Row(), c.Col(), cell.NewEmpty())
	return nil
}

// callableNameLocked reports whether name is defined somewhere in the
// workbook, allowing calls to lambda-valued defined names.
func (wb *Workbook) callableNameLocked(name string) bool {
	upper := strings.ToUpper(strings.TrimSpace(name))
	for _, e := range wb.names {
		if e.def.Name == upper {
			return true
		}
	}
	return false
}

// SetArrayFormula stores a legacy CSE array formula anchored at c whose fixed
// footprint is rows x cols (including the anchor). CSE formulas never spill:
// their array result distributes into the footprint, with unfilled cells set
// to #N/A.
func (wb *Workbook) SetArrayFormula(c cell.Coord, text string, rows, cols int) error {
	if rows < 1 || cols < 1 {
		return fmt.Errorf("engine: array formula dimensions must be positive")
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkSheet(c); err != nil {
		return err
	}
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	r2 := int64(c.Row()) + int64(rows) - 1
	c2 := int64(c.Col()) + int64(cols) - 1
	if r2 >= int64(cell.MaxRows) || c2 >= int64(cell.MaxCols) {
		return fmt.Errorf("engine: array formula footprint out of bounds")
	}
	if _, ok := wb.arrayRects[c]; ok {
		wb.clearArrayRectsLocked(c)
	}
	if err := wb.setFormulaLocked(c, text); err != nil {
		return err
	}
	wb.arrayRects[c] = formula.RangeRect{
		Sheet: c.Sheet(),
		R1:    c.Row(), C1: c.Col(),
		R2: uint32(r2), C2: uint32(c2),
	}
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
	spills := make(map[cell.Coord]formula.RangeRect, len(wb.spills))
	for k, rec := range wb.spills {
		spills[k] = rec.rect
	}
	arrayRefs := make(map[cell.Coord]formula.RangeRect, len(wb.arrayRects)+len(spills))
	for k, r := range wb.arrayRects {
		arrayRefs[k] = r
	}
	for k, r := range spills {
		if _, ok := arrayRefs[k]; !ok {
			arrayRefs[k] = r
		}
	}
	s := &Snapshot{
		Tiles:        tiles,
		Formulas:     formulas,
		CellStyles:   cellStyles,
		SheetMeta:    sheetMeta,
		Sheets:       append([]Sheet(nil), wb.sheets...),
		Names:        wb.namesListLocked(),
		Tables:       wb.tablesListLocked(),
		Date1904:     wb.date1904,
		StylesXML:    wb.stylesXML,
		StyleFormats: append([]string(nil), wb.styleFormats...),
		Spills:       spills,
		ArrayRefs:    arrayRefs,
		Iterative:    wb.iterate,
		IterateCount: wb.iterateCount,
		IterateDelta: wb.iterateDelta,
		In:           wb.in,
	}
	wb.snaps = append(wb.snaps, weak.Make(s))
	wb.snap.Store(s)
	return s
}

func (wb *Workbook) compactSnapsLocked() {
	live := wb.snaps[:0]
	for _, wp := range wb.snaps {
		if wp.Value() != nil {
			live = append(live, wp)
		}
	}
	for i := len(live); i < len(wb.snaps); i++ {
		wb.snaps[i] = weak.Pointer[Snapshot]{}
	}
	wb.snaps = live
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
