# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). The current version
lives in [`VERSION`](./VERSION); see [`VERSIONING.md`](./VERSIONING.md) for the
release policy.

## [1.5.0] - 2026-12-19

### Added

- **Serialization-friendly patch/viewport API** — added `CellValueData`,
  `CellUpdate`, `PatchUpdate`, and `DisplayCell` JSON-ready DTOs;
  `Workbook.EncodePatch`/`Snapshot.EncodePatch` resolve interned strings and
  error literals; `Workbook.ViewportCells`/`Snapshot.ViewportCells` return
  sparse row-major formatted cells for visible ranges; `pkg/format` display
  metadata structs (`FormatColor`, `SectionMeta`, `FormatMeta`,
  `DisplayResult`) now carry JSON tags.
- **Benchmark sign-off harness** — added `tools/benchsignoff`, which pins
  `GOMAXPROCS` (default 6), runs configurable multi-trial benchmark suites,
  parses standard/custom metrics into min/median/mean/max, checks §12.2 and
  Production Readiness targets on the worst trial, records hardware/governor/
  thermal context, and supports text/JSON/report-file output.
- **Optional columnar analytics package** — added zero-dependency `columnar`
  with immutable nullable typed columns (float64/bool/string), builders,
  validity bitmasks, accessors/statistics, `Select`/`Filter`/`Take`/`SortBy`,
  and `GroupBy` (`AggCount`/`AggSum`/`AggMin`/`AggMax`/`AggMean`); added
  `Snapshot.ColumnarTable` (range type inference) and
  `Snapshot.ColumnarTableFromTable` (Excel table data rows) bridges.
- **Real-world `.xlsx` corpus** — added 21 Apache POI workbooks (Apache-2.0,
  listed in `xlsx/testdata/corpus_real/SOURCES.json`) covering charts/chart
  sheets, pivot tables, tables, comments, validations, shared formulas,
  Unicode sheet names, and dynamic arrays, plus `TestRealWorldCorpusRoundTrip`
  (two-pass round-trip idempotence; requires 10+ files).
- **Desktop Excel reopen verification** — added `tools/oracle/reopen.ps1`,
  `tools/oracle/reopen.sh`, and `tools/oracle export`/`reopen-check` commands to
  round-trip the 12 synthetic + 21 real-world corpus workbooks and open each in
  desktop Excel via the WinApps/FreeRDP RemoteApp; all 33 reopen cleanly on
  Excel 16.0 build 20625.
- **Supporting docs** — added `CONTRIBUTING.md` (including the built-in
  function checklist, golden-oracle and corpus workflows) and consolidated the
  documentation set under `docs/` (`PROJECT_SPECIFICATIONS.md`,
  `ARCHITECTURE_AND_STRUCTURE.md`, `IMPLEMENTATION_PLAN.md`, `TEST_PLAN.md`,
  `PROJECT_DOCUMENTATION.md`); removed legacy root/docs design files and now
  track `docs/`; added package comments for `cell`, `formula`, and `storage`,
  and Godoc for exported `String` methods.

### Fixed

- **OOXML round-trip/openability fixes** — emit row elements for row heights
  even when a row has no cells; preserve worksheet/workbook root namespace
  attributes (`xmlns:*`, `mc:Ignorable`); order workbook and worksheet children
  into OOXML schema order while preserving raw elements (`workbookPr`
  attributes kept with `date1904` synchronized); handle chart sheets via
  preserved relationship IDs/parts; resolve all relative workbook relationship
  targets under `xl/` and match ZIP part names case-insensitively.
- **Dynamic-array serialization** — blocked spills and dynamic `#CALC!` results
  are now written as dynamic-array formulas (`cm`/XLDAPR metadata, single-cell
  `t="array"` ref, cached `#VALUE!` matching Excel's own encoding) with the
  correct `/sheetMetadata` relationship type instead of `/metadata`; added
  `TestRoundTripBlockedSpillAndCalcError`.

### Added (post-1.4.1 gap closure and follow-ups)

- **Formula transposition on paste** — `formula.TransposeFormula` rewrites
  relative references across swapped row/column axes (transposing ranges and
  whole row/column references, keeping absolute references fixed), and
  `PasteSpecial` now supports `Transpose` together with `Formulas`.
- **OOXML data-table round-trip** — worksheets now read and write
  `<f t="dataTable">` (`ref`, `dt2D`, `dtr`, `r1`/`r2`) and map it to engine
  `DataTable` metadata.
- **Scenario persistence** — `Scenario` gained `Comment`, `User`, `Locked`, and
  `Hidden`; named scenarios persist in `.calcbin` and `.xlsx`
  `<scenarios>`/`<scenario>`/`<inputCells>` blocks.
- **Protection password hashes** — added `PasswordHash` (legacy 16-bit and
  modern algorithm/salt/spin verification), sheet/workbook protection hash
  round-trip in `.xlsx` and `.calcbin`, and APIs
  `SetSheetProtectionPassword`/`SetSheetProtectionHash`/`VerifySheetPassword`,
  `SetWorkbookStructurePassword`/`SetWorkbookStructureHash`/
  `VerifyWorkbookStructurePassword`.
- **`GETPIVOTDATA` and read-only pivot models** — added the 246th built-in
  `GETPIVOTDATA` with `formula.PivotResolver`/`VM.SetPivots`, engine
  `PivotTable`/`PivotDataField`/`PivotRecord` models
  (`SetPivotTable`/`PivotTable`/`PivotTables`/`Snapshot.PivotTable`) supporting
  name or anchor lookup, field/item filters, and
  sum/count/countNums/average/min/max/product/var/varp/stddev/stddevp
  aggregations; `.xlsx` reads pivot caches/definitions into models (pivot parts
  still pass through verbatim) and `.calcbin` persists models.
- **Full incremental recalculation for dynamic/volatile workbooks** — volatile
  and dynamic formulas (`RAND`/`RANDBETWEEN`/`RANDARRAY`/`NOW`/`TODAY`/
  `OFFSET`/`INDIRECT`) are tracked in the reverse precedence index and always
  marked dirty in the closure instead of forcing a full workbook wave;
  spill/CSE/data-table footprint readers/owners, inner formula cells,
  overlapping CSE anchors, blocked spill anchors (retried each dirty closure),
  and data-table row/column margin reads (attached to the corner formula)
  participate in closures; partial
  waves evaluate the full static schedule filtered to dirty nodes (and
  dynamic-edge rebuilds tie-break by full static rank) and roll back/retry
  with newly affected readers when spill footprints change;
  footprint metadata changes invalidate the dep index; deferred data-table work
  flushes on explicit `Calculate`.
- **Per-permission protection options and workbook lock flags** — added
  `SheetProtectionOptions`/`DefaultSheetProtectionOptions` (OOXML prohibition
  semantics for objects, scenarios, formatting, insert/delete, selection, sort,
  autoFilter, pivot tables), `SetSheetProtectionOptions`/`SheetProtectionOptions`
  (workbook and snapshot), and `SetWorkbookProtectionOptions`/
  `WorkbookProtectionOptions` for `lockStructure`/`lockWindows`/`lockRevision`;
  all round-trip through `.xlsx` and `.calcbin`.

### Changed

- **Prod-ready release gate lowered to 6-core/14 GB** — the reference
  hardware envelope for §12.2 benchmark sign-off is now 6 cores / 14 GB at
  `GOMAXPROCS=6` (previously 8 cores / 16 GB at `GOMAXPROCS=8`);
  `tools/benchsignoff` now defaults to `-gomaxprocs 6`, and historical
  8-core/16 GB measurements are labeled as historical in the docs.

## [1.4.1] - 2026-12-18

### Added

- **Excel desktop-VM golden oracle** — added `tools/oracle` (`main.go`,
  `oracle.ps1`, `run.sh`) to evaluate the golden corpus in desktop Microsoft
  Excel through WinApps/FreeRDP RemoteApp and PowerShell COM (`Formula2`,
  `CalculateFullRebuild`) and merge `.Value2`/error/text results back into
  `formula/testdata/*_golden.json`. Regenerated all **648 cases across 14
  fixtures** from Excel 16.0 build 20625 (`source: desktop-vm`,
  `excelVersion`, `locale: en-US`); doubles now carry Excel's exact IEEE
  values, the stale LibreOffice `argumentSeparator`/`excluded` notes are
  removed, and the `RANK.AVG` fixture uses the `H1:H4` duplicate layout range
  because Excel rejects array constants for the `ref` argument. Also ran a
  clean 1-hour `FuzzFormulaEngine` campaign (31,087,949 executions) and
  `GOMAXPROCS=8` benchmarks (`LinearChain_100k` 20.2 ms, `FanOut_100k`
  11.8 ms, `ColumnarSum_1M` 1.25 ms).

### Fixed

- **Excel-oracle parity fixes** — `POWER(0,0)` (and `0^0`) now returns
  `#NUM!` instead of `1`; `INDEX(reference,0,col)` / `INDEX(reference,row,0)`
  return a whole-column/whole-row reference (recorded as a dynamic dependency)
  and `INDEX(array,0,col)` returns the column/row sub-array instead of
  `#VALUE!`, matching Excel's dynamic-array semantics.

## [1.4.0] - 2026-12-18

### Added

- **v4 full spec** — two-tier `storage.TransientSlab`/`DurableSlab` with
  visited-set `CopyPromoteHandle`/`SlabPromoter` (VM arrays and lambda
  closures live in the per-run transient slab; committed spill `ArrayMatrix`
  handles allocate durable slots), undo/redo pin sets
  (`PreSlabPins`/`PostSlabPins`) with redo-tail reclamation, and
  `formula.CopyPromoteArrayHandle`; `storage.ColumnSegment` promotion of
  numeric/empty vertical runs, non-numeric split/demotion, spill-blocking,
  structural row/column/sheet re-indexing, copy-on-write snapshot
  descriptors, segment-backed `RangeStats`/`ScanRange` loops, and
  `engine.RangeView`/`RangeBlock`/`ForEachBlock` with `BlockColumnSegment`/
  `BlockTileSpan` and `SegOffset` invariants; lock-free per-worker
  work-stealing chunk queues and small-layer sequential merging; and
  `WorkerSteals`/`AllocBytesPerRecalc` populated in `EngineStats`. §12.2
  targets now met locally: `BenchmarkLinearChain_100k` ~19–21 ms (<25 ms),
  `BenchmarkFanOut_100k` ~11–12 ms (<20 ms), `BenchmarkColumnarSum_1M`
  ~1.2 ms (<5 ms). Added tests for slab copy-promotion, segments,
  `RangeView.ForEachBlock`, durable spill pinning/reclamation, work stealing,
  and stats plumbing. `Calculate` now publishes snapshots on demand via
  `PublishSnapshot` while previously published snapshots remain immutable
  through tile/segment copy-on-write (previously each wave copied full tile
  and formula maps and marked every tile shared).
- **Golden corpus expansion & function parity** — expanded the LibreOffice
  differential-smoke golden fixtures from 166 to **648 cases across 14 JSON
  fixtures** (math, stats, criteria, text, date/time, lookup, financial, and
  info/logical families) with `TestGoldenCorpusSize` enforcing the 500+ case
  gate. Added `QUOTIENT`, `EVEN`, `ODD`, `FACTDOUBLE`, `COMBIN`, `PERMUT`,
  `RADIANS`, `DEGREES`, `SIN`/`COS`/`TAN`/`ASIN`/`ACOS`/`ATAN`/`ATAN2`/
  `SINH`/`COSH`/`TANH`, `AVEDEV`, `DEVSQ`, and `LOOKUP` (vector and array
  forms), bringing the registry to 245 functions. Fixed `YEARFRAC` basis 1 to
  average every calendar year spanned inclusive, allowed `LEFT`/`RIGHT` to
  omit `num_chars` (default 1), and made `INDEX` accept a `0` row/column index
  on single-row/single-column references. Added a `SheetResolver` to the
  golden runner's `mapSource` so sheet-qualified `INDIRECT` fixtures resolve.
- **Prod-ready hardening** — added engine `FuzzFormulaEngine` driving random
  formula/edit/spill/undo/redo sequences on a 1-worker and an 8-worker workbook
  with outcome/state equality, fixed-seed RNG/clock reproducibility, and
  incremental-vs-cold recalculation parity (the parse/eval target was renamed
  `FuzzFormulaParseEval`); a 1,522,613-execution fuzz campaign completed with
  zero panics or invariant violations. Added a 12-file LibreOffice 24.2
  generated `.xlsx` corpus under `xlsx/testdata/corpus/` with
  `TestCorpusRoundTrip` (two-pass idempotence) and opt-in
  `TestCorpusLibreOfficeReopen` (`CALC_XLSX_CORPUS_REOPEN=1`). Added the
  remaining Production Readiness blocker benchmarks: `BenchmarkCellValueAlloc`,
  `BenchmarkTileGet`, `BenchmarkObjSlabAlloc`,
  `BenchmarkCancellationLatency`, `BenchmarkMemory_1M`,
  `BenchmarkUndoRedoStackTruncation`, and `BenchmarkInternerGrowth`; measured
  ~18.03 MB live heap and 0.02 ms GC pause for a dense 1M-cell workbook,
  ~11–43 µs average cancellation latency, ~80 KB interned bytes under a 128 KB
  ceiling across 1M formula edits, and ~264 KB heap growth over 10k
  edit/undo/edit cycles.
- **UX-5 large workbook & hardening** — worksheet XML is now decoded with a
  streaming `encoding/xml` token reader (`xlsx/stream.go`) instead of a full
  worksheet DOM: pass one collects sheet metadata, shared-formula masters,
  dynamic-array anchors, and table parts while skipping values, and pass two
  applies rows/cells; unknown sheet child elements are collected from the same
  ZIP read and table parts are registered without re-reading or re-unmarshaling
  the worksheet. The writer now compresses translation-equivalent formula runs
  along rows or columns into size-gated `t="shared"` master/slave groups
  (`xlsx/shared.go`), excluding array/opaque formulas and verifying round-trip
  translation before emitting. Added fuzz targets `FuzzFormulaEngine`,
  `FuzzStreamWorksheet`, `FuzzOOXMLTextRoundTrip`, and `FuzzReadArchive`, plus a
  3,000-row streaming test, shared-formula compression tests, short-formula
  non-compression check, and malformed-XML rejection test.
- **UX-4 formatting & analysis** — structured display-format metadata
  (`format.FormatMeta`, `SectionMeta`, `FormatColor`, `DisplayResult`,
  `CompileFormat`/`CompileFormatCached`, `DisplayNumber`/`DisplayText`) covering
  colors, conditional-section conditions, accounting `_` padding, and `*` fill;
  engine `Workbook.Display`/`Snapshot.Display` (and `DisplayWithOptions`) return
  rendered text plus selected-section metadata and support locale
  `Decimal`/`Thousands` separators for currency/number grouping. Added a
  bounded compiled-format LRU cache (default 256 entries, configurable,
  stats/clear APIs) and calendar systems: arithmetic Hijri (`[$-1070000]`),
  Thai Buddhist (`[$-41E]`), and Japanese era parity for `[$-411]`/explicit
  `CalendarJapanese`, with `Locale.Calendar`, `Thai`, and `Hijri` locale tables.
  What-if analysis gained `GoalSeekWithOptions` (tolerance, iterations, initial
  step, expansion bound, explicit derivative-free brackets), 1D/2D data tables
  (`DataTable`, `SetDataTable`/`DeleteDataTable`/`DataTables`, `=TABLE(...)`
  detection in `SetArrayFormula`, body evaluation through an overlay evaluator,
  `CalcAutoExceptTables` deferral until `RecalculateTables`/explicit
  `Calculate`, structural-edit shifts, `.calcbin` round-trip), and named
  scenarios (`Scenario`, `SetScenario`/`DeleteScenario`/`Scenarios`,
  `EvaluateScenario`/`ApplyScenario`/`EvaluateScenarios`) evaluated on
  copy-on-write state with restoration.
- **UX-3 formula parity & diagnostics** — whole-column/whole-row references
  (`A:A`, `1:1`, `$A:$C`, `Sheet2!1:3`) across parsing, compilation,
  evaluation, `ShiftFormula`, structural/cross-sheet rewriting, `INDIRECT`,
  and A1↔R1C1 translation (`ToR1C1`/`FromR1C1` row/column shorthand
  `C1`/`R1`/`C1:C3`/`R1:R3`). Parenthesized union references
  (`(A1:A2,B1:B2)`) make `AREAS` multi-area aware and feed iteration-based
  functions; `CELL("filename")` reports `path\[workbook]Sheet` through
  `Workbook.SetFileName`/`FileName`/`SheetName` (and `xlsx.Open`), and
  `CELL("format")` now classifies date/time formats as `D1`–`D9`. Formula parse
  errors are `*formula.ParseError` values carrying `Message`, `Source`, `Pos`,
  `Line`, `Col`, and `Context`. New diagnostics APIs: `Workbook.Precedents`,
  `Workbook.Dependents`, and `Workbook.SpillBlocker`/
  `Snapshot.SpillBlocker` (reporting the cell blocking a `#SPILL!` anchor).
  Locale tables gained `InputLocale.ErrorAliases` for localized error literals
  (`#WERT!`, `#BEZUG!`, `#NV`, `#VALEUR!`, `#NOM?`, `#NOMBRE!`, …),
  expanded German/French function aliases, and localized error round-tripping
  in `TranslateLocalized`/`ToLocalized`.
- **UX-2 editing & clipboard primitives** — `PasteSpecial` (`PasteOptions`:
  values, formulas, formats, column widths, transpose, skip blanks; presets
  `PasteAll`/`PasteValues`/`PasteFormats`/`PasteFormulas`), `ClearContents`,
  `ClearFormats`, `FillSeries` (`FillAuto`/`FillCopy`/`FillLinear`/`FillDays`/
  `FillWeekdays`/`FillMonths`/`FillYears`, formula pattern translation, month
  names, year/month/day series), `SortRange` (stable multi-key sort with blanks
  last and formula translation), and `FindAll`/`FindReplace` (case/whole-cell
  matching, value and formula-text modes with parse rollback). Cross-sheet
  `MoveRange` now rewrites references with qualified destination sheets and
  re-qualifies moved formulas' external references
  (`formula.RewriteMoveTo`/`RewriteMovedFormula`). Grouped undo commands
  (`BeginUndoGroup`/`EndUndoGroup`/`InUndoGroup`) and an optional undo depth
  cap (`SetUndoDepthLimit`/`UndoDepthLimit`) were added; paste/fill/clear/sort/
  replace commands use user-facing names (`Paste`, `Fill`, `Clear`, `Sort`,
  `Replace`). Editing semantics now cover merged cells (`MergeCells`/
  `UnmergeCells`, writes to any merged cell redirect to the anchor),
  sheet visibility (`SetSheetVisibility`: visible/hidden/veryHidden with at
  least one visible sheet), hidden rows/columns (`SetRowHidden`/`SetColHidden`,
  shifted by structural edits, feeding new `SUBTOTAL` nested-subtotal and
  `AGGREGATE` hidden-row option semantics), and protection flags
  (`SetSheetProtected`/`SetWorkbookStructureProtected`, returning
  `ErrSheetProtected`/`ErrWorkbookProtected`). New metadata round-trips through
  `.xlsx` (`state`, `hidden`, `sheetProtection`, `workbookProtection`) and
  `.calcbin`.
- **UX-1 recalculation architecture** — incremental dirty-set recalculation
  with a lazily built reverse precedence index (`cellReaders`, tile-bucketed
  range readers, defined-name/structured-ref/lambda expansion), conservative
  dirty-closure propagation, and full-wave fallback for volatile/dynamic
  (`RAND`/`RANDBETWEEN`/`RANDARRAY`/`NOW`/`TODAY`/`OFFSET`/`INDIRECT`) formulas
  and array/spill/CSE workbooks (`Program.Volatile` compile-time marking).
  New `CalcMode` (`CalcManual` default, `CalcAuto`, `CalcAutoExceptTables`) with
  `SetCalcMode`/`CalcMode`, `BeginBatch`/`CommitBatch`/`BatchDepth` coalescing,
  `RecalculateTables`, and live `EngineStats.PendingDirtyCount`. New
  `SetPrecisionAsDisplayed`/`PrecisionAsDisplayed` rounds numeric inputs and
  formula/spill results to the cell's displayed precision via
  `format.RoundToFormat` (percent/scale aware), persists in `.calcbin`, and
  reads/writes xlsx `<calcPr precisionAsDisplayed="1">`. Repeat `Calculate` calls
  with no pending dirty work are no-op waves that still advance the epoch.
- **UX-0 fidelity foundations** — unsupported `.xlsx` formulas are preserved as
  opaque formulas (`Workbook.SetOpaqueFormula(coord, text, cached)`,
  `Snapshot.OpaqueFormulas`) with cached values instead of being replaced by
  values; `FormulaText`/`FORMULATEXT`/`ISFORMULA` recognize them, and
  structural edits/copy/move/undo/redo/`.calcbin` carry them (best-effort
  reference rewriting when the lexer can parse the text). Rich-text string runs
  (`<r><rPr>…`) from shared strings and inline strings are preserved per cell
  (`SetCellRichText`/`CellRichText`, `Snapshot.RichText`) and written back
  verbatim, with overwrites clearing metadata. Original table XML is retained
  in `PackageExtras.TableXML` and written back with `id`/`ref`/`name`/
  `displayName`/header/totals attributes patched from the live table (preserving
  table styles, AutoFilter state, and calculated-column formulas), falling back
  to generated XML only when the column model changes.
- **Structural edits** — transactional `Workbook.InsertRows`, `DeleteRows`,
  `InsertCols`, `DeleteCols`, and `DeleteSheet`. Cells, formulas, styles,
  merges, column widths, row heights, freeze panes, tables, CSE footprints, and
  defined names are shifted; formulas and name bodies are rewritten through new
  `formula.RewriteInsert`/`RewriteDelete`/`RewriteDeleteSheet` token-level
  rewriters (relative and absolute references move, deleted references become
  `#REF!`, ranges shrink/expand, and `#` spill operators collapse with
  `#REF!`); spill footprints re-spill through automatic recalculation.
- **Copy/paste & cut/paste** — `CopyRange` translates relative references with
  `formula.ShiftFormula` (preserving `$` markers/sheet qualifiers) and copies
  styles; `MoveRange` moves cells and rewrites all workbook precedents via
  `formula.RewriteMove`. Both reject writes into active spill ghosts with
  `ErrSpillProtected` and recalculate transactionally.
- **Undo/redo** — copy-on-write `EditCommand` history (`Undo`, `Redo`,
  `CanUndo`, `CanRedo`, `UndoDepth`, `LastCommand`, `ClearHistory`,
  `SetUndoEnabled`/`UndoEnabled`) with `PrePins`/`PostPins` spill/CSE anchors.
  Single-cell edits store sparse deltas; structural edits/goal seek snapshot
  full mutable state with shared tiles cloned on write. New edits truncate and
  release the redo tail. Undo/redo restore state and recalculate.
- **Goal seek** — `Workbook.GoalSeek(target, goal, changing)` runs Brent's
  method with outward bracket expansion around the current input (100
  iterations, 1e-7 tolerance), commits the solved input and recalculation, and
  restores the pre-solve state on `ErrGoalSeekNoRoot` or other errors.
- **Telemetry & patch metadata** — `Patch`/`RecalcPatch` now carry
  `SchemaVersion`, `Epoch`, `DurationNs`, `DirtyCount`, and `EvalCount`; new
  `EngineStats`/`SheetCalcStats` (`Workbook.Stats()`) report dirty nodes,
  evaluation count, lookup-cache hits, max SCC size, passes, workers, spill
  anchors, timing, and cancellation state. `VM.LookupCacheHits` exposes
  per-wave lookup hash hits.
- **`.calcbin` snapshot cache** — `MarshalCalcBin`/`UnmarshalCalcBin` plus
  `SaveCalcBin`/`OpenCalcBin` serialize sheets, cells, formulas, styles,
  layout metadata, names, tables, spills/CSE footprints, settings, and package
  extras behind a header carrying magic, format version, cell-value layout
  version, `MaxArrayCells`, `formula.FuncTableHash()`, and a SHA-256 payload
  checksum (`ErrCalcBinVersion`, `ErrCalcBinCorrupt`).
- **`.xlsx` fidelity upgrades** — `_xHHHH_` decode/encode (including literal
  `_x005F_` escapes) across shared/inline/`t="str"` strings, formulas, and
  defined names; `xml:space="preserve"` whitespace preservation; future-function
  prefix restoration on write via `formula.RestoreFuturePrefixes` (no double
  prefixes); `calcChain.xml` omission; and `engine.PackageExtras` passthrough
  of unknown ZIP parts, content-type defaults/overrides, root/workbook/sheet
  relationships (keeping IDs and `TargetMode`), and raw unknown
  worksheet/workbook XML elements (`conditionalFormatting`, `dataValidations`,
  `hyperlinks`, `drawing`, `sheetPr`, `extLst`, …) with collision-free
  relationship ID allocation for generated tables.
- **Advanced date formatting** — LCID tag overrides (`[$-409]` English,
  `[$-407]` German, `[$-40C]` French, `[$-411]` Japanese, `[$-804]` Chinese
  Simplified, `[$-404]` Chinese Traditional, `[$-412]` Korean), CJK `aaa`/`aaaa`
  weekday tokens, Japanese Emperor Era formatting (`[$-1010411]ggge"年"m"月"d"日"`,
  Reiwa/Heisei/Showa/Taisho/Meiji) via `g`/`gg`/`ggg` and `e` tokens, new
  exported locales (`Japanese`, `Chinese`, `ChineseTraditional`, `Korean`), and
  `#VALUE!` from `TEXT()` for unsupported non-Gregorian calendars. `Locale`
  gains a `CJK` flag.
- **v5 tests** — `formula/rewrite_test.go` (insert/delete/move/sheet-delete
  rewrite, future prefixes, function-table hash),
  `formula/v5_format_test.go`, `engine/v5_structure_test.go` (structural
  edits, spills, sheet delete/undo, copy/move, undo/redo/truncation, goal
  seek), `engine/v5_stats_test.go` (stats/patch metadata, `.calcbin` round-trip
  and corruption/version checks), `pkg/format/v5_test.go` (CJK/locale/era), and
  `xlsx/v5_test.go` (ZIP passthrough, `_xHHHH_`, future prefixes, shared
  formulas with structural edits).
- **Iterative circular-reference solver** — `Workbook.SetIterative(enabled,
  maxIterations, maxChange)` / `Iterative()` (defaults 100 iterations, 0.001
  delta), xlsx `<calcPr iterate iterateCount iterateDelta>` round-tripping, and
  SCC convergence in sorted coordinate order from current cached values.
  Non-convergence sets every SCC member to `#NUM!`; non-iterative cyclic cells
  still become `0`.
- **Cooperative cancellation & rollback** — `Workbook.CalculateContext(ctx)`
  polls cancellation in the VM bytecode loop (every 1,024 instructions),
  tail-call loops, array lifting, and combinator loops; cancellation or mid-wave
  failure restores cell values, spill ghost masks/spill maps, and CSE maps to
  the pre-wave state while leaving the published snapshot untouched.
- **Deterministic MTC layer evaluation** — `Workbook.SetWorkers(n)` /
  `Workers()` (default `GOMAXPROCS(0)`), chunked worker pool for ready layers
  of 32+ independent cells, worker-private string interning with deterministic
  sorted coordinator canonicalization/commit, static graph and schedule caching,
  and closure-body (`Program.Lambdas`) precedent/footprint dependency
  discovery. 1-worker and 8-worker runs produce bit-for-bit identical patches
  including strings, `RAND`, and `NOW`.
- **Range scan & numeric fast paths** — `formula.RangeScanner` and
  `formula.RangeStatsSource` optional source interfaces implemented by the
  engine live source and snapshots; `eachCell` scans tiles directly and
  single-range `SUM`/`COUNT`/`AVERAGE`/`MIN`/`MAX` use tile-level numeric
  aggregation. Lazy RNG seeding avoids per-cell ChaCha8 setup.
- **v4 tests & benchmarks** — `engine/v4_test.go` (iterative convergence and
  non-convergence, cancellation rollback, pre-canceled context, range-stats
  parity, closure dependency ordering, worker determinism),
  `xlsx.TestIterativeSettingsRoundTrip`, and
  `BenchmarkLinearChain_100k` / `BenchmarkFanOut_100k` /
  `BenchmarkColumnarSum_1M`.
- **Dynamic arrays & spill lifecycle** — `VM.RunRaw` exposes top-level array
  results so the engine can spill them from their anchor into ghost cells
  tracked by tile `SpillGhostMask` bits. Spilled anchors store the top-left
  value and populate ghost cells; blocked anchors (non-empty cells, formula
  cells, out-of-bounds, or higher-priority spills) store `#SPILL!` and create
  no ghosts so would-be ghost cells stay `TypeEmpty`. Footprints clear on
  anchor overwrite, scalar results, or shrinking spills; ghost writes return
  `ErrSpillProtected`; snapshots expose `Spills`/`ArrayRefs`; spill-aware
  recalculation passes add dependency edges for formulas reading spilled cells.
- **Spill reference operator (`#`)** — `A1#` resolves a spill or CSE footprint
  through the new optional `formula.SpillResolver` interface, propagates
  `#SPILL!` from blocked anchors, and yields `#REF!` on non-array scalars.
- **CSE array formulas** — `Workbook.SetArrayFormula(coord, text, rows, cols)`
  stores legacy CSE footprints that distribute results atomically, fill
  unfilled cells with `#N/A`, and never spill; imported `.xlsx` `t="array"`
  formulas and saved dynamic-array anchors use this footprint envelope
  (`<f t="array" ref="...">`) so spilled ranges round-trip.
- **`LET` / `LAMBDA`** — compiler special forms with fresh lexical scopes
  (sequential evaluation, shadowing), capture-by-value closures, currying
  (`LAMBDA(x,y,x+y)(2)(3)`), bracketed optional parameters binding
  `TypeOmitted`, `ISOMITTED`, LET-bound and defined-name recursion, and
  postfix call chaining. Duplicate LAMBDA parameters fail at compile time.
- **Tail-call trampolining & recursion guards** — tail-position closure calls
  through `IF`/`IFS`/`SWITCH`/`CHOOSE`/`IFERROR`/`IFNA` and final `LET`
  expressions reuse the active frame without growing the Go stack; non-tail
  recursion is bounded by `MaxNestingDepth` and runaway tail loops by
  `MaxTailIterations` (`#NUM!`), with `REDUCE(0, SEQUENCE(100000), ...)`
  completing iteratively.
- **Array shaping functions** — `SEQUENCE`, `RANDARRAY`, `FILTER`, `SORT`,
  `SORTBY`, `UNIQUE`, `HSTACK`, `VSTACK`, `TOCOL`, `TOROW`, `WRAPCOLS`,
  `WRAPROWS`, `TAKE`, `DROP`, `EXPAND`, `CHOOSECOLS`, and `CHOOSEROWS` with
  `MaxArrayCells`/worksheet bounds checks, zero-dimension `#CALC!`, stable
  type-ordered sorting with errors last, and full-domain deduplication.
- **Text shaping functions** — `TEXTSPLIT`, `TEXTBEFORE`, `TEXTAFTER`,
  `VALUETOTEXT`, and `ARRAYTOTEXT` with string or array delimiters,
  ignore-empty/match-mode/instance options, `match_end`/`if_not_found`
  handling, and concise/strict format modes.
- **Higher-order combinators** — `MAP` (union-shape broadcasting), `REDUCE` and
  `SCAN` (omitted-initial seeding from the first element), `BYROW`/`BYCOL`
  (row/column slices with `#CALC!` on multi-cell results), and `MAKEARRAY`
  (1-based indices); nested array/lambda results are rejected at commit with
  `#CALC!`/`#VALUE!`.
- **Array criteria lifting** — `COUNTIF`, `SUMIF`, `AVERAGEIF`, `COUNTIFS`,
  `SUMIFS`, `AVERAGEIFS`, `MINIFS`, and `MAXIFS` accept array or multi-cell
  reference criteria: results lift per criterion element, broadcast multiple
  criteria arguments to their union shape (mismatched axes pad with `#N/A`),
  and spill from formula anchors. Criteria range arguments now also accept
  array constants without collapsing to their top-left element.
- **Dynamic-array metadata round-trip** — `.xlsx` read/write supports
  `xl/metadata.xml` `XLDAPR` `fDynamic="1"` records and per-cell `cm`
  indices. Dynamic spill anchors are saved with `t="array"`/`ref` plus
  metadata, reload as dynamic formulas with cached ghost cells skipped, and
  can shrink or grow again after reload; legacy CSE array formulas without
  metadata keep their fixed footprint.
- **Spill reference operator extensions** — `#` now passes array-valued
  expressions through (`SEQUENCE(3)#`, `FILTER(...)#`, `LET(x, SEQUENCE(3),
  SUM(x#))`) and accepts a multi-cell reference that exactly names an existing
  spill/CSE footprint, while non-footprint multi-cell references still yield
  `#REF!`.
- **v3 tests & benchmark** — formula tests for LET/LAMBDA/TCO and all shaping/
  combinator functions, engine spill/CSE/write-protection/dependency tests, an
  `.xlsx` spill round-trip test, and the `BenchmarkDynamicArraySpill_10k`
  baseline.
- **Date/time functions** — `WEEKDAY`, `EDATE`, `EOMONTH`, `DAYS`,
  `NETWORKDAYS`, `WORKDAY`, `TIME`, `HOUR`, `MINUTE`, `SECOND`, `TODAY`, `NOW`,
  built on the workbook serial-date core. `TODAY`/`NOW` use an injectable clock
  (`VM.SetClock`, `Workbook.SetClock`) so recalculation is deterministic in
  tests and reproducible models.
- **Lookup functions** — `HLOOKUP` (exact + approximate) and `XLOOKUP` (exact,
  next-smaller/larger, wildcard match, reverse search).
- **Reference functions** — `ROWS`, `COLUMNS`, `ADDRESS`, `ROW([reference])`,
  `COLUMN([reference])`, `OFFSET` (negative height/width grow up/left), and
  `INDIRECT` (A1 and R1C1 text, sheet-qualified names). Zero-argument
  `ROW()`/`COLUMN()` use the VM's current-cell context, which the engine now
  supplies.
- **Math & aggregate functions** — `PRODUCT`, `SUMPRODUCT` (same-shape arrays,
  text/blanks as zero, logicals as 1/0), `SUBTOTAL` (function numbers 1–11 and
  101–111), `PI`, `GCD`, `LCM`, and `FACT`.
- **Information functions** — `ISEVEN`, `ISODD`, `N`, `NA`, `TYPE`,
  `ERROR.TYPE`, and `XOR`.
- **Text functions** — `REPLACE` and `NUMBERVALUE` (custom separators, ignored
  spaces, trailing `%` scaling).
- **Date functions** — `DATEDIF` for `Y`, `M`, `D`, `MD`, `YM`, and `YD`,
  preserving Excel's historical negative-`MD` behavior.
- **Financial functions** — `PMT`, `FV`, `PV`, `NPER`, `RATE`, `NPV`, `IRR`,
  `IPMT`, and `PPMT`, including beginning-of-period payments. `RATE`/`IRR` use
  Newton iteration with a bracketed-bisection fallback and report `#NUM!` when
  no root exists.
- **Defined names** — workbook-scoped and sheet-local names via
  `Workbook.SetName`/`DeleteName`/`Names`, with sheet-local-before-workbook
  precedence, name-to-name composition, cycle detection (`#NAME?`), nesting
  limits, and dependency-graph expansion so names that point at formula cells
  order correctly. `.xlsx` `<definedNames>` round-trip, including
  `localSheetId`.
- **Cross-sheet references** — `Sheet2!A1`, quoted `'My Sheet'!A1`, and
  sheet-qualified ranges, available to formulas and defined-name bodies.
- **1904 date system** — `Workbook.SetDate1904`/`Date1904` and the
  `<workbookPr date1904>` flag. `DATE`, `YEAR`, `MONTH`, `DAY`, `WEEKDAY`,
  `EDATE`, `EOMONTH`, `DATEDIF`, `TODAY`, `NOW`, `VALUE`, and `TEXT` all honor
  the active system, including bounds and the Friday anchor for serial 0.
- **Golden fixtures & CI** — JSON fixtures for the date/time, math/information/
  text, financial, and lookup/reference families, generated by the LibreOffice
  headless smoke oracle. The runner loads every `formula/testdata/*_golden.json`,
  understands number/text/bool/error expectations, and honors per-fixture date
  systems and per-case tolerances. GitHub Actions runs gofmt, `go vet`,
  `go test`, and `go test -race`.
- **Style & number-format fidelity** — `.xlsx` import now reads `xl/styles.xml`
  and per-cell `s` indices, preserves the style document verbatim on save (so
  fonts, fills, borders, and number formats survive), and exposes
  `Workbook.CellStyle`/`NumberFormat` plus snapshot equivalents.
  `Workbook.SetCellStyle` applies an imported style; `SetStyles` installs the
  imported table for custom importers.
- **Sheet layout fidelity** — merged cells, custom column widths, custom row
  heights, and frozen panes round-trip through `.xlsx` and are exposed via
  `Workbook.SetSheetMeta`/`Merges`/`ColumnWidth`/`RowHeight`/`Freeze` plus the
  matching snapshot accessors.
- **Project documentation** — `DOCUMENTATION.md` inventories every package,
  exported API, built-in function, formula opcode/token, file-format feature,
  test fixture, CI step, and roadmap stage. `README.md` now states the
  under-development status, current capabilities, gaps, quick start, and
  package map.
- **Shared formulas & modern xlsx compatibility** — `.xlsx` shared formulas
  (`t="shared"`, `si`) are now translated per slave cell with a new
  `formula.ShiftFormula` helper (relative/absolute references, ranges, quoted
  and unquoted sheet qualifiers, strings preserved; off-sheet results become
  `#REF!`; unresolved groups fall back to cached values). The lexer strips
  Excel's `_xlfn.`, `_xlfn._xlws.`, and `_xlws.` call prefixes, and the `@`
  implicit-intersection operator is supported with single-row, single-column,
  and two-dimensional range semantics.
- **Structured table references** — `Workbook.SetTable`/`DeleteTable`/`Table`/
  `Tables` model named tables (range, header/totals rows, column names).
  Formulas support `Table1[Column]`, column ranges (`[Qty]:[Price]`),
  `[#All]`/`[#Data]`/`[#Headers]`/`[#Totals]`/`[#This Row]`, `@` shorthand,
  implicitly scoped `[@Column]`, bare `Table1` data-body references, apostrophe
  escapes in column names, and case-insensitive table/column lookup. Table
  references participate in dependency ordering and `.xlsx` reads/writes
  `tableParts`, worksheet relationships, and `xl/tables/*.xml` round-trip.
- **Array constants, lifting & broadcasting** — array constants (`{1,2;3,4}`)
  and multi-cell references lift to intermediate `ArrayMatrix` values.
  Operators and scalar built-ins broadcast element-wise (padding mismatched
  shapes with `#N/A`), while `IF`/`IFERROR`/`IFNA` apply per element and
  `IFS`/`SWITCH` reject arrays. Array-aware `AND`/`OR`/`XOR`, aggregates,
  statistical functions, `SUMPRODUCT`, `MMULT`, `TRANSPOSE`, and `COUNTBLANK`
  consume arrays and ranges directly. `MaxArrayCells` bounds matrix
  allocations, and `TRANSPOSE` converts empty range cells to `0`. Top-level
  array results scalarize to their top-left element until the v3 spill
  lifecycle lands.
- **Dynamic dependencies & wave-frozen clock** — `OFFSET`/`INDIRECT` record
  resolved references (`VM.DynamicDeps`), and `Calculate` merges them into
  precedence edges through convergent extra passes (dynamic cycles are zeroed
  and patches stay deduplicated). `TODAY`/`NOW` are pinned to one timestamp per
  `Calculate` wave via `VM.SetWaveNow`; standalone `VM.Run` calls capture one
  local wave timestamp so repeated calls within a formula agree.
- **Lookup hash cache & benchmark** — exact-match `MATCH`, `VLOOKUP`,
  `HLOOKUP`, and `XLOOKUP` lazily build a value-only hash index cached per
  `(RangeRect, RangeVersion)` when the cell source implements the new
  `formula.RangeVersionSource`; the engine's live source combines tile
  `MutationVersion`s so cache entries invalidate when key cells change.
  Wildcard patterns, empty-equality edge cases, and MATCH error propagation
  fall back to linear scans; the cache is bounded at 64 entries. Added the
  `BenchmarkVLookupTable_50k` baseline.
- **Extended v2 functions** — added `XMATCH` (exact/approximate/wildcard/reverse
  with the versioned lookup cache), `MUNIT`, and missing Tier 1/2 coverage:
  date/time `DAYS360`, `WEEKNUM`, `ISOWEEKNUM`, `DATEVALUE`, `TIMEVALUE`,
  `YEARFRAC`, `NETWORKDAYS.INTL`, `WORKDAY.INTL`; statistics `MINIFS`,
  `MAXIFS`, `MODE.MULT`, `RANK.AVG`, `PERCENTILE.EXC`, `QUARTILE.EXC`,
  `CORREL`, `COVARIANCE.P`, `COVARIANCE.S`, `SLOPE`, `INTERCEPT`, `RSQ`,
  `FORECAST.LINEAR`; financial `SLN`, `SYD`, `EFFECT`, `NOMINAL`, `MIRR`,
  `XNPV`, `XIRR`; and text/info `CLEAN`, `UNICHAR`, `UNICODE`, `ISNONTEXT`,
  `T`.
- **Workbook metadata functions** — added `SHEET`, `SHEETS`, `FORMULATEXT`,
  `ISFORMULA`, and `CELL` via an optional `formula.MetaResolver` (implemented
  by the engine live source and snapshots) covering address, coordinates,
  contents, type, custom column width, and number-format summary codes.
  `CELL` returns defaults for unmodeled alignment/protection fields and
  `#VALUE!` for unsupported info types such as `filename`.
- **Extended golden fixture corpus** — added
  `formula/testdata/extended_golden.json` with 69 LibreOffice-headless
  differential-smoke cases covering probability distributions, `DB`/`DDB`,
  extended v2 statistics/date/financial/text functions, and Tier 1 helpers
  (`AGGREGATE`, `ISREF`, `AREAS`, `HYPERLINK`, `INFO("recalc")`), bringing the
  checked-in corpus to 166 cases across 6 fixtures. Environment-dependent or
  LibreOffice-unsupported cases remain hand tests until the Excel VM
  regenerates authoritative fixtures.
- **Localized formula I/O** — expanded `format.InputLocale` with
  `ArgSep`/`ArrayColSep`/`ArrayRowSep`/`CurrencySymbol`/`CaseLocale`/
  `FuncAliases` plus `WithDefaults`, en-US/de-DE/fr-FR tables with German and
  French function/boolean aliases, and `format.German`/`format.French` date
  name tables. Added `formula.TranslateLocalized`, `formula.ParseLocalized`,
  and `formula.ToLocalized` for canonical en-US ↔ localized formula
  translation, `Workbook.SetLocalizedFormula`, locale-derived `NUMBERVALUE`
  defaults, locale currency-prefix handling in `VALUE`, and Turkish
  dotted/dotless I casing for `UPPER`/`LOWER` via `CaseLocale`.
- **A1↔R1C1 formula translation** — added `formula.ToR1C1(src, sheets, anchor)`
  and `formula.FromR1C1(src, anchor)` for converting cell/range references
  between A1 and R1C1 notation relative to an anchor cell, preserving absolute
  markers, sheet qualifiers, strings, structured references, function names,
  and operators; out-of-bounds relative targets become `#REF!`.
- **Interner byte ceiling & epoch sweep** — added `intern.MaxInternedBytes`
  (512 MB default), `TryIntern` ceiling checks, byte accounting (`Bytes`,
  `SetMaxBytes`, `NeedsSweep` at 85%), epoch tracking (`SetEpoch`, `LastSeen`,
  `SweepEpoch`), and engine APIs `SetMaxInternedBytes`, `InternedBytes`, and
  `SweepInterner`. `Calculate` sweeps automatically at the threshold, pins
  strings reachable from current cells/formulas and weakly tracked live
  snapshots, prunes stale compiled programs, and returns `#NUM!` for formula
  strings that exceed the hard ceiling.
- **Tier 1 helpers** — added `AGGREGATE` (reference functions 1–13, array
  functions 14–19 with `k`, options 0–7 with nested `SUBTOTAL`/`AGGREGATE`
  skipping via formula metadata and error ignoring), `ISREF`, `INFO`,
  `AREAS`, `SINGLE`, and `HYPERLINK`.
- **Probability distributions & depreciation** — added `NORM.DIST`,
  `NORM.INV`, `NORM.S.DIST`, `NORM.S.INV`, `T.DIST`, `T.INV`, `CHISQ.DIST`,
  and `F.DIST` (erf-based normal CDF, Acklam+Halley normal quantile,
  regularized incomplete beta/gamma via Lentz continued fractions), plus
  fixed-declining `DB` and double-declining `DDB` with Excel's validation and
  salvage-floor behavior.
- **Deterministic volatile `RAND`/`RANDBETWEEN`** — added `RAND` and
  `RANDBETWEEN` backed by a ChaCha8 stream seeded from
  `(seed, epoch, anchor cell)`. `VM.SetRandomSeed(seed, epoch)` and
  `Workbook.SetSeed`/`Epoch` control reproducibility; `Calculate` bumps the
  epoch each wave so values refresh while staying reproducible, and volatile
  calls are memoized per top-level evaluation so dynamic-dependency convergence
  passes and repeated references agree on one value.

### Fixed

- **Fuzzing and corpus hardening fixes** — undoing an overlapping CSE array
  footprint no longer clears formulas/cells owned by another active spill or
  CSE array record; full-state undo/redo recompiles a missing formula program
  when redo restores a formula cell; SCC scheduling ignores edges to cells
  outside the current wave and missing-program conditions return errors instead
  of panicking; failed `SetArrayFormula` replacements no longer clear the
  existing footprint before validation; spill blocking treats CSE array
  footprints as occupied independent of commit order and spill cleanup
  preserves cells owned by another spill/CSE footprint; `SEQUENCE` and
  `RANDARRAY` poll cancellation before and during array generation (bringing
  cancellation latency under 500 µs); and the `.xlsx` writer emits style-only
  empty cells (`<c r="..." s="..."/>`) so styled blank cells round-trip.
- `encodeOOXMLText` now escapes literal `_xHHHH` prefixes even without a
  trailing underscore, so a following escaped control character cannot complete
  an unintended `_xHHHH_` sequence on decode (found by
  `FuzzOOXMLTextRoundTrip`).
- Compiled formula programs are cached per (formula text, sheet), so the same
  formula text on different sheets no longer shares relative references.
- `PMT` with `nper = 0` now returns `#NUM!` (oracle-verified) instead of
  `#DIV/0!`.

### Known limitations

- Defined-name bodies that use syntax the parser does not accept are skipped
  on `.xlsx` import rather than failing the file.
- Workbook-level names compile unqualified cell references against Sheet1;
  write sheet-qualified bodies (`Sheet1!A1`) for portable global names.
- Three-dimensional ranges across sheets (`Sheet1:Sheet3!A1`) are rejected;
  cross-sheet rectangles on a single sheet are supported.
- Styles are preserved for imported workbooks, but authoring brand-new styles
  is not supported until a style builder lands; outline levels are not modeled
  yet.
- Row heights round-trip only for rows that contain cells; a custom height on a
  completely empty row is dropped.
- Table definitions round-trip name, range, header/totals rows, and column
  names; table styles, filters/sort state, and calculated-column metadata are
  not modeled. A structured reference addresses one table area per reference
  (no multi-area unions).
- `INDIRECT`/`OFFSET` dynamic dependencies converge through extra passes capped
  at twice the formula-cell count plus 4; pathological oscillating dynamic dependencies stop
  at the pass cap. Dynamic edges are recomputed on each `Calculate`.
- Lookup hash caching requires a `RangeVersionSource`; custom `CellSource`
  implementations without one fall back to linear scans. The cache holds at
  most 64 range/version entries per VM and clears when full.
- `SUBTOTAL` cannot exclude nested `SUBTOTAL` results from a range yet, because
  ranges expose only evaluated values.
- `RAND`/`RANDBETWEEN`/`RANDARRAY` are deterministic from `(workbook seed,
  epoch, anchor)` by design rather than OS entropy; use `Workbook.SetSeed` to
  vary streams. `CELL` covers common metadata info types including
  `CELL("filename")` and `D1`–`D9` date/time classification in
  `CELL("format")`; alignment and protection metadata are not modeled.
- OpenTelemetry span export is deferred to preserve the zero-dependency rule;
  telemetry is exposed through `EngineStats`/`RecalcPatch`.
- Dynamic-array spills, CSE array formulas, `LET`/`LAMBDA`, and combinators are
  evaluated in sequential passes or parallel ready layers; blocked spill
  anchors retry on each full `Calculate`. `#` accepts single-cell anchors,
  exact spill/CSE footprints, and array-valued expressions; other multi-cell
  references yield `#REF!`. `TYPE` still reports `64` for a multi-cell
  reference or array.
- Spilled footprints round-trip through `.xlsx` as dynamic arrays using
  `<f t="array" ref="...">`, `cm` indices, and `xl/metadata.xml` `XLDAPR`
  `fDynamic="1"` records, restoring dynamic spill semantics on reload. Legacy
  CSE array formulas imported without that metadata keep their fixed footprint
  by design.
- Non-tail closure recursion is bounded by `MaxNestingDepth` and tail calls by
  `MaxTailIterations`, both returning `#NUM!` on exhaustion. Lambda-valued
  defined names are callable only when the name exists at formula compile time
  (re-set the formula after adding a new name).
- `NUMBERVALUE` follows the VM input-locale separators (defaulting to en-US
  `.`/`,`) and accepts explicit separator overrides.

## [0.1.0] - 2026-12-13

Initial development snapshot: the compute core works end to end but the public
API is still pre-1.0 and may change in minor releases.

### Added

- **Compute core** — bit-packed `CellCoord`, invariant-checked `CellValue`,
  single-tier object slab, tile storage with copy-on-write snapshots, and a
  string interner.
- **Formula pipeline** — lexer, Pratt parser with precedence and nesting caps,
  bytecode compiler with lazy thunks, and a stack VM with range references and
  error propagation.
- **Engine** — workbook API (`SetValue`/`SetFormula`/`Calculate`/`Get`),
  dependency graph, SCC-based recalculation with cycle zeroing, change patches,
  and immutable published snapshots.
- **`.xlsx` I/O** — minimal reader/writer covering values and formulas with
  round-trip tests.
- **`pkg/format`** — `General`, four-section numeric formats, conditional
  sections, grouping and trailing-comma scaling, fractions, scientific
  notation, date/time tokens, text sections, locale seams for names and input
  separators, and width-aware `*` fill (`NumberWidth`).
- **Built-in functions (~87)** — aggregates and criteria (`SUMIF(S)`,
  `COUNTIF(S)`, `AVERAGEIF(S)`), lookup (`VLOOKUP`, `INDEX`, `MATCH`), date
  serials, text (`TEXT`, `TEXTJOIN`, `VALUE`, `SEARCH`, `SUBSTITUTE`, …), math,
  and statistics (`MEDIAN`, `MODE.SNGL`, `STDEV.*`, `VAR.*`, `LARGE`, `SMALL`,
  `RANK.EQ`, `PERCENTILE.INC`, `QUARTILE.INC`).
- **Tests** — unit and integration suites, `-race` coverage, and a golden
  fixture harness. The first fixture (`stats_golden.json`) is generated by
  LibreOffice headless as a differential-smoke oracle; the Excel VM remains the
  final parity gate.

### Notes

- Pre-1.0: incompatible changes may land in minor releases.
- Reaching the roadmap's v1 compute-core gate publishes `1.0.0`.
