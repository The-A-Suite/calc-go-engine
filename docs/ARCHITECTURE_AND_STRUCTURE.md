# Project Architecture & Structure

This document describes how `calc-go-engine` is designed and how the
repository is organized: package layering, data structures, calculation
architecture, I/O, concurrency, and module/file boundaries.

Related documents:

- [PROJECT_SPECIFICATIONS.md](PROJECT_SPECIFICATIONS.md) — requirements,
  data model summary, API contract.
- [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) — roadmap and status.
- [TEST_PLAN.md](TEST_PLAN.md) — verification architecture.
- [PROJECT_DOCUMENTATION.md](PROJECT_DOCUMENTATION.md) — complete API and file
  reference.

---

## 1. Architecture overview

`calc-go-engine` is a headless Go library composed of five layers:

1. **Value & coordinate primitives** (`cell`) — compact, pointer-free values,
   coordinates, error codes, coercion, and date serials.
2. **Storage & runtime support** (`storage`, `intern`, `pkg/format`,
   `internal/xdate`, `internal/xnum`) — sparse tiles, columnar segments,
   generational object slabs, string interning, formatting, numerical/date
   helpers.
3. **Formula engine** (`formula`) — lexer, Pratt parser, AST, bytecode
   compiler, stack VM, built-ins, closures/combinators, rewriting, localization.
4. **Workbook engine** (`engine`) — workbook model, dependency graph,
   recalculation (single-threaded and multi-threaded), dynamic arrays/spills,
   editing/structure/undo, what-if, diagnostics, formatting display, `.calcbin`.
5. **File I/O and tooling** (`xlsx`, `tools/oracle`) — streaming OOXML
   read/write with package fidelity; Excel golden/reopen tooling.

Design goals:

- **Excel compatibility** (semantics, formatting, dynamic arrays, files).
- **Deterministic** results across worker scheduling and cancellation states.
- **Low memory / GC pressure** via pointer-free values, sparse tiles, and
  columnar runs.
- **Zero third-party dependencies**; pure Go; no Windows/Excel requirement in
  the library or CI.
- **Fidelity first on files:** unknown content is preserved, not silently
  dropped.

---

## 2. Package architecture

```text
cell            coordinates, typed values, errors, coercion, date serials
  ^
  |-- pkg/format    Excel number/date/text formatting, locale & calendars
  |-- intern        concurrent string interner with byte ceiling
  |-- storage       sparse 64x64 tiles, columnar segments, generational slab
  |-- columnar      optional nullable typed column tables for analytics
  |-- formula       lexer, parser, bytecode, VM, LET/LAMBDA, built-ins
  |-- engine        workbook model, dependency graph, calculation, editing, undo
  \-- xlsx          streaming .xlsx reader/writer + package fidelity
      \-- tools/oracle      Excel desktop-VM golden oracle & reopen checker
      \-- tools/benchsignoff multi-trial benchmark sign-off harness

internal/xdate, internal/xnum   shared date/numeric helpers
```

Dependency rules:

- `cell` depends only on `pkg/format` and `internal/xdate`.
- `storage` depends only on `cell`.
- `columnar` is a leaf package with standard-library-only dependencies.
- `formula` depends on `cell`, `storage`, `intern`, `pkg/format`, and
  `internal/xnum`. It never depends on `engine`; the VM talks to workbooks via
  interfaces (`CellSource`, `MetaResolver`, `NameResolver`, `TableResolver`,
  `SpillResolver`, `WorkbookInfoResolver`, `RangeStatsSource`, etc.).
- `engine` composes `cell`, `storage`, `formula`, `intern`, `pkg/format`, and
  `columnar` (for the optional range/Excel-table bridge).
- `xlsx` composes `engine`, `formula`, `cell`, `storage`.
- `tools/oracle` and `tools/benchsignoff` are developer/CI tools, not part of
  the library API.

The architecture keeps the formula VM decoupled from workbook mutation. The
engine supplies read-only snapshots through the VM's source interfaces, and the
formula package owns all parsing/evaluation semantics.

---

## 3. Repository structure

```text
.
├── README.md                 # Project overview, status, quickstart, doc links
├── CONTRIBUTING.md           # Build/test workflow, adding functions, oracle
├── CHANGELOG.md              # Keep a Changelog history
├── VERSION                   # Current version (1.5.0)
├── VERSIONING.md             # Semantic versioning & release checklist
├── LICENSE                   # PolyForm Internal Use License 1.0.0
├── go.mod                    # Module path + Go 1.27.5
├── AGENTS.md                 # local graphify knowledge-graph usage (ignored)
├── docs/
│   ├── PROJECT_SPECIFICATIONS.md
│   ├── ARCHITECTURE_AND_STRUCTURE.md
│   ├── IMPLEMENTATION_PLAN.md
│   ├── TEST_PLAN.md
│   └── PROJECT_DOCUMENTATION.md
├── cell/                     # coord.go, value.go, coerce.go, date.go, tests
├── columnar/                 # optional typed nullable column tables/analytics
├── engine/                   # workbook, calc/dirty, spills, structure, undo,
│                             # display, serialize/viewport, columnar bridge,
│                             # what-if, calcbin, tests, benchmarks
├── formula/                  # lexer, parser, ast, compiler, vm, builtins_*.go,
│                             # rewrite/shift/r1c1/locale, tests, fixture JSON
├── intern/                   # concurrent string interner + tests
├── internal/
│   ├── xdate/                # 1900/1904 serial-date conversion
│   └── xnum/                 # Excel 15-significant-digit numeric helpers
├── pkg/format/               # number/date/text formatting, locales, calendars
├── storage/                  # tiles, column segments, slabs
├── xlsx/                     # read/write/stream/shared/ooxml + corpus tests
│   └── testdata/
│       ├── corpus/           # 12 synthetic workbooks
│       └── corpus_real/      # 21 Apache POI workbooks + SOURCES.json
├── tools/oracle/             # Oracle CLI, PowerShell/RDP scripts
├── tools/benchsignoff/       # Repeatable multi-trial benchmark sign-off CLI
├── graphify-out/             # generated knowledge graph (ignored)
└── .github/workflows/ci.yml  # gofmt, vet, test, race
```

### Package/file responsibilities (source)

| Package | Key files | Responsibility |
|---|---|---|
| `cell` | `coord.go`, `value.go`, `coerce.go`, `date.go` | 50-bit coordinates, 16-byte values, errors, coercion/compare/arithmetic, date serials |
| `columnar` | `column.go`, `table.go`, `aggregate.go` | Immutable typed nullable columns, builders, filter/select/take/sort, column aggregates, grouped aggregation |
| `storage` | `tile.go`, `segment.go`, `slab.go` | 64×64 tiles + masks, promoted column segments, generational slabs and copy-promotion |
| `intern` | `interner.go` | Concurrent string interning, reserved empty string, byte ceiling/epoch sweep |
| `formula` | `lexer.go`, `parser.go`, `ast.go`, `compiler.go`, `bytecode.go`, `vm.go`, `lambda.go`, `arrays.go`, `slab.go`, `builtins*.go`, `rewrite.go`, `shift.go`, `r1c1.go`, `locale.go`, `future.go`, `structured.go`, `errors.go`, `random.go` | Formula pipeline, function registry/built-ins, closures/combinators, rewriting, localization |
| `engine` | `engine.go`, `calc.go`, `dirty.go`, `mtc.go`, `spills.go`, `segment.go`, `rangeview.go`, `scan.go`, `names.go`, `tables.go`, `sheetmeta.go`, `styles.go`, `structure.go`, `edit.go`, `paste.go`, `fill.go`, `sort.go`, `findreplace.go`, `undo.go`, `whatif.go`, `display.go`, `serialize.go`, `columnar.go`, `stats.go`, `diagnostics.go`, `calcbin.go`, `extras.go` | Workbook state, dependency graph/recalc, dynamic arrays, editing/structure, undo, what-if, display, JSON/viewport projections, columnar bridge, persistence, telemetry |
| `pkg/format` | `general.go`, `number.go`, `date.go`, `fraction.go`, `text.go`, `conditions.go`, `display.go`, `locale.go`, `calendars.go`, `precision.go` | Format parsing/rendering, locale/calendar tables, structured display metadata (JSON-tagged), LRU cache, rounding |
| `xlsx` | `xlsx.go`, `read.go`, `write.go`, `stream.go`, `shared.go`, `ooxml.go` | Streaming OOXML read/write, shared-formula compression, package fidelity, OOXML escaping/ordering |
| `tools/oracle` | `main.go`, `oracle.ps1`, `run.sh`, `reopen.ps1`, `reopen.sh` | Golden manifest emit/merge, Excel COM evaluation, workbook export/reopen check |
| `tools/benchsignoff` | `main.go` | Pinned-GOMAXPROCS, multi-trial benchmark sign-off with hardware context and target checks |

Test files and the complete file inventory are listed in
[PROJECT_DOCUMENTATION.md Appendix B](PROJECT_DOCUMENTATION.md#19-appendix-b--complete-file-inventory),
and test cases in [TEST_PLAN.md](TEST_PLAN.md).

---

## 4. Core data model and storage architecture

### 4.1 Coordinates and references

- `cell.Coord` packs sheet (16 bits), row (20 bits), column (14 bits) into
  50 bits; top bits are zero for canonical map keys.
- Columns use bijective base-26 (`A`=0 … `XFD`=16383); sheet names are
  case-insensitive for lookup while preserving display casing/escaping.
- References in formulas become `RefNode`/`RangeNode`/`StructRefNode` AST
  nodes. At evaluation time they may become `TypeReference` values backed by
  range views; `formula` resolves them against `CellSource`/`SpillResolver`
  interfaces. Whole-column/row refs (`A:A`, `1:1`) are supported; union refs
  (`(A1:A2,B1:B2)`) are supported for `AREAS` and iteration-based functions;
  3D ranges are rejected.

### 4.2 Cell values

`cell.CellValue` is a 16-byte pointer-free struct:

```go
type CellValue struct {
    Type   ValueType   // empty, number, bool, string, error, array, reference, lambda, entity, omitted
    Err    ErrorCode   // Excel error code
    Bool   bool
    _      byte
    Handle uint32      // interned string ID or packed slab handle
    Num    float64     // number or date/time serial
}
```

- Active-field invariants prevent dirty fields; constructors and
  `AssertValid`/`Validate` enforce them.
- Strings are interned (`Handle`); `0` is reserved for `""`.
- Arrays, lambdas, and references live in generational slabs referenced by
  packed `(slot, generation)` handles; stale generations panic as internal
  invariant violations.
- `TypeOmitted` exists only inside lambda call frames and cannot be stored in
  tiles or arrays.
- IEEE `NaN`/`±Inf` are never stored as numbers; operations producing them
  return `#NUM!` (division by zero returns `#DIV/0!`).

### 4.3 Sparse tiles, column segments, and slabs

- **Tiles:** `storage.Tile` stores 4,096 `CellValue`s (`64×64`) plus populated
  mask(s) and mutation version. A tile key packs `(SheetID << 32) | (Row>>6 <<
  16) | (Col>>6)`. Range iteration scans masks with `bits.TrailingZeros64`.
- **Column segments:** contiguous vertical runs of ≥64 numeric/empty cells are
  promoted to `storage.ColumnSegment` (values + valid mask). Promotion is
  blocked across spill anchors/ghosts; non-numeric writes split/demote;
  structural row/column/sheet edits re-index; snapshots keep COW descriptors.
  Segment-backed range scans power fast `SUM`/`AVERAGE`/`MIN`/`MAX`/`COUNT`.
- **Object slabs:** `storage.Slab` is the base generational allocator;
  `TransientSlab` is a per-evaluation bump arena for intermediate arrays/lambdas/
  references; `DurableSlab` is coordinator-owned durable storage for committed
  spill `ArrayMatrix` objects; `SlabPromoter`/`CopyPromoteHandle` deep-copies
  reachable object graphs from transient to durable slots with visited-set
  memoization. Undo `EditCommand`s carry `PreSlabPins`/`PostSlabPins` so handles
  survive undo/redo and are reclaimed on redo-tail truncation.
- **String interner:** concurrent `intern.Interner` with reserved empty ID,
  configurable `MaxInternedBytes` (default 512 MB), epoch sweep, and snapshot
  pinning via weak references. Exceeding the ceiling returns `#NUM!` inside
  formulas.
- **Copy-on-write snapshots:** `engine.Snapshot` is an immutable view of tiles,
  formulas, metadata, styles, names, tables, spills/arrays, column segments,
  data tables, settings, and `PackageExtras`. Snapshots are published on demand
  (`PublishSnapshot`) and shared by readers without locking; writers stage
  changes and publish a new view.

---

### 4.4 Serialization-friendly viewport/patch layer

To keep the engine headless while enabling a JSON/Wails frontend:

- `engine/serialize.go` defines `CellValueData`, `CellUpdate`, `PatchUpdate`,
  and `DisplayCell` DTOs with JSON tags. `EncodePatch` resolves interned string
  handles and error literals so no `Handle`/slab internals leave the engine.
- `ViewportCells` (on both `Snapshot` lock-free and `Workbook` under the write
  lock with pending auto-calc applied) scans an inclusive rectangle row-major
  and returns sparse cells that are non-empty or styled, along with the
  rendered `Display` string and structured `format.SectionMeta`.
- `pkg/format` display metadata structs (`FormatColor`, `SectionMeta`,
  `FormatMeta`, `DisplayResult`) carry JSON tags for the same transport path.
- Existing incremental mechanisms (`Patch`, `BeginBatch`/`CommitBatch`,
  `CalculateContext`, `DisplayWithOptions`) remain unchanged; these additions
  are additive projections over snapshots/patches.

### 4.5 Columnar analytics layer (`columnar`)

The optional `columnar` package provides structured analytics alongside the
sparse cell grid:

- **Columns:** immutable named columns with `KindNumber` (float64),
  `KindBool`, or `KindString`, a bitmask validity vector for nulls, typed
  builders (`NewNumberBuilder`/`NewBoolBuilder`/`NewStringBuilder` with
  `Append*`/`AppendNull`/`Build`), and accessors (`Number`/`Bool`/`String`,
  `IsNull`, `Count`, `NullCount`). Column aggregates (`Sum`, `Min`, `Max`,
  `Mean`) skip nulls.
- **Tables:** `NewTable` validates equal lengths, non-empty/unique names;
  `Select` shares immutable columns; `Filter`/`Take` gather rows; `SortBy` is
  stable with nulls last; `GroupBy` encodes multi-column keys, preserves
  first-seen group order, keeps key column types/nulls, and computes
  `AggCount`/`AggSum`/`AggMin`/`AggMax`/`AggMean` numeric outputs.
- **Engine bridge:** `engine/columnar.go` adds `Snapshot.ColumnarTable`
  (inclusive range → table with per-column type inference; empty → null,
  mixed/error → string) and `Snapshot.ColumnarTableFromTable` (named Excel
  table data rows, excluding header/totals rows, preserving column names and
  table name).
- The grid remains the authoritative workbook model; columnar tables are
  in-memory analytics views and are not persisted by `.xlsx`/`.calcbin`.

## 5. Formula pipeline architecture

### 5.1 Lexer

`formula/lexer.go` tokenizes en-US canonical formulas (and localized input via
`InputLocale` translation): numbers, strings, booleans vs `TRUE()`/`FALSE()`,
error literals, identifiers, A1/R1C1/whole-row/column/structured references,
operators, array braces/separators, whitespace intersection, and `@`/`#`
operators. `MaxFormulaChars` (8,192) bounds input; syntax errors become
`*formula.ParseError` with source position/context.

### 5.2 Parser and AST

`formula/parser.go` is a Pratt parser with Excel precedence:

| Precedence | Operators | Associativity |
|---|---|---|
| 8 | `:` range, space intersection, `,` union | left |
| 7 | unary `+`/`-` | right/chained |
| 6 | `%` | left postfix |
| 5 | `^` | left (Excel quirk: `2^3^2 = 64`) |
| 4 | `*`, `/` | left |
| 3 | `+`, `-` | left |
| 2 | `&` | left |
| 1 | `=`, `<>`, `<`, `<=`, `>`, `>=` | left |

AST node types cover literals, unary/binary, range/union/implicit/spill,
calls, lambdas, `LET` bindings, names, structured references, arrays, and
omitted parameters. Static arity checks run for built-ins; closure arity is
checked at runtime.

### 5.3 Compiler and bytecode

`formula/compiler.go` compiles ASTs into `formula.Program` bytecode:
constant/ref/range pools, instructions (`OpPushConst`, `OpLoadCell`,
`OpLoadRange`, arithmetic/compare/concat, `OpCall`, `OpCallLazy`,
`OpCallRef`, scopes/locals, lambda/closures, array/spill/union ops),
shared formulas, `Volatile` marking, and program caches keyed by formula ID
and sheet. `LET` bindings use local slots; lambda closures capture by value
with `SelfName` for defined-name and LET recursion.

### 5.4 Virtual machine

`formula/vm.go` is a stack VM with:

- Excel coercion/error propagation; spreadsheet errors are values, never Go
  panics.
- Eager, lazy-thunk, reference-returning (`RefFn`), and array-aware built-in
  dispatch; function registry with 246 built-ins (including `GETPIVOTDATA`
  through an optional `formula.PivotResolver`).
- Array lifting/broadcasting; element-wise errors; `IF`/`IFERROR`/`IFNA`
  per-element semantics; array-aware reducers.
- Dynamic dependency recording (`INDIRECT`/`OFFSET`/`INDEX`) through dynamic
  refs.
- Spill resolution (`A1#`) and implicit intersection (`@`).
- Volatile memoization per top-level cell evaluation (keyed by program/function/
  call-site/argument hash); deterministic PRNG seeded from workbook seed/epoch/
  anchor.
- Resource caps and cancellation checks (`vm.checkCancel()` every 1,024 VM
  instructions, array sizes against `MaxArrayCells`, recursion/iteration
  depth/tail caps).
- Lazy `IF` family never evaluates untaken branches; `AND`/`OR`/`XOR` evaluate
  all arguments as in Excel.

### 5.5 Functions, LET/LAMBDA, and dynamic arrays

- **Built-ins:** registered in `formula/builtins.go` and family files
  (`builtins_aggregate.go`, `builtins_math_*.go`, `builtins_stats*.go`,
  `builtins_text*.go`, `builtins_date*.go`, `builtins_lookup*.go`,
  `builtins_financial*.go`, `builtins_array*.go`, `builtins_combinators.go`,
  `builtins_v3_*.go`, etc.) using `register`, `registerRef`, `registerRefFn`,
  `registerLazy`, `registerAcceptOmitted`, and `markArrayAware`.
- **LET/LAMBDA:** lexical scopes, capture-by-value, currying, optional
  parameters/`ISOMITTED`, tail-call trampolining, named/LET recursion, and
  combinators (`MAP`, `REDUCE`, `SCAN`, `BYROW`, `BYCOL`, `MAKEARRAY`).
- **Arrays/spills:** `ArrayMatrix` holds row-major values. Top-level array
  results spill into ghost cells with deterministic upper-left-first conflict
  resolution; blocked anchors store `#SPILL!` and report blockers; CSE arrays
  commit atomically into fixed rectangles; nested arrays/lambdas are rejected
  at commit; `#` refers to exact spill/CSE footprints.

---

## 6. Calculation engine architecture

### 6.1 Dependency graph

The engine tracks:

- Direct precedents/dependents per cell from compiled `Program.Refs` and
  `Ranges`, including defined names and structured references.
- Range subscriptions and spill/CSE footprint readers.
- Dynamic dependencies recorded during evaluation for `INDIRECT`/`OFFSET`/
  `INDEX`; dynamic passes converge with a bounded pass cap.
- Closure-captured cell dependencies so host formulas dirty when captured
  cells change.

Incremental recalculation builds a reverse precedence index (including
spill/CSE/data-table footprint readers/owners, inner formulas, blocked-spill
anchors, and data-table margin dependencies) and computes the dirty closure
from changed cells/metadata; volatile/dynamic cells reseed each wave and
converge through dynamic passes, while spill-footprint growth expands and
retries the partial closure. Partial waves evaluate dirty nodes in the full
static schedule's task order (and dynamic-edge rebuilds tie-break by full
static-schedule rank) so overlapping footprints and cyclic SCCs keep
cold-recalculation parity. `Precedents`/`Dependents` diagnostics expose graph
relationships.

### 6.2 Calculation modes and waves

- **`CalcManual`** (default): mutations mark dirty; `Calculate` runs the
  dirty closure.
- **`CalcAuto`**: mutations trigger recalculation (with batch coalescing via
  `BeginBatch`/`CommitBatch`).
- **`CalcAutoExceptTables`**: data-table placeholders are tracked dirty but
  deferred until `RecalculateTables` or explicit `Calculate`; reported in
  `EngineStats.PendingDirtyCount`.

A calculation wave captures a frozen `WaveNow` clock (so `NOW`/`TODAY` are
consistent), marks dirty nodes, builds ready layers from `InDegree`, evaluates
layers sequentially or with workers, commits results, and returns a
deterministic `Patch` sorted by `(SheetID, Row, Col)`.

### 6.3 Multi-threaded calculation (MTC)

- `SetWorkers(n)` configures a deterministic worker pool (default
  `GOMAXPROCS`).
- Ready layers are chunked into per-worker lock-free work-stealing queues;
  workers evaluate against immutable snapshots with private evaluation state
  and commit in deterministic order.
- Small layers may be evaluated sequentially for lower overhead.
- Determinism contract: 1 worker vs N workers produce identical values and
  sorted patches for the same seed/clock.
- Telemetry: `WorkerSteals`, `AllocBytesPerRecalc`, `DirtyNodesMarked`,
  `CellsEvaluated`, per-sheet stats.

### 6.4 Cycles and iterative solving

Cyclic cells are detected with strongly connected components:
non-iterative mode sets cycle members to zero and evaluates downstream;
iterative mode seeds, iterates to the configured iterations/delta/change,
and sets `#NUM!` for all members on non-convergence. `SetIterative` and xlsx
`calcPr` (`iterate`, `iterateCount`, `iterateDelta`) mirror each other.

### 6.5 Cancellation and snapshots

`CalculateContext(ctx)` checks cancellation in VM instructions, array loops,
lookups, and solvers. On cancellation or failure, staged changes are discarded
(rollback) and the pre-wave state/snapshot remains consistent. Published
snapshots remain immutable throughout writes via copy-on-write.

---

## 7. Formatting architecture

`pkg/format` separates parsing, rendering, locale tables, and display metadata:

- **Parsers:** four-section format (`positive;negative;zero;text`), conditions,
  colors, accounting `_`/`*` rules, fractions, scientific, date/time tokens
  (`m`/`mm` disambiguation, elapsed `[h]`), CJK day tokens, Japanese era,
  Hijri/Thai calendars, and locale decimal/grouping rules.
- **Renderers:** `General` with 15-significant-digit behavior, numbers,
  date/time, fractions, scientific, accounting, and text sections; negative
  zero normalizes to `0`.
- **Structured metadata:** `FormatMeta`/`SectionMeta`/`FormatColor`/
  `DisplayResult` expose colors, conditions, accounting padding/fill for UI
  rendering; `DisplayOptions` carries width fill, locale separators, date
  system.
- **Caching:** `CompileFormatCached` uses a bounded LRU (default 256 entries,
  configurable) with stats; direct per-call APIs parse on demand.
- **Precision integration:** `RoundToFormat` supports `PrecisionAsDisplayed`,
  rounding committed numeric values to displayed precision for numeric format
  patterns.

---

## 8. Editing, structure, undo, and what-if architecture

- **Formula rewriting:** structural edits tokenize/parse formulas and rewrite
  references at the token/AST level (`RewriteInsert`, `RewriteDelete`,
  `RewriteDeleteSheet`, `RewriteMove`/`RewriteMoveTo`, `RewriteMovedFormula`),
  including cross-sheet qualified refs and defined names; unsupported syntax is
  left as text.
- **Structural edits:** `InsertRows`/`DeleteRows`/`InsertCols`/`DeleteCols`/
  `DeleteSheet` re-index tiles, segments, spills, sheets, and metadata;
  formulas and defined names rewrite to `#REF!` where targets disappear.
- **Clipboard/fill/sort:** `CopyRange`/`MoveRange` translate/rewrite formulas;
  `PasteSpecial` supports values/formats/formulas/column widths/transpose/
  skip-blanks; `FillSeries` supports copy/linear/day/weekday/month/year; `SortRange`
  translates formulas with blank-last/merge rules; `FindAll`/`FindReplace` cover
  values/formulas with rollback.
- **Layout/protection:** merged-cell writes redirect to anchor; sheet
  visibility/hidden rows/cols; sheet/workbook protection flags enforced on
  edits and round-tripped.
- **Undo/redo:** copy-on-write `EditCommand` snapshots/deltas with grouped
  commands, depth cap, and slab pin sets; redo-tail truncation reclaims pins.
- **What-if:** Brent `GoalSeek`/`GoalSeekWithOptions` over COW snapshots with
  rollback; 1D/2D `{=TABLE(...)}` data tables evaluated via overlays with
  `CalcAutoExceptTables` deferral; named scenario evaluation/apply/restore.
- **`.calcbin`:** versioned binary persistence of cells/formulas/styles/layout/
  names/tables/spills/data-tables/settings/package extras.

---

## 9. File I/O architecture (`.xlsx`)

### 9.1 Read path

1. Open ZIP; locate parts case-insensitively (`findPart`).
2. Parse `[Content_Types].xml`, root rels, workbook rels, and workbook.xml
   (sheets, defined names, protection, `calcPr`, `workbookPr` date system).
3. Read `sharedStrings.xml` (plain and rich text), `styles.xml` (verbatim XML
   plus number-format per style), `metadata.xml` (XLDAPR dynamic-array map),
   and `calcChain` (ignored for ordering).
4. For each worksheet:
   - Stream pass 1: collect column widths/hidden cols, panes/freeze, merges,
     protection, table parts, shared-formula masters, and dynamic-array anchors
     (cells with `cm` referencing XLDAPR metadata and `t="array"`).
   - Stream pass 2: apply row heights/hidden rows, style indices, cell values/
     formulas/rich text/opaque formulas; translate shared-formula slaves;
     dynamic anchors become regular formulas (re-spilled on calc), legacy CSE
     arrays keep fixed footprints.
5. Collect `PackageExtras`: unknown/auxiliary ZIP parts, content types,
   relationships, raw worksheet/workbook child elements, root attributes,
   chart-sheet relationship IDs, table XML, sheet root attrs.

### 9.2 Write path

1. Publish snapshot; build per-sheet cell maps from tiles, formulas, opaque
   formulas, styled empty cells, and spill metadata.
2. Build dynamic-array anchor set (spill anchors + blocked spills/dynamic
   `#CALC!`) with `cm` indices and `xl/metadata.xml` XLDAPR records; blocked
   spills/`#CALC!` emit single-cell `t="array"` with cached `#VALUE!`.
3. Emit package parts: `[Content_Types].xml`, root rels, `workbook.xml` with
   schema-ordered children and preserved raw elements/root attrs,
   `workbook.xml.rels` (including `/sheetMetadata` when metadata present),
   `styles.xml`, tables, worksheets.
4. Worksheet XML merges generated elements with preserved raw children sorted
   by OOXML CT_Worksheet schema order; preserves root namespace/compat attrs;
   emits rows for cells/hidden rows/row heights; optional shared-formula
   compression (size-gated, verified by `ShiftFormula`).
5. Chart sheets are skipped in worksheet generation; preserved chart-sheet
   parts/relationships are emitted verbatim. Unknown parts are appended
   verbatim after generated parts.

### 9.3 OOXML fidelity rules

- Preserve schema child order for workbook/worksheet.
- Preserve root `xmlns:*`/`mc:Ignorable` attributes needed by preserved raw
  elements.
- Preserve `workbookPr` raw attributes and synchronize `date1904`.
- Handle chart sheets via relationship type `/chartsheet`.
- Resolve all relative workbook targets under `xl/`; case-insensitive ZIP
  lookup.
- Preserve `_xHHHH_` escapes and `xml:space="preserve"`; restore `_xlfn.`
  prefixes; preserve rich text runs.
- Preserve opaque formulas with cached values; unsupported arrays saved without
  `t="array"` footprint.

---

## 10. Concurrency and determinism architecture

- **SWMR/MVCC model:** single writer (workbook mutation/coordinator) +
  immutable snapshots for lock-free readers/workers.
- **Worker-local evaluation state:** VM/slabs/PRNG volatile memo are per worker/
  per top-level cell; results commit in deterministic order.
- **Deterministic PRNG:** `math/rand/v2` ChaCha8 seeded from `(workbook seed,
  epoch, cell coordinate)`; re-running the same seed/epoch yields identical
  results regardless of scheduling.
- **Snapshot pinning:** interner entries and slab handles reachable from live
  snapshots/undo commands are pinned; unreferenced entries can be reclaimed.
- **Cancellation:** context checks with rollback preserve pre-wave consistency.
- **Thread safety:** `-race` test gate with N=8 workers and concurrent snapshot
  readers.

---

## 11. Tooling and deployment architecture

- **Library deployment:** import as Go module
  `github.com/The-A-Suite/calc-go-engine`; compile into any Go binary; no
  external services or Cgo.
- **CI:** `.github/workflows/ci.yml` runs `gofmt`, `go vet ./...`,
  `go test ./...`, `go test -race ./...` on Linux with Go from `go.mod`.
- **Oracle tooling (`tools/oracle`):** developer-only CLI/manifest + PowerShell
  COM scripts driven through WinApps/FreeRDP RemoteApp on a Windows VM with
  desktop Excel:
  - `oracle emit` builds a manifest of golden cases.
  - `oracle merge` writes Excel results/metadata back to fixtures.
  - `oracle export` writes round-tripped corpus workbooks.
  - `oracle reopen-check` validates desktop Excel reopen results.
  - `run.sh`/`reopen.sh` orchestrate Linux↔VM execution.
- **Benchmark sign-off (`tools/benchsignoff`):** runs `go test -bench` across
  `cell`/`engine`/`formula`/`storage` with a pinned `GOMAXPROCS` (default 6),
  configurable trial count/benchtime/regex, parses standard and custom metrics,
  computes min/median/mean/max per metric, checks §12.2/blocker targets on the
  worst trial, and records Go/CPU/memory/governor/temperature context; supports
  text and JSON output plus optional report file.
- **Future app track:** separate repository consuming the engine public API;
  no app/UI code lives here.
- **Telemetry:** `EngineStats`/`RecalcPatch` built in; OTel spans intentionally
  deferred for zero-dependency guarantee.

---

## 12. Architecture decisions (ADRs summary)

| ADR | Decision |
|---|---|
| ADR-0001 | Engine↔app transport: in-process Go library with serialization-friendly API |
| ADR-0002 | Localized I/O from the start; internal formula model stays canonical en-US |
| ADR-0003 | Excel parity is bug-for-bug identical, including documented quirks |
| ADR-0004 | Module path `github.com/The-A-Suite/calc-go-engine` |
| ADR-0005 | PolyForm Internal Use License 1.0.0 (not OSI open source) |
| ADR-0006 | Pin latest stable Go in `go.mod`; currently 1.27.5 |
| ADR-0007 | Excel oracle production path: Windows VM + PowerShell COM (Graph deferred) |

---

## 13. Production-readiness architecture checklist

The engine is production-ready once all Production Readiness Blockers are
green in CI on the golden corpus under `-race`:

- Correctness (silent wrong answers): dynamic deps, volatile memo scope,
  wave-frozen clock, `INDEX` zero index, `SUMPRODUCT`/`MMULT` dimension errors,
  lookup bisection parity, non-transitive equality, round/epsilon snapping,
  interner ceiling/sweep, `TEXT()` parity, negative zero.
- Dynamic arrays/spills: consistent ghost reads, `#SPILL!` would-be ghosts,
  closure capture dirtying, `PrecisionAsDisplayed` consistency, recursive
  lambda parity, `REDUCE`/`SCAN` omitted initial values, array/tail/nesting caps.
- Concurrency: generation-safe slabs, cancellation snapshot consistency, MTC
  bit-for-bit determinism, unambiguous spill anchor priority, iterative SCC
  non-convergence `#NUM!`.
- File I/O: real-world round-trip preserves all ZIP parts, shared formulas
  survive structural edits, 1904 dates, `_xlfn.` restore, `_xHHHH_`/`xml:space`,
  unknown parts/`extLst` passthrough.
- Undo/redo: sheet-deletion handles restored, redo pin sets, truncation
  reclamation, `FORMULATEXT` rewritten formulas.
- Resource limits: `MaxArrayCells`, `MaxTailIterations`, `MaxNestingDepth`,
  1M-cell heap/GC targets.

Current status and gate evidence are tracked in
[IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md); test evidence is in
[TEST_PLAN.md](TEST_PLAN.md).
