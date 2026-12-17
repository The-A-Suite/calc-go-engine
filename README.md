# calc-go-engine

**Status: under active development. Pre-1.0 (`0.1.0`), API unstable, not
production-ready.**

A headless, embeddable, Excel-compatible calculation engine written in Go:
formula parsing and evaluation, a workbook model with dependency-driven
recalculation, Excel number/date formatting, and a practical `.xlsx` subset.

> This project is a work in progress. Capabilities are delivered version by
> version (see [`docs/VERSIONS.md`](docs/VERSIONS.md)). Expect incomplete
> features and breaking API changes, including in minor releases. Do not use it
> in production yet.

---

## What works today

- **Core model** — bit-packed `cell.Coord`, invariant-checked `cell.CellValue`,
  64×64 tiles with populated masks, copy-on-write snapshots, generational slab,
  concurrent string interner with a 512 MB configurable byte ceiling, epoch
  sweeping, and snapshot pinning.
- **Formula pipeline** — en-US lexer, Pratt parser, bytecode compiler, stack VM,
  scalar and range references, lazy arguments, error propagation.
- **Workbook engine** — set values/formulas, full recalculation in dependency
  order, cycles zeroed, sorted change patches, immutable snapshots. Dynamic
  `OFFSET`/`INDIRECT` references converge through extra passes, and
  `TODAY`/`NOW` freeze to one timestamp per `Calculate` wave.
- **Dynamic arrays & spills** — array results spill from their anchor into ghost
  cells with deterministic upper-left-first conflict resolution, `#SPILL!` for
  blocked anchors, ghost read/write protection (`ErrSpillProtected`), the `A1#`
  spill reference operator, and `SetArrayFormula` for fixed CSE footprints.
- **Concurrency & iterative solving** — deterministic worker-pool evaluation of
  independent dependency layers (`SetWorkers`, chunked work queue, private
  string interning with sorted coordinator commit), iterative circular-reference
  solving (`SetIterative`, xlsx `calcPr` round-trip), cooperative cancellation
  with pre-wave rollback (`CalculateContext`), static graph/schedule caching,
  closure-body dependency edges, and fast tile-based range scans/numeric
  aggregations.
- **`LET`/`LAMBDA` & combinators** — lexical scopes, capture-by-value closures,
  currying, optional bracketed parameters with `ISOMITTED`, defined-name and
  LET recursion, tail-call trampolining, plus `MAP`, `REDUCE`, `SCAN`, `BYROW`,
  `BYCOL`, and `MAKEARRAY`.
- **224 built-in functions** — aggregates and criteria, statistics/regression,
  text, math, information, date/time, lookup/reference, financial, lazy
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
  the `@` implicit-intersection operator, and A1↔R1C1 reference translation
  (`formula.ToR1C1`/`formula.FromR1C1`).
- **Localized formula I/O** — en-US/de-DE/fr-FR `format.InputLocale` tables
  (decimal/thousands/argument/array separators, currency symbol, function and
  boolean aliases), `formula.TranslateLocalized`/`ParseLocalized`/`ToLocalized`,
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
  scientific notation, text sections, locale names, width-aware fill.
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
  number-format summary, and defaults for alignment/protection fields) backed
  by an optional `MetaResolver` implemented by the engine live source and
  snapshots.
- **`.xlsx` subset** — multiple sheets, values, formulas with cached values
  (shared formulas translated on read), inline/shared strings, defined names,
  table definitions, styles and number formats (preserved), merged cells,
  column widths, row heights, and frozen panes.
- **Verification** — unit/integration tests, `-race` coverage, 166 checked-in
  golden fixture cases, `BenchmarkVLookupTable_50k` and
  `BenchmarkDynamicArraySpill_10k` baselines, and CI.

## Not implemented yet

- Legacy CSE array formulas imported without dynamic-array metadata keep a
  fixed footprint (dynamic arrays with `cm`/`XLDAPR` metadata round-trip
  dynamically).
- Remaining v4 work: two-tier slab copy-promotion/pin sets, promoted
  `ColumnSegment` storage, `PrecisionAsDisplayed`, manual/batched calc modes,
  and strict architecture benchmark targets.
- Structural edits, copy/paste, undo/redo, goal seek (v5).
- Full `.xlsx` fidelity: charts, pivots, images, comments, VBA, unknown-part
  passthrough.

See [Known limitations](DOCUMENTATION.md#17-known-limitations) for details.

---

## Requirements

- Go **1.27.5** (pinned in [`go.mod`](go.mod))
- No third-party dependencies

## Build and test

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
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

| Package | Purpose |
|---|---|
| `cell` | Coordinates, values, coercion, error codes, date serials |
| `engine` | Workbook, calculation, defined names, styles, sheet metadata |
| `formula` | Lexer, parser, compiler, VM, built-ins |
| `intern` | Concurrent string interner |
| `pkg/format` | Excel number/date/text formatter |
| `storage` | Tiles, tile keys, generational object slab |
| `xlsx` | OOXML `.xlsx` reader/writer |

## Documentation

- [DOCUMENTATION.md](DOCUMENTATION.md) — complete project reference: all
  packages, APIs, functions, opcodes, tests, and limitations.
- [Architecture specification](docs/calc-go-engine-architecture.md)
- [Version roadmap](docs/VERSIONS.md)
- [v1 scope boundary](docs/V1-SCOPE.md)
- [Test oracle strategy](docs/TEST-ORACLE.md)
- [Changelog](CHANGELOG.md)

## Versioning

The project follows Semantic Versioning, but while it is pre-1.0 the public API
is deliberately unstable. See [`VERSIONING.md`](VERSIONING.md) and
[`CHANGELOG.md`](CHANGELOG.md).

## License

[PolyForm Internal Use License 1.0.0](LICENSE). Free for internal use,
including commercial internal use; third-party distribution is not permitted.
This is not an OSI open-source license.
