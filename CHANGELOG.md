# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). The current version
lives in [`VERSION`](./VERSION); see [`VERSIONING.md`](./VERSIONING.md) for the
release policy.

## [Unreleased]

### Added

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

- Compiled formula programs are cached per (formula text, sheet), so the same
  formula text on different sheets no longer shares relative references.
- `PMT` with `nper = 0` now returns `#NUM!` (oracle-verified) instead of
  `#DIV/0!`.

### Known limitations

- Defined-name bodies that require `LAMBDA` or other syntax the parser does
  not accept are skipped on `.xlsx` import rather than failing the file; names
  in call position (`MyName(5)`) wait for v3.
- Workbook-level names compile unqualified cell references against Sheet1;
  write sheet-qualified bodies (`Sheet1!A1`) for portable global names.
- Three-dimensional ranges across sheets (`Sheet1:Sheet3!A1`) are rejected;
  cross-sheet rectangles on a single sheet are supported.
- Styles are preserved for imported workbooks, but authoring brand-new styles
  is not supported until a style builder lands; hidden rows/columns and outline
  levels are not modeled yet.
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
  vary streams. `CELL` covers common metadata info types; `CELL("filename")`,
  alignment, and protection metadata are not modeled, and `CELL("format")` is a
  summary-code approximation.
- v4 concurrency covers deterministic worker-pool layer evaluation, iterative
  SCC solving, cooperative cancellation with rollback, closure dependency edges,
  and range numeric scan fast paths. Still deferred: two-tier
  `TransientSlab`/`DurableSlab` copy-promotion with pin sets, promoted
  `ColumnSegment` storage/`BlockColumnSegment`, `PrecisionAsDisplayed`,
  `CalcManual`/`CalcAutoExceptTables` dirty batching, and
  `EngineStats`/OTel telemetry. Benchmark baselines are recorded, but the
  architecture's strict latency targets are not all met yet.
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
- `NUMBERVALUE` defaults to the en-US `.`/`,` separators; the locale seam
  arrives with the v2 input-locale work.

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
