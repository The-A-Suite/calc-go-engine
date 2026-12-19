# Project Specifications

This document is the consolidated specification for `calc-go-engine`: what
the project must do, the quality constraints it must meet, how users interact
with it, its data storage model, and its public API contract.

Related documents:

- [ARCHITECTURE_AND_STRUCTURE.md](ARCHITECTURE_AND_STRUCTURE.md) — system and
  repository design.
- [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) — roadmap, gates, status.
- [TEST_PLAN.md](TEST_PLAN.md) — verification strategy and test cases.
- [PROJECT_DOCUMENTATION.md](PROJECT_DOCUMENTATION.md) — complete API and
  package reference.

---

## 1.1 Functional Requirements

### Positioning and scope

`calc-go-engine` is a **headless, embeddable, Excel-compatible calculation
engine written in Go**. It parses, compiles, and evaluates spreadsheet
formulas, maintains a workbook model with dependency-driven recalculation,
renders Excel number/date formats, and reads/writes `.xlsx` files with
fidelity.

The project uses a **two-track model**:

| Track | Repository | Responsibility |
|---|---|---|
| Engine | this repo | Formula parsing/evaluation, workbook model, formatting, `.xlsx` I/O, recalculation, editing primitives |
| App | future, separate repo | Grid rendering, dialogs, clipboard UX, charts, desktop/web front end |

The engine must never depend on UI concerns, and consuming apps must use the
public API rather than forking the engine.

### Functional requirement matrix

| ID | Requirement | Status |
|---|---|---|
| FR-01 | Cell coordinates support Excel grid limits (1,048,576 rows × 16,384 columns, 65,536 sheets), bijective base-26 A1 column names, A1 parsing, sheet-qualified and escaped sheet names | Delivered |
| FR-02 | Typed cell values (empty, number, bool, interned string, error, array, reference, lambda, entity, omitted) with Excel coercion, comparison, arithmetic, concatenation, and error propagation | Delivered |
| FR-03 | Excel formula language: en-US lexer, Pratt parser, bytecode compiler, stack VM, operators/precedence, array constants, references/ranges, cross-sheet references, defined names, structured table references, `_xlfn.`/`_xlws.` prefixes, `@` implicit intersection, `#` spill references, whole-column/row and union references, A1↔R1C1 translation | Delivered |
| FR-04 | Built-in function library of **246** functions covering aggregate, statistics, text, logical/information, math/trig, date/time, lookup/reference (including `GETPIVOTDATA`), financial, dynamic-array shaping, and higher-order families | Delivered |
| FR-05 | `LET`/`LAMBDA` lexical scopes, capture-by-value closures, currying, optional parameters with `ISOMITTED`, named/LET recursion, tail-call optimization, and combinators (`MAP`, `REDUCE`, `SCAN`, `BYROW`, `BYCOL`, `MAKEARRAY`) | Delivered |
| FR-06 | Dynamic array spilling with deterministic upper-left-first conflict resolution, `#SPILL!` blocked anchors, ghost-cell read/write semantics, `A1#` spill range references, legacy CSE array formulas (`SetArrayFormula`), and array resource caps | Delivered |
| FR-07 | Dependency-driven recalculation: scalar/range/defined-name/structured-ref/closure/dynamic dependencies, incremental dirty-set waves for volatile/dynamic formulas, array/spill footprints, and data tables (volatile reseeding, dynamic dependency passes, spill-growth reader expansion), cycles (zero or iterative solver), wave-frozen `NOW`/`TODAY`, deterministic PRNG | Delivered |
| FR-08 | Calculation modes `CalcManual`, `CalcAuto`, `CalcAutoExceptTables`, batch coalescing (`BeginBatch`/`CommitBatch`), cancellation with pre-wave rollback, and deterministic multi-worker evaluation (`SetWorkers`) | Delivered |
| FR-09 | Excel-compatible number/date/text formatting: General, fixed/percent/currency/accounting, scientific, fractions, dates/times/elapsed, four-section formats, colors/conditions, locale names/separators, calendars (Hijri/Thai/Japanese era), structured display metadata, bounded format cache | Delivered |
| FR-10 | Workbook diagnostics: precedents/dependents, spill blocker lookup, `FORMULATEXT`/`ISFORMULA`, positioned `formula.ParseError`, `ENGINE` stats, deterministic sorted recalc patches | Delivered |
| FR-11 | Defined names (workbook and sheet-local, constants/ranges/formulas/lambdas, composition, cycle detection), Workbooks sheets (add/delete/visibility/order), tables (structured references and table-part round-trip), and named/cell styles | Delivered |
| FR-12 | Editing primitives: set/clear values and formulas, merged-cell writes, row/column insert/delete, sheet delete, copy/move range, paste special, fill series, sort, find/replace, clear contents/formats | Delivered |
| FR-13 | Copy-on-write undo/redo with grouped commands, optional depth limit, and pin sets preserving slab-backed values | Delivered |
| FR-14 | What-if analysis: Brent `GoalSeek`/`GoalSeekWithOptions`, 1D/2D `{=TABLE(...)}` data tables with `CalcAutoExceptTables` deferral, named scenario evaluation/application | Delivered |
| FR-15 | `.xlsx` streaming read/write: cell values, formulas with cached values, shared formulas, rich text/hyperlinks, styles/number formats, merged cells, column widths/row heights, freeze panes, defined names, tables, sheet metadata/protection/visibility, 1904 dates, `calcPr` settings, opaque formula preservation | Delivered |
| FR-16 | `.xlsx` fidelity: unknown/auxiliary ZIP parts, content types, relationships, raw worksheet/workbook XML, charts/chart sheets, drawings, comments, validations, pivots, conditional formatting, `extLst`, `_xHHHH_`/`xml:space`, `_xlfn.` restore, OOXML schema child ordering, dynamic-array metadata (`cm`/XLDAPR + `/sheetMetadata`) | Delivered |
| FR-17 | Versioned `.calcbin` binary snapshot persistence with function-table hash, layout/version checks, and SHA-256 checksum | Delivered |
| FR-18 | Localized formula I/O (`InputLocale` en-US/de-DE/fr-FR, aliases, localized error literals, locale-aware numeric text/casing) and display locale/calendar support | Delivered |
| FR-19 | Workbook metadata functions (`SHEET`, `SHEETS`, `FORMULATEXT`, `ISFORMULA`, `CELL`, `INFO`), `SetFileName`/`FileName`/`SheetName` | Delivered |
| FR-20 | Excel desktop-VM oracle workflow (`tools/oracle`) to generate ground-truth golden fixtures and verify exported workbook reopen in Excel | Delivered |
| FR-21 | Real-world and synthetic `.xlsx` corpus round-trip and Excel reopen verification | Delivered |
| FR-22 | Serialization-friendly engine payloads: JSON-ready cell values, patch updates (`EncodePatch`), sparse viewport/display-range cells (`ViewportCells`), and JSON tags on display metadata | Delivered |
| FR-23 | Optional zero-dependency columnar analytics package (`columnar`): nullable typed columns, filter/select/take/sort, column aggregates, grouped aggregation, and snapshot range/Excel-table bridges | Delivered |
| FR-24 | Repeatable benchmark sign-off harness (`tools/benchsignoff`): pins `GOMAXPROCS`, runs multiple trials, records hardware/governor/thermal context, checks §12.2 and blocker targets | Delivered |
| FR-25 | Pivot-table models (`PivotTable`/`PivotDataField`/`PivotRecord`, `SetPivotTable`) with `GETPIVOTDATA` field/item filtering and aggregations, OOXML pivot-cache loading and `.calcbin` persistence, sheet/workbook permission options (`SheetProtectionOptions`, workbook lock flags) and `GETPIVOTDATA` function | Delivered |

### Engine functional boundary

**In scope for the engine:** `.xlsx` read/write, formula evaluation with Excel
semantics, function library, number/date formatting, dependency-driven
recalculation, structural edits, undo/redo primitives, headless/deterministic
operation.

**Out of scope for the engine (never does):** rendering, layout, fonts,
themes, UI event loops, OS integration, VBA/macro execution, add-ins/COM,
real-time collaboration, pivot refresh/edit, chart editing,
conditional-formatting/data-validation rule editing, Power Query/external
connections/OLAP, 3D ranges, and a guarantee of 100% bug-for-bug parity on
every Excel feature.

### Testable version-1 boundary

Product-v1 requires the common mainstream formula/formatting/I/O/editing
surface (the original `V1-SCOPE` checklist) plus the engine reaching at least
v2 capability:

- **Common functions:** arithmetic/aggregate, common statistics, logical,
  information, text, date/time, lookup/reference, common financial functions,
  and the dynamic-array/LET family for v3.
- **Formatting:** General 15-digit display, fixed/percent/currency/thousands,
  date/time tokens, negative-zero normalization, `TEXT()` using the same
  renderer.
- **File I/O:** values/formulas/defined names/sheets; styles/layout/merged
  cells; shared formulas/`calcPr`/`workbookPr`/1904/hyperlinks; shared strings,
  `_xlfn.`, `_xHHHH_`, `xml:space`; verbatim preservation of unsupported
  features; open→save→reopen with zero Excel repair dialogs.
- **Editing primitives:** set/clear cells/ranges, recalc patches, defined-name
  management, row/column/sheet edits, copy/paste/cut/paste/fill, sort,
  undo/redo.
- **Acceptance:** every implemented function has Excel-oracle golden coverage;
  formatting matches Excel display strings; corpus round-trips and reopens in
  Excel without repair; unsupported features are preserved or explicitly
  reported rather than silently dropped.

### Explicitly deferred / not implemented

- Generation of brand-new style definitions (imported styles preserve).
- OOXML shared-formula grouping is heuristic on write; readers always expand
  shared formulas.
- OpenTelemetry span export (deferred to preserve zero dependencies; telemetry
  is exposed through `EngineStats`/`RecalcPatch`).
- Pivot refresh, pivot-layout editing, and fine-grained per-cell locked/unlocked
  style enforcement; pivot cache models are read-only inputs for `GETPIVOTDATA`,
  and per-permission sheet/workbook protection options round-trip.
- Hidden-column filtering in `SUBTOTAL`/`AGGREGATE` (hidden rows are modeled).
- Non-tail Lambda recursion beyond caps, unsupported defined-name bodies,
  exotic Excel functions not in the 246-function registry.
- Full OOXML fidelity for charts/pivots/etc. is **preservation**, not editing.

---

## 1.2 Non-Functional Requirements

| ID | Requirement | Acceptance / evidence |
|---|---|---|
| NFR-01 | **Excel parity** (bug-for-bug target): coercion, equality quirks, rounding, dates, errors, dynamic arrays, spills | 648 Excel-authored golden cases across 14 fixtures; `TestGoldenFixtures`; mismatches are bugs |
| NFR-02 | **Determinism**: identical results for fixed seed across worker counts and scheduling | 1-worker vs 8-worker `RecalcPatch` equality tests; `FuzzFormulaEngine`; wave-frozen clocks; deterministic `ChaCha8` PRNG |
| NFR-03 | **Thread safety / race freedom** | `go test -race ./...` clean; immutable COW snapshots; single-writer coordinator + read-only workers |
| NFR-04 | **Performance targets** (§12.2): streaming and parallel calculation | On the 6-core/14 GB reference hardware at `GOMAXPROCS=6`: `LinearChain_100k` <25 ms, `FanOut_100k` <20 ms, `ColumnarSum_1M` <5 ms, `VLookupTable_50k` <25 ms, `DynamicArraySpill_10k` <15 ms. Historical 8-core/16 GB dev measurements (`GOMAXPROCS=8`): `LinearChain_100k` ~20 ms, `FanOut_100k` ~11–12 ms, `ColumnarSum_1M` ~1.25 ms, `VLookupTable_50k` ~1.7 µs/query, `DynamicArraySpill_10k` ~9.4 ms |
| NFR-05 | **Memory and GC bounds** | 1M dense cells ~18.03 MB live heap (<45 MB), ~0.02 ms GC pause (<1 ms); pointer-free 16-byte `CellValue`; sparse tiles/segments |
| NFR-06 | **Resource caps** | `MaxRows` 1,048,576; `MaxCols` 16,384; `MaxSheets` 65,536; `MaxFormulaChars` 8,192; `MaxNestingDepth` 64; `MaxTailIterations` 1,048,576; `MaxArrayCells` 4,194,304; `MaxInternedBytes` 512 MB |
| NFR-07 | **Robustness**: spreadsheet errors never panic; malformed input fails cleanly | Errors are stack values (`#DIV/0!`, `#VALUE!`, …); internal invariant panics reserved for engine bugs; 5 fuzz targets; 1-hour `FuzzFormulaEngine` campaign 31,087,949 executions with zero failures |
| NFR-08 | **Portability and zero dependencies** | Go 1.27.5 pinned; standard library only; pure Go; no Excel/LibreOffice/Windows/network requirement for CI or normal library use |
| NFR-09 | **File fidelity** | Real-world corpus round-trips idempotently; 33/33 exported corpus workbooks reopen in desktop Excel 16.0 build 20625 without repair; unknown parts/raw XML preserved |
| NFR-10 | **Cancellation and rollback** | `CalculateContext` cancellation polls VM/loops; failed/aborted wave leaves consistent pre-wave snapshot; latency ~11–43 µs |
| NFR-11 | **Maintainability and quality gates** | `gofmt -l .` clean; `go vet ./...`; `go test ./...`; `go test -race ./...`; 368 Go test functions across 102 test files; CI runs all gates |
| NFR-12 | **Documentation** | Package and exported-identifier Godoc; consolidated documentation set; CONTRIBUTING/CHANGELOG/VERSIONING maintained |
| NFR-13 | **Observability without dependencies** | `EngineStats`, `SheetCalcStats`, sorted `RecalcPatch`; optional OTel deferred |
| NFR-14 | **Licensing** | PolyForm Internal Use License 1.0.0: free internal/commercial use; third-party distribution forbidden; not OSI open source |
| NFR-15 | **Versioning governance** | Semantic Versioning; `VERSION` source of truth; pre-1.0 API unstable; `2.0.0` requires `/v2` module suffix; release checklist in `VERSIONING.md` |
| NFR-16 | **Security/sandboxing** | Formula evaluation performs no OS/network/DB access; no macro execution; bounded recursion/iterations/arrays/strings |
| NFR-17 | **Reference-hardware sign-off** | Production readiness requires all blockers green under `-race`, 1-hour fuzz clean, real-world corpus clean, §12.2 targets on the 6-core/14 GB reference hardware at `GOMAXPROCS=6`, and 500+ Excel golden cases; `tools/benchsignoff` makes multi-trial sign-off repeatable with hardware/governor/thermal context |
| NFR-18 | **App enablement without UI coupling** | JSON-friendly patch/viewport DTOs expose resolved scalar values, coordinates, and display metadata without leaking interned/slab handles; the engine remains headless and the UI track stays in a separate repository |

Performance note: historical dev measurements were recorded on an 8-core
(16-thread) Ryzen 7 7730U with 15 W TDP class at `GOMAXPROCS=8`; the
Prod-ready release gate is defined for 6-core/14 GB reference hardware at
`GOMAXPROCS=6`. The `1.5.0` sign-off run recorded the hardware/governor/thermal
context and pinned `GOMAXPROCS=6` in
[`IMPLEMENTATION_PLAN.md`](IMPLEMENTATION_PLAN.md#gate-evidence-status).

---

## 1.3 UI/UX Design

### Engine interaction model

`calc-go-engine` is a **library with no graphical UI**. Its "UX" is the
programmatic contract exposed to applications:

- **Workbook lifecycle:** construct a workbook, add sheets, set values/formulas,
  calculate, read values or formatted display output, save/load `.xlsx` or
  `.calcbin`.
- **Predictable errors:** spreadsheet errors flow as `cell.CellValue` error
  values; API misuse and malformed formulas return Go errors such as
  `*formula.ParseError` with source position/context; internal invariant
  violations panic only for engine bugs.
- **Incremental updates:** `Calculate`/`CalculateContext` return a
  deterministically sorted `Patch` (`RecalcPatch`) of changed cells; callers
  can drive UI updates from cell patches, not full-workbook scans.
- **Responsiveness:** `CalcManual`/`CalcAuto`/`CalcAutoExceptTables`,
  `BeginBatch`/`CommitBatch`, `PendingDirtyCount`, cancellation with rollback,
  and multi-worker evaluation support interactive editing.
- **Display contract:** `Workbook.Display`/`DisplayWithOptions` and
  `Snapshot.Display` return formatted strings plus structured metadata
  (`FormatMeta`, `SectionMeta`, colors, accounting padding/fill, conditions),
  so a UI can render numbers, dates, locales, calendars, and alignment data
  without reimplementing formatting.
- **Diagnostics:** `Precedents`/`Dependents`, `SpillBlocker`, `Stats`,
  `FormulaText`, `FileName`/`SheetName`, and parse-error positions make
  errors and dependencies explainable.
- **Serialization-friendly integration:** `EncodePatch` projects recalculation
  patches into JSON-ready `PatchUpdate`/`CellUpdate`/`CellValueData` values
  (resolving interned strings and errors), and `ViewportCells` returns sparse
  row-major `DisplayCell` entries with resolved values and display metadata.
  `format` display metadata types carry JSON tags, so a Wails/JSON frontend can
  render visible viewports and incremental patches without engine internals.
- **Localized interaction:** localized formula input/output can be enabled via
  `InputLocale` and `SetLocalizedFormula` while the stored/canonical formula
  model remains en-US.

### UX acceptance criteria

- Editing a cell updates only its dirty dependents (where incremental mode
  applies) and reports changed cells in deterministic order.
- Blocked dynamic-array anchors report `#SPILL!` and expose the blocking cell.
- Formatted display output matches Excel for all supported format classes and
  never renders negative zero as `-0.00`.
- Opening a real workbook and re-saving it never corrupts it or triggers an
  Excel repair dialog; unsupported features are preserved or surfaced.
- Cancellation returns the pre-wave snapshot and reports the cancellation
  error rather than partial results.

### Future app UX boundary (separate repository)

The long-run app track is not built in this repository. Its UX boundary is:

- **View everything faithfully, edit the common core:** open real `.xlsx`
  files and display values, formats, colors, borders, charts, conditional
  formatting, tables, and pivots without corruption; edit common formulas,
  formatting, and layout.
- **Core workflows:** open a real workbook; enter/edit formulas with immediate
  correct results; edit cell/range/row/column operations, copy/paste,
  number/date formatting; responsive editing on typical files; familiar
  keyboard/selection/clipboard UX.
- **App UI scope (future):** virtualized grid rendering, selection and
  keyboard navigation, formula bar/autocomplete, formatting toolbar, system
  clipboard, sort/filter/freeze/find-replace UI, read-only charts/conditional
  formatting/pivot rendering, data-validation UI, open/save/recent-files/autosave.
- **Out of scope for app v1:** VBA execution, add-ins/COM/Office Scripts,
  real-time collaboration, pivot refresh/edit, chart editing, rule editing,
  Power Query/external connections/OLAP.

---

## 1.4 Database Design

There is no external SQL/database server. The "database" is the in-memory
workbook storage model plus `.xlsx` and `.calcbin` persistence. The design
prioritizes sparse storage, pointer-free values, copy-on-write snapshots, and
lossless file round-trips.

### Logical entities and relationships

```text
Workbook
 ├── Sheets (ID, name, visibility) ──1:N── SheetMeta (freeze, widths/heights,
 │                                         hidden rows/cols, merges, protection)
 ├── Tiles (64x64 sparse cells) ──1:N── Tile (CellValue[4096], populated mask)
 ├── ColumnSegments (promoted numeric/empty column runs)
 ├── FormulaPrograms (compiled bytecode, shared by formula cells)
 ├── Side maps: Formulas, OpaqueFormulas, RichText, CellStyles,
 │             Spills, SpillBlockers, ArrayRefs
 ├── DefinedNames (global or sheet-local; constant/range/formula/lambda)
 ├── Tables (name, sheet, rectangle, header/totals, columns)
 ├── DataTables / Scenarios (what-if)
 ├── Undo/Redo history (EditCommand + pin sets)
 ├── PackageExtras (preserved .xlsx parts/content types/rels/raw XML)
 └── Snapshots (immutable COW views for readers and undo/what-if)
```

### Coordinate and value schema

- **Coordinate (`cell.Coord`, 50-bit packed value):** top 14 bits zeroed;
  bits 49..34 = sheet ID (16), bits 33..14 = row (20), bits 13..0 = column (14).
  It is a pure immutable map key; runtime flags live in tile bitsets/maps.
- **Value (`cell.CellValue`, 16 bytes, zero Go pointers):**

| Field | Size | Meaning |
|---|---:|---|
| `Type` | 1 byte | `ValueType`: empty, number, bool, string, error, array, reference, lambda, entity, omitted |
| `Err` | 1 byte | Excel error code (`ErrNone`, `ErrDiv0`, `ErrValue`, `ErrRef`, `ErrName`, `ErrNum`, `ErrNA`, `ErrSpill`, `ErrCalc`, …) |
| `Bool` | 1 byte | Boolean payload |
| padding | 1 byte | Alignment |
| `Handle` | 4 bytes | Interned string ID (`0` = `""`) or slab handle (slot + generation) |
| `Num` | 8 bytes | IEEE-754 float64 (also date/time serials) |

Active-field invariants are enforced by constructors and validation:
`TypeNumber` forbids NaN/Inf; `TypeOmitted` is allowed only in lambda frames,
never stored in tiles/arrays; error values propagate as values rather than
panics.

### In-memory storage

- **Tiles:** sparse 64×64 tiles (`storage.Tile`) with populated masks and a
  mutation version; coordinates pack to `TileKey(Sheet, Row>>6, Col>>6)`.
- **Column segments:** promoted contiguous vertical numeric/empty runs
  (`storage.ColumnSegment`) for fast range scans; split/demote on non-numeric
  writes, spill overlap, or structural edits; invalidated on spill footprints.
- **String interner:** concurrent `intern.Interner` with reserved empty-string
  ID `0`, configurable byte ceiling (default 512 MB), epoch sweeping, and
  snapshot pinning; snapshot-only strings may be swept when unreferenced.
- **Object slabs:** `storage.Slab`/`TransientSlab`/`DurableSlab` with packed
  `(slot:24 | generation:8)` handles for arrays, lambdas, and references;
  generation mismatch detects stale handles; copy-promotion copies transient
  VM results into durable storage; undo/redo pin sets preserve handles.
- **Copy-on-write snapshots:** `engine.Snapshot` holds immutable slices/maps
  and COW tile/segment descriptors; published on demand via
  `PublishSnapshot`; readers are lock-free while writers stage changes.
- **Metadata side maps on the workbook:** formula IDs per cell, opaque formulas
  + cached values, rich-text run XML, style indices, sheet metadata, spills,
  spill blockers, CSE array rectangles, defined names, tables, package extras.
- **Optional columnar analytics tables (`columnar`):** immutable typed columns
  (float64/bool/string) with validity bitmasks, builders, row selection/filter/
  take/sort, per-column aggregates, and grouped aggregation (first-seen group
  order, null-skipping numeric aggregates). Columnar tables are in-memory
  analytics structures separate from the cell grid and are not serialized by
  `.xlsx`/`.calcbin`; `Snapshot.ColumnarTable` and
  `Snapshot.ColumnarTableFromTable` bridge cell ranges/Excel tables into this
  representation.

### Persistence formats

#### `.xlsx` (OOXML)

The package (`xlsx`) reads and writes:

- Workbook: `xl/workbook.xml`, relationships, content types, defined names,
  `calcPr`, `workbookPr` (`date1904`), sheet refs/visibility, `calcChain`
  omitted/regenerated.
- Worksheets: streaming XML decode (metadata/shared masters/dynamic anchors/
  table parts in pass 1; cells in pass 2); cells, formulas/cached values,
  shared formulas, rich inline/shared strings, styles, merges, widths/heights,
  hidden rows/cols, freeze panes, hyperlinks, protection, table parts, raw
  unknown child elements.
- Preserved parts/metadata: `xl/styles.xml` verbatim; unknown/auxiliary ZIP
  parts; content types; relationships; chart-sheet relationships/parts;
  root namespace/compat attributes; unknown workbook/worksheet XML in schema
  order; table XML patched in place where possible.
- Dynamic arrays: `cm` cell metadata, `xl/metadata.xml` with `XLDAPR`
  `fDynamic="1"`, `/sheetMetadata` workbook relationship; blocked spills and
  dynamic `#CALC!` are written as single-cell `t="array"` cells with cached
  `#VALUE!`.
- OOXML text: `_xHHHH_`/`_x005F_` escapes and `xml:space="preserve"` preserved;
  `_xlfn.`/`_xlws.` prefixes restored on save.

#### `.calcbin` (binary workbook cache)

Versioned binary snapshot serialized by `engine.MarshalCalcBin`/
`SaveCalcBin` and loaded by `UnmarshalCalcBin`/`LoadCalcBin`:

- Stores cells, formulas, styles, layout metadata, names, tables, spill/CSE
  footprints, data tables, workbook settings, package extras, and opaque/rich
  metadata.
- Header/version fields: format version, `CellValueLayoutVersion`,
  `MaxArrayCells`, `FuncTableHash`, SHA-256 checksum.
- Rejects incompatible format/layout/function-table hashes with
  `ErrCalcBinVersion`/`ErrCalcBinCorrupt` rather than silently misreading;
  compiled-program caches are not persisted across format versions.

### Data integrity and lifecycle

- Workbook mutations are serialized through a single writer; snapshots are
  immutable for concurrent readers.
- Structural edits re-index tiles, segments, spill rectangles, formulas, and
  defined names; invalid table geometry is dropped.
- Undo/redo uses copy-on-write state snapshots plus slab pin sets; redo-tail
  truncation reclaims pins.
- Round-trip tests require two-pass idempotence for both synthetic and
  real-world corpora; unsupported content is preserved verbatim wherever
  possible.
- No database migrations/backups apply (embedded library); `.calcbin` uses
  explicit version rejection, and `.xlsx` uses Excel-compatible OOXML.

---

## 1.5 API Specification

Public packages:

| Package | Purpose |
|---|---|
| `cell` | Coordinates, cell values, errors, coercions, arithmetic, date serials |
| `columnar` | Optional zero-dependency nullable typed column tables for analytics |
| `engine` | Workbook model, recalculation, edits, names/tables, what-if, undo, calcbin, serialization/viewport helpers |
| `formula` | Lexer, parser, compiler, VM, built-ins, rewriting, R1C1, localization |
| `intern` | Concurrent string interner |
| `pkg/format` | Excel number/date/text formatter, locales, calendars, display metadata |
| `storage` | Tiles, column segments, generational slabs |
| `xlsx` | Streaming `.xlsx` reader/writer |
| `tools/oracle` | CLI for Excel golden generation and reopen verification (tooling, not library API) |
| `tools/benchsignoff` | CLI for repeatable multi-trial benchmark sign-off (tooling, not library API) |

### Core engine API (summary)

```go
// Construction / lifecycle
wb := engine.New()          // one sheet ("Sheet1")
wb := engine.NewBlank()     // empty workbook; AddSheet to build
wb, err := xlsx.Open(path)  // load .xlsx
err := xlsx.Save(wb, path)  // save .xlsx
data, err := xlsx.Marshal(wb)
wb, err := xlsx.Read(readerAt, size)

// Cells / formulas
wb.SetValue(coord, cell.NewNumber(2))
wb.SetFormula(coord, "=A1*3")
wb.SetArrayFormula(coord, "=SEQUENCE(2,2)", 2, 2)
wb.SetOpaqueFormula(coord, rawText, cachedValue)
v := wb.Get(coord)
text, ok := wb.FormulaText(coord)

// Calculation
patch, err := wb.Calculate()
patch, err := wb.CalculateContext(ctx)
wb.SetCalcMode(engine.CalcAuto)
wb.SetWorkers(8)
wb.BeginBatch(); /* edits */; wb.CommitBatch()
snap := wb.PublishSnapshot()

// Structure / edits / undo
wb.InsertRows(sheet, at, count); wb.DeleteCols(sheet, at, count)
wb.CopyRange(...); wb.PasteSpecial(...); wb.FillSeries(...)
wb.SortRange(...); wb.FindReplace(...); wb.ClearContents(...)
wb.Undo(); wb.Redo(); wb.SetUndoDepthLimit(n)

// Formatting / display
res, err := wb.Display(coord)
res, err := wb.DisplayWithOptions(coord, format.DisplayOptions{...})
cells, err := snap.ViewportCells(sheet, r1, c1, r2, c2, format.DisplayOptions{})
updates := snap.EncodePatch(patch) // or wb.EncodePatch(patch)

// Optional columnar analytics bridge
tbl, err := snap.ColumnarTable(sheet, r1, c1, r2, c2, headers)
tbl, err = snap.ColumnarTableFromTable("Table1")

// Names, tables, layout, metadata
wb.SetName(engine.DefinedName{...}); wb.SetTable(engine.Table{...})
wb.SetSheetMeta(sheet, engine.SheetMeta{...}); wb.SetCellStyle(coord, style)

// What-if / persistence / diagnostics
wb.GoalSeek(target, goal, changing)
wb.SetDataTable(engine.DataTable{...}); wb.RecalculateTables()
wb.SetScenario(engine.Scenario{...}); wb.EvaluateScenario(...)
engine.MarshalCalcBin(wb); engine.UnmarshalCalcBin(data)
wb.Precedents(coord); wb.Dependents(coord); wb.SpillBlocker(anchor)
stats := wb.Stats()
```

`Workbook` exposes the complete method set (values, formulas, calculation,
snapshots, settings, names, tables, sheet metadata, styles, structure,
clipboard/fill/sort/find, undo/redo, what-if, display, diagnostics, calccache,
package extras). See [PROJECT_DOCUMENTATION.md §10](PROJECT_DOCUMENTATION.md#10-workbook-engine-engine)
for the detailed workbook and snapshot API.

### Formula package API (summary)

- `formula.Evaluate(src, sheet, src, interner)` — one-shot evaluation.
- `formula.NewLexer`/`Parse`/`Compile`/`VM` for custom evaluation contexts;
  `CellSource`, `MetaResolver`, `NameResolver`, `TableResolver`,
  `SpillResolver`, `WorkbookInfoResolver`, `RangeStatsSource`,
  `RangeVersionSource` are the VM integration interfaces.
- Rewriting/copy: `ShiftFormula`, `RewriteInsert`, `RewriteDelete`,
  `RewriteDeleteSheet`, `RewriteMove`, `RewriteMoveTo`,
  `RewriteMovedFormula`, `RestoreFuturePrefixes`.
- Localization/coordinates: `TranslateLocalized`, `ToLocalized`, `ToR1C1`,
  `FromR1C1`.
- Registry introspection: `LookupBuiltin`, `FuncCount`, `FuncTableHash`.
- Limits: `MaxFormulaChars` (8192), `MaxNestingDepth` (64),
  `MaxTailIterations` (1<<20), `MaxArrayCells` (1<<22).

### Serialization, viewport, and columnar API (summary)

- `Snapshot.EncodePatch(Patch) PatchUpdate` / `Workbook.EncodePatch(Patch)`
  return JSON-ready `PatchUpdate` with `CellUpdate` (`sheet`, `row`, `col`,
  `ref`, old/new `CellValueData`) resolving interned strings and error literals.
- `Snapshot.ViewportCells(sheet, r1, c1, r2, c2, opts)` /
  `Workbook.ViewportCells(...)` return sparse row-major `DisplayCell` entries
  (non-empty or styled cells) with `CellValueData`, rendered `Display`, and
  `format.SectionMeta`; JSON tags are present on display metadata types.
- `columnar` package: `NewNumberBuilder`/`NewBoolBuilder`/`NewStringBuilder`
  (`Append*`, `AppendNull`, `Build`), immutable `Column` accessors/stats
  (`Number`/`Bool`/`String`, `IsNull`, `Count`, `NullCount`, `Sum`, `Min`,
  `Max`, `Mean`), `NewTable`, `Select`, `Filter`, `Take`, `SortBy`, `GroupBy`
  with `Aggregate`/`AggregateFunc` (`AggCount`, `AggSum`, `AggMin`, `AggMax`,
  `AggMean`) and `WithName`.
- `Snapshot.ColumnarTable(...)` and `Snapshot.ColumnarTableFromTable(name)`
  bridge ranges/Excel tables with type inference (numbers/bools/strings;
  mixed/error columns become strings; empty cells become nulls).

### Formatting API (summary)

- `format.Number(x, pattern)`, `NumberWidth`, `Date`, `DateLocale`,
  `DateLocaleSystem`, `Text`, `General`, `IsDatePattern`, `RoundToFormat`.
- Structured display: `CompileFormat`, `CompileFormatCached`,
  `DisplayNumber`, `DisplayText`, `FormatMeta`, `SectionMeta`,
  `FormatColor`, `DisplayResult`, `DisplayOptions`.
- Locale/calendar types and tables: `InputLocale`, `Locale`, `DateSystem`,
  `Calendar`, `InputEN`/`InputDE`/`InputFR`, `English`, `German`, `French`,
  `Japanese`, `Chinese`, `ChineseTraditional`, `Korean`, `Thai`, `Hijri`.
- Cache: `SetCompiledFormatCacheSize`, `ClearCompiledFormatCache`,
  `FormatCacheStats` (default 256 entries).

### XLSX API (summary)

`Open(path) (*engine.Workbook, error)`, `Read(io.ReaderAt, int64)`,
`Save(wb, path)`, `Write(wb, io.Writer)`, `Marshal(wb) ([]byte, error)`.
Reading/writing is streaming for worksheets and preserves auxiliary package
parts; see [PROJECT_DOCUMENTATION.md §11](PROJECT_DOCUMENTATION.md#11-xlsx-io-xlsx).

### Cell/storage/intern API (summary)

- `cell`: `MakeCoord`, coordinate accessors/constructors, `ParseA1`,
  `ColumnName`/`ColumnIndex`, value constructors (`NewEmpty`, `NewNumber`,
  `NewBool`, `NewString`, `NewError`), coercion/operation helpers, date
  serial functions, `MaxRows`/`MaxCols`/`MaxSheets`, `ValueType`, `ErrorCode`,
  `ErrFromLiteral`, `AssertValid`/`Validate`.
- `intern`: `New(...)`, `Intern`, `Get`, byte-ceiling/sweep controls
  (`MaxInternedBytes`).
- `storage`: tile geometry/keys/accessors, `ColumnSegment`, slabs and
  copy-promotion (`Slab`, `TransientSlab`, `DurableSlab`, `SlabPromoter`).

### Contract and error-handling rules

- Spreadsheet errors are values (`cell.CellValue{Type: TypeError, Err: ...}`),
  including `#SPILL!`, `#CALC!`, `#N/A`, `#DIV/0!`, etc. Callers must not
  expect Go errors for formula evaluation failures.
- Go errors are returned for invalid API usage, malformed formulas/files,
  protected edits, invalid handles/versions, and cancellation. Parse failures
  expose `*formula.ParseError` with message/source/position/line/column/context.
- Internal invariant violations (slab generation mismatch, corrupt
  `CellValue`) intentionally panic to distinguish engine bugs from spreadsheet
  errors.
- Avoid retaining internal handles outside their valid lifecycle; snapshots
  are immutable and safe for concurrent readers. Public API is versioned per
  [`VERSIONING.md`](../VERSIONING.md); while on 1.x it remains pre-2.0 and may
  change in minor releases.
