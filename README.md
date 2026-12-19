# calc-go-engine

**Status: version `1.5.0` — Production Readiness hardening complete under the documented scope limits. API remains pre-2.0 and may change in minor releases.**

A headless, embeddable, Excel-compatible calculation engine written in Go:
formula parsing and evaluation, a workbook model with dependency-driven
recalculation, Excel number/date formatting, and a practical `.xlsx` subset.

> Capabilities are delivered version by version (see
> [`docs/IMPLEMENTATION_PLAN.md`](docs/IMPLEMENTATION_PLAN.md)). Incompatible
> public API changes follow [`VERSIONING.md`](VERSIONING.md); see
> [Scope limits and future work](#scope-limits-and-future-work) for documented
> limits before adopting in production.

***

## What works today

- **Core model** — bit-packed `cell.Coord`, invariant-checked `cell.CellValue`,
  64×64 tiles with populated masks, copy-on-write snapshots, generational slab,
  concurrent string interner with a 512 MB configurable byte ceiling, epoch
  sweeping, and snapshot pinning.
- **Formula pipeline** — en-US lexer, Pratt parser, bytecode compiler, stack VM,
  scalar and range references, lazy arguments, error propagation.
- **Workbook engine** — set values/formulas, dependency-ordered recalculation,
  cycles zeroed, sorted change patches, immutable snapshots. Incremental
  dirty-set recalculation tracks changed inputs through a cached reverse
  precedence index (direct refs, ranges, defined names, structured refs,
  spill/CSE/data-table footprints) and handles volatile/dynamic formulas,
  dynamic-array spills, and data tables without falling back to full-workbook
  waves: volatile cells reseed each wave, dynamic dependencies converge through
  extra passes, and spill-footprint growth expands the dirty closure.
  Calculation modes (`CalcManual` default, `CalcAuto`,
  `CalcAutoExceptTables`), `BeginBatch`/`CommitBatch` coalescing,
  `EngineStats.PendingDirtyCount`, and `PrecisionAsDisplayed` rounding are
  exposed on the workbook. Dynamic `OFFSET`/`INDIRECT` references converge
  through extra passes, and `TODAY`/`NOW` freeze to one timestamp per
  `Calculate` wave. Diagnostics APIs expose `Precedents`/`Dependents`,
  `SpillBlocker` (the cell blocking a `#SPILL!` anchor),
  `SetFileName`/`FileName`/`SheetName`, and positioned `formula.ParseError`
  values from formula parses. `Display`/`DisplayWithOptions` return formatted
  text plus structured format metadata (colors, conditional sections,
  accounting padding/fill); data tables (`SetDataTable`, `=TABLE(...)`), named
  scenarios (`SetScenario`/`EvaluateScenario`), pivot-table models with
  `GETPIVOTDATA` resolution, and `GoalSeekWithOptions` cover what-if analysis.
- **Dynamic arrays & spills** — array results spill from their anchor into ghost
  cells with deterministic upper-left-first conflict resolution, `#SPILL!` for
  blocked anchors, ghost read/write protection (`ErrSpillProtected`), the `A1#`
  spill reference operator, and `SetArrayFormula` for fixed CSE footprints.
- **Concurrency & iterative solving** — deterministic worker-pool evaluation of
  independent dependency layers (`SetWorkers`, chunked work queue, private
  string interning with sorted coordinator commit), iterative circular-reference
  solving (`SetIterative`, xlsx `calcPr` round-trip), cooperative cancellation
  with pre-wave rollback (`CalculateContext`), static graph/schedule caching,
  closure-body dependency edges, fast tile-based range scans/numeric
  aggregations, and `EngineStats`/`RecalcPatch` telemetry.
- **Structure, editing & what-if** — transactional `InsertRows`/`DeleteRows`/
  `InsertCols`/`DeleteCols`/`DeleteSheet` with formula and defined-name
  reference rewriting, `CopyRange`/`MoveRange` (including cross-sheet cut/paste
  with qualified reference rewriting), `PasteSpecial` (values/formulas/
  formats/column widths/transpose/skip blanks, including transposed formula
  reference rewriting), `FillSeries` (copy, linear,
  day, weekday, month-name/date, year), `SortRange` with formula translation,
  `FindAll`/`FindReplace`, `ClearContents`/`ClearFormats`, merged-cell write
  redirection (`MergeCells`/`UnmergeCells`), sheet visibility
  (visible/hidden/veryHidden), hidden rows/columns feeding
  `SUBTOTAL`/`AGGREGATE`, sheet/workbook-structure protection flags with
  legacy and modern OOXML password-hash modeling (`PasswordHash`,
  `SetSheetProtectionPassword`, `VerifySheetPassword`,
  `SetWorkbookStructurePassword`, `VerifyWorkbookStructurePassword`),
  copy-on-write undo/redo (`Undo`/`Redo`, grouped commands, undo depth cap,
  `EditCommand` pin sets, redo-tail truncation), Brent `GoalSeek` and
  `GoalSeekWithOptions` (`#REF!`/rollback safety, explicit brackets), 1D/2D
  `{=TABLE(...)}` data tables (`CalcAutoExceptTables` deferral, `.calcbin` and
  OOXML `<f t="dataTable">` round-trip), and named scenario
  evaluation/state restoration with `.calcbin`/`.xlsx` persistence.
- **App/analytics enablement** — JSON-friendly patch and viewport projections
  (`EncodePatch` → `PatchUpdate`/`CellUpdate`/`CellValueData`;
  `ViewportCells` → sparse `DisplayCell` with resolved values, display text,
  and JSON-tagged format metadata), plus an optional zero-dependency `columnar`
  package for nullable typed columns, filter/select/take/sort, aggregates,
  grouped aggregation, and snapshot range/Excel-table bridges.
- **Persistence** — versioned `.calcbin` binary snapshots
  (`MarshalCalcBin`/`UnmarshalCalcBin`, `FuncTableHash`, SHA-256 checksum;
  scenarios, data tables, and protection hashes included), `.xlsx` data-table
  (`<f t="dataTable">`), scenario (`<scenarios>`), and protection password-hash
  round-trip, plus `.xlsx` unknown-part passthrough.
- **`LET`/`LAMBDA` & combinators** — lexical scopes, capture-by-value closures,
  currying, optional bracketed parameters with `ISOMITTED`, defined-name and
  LET recursion, tail-call trampolining, plus `MAP`, `REDUCE`, `SCAN`, `BYROW`,
  `BYCOL`, and `MAKEARRAY`.
- **246 built-in functions** — aggregates and criteria, statistics/regression
  (including `AVEDEV`/`DEVSQ`), text, math (including rounding, combinatorics,
  and trig/hyperbolic), information, date/time, lookup/reference (including
  `LOOKUP` and `GETPIVOTDATA`), financial, lazy
  `IF`-family, deterministic `RAND`/`RANDBETWEEN`/`RANDARRAY`, and dynamic-array
  shaping (`SEQUENCE`, `FILTER`, `SORT`, `SORTBY`, `UNIQUE`, `HSTACK`,
  `VSTACK`, `TOCOL`, `TOROW`, `WRAPCOLS`, `WRAPROWS`, `TAKE`, `DROP`, `EXPAND`,
  `CHOOSECOLS`, `CHOOSEROWS`), text shaping (`TEXTSPLIT`, `TEXTBEFORE`,
  `TEXTAFTER`, `VALUETOTEXT`, `ARRAYTOTEXT`), and array-aware `MMULT`,
  `TRANSPOSE`, and `COUNTBLANK`.
- **Defined names** — workbook and sheet-local scope, name-to-name composition,
  cycle detection.
- **Cross-sheet references** — `Sheet2!A1`, quoted `'My Sheet'!A1`, and
  sheet-qualified ranges.
- **Structured table references** — `Table1[Amount]`,
  `[[#Headers],[Amount]]`, `[#Data]`/`[#Totals]`/`[#All]`, `[@Column]`,
  column ranges, implicit `[@Column]` refs, bare table names, and `.xlsx`
  table-part round-tripping.
- **Modern formula compatibility** — `_xlfn.`/`_xlfn._xlws.` function prefixes,
  the `@` implicit-intersection operator, whole-column/whole-row references
  (`A:A`, `1:1`) and union references (`(A1:A2,B1:B2)`), and A1↔R1C1 reference
  translation including row/column shorthand (`formula.ToR1C1`/
  `formula.FromR1C1`).
- **Localized formula I/O** — en-US/de-DE/fr-FR `format.InputLocale` tables
  (decimal/thousands/argument/array separators, currency symbol, function and
  boolean aliases, localized error literals such as `#WERT!`/`#VALEUR!`),
  `formula.TranslateLocalized`/`ParseLocalized`/`ToLocalized`,
  `Workbook.SetLocalizedFormula`, locale-aware `NUMBERVALUE`/`VALUE`/
  `UPPER`/`LOWER` (including Turkish I casing), and German/French date-name
  tables.
- **Array constants & lifting** — `{1,2;3,4}` constants, element-wise
  broadcasting for operators and scalar functions, array `IF`/`IFERROR`/`IFNA`,
  and array-aware reducers (`AND`/`OR`/`XOR`, `SUMPRODUCT`, `MMULT`,
  `TRANSPOSE`, `COUNTBLANK`). Top-level arrays scalarize to top-left until v3
  spills.
- **Date systems** — 1900 and 1904 epochs, including the phantom 1900 leap day.
- **Formatting** — General, four-section number formats, dates/times, fractions,
  scientific notation, text sections, locale names, width-aware fill,
  LCID-tag overrides (`[$-409]`, `[$-407]`, `[$-411]`, …), CJK `aaa`/`aaaa`
  weekday tokens, Japanese era tokens (`[$-1010411]`/`[$-411]`), arithmetic
  Hijri (`[$-1070000]`) and Thai Buddhist (`[$-41E]`) calendars,
  locale decimal/grouping separators, structured display metadata
  (`FormatMeta`/`SectionMeta`/`DisplayResult`), and a bounded compiled-format
  LRU cache (`CompileFormatCached`, default 256 entries).
- **Lookup caching** — exact-match `MATCH`/`VLOOKUP`/`HLOOKUP`/`XLOOKUP`/`XMATCH`
  reuse a versioned hash index keyed by `(range, RangeVersion)`; wildcard/empty/
  error edge cases fall back to linear semantics, with a
  `BenchmarkVLookupTable_50k` baseline.
- **Extended v2 functions** — `DAYS360`, `WEEKNUM`, `ISOWEEKNUM`, `DATEVALUE`,
  `TIMEVALUE`, `YEARFRAC`, `NETWORKDAYS.INTL`, `WORKDAY.INTL`, `MINIFS`,
  `MAXIFS`, `MODE.MULT`, `RANK.AVG`, `PERCENTILE.EXC`, `QUARTILE.EXC`,
  `CORREL`, `COVARIANCE.P`/`.S`, `SLOPE`, `INTERCEPT`, `RSQ`,
  `FORECAST.LINEAR`, `SLN`, `SYD`, `DB`, `DDB`, `EFFECT`, `NOMINAL`, `MIRR`,
  `XNPV`, `XIRR`, `CLEAN`, `UNICHAR`, `UNICODE`, `ISNONTEXT`, `T`, `MUNIT`,
  `NORM.DIST`, `NORM.INV`, `NORM.S.DIST`, `NORM.S.INV`, `T.DIST`, `T.INV`,
  `CHISQ.DIST`, `F.DIST`, `AGGREGATE`, `ISREF`, `INFO`, `AREAS`, `SINGLE`,
  and `HYPERLINK`.
- **Workbook metadata functions** — `SHEET`, `SHEETS`, `FORMULATEXT`,
  `ISFORMULA`, and `CELL` (address, coordinates, contents, type, width,
  number-format summary including `D1`–`D9` date/time codes, `filename`, and
  defaults for alignment/protection fields) backed by an optional
  `MetaResolver`/`WorkbookInfoResolver` implemented by the engine live source
  and snapshots.
- **`.xlsx` fidelity** — multiple sheets, values, formulas with cached values
  (shared formulas translated on read and size-gated `t="shared"` compression
  on write), streaming worksheet XML decoding with one read per sheet for
  cells/metadata/tables, inline/shared strings, defined names, table
  definitions, styles and number formats (preserved), merged cells, column
  widths, row heights, frozen panes, `_xHHHH_` escaping,
  `xml:space="preserve"`, `_xlfn.` prefix restore on save, dynamic-array
  metadata, verbatim pass-through of unknown ZIP parts, content types,
  relationships, and unknown worksheet/workbook XML elements, opaque
  preservation of unsupported formulas with their cached values, per-cell
  rich-text run preservation, and source table XML preservation with range
  patching.
- **Verification** — 368 Go test functions across 102 `_test.go` files,
  `-race` coverage, 648 checked-in Excel-authored golden fixture cases across
  14 JSON fixtures generated from desktop Microsoft Excel 16.0 via
  `tools/oracle` (`TestGoldenCorpusSize` enforces the 500+ gate), a 12-file
  LibreOffice-generated `.xlsx` corpus plus a 21-file Apache POI real-world
  corpus (`SOURCES.json`, charts/chart sheets, pivots, tables, comments,
  validations, shared formulas, Unicode sheet names, dynamic arrays) with
  two-pass round-trip idempotence; all 33 exported corpus workbooks reopen
  cleanly in desktop Excel (`tools/oracle/reopen.sh`, Excel 16.0 build 20625),
  5 fuzz targets (including engine `FuzzFormulaEngine`, 31.1M-execution
  1-hour campaign clean plus a 10-minute/5.4M-execution post-fix hardening
  campaign clean with saved parity seeds), 12 benchmarks
  (`BenchmarkVLookupTable_50k`, `BenchmarkDynamicArraySpill_10k`, the §12.2
  targets met on the `GOMAXPROCS=6` gate: worst `BenchmarkLinearChain_100k`
  24.28 ms, `BenchmarkFanOut_100k` 14.73 ms, `BenchmarkColumnarSum_1M`
  1.32 ms, and the Production Readiness blocker benchmarks; 10/10 sign-off
  checks pass), a repeatable multi-trial sign-off harness
  (`go run ./tools/benchsignoff`), and CI.

## Scope limits and future work

### Deliberate scope limits

- Legacy CSE array formulas imported without dynamic-array metadata keep a
  fixed footprint (Excel-compatible); dynamic arrays carrying `cm`/`XLDAPR`
  metadata round-trip dynamically.
- `CalcAutoExceptTables` defers data-table bodies until `RecalculateTables` or
  an explicit `Calculate`; explicit calculation flushes deferred table work.
- OpenTelemetry span export is deferred to preserve the zero-dependency
  guarantee; telemetry is exposed through `EngineStats` and `RecalcPatch`.
- `columnar` tables are optional in-memory analytics views (float64/bool/string
  columns, null masks): they are not formula-addressable and are not persisted
  by `.xlsx`/`.calcbin`. The serialization/viewport APIs are read-only
  projections, and the Wails/UI app track remains a separate repository.
- Protection flags, legacy/modern password hashes, and per-permission
  `SheetProtectionOptions` (format/insert/delete/sort/auto-filter/pivot flags)
  plus workbook lock flags round-trip through `.xlsx` and `.calcbin`; fine-
  grained per-cell locked/unlocked style enforcement remains coarse headless
  protection. Hidden-column metadata is preserved; `SUBTOTAL`/`AGGREGATE`
  hidden filtering applies to hidden rows, matching Excel.
- Pivot-table models are read-only inputs for `GETPIVOTDATA` (loaded from OOXML
  pivot caches on `.xlsx` read or set via `SetPivotTable`); pivot refresh and
  pivot-layout editing are not modeled. Chart rendering/editing remains in the
  separate UI track.
- OOXML `<f t="dataTable">` and `<scenarios>` blocks round-trip through `.xlsx`;
  scenario groups are per-sheet and limited to inputs on that sheet, while
  `.calcbin` preserves cross-sheet scenario inputs. Data-table body cells are
  cached values and are recalculated on load/refresh.
- `.xlsx` unknown parts are preserved verbatim; elements inside preserved sheet
  XML that reference non-hyperlink relationships rely on their original
  relationship IDs, and generated tables avoid those IDs.

### Release status and future work

- `1.5.0` (2026-12-19) completes the Production Readiness hardening gate:
  `-race` suite, golden/corpus round-trips, desktop Excel reopen, pinned
  `GOMAXPROCS=6` multi-trial benchmarks, and `FuzzFormulaEngine` hardening are
  recorded in
  [`docs/IMPLEMENTATION_PLAN.md`](docs/IMPLEMENTATION_PLAN.md#gate-evidence-status).
- Optional future work (policy or separate app track): OTel span export if the
  dependency policy changes, UI/pivot/chart editing, and pivot refresh.

See [Known limitations](docs/PROJECT_DOCUMENTATION.md#17-known-limitations) for details.

***

## Requirements

- Go **1.27.5** (pinned in [`go.mod`](go.mod))
- No third-party dependencies

## Build and test

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
go run ./tools/benchsignoff   # repeatable multi-trial benchmark sign-off
```

## Quick start

```go
package main

import (
    "fmt"

    "github.com/The-A-Suite/calc-go-engine/cell"
    "github.com/The-A-Suite/calc-go-engine/engine"
)

func main() {
    wb := engine.New() // one sheet: "Sheet1"

    _ = wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(2)) // A1
    _ = wb.SetFormula(cell.MakeCoord(0, 1, 0), "=A1*3")        // A2

    if _, err := wb.Calculate(); err != nil {
        panic(err)
    }
    fmt.Println(wb.Get(cell.MakeCoord(0, 1, 0)).Num) // 6
}
```

```go
wb, err := xlsx.Open("input.xlsx")
if err == nil {
    wb.Calculate()
    _ = xlsx.Save(wb, "output.xlsx")
}
```

## Packages

| Package      | Purpose                                                      |
| ------------ | ------------------------------------------------------------ |
| `cell`       | Coordinates, values, coercion, error codes, date serials     |
| `columnar`   | Optional nullable typed column tables for analytics          |
| `engine`     | Workbook, calculation, names, styles, sheet metadata        |
| `formula`    | Lexer, parser, compiler, VM, built-ins                       |
| `intern`     | Concurrent string interner                                   |
| `pkg/format` | Excel number/date/text formatter                             |
| `storage`    | Tiles, tile keys, generational object slab                   |
| `xlsx`       | OOXML `.xlsx` reader/writer                                  |

## Documentation

- [How to Use (Tutorial)](HOW_TO_USE.md) — step-by-step tutorial with runnable
  examples for workbooks, formulas, editing, what-if, pivots, formatting,
  protection, persistence, and analytics.
- [Project Specifications](docs/PROJECT_SPECIFICATIONS.md) — functional and
  non-functional requirements, UI/UX design, data storage design, API spec.
- [Architecture and Structure](docs/ARCHITECTURE_AND_STRUCTURE.md) — system
  design, package/module structure, subsystem architecture.
- [Implementation Plan](docs/IMPLEMENTATION_PLAN.md) — v1–v5 roadmap, gates,
  current status, remaining work.
- [Test Plan + Test Cases](docs/TEST_PLAN.md) — oracle strategy, golden/corpus
  fixtures, fuzzing, benchmarks, full test inventory.
- [Project Documentation](docs/PROJECT_DOCUMENTATION.md) — complete reference:
  all packages, APIs, functions, opcodes, tests, and limitations.
- [Contributing](CONTRIBUTING.md) — build/test workflow, adding a built-in
  function, golden oracle, and corpus conventions.
- [Changelog](CHANGELOG.md)
- [Versioning Policy](VERSIONING.md)

## Versioning

The project follows Semantic Versioning, but while it is pre-1.0 the public API
is deliberately unstable. See [`VERSIONING.md`](VERSIONING.md) and
[`CHANGELOG.md`](CHANGELOG.md).

## License

[PolyForm Internal Use License 1.0.0](LICENSE). Free for internal use,
including commercial internal use; third-party distribution is not permitted.
This is not an OSI open-source license.
