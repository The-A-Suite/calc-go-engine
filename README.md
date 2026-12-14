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
  concurrent string interner.
- **Formula pipeline** — en-US lexer, Pratt parser, bytecode compiler, stack VM,
  scalar and range references, lazy arguments, error propagation.
- **Workbook engine** — set values/formulas, full recalculation in dependency
  order, cycles zeroed, sorted change patches, immutable snapshots.
- **134 built-in functions** — aggregates and criteria, statistics, text, math,
  information, date/time, lookup/reference, financial, and lazy `IF`-family
  functions.
- **Defined names** — workbook and sheet-local scope, name-to-name composition,
  cycle detection.
- **Cross-sheet references** — `Sheet2!A1`, quoted `'My Sheet'!A1`, and
  sheet-qualified ranges.
- **Date systems** — 1900 and 1904 epochs, including the phantom 1900 leap day.
- **Formatting** — General, four-section number formats, dates/times, fractions,
  scientific notation, text sections, locale names, width-aware fill.
- **`.xlsx` subset** — multiple sheets, values, formulas with cached values,
  inline/shared strings, defined names, styles and number formats (preserved),
  merged cells, column widths, row heights, and frozen panes.
- **Verification** — unit/integration tests, `-race` coverage, 97 checked-in
  golden fixture cases, and CI.

## Not implemented yet

- Dynamic arrays, spills, `LET`/`LAMBDA`, and array combinators (v3).
- `RAND`/`RANDBETWEEN`, `CELL`, `TRANSPOSE`, `COUNTBLANK`.
- Structured table references and `_xlfn.`/`@` handling.
- Multi-threaded calculation and performance optimizations (v4).
- Structural edits, copy/paste, undo/redo, goal seek (v5).
- Full `.xlsx` fidelity: shared-formula slaves, charts, pivots, images,
  comments, VBA, unknown-part passthrough.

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
