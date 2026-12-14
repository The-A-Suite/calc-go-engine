# calc-go-engine — Project Documentation

A complete reference for everything currently in the repository: architecture,
packages, public APIs, formula functions, file I/O, formatting, tests, tooling,
governance, and the roadmap.

---

## Table of contents

1. [Project at a glance](#1-project-at-a-glance)
2. [What this project is](#2-what-this-project-is)
3. [Repository layout](#3-repository-layout)
4. [Build, test, and CI](#4-build-test-and-ci)
5. [Quick start](#5-quick-start)
6. [Core data model (`cell`)](#6-core-data-model-cell)
7. [Storage (`storage`, `intern`)](#7-storage-storage-intern)
8. [Formula pipeline (`formula`)](#8-formula-pipeline-formula)
9. [Built-in function catalog](#9-built-in-function-catalog)
10. [Workbook engine (`engine`)](#10-workbook-engine-engine)
11. [XLSX I/O (`xlsx`)](#11-xlsx-io-xlsx)
12. [Number and date formatting (`pkg/format`)](#12-number-and-date-formatting-pkgformat)
13. [Internal helpers](#13-internal-helpers)
14. [Testing and the oracle](#14-testing-and-the-oracle)
15. [Documentation, decisions, and licensing](#15-documentation-decisions-and-licensing)
16. [Versioning and roadmap](#16-versioning-and-roadmap)
17. [Known limitations](#17-known-limitations)
18. [Appendix A — Complete test inventory](#18-appendix-a--complete-test-inventory)
19. [Appendix B — Complete file inventory](#19-appendix-b--complete-file-inventory)

---

## 1. Project at a glance

| Item | Value |
|---|---|
| Module path | `github.com/The-A-Suite/calc-go-engine` |
| Language | Go |
| Go version pinned in `go.mod` | `1.27.5` |
| Third-party dependencies | None (standard library only) |
| Current version | `0.1.0` (`VERSION`) |
| Release stage | Pre-1.0; public API may change in minor releases |
| Production status | Headless calculation core works end to end; advanced Excel features are staged across v1–v5 |
| License | PolyForm Internal Use License 1.0.0 (not OSI open source; internal/commercial use allowed, third-party distribution forbidden) |
| Architecture spec | [`docs/calc-go-engine-architecture.md`](docs/calc-go-engine-architecture.md) |
| Public packages | `cell`, `engine`, `formula`, `intern`, `pkg/format`, `storage`, `xlsx` |
| Internal packages | `internal/xdate`, `internal/xnum` |
| Built-in functions | **134** registered functions |
| Go test functions | **149** across **33** `_test.go` files |
| Golden fixture cases | **97** across 5 JSON fixtures |
| CI | GitHub Actions: `gofmt -l`, `go vet`, `go test`, `go test -race` |
| Knowledge graph | `graphify-out/graph.json`, `graph.html`, `GRAPH_REPORT.md` |

---

## 2. What this project is

`calc-go-engine` is a **headless, embeddable, Excel-compatible calculation
engine written in Go**. It parses, compiles, and evaluates spreadsheet formulas,
stores a workbook model with dependency-driven recalculation, renders Excel
number/date formats, and reads/writes a practical subset of `.xlsx`.

The project follows a **two-track model**:

| Track | Repository | Responsibility |
|---|---|---|
| Engine | this repo | Parsing, evaluation, workbook model, formatting, `.xlsx` I/O, recalculation |
| App | future, separate repo | Grid rendering, editing UX, dialogs, clipboard, charts |

Design constraints:

- The engine never depends on UI concerns.
- The public API is serialization-friendly; no internal slab handles or range
  views cross it.
- Excel parity is the target, including documented quirks (1900 phantom leap
  day, `DATEDIF` behavior, non-transitive equality).
- Calculation is currently single-threaded and deterministic.

---

## 3. Repository layout

```text
.
├── AGENTS.md                 # graphify knowledge-graph usage rules
├── CHANGELOG.md              # Keep a Changelog history
├── LICENSE                   # PolyForm Internal Use 1.0.0
├── README.md                 # Project title
├── VERSION                   # 0.1.0
├── VERSIONING.md             # Semantic-versioning and release policy
├── go.mod                    # Module path and Go version
├── cell/                     # Coordinates, values, coercion, date serials
├── engine/                   # Workbook, calculation, names, styles, sheet metadata
├── formula/                  # Lexer, parser, AST, compiler, VM, built-ins
├── intern/                   # Concurrent string interner
├── internal/
│   ├── xdate/                # 1900/1904 serial-date conversion
│   └── xnum/                 # Excel 15-significant-digit numeric helpers
├── pkg/format/               # Number/date/text formatter
├── storage/                  # Tiles, tile keys, generational object slab
├── xlsx/                     # OOXML reader/writer
├── docs/                     # Architecture, ADRs, roadmap, scope, oracle strategy
├── graphify-out/             # Generated knowledge graph (not source code)
└── .github/workflows/ci.yml  # Continuous integration
```

---

## 4. Build, test, and CI

There is no CLI binary; the project is a Go library.

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
gofmt -l .          # should print nothing
```

### Continuous integration

[`.github/workflows/ci.yml`](.github/workflows/ci.yml) runs on every push and
pull request:

1. `gofmt` check
2. `go vet ./...`
3. `go test ./...`
4. `go test -race ./...`

CI uses `go-version-file: go.mod` and does **not** require Excel, LibreOffice,
Windows, or a license.

---

## 5. Quick start

### Workbook calculation

```go
package main

import (
    "fmt"

    "github.com/The-A-Suite/calc-go-engine/cell"
    "github.com/The-A-Suite/calc-go-engine/engine"
)

func main() {
    wb := engine.New() // one sheet: "Sheet1"

    wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(2)) // A1
    wb.SetFormula(cell.MakeCoord(0, 1, 0), "=A1*3")        // A2

    patch, err := wb.Calculate()
    if err != nil {
        panic(err)
    }
    fmt.Println(wb.Get(cell.MakeCoord(0, 1, 0)).Num) // 6
    fmt.Println(len(patch.Cells))                    // changed cells
}
```

### Defined names and date system

```go
wb := engine.New()
wb.SetDate1904(true)

wb.SetName(engine.DefinedName{Name: "TaxRate", Sheet: -1, Formula: "0.2"})
wb.SetFormula(cell.MakeCoord(0, 0, 0), "=DATE(2024,1,1)")
wb.SetFormula(cell.MakeCoord(0, 1, 0), "=TaxRate*100")
wb.Calculate()
```

### XLSX open/save

```go
wb, err := xlsx.Open("input.xlsx")
if err != nil {
    panic(err)
}
wb.Calculate()
err = xlsx.Save(wb, "output.xlsx")
```

### One-shot formula evaluation

```go
type emptySource struct{}

func (emptySource) CellAt(cell.Coord) cell.CellValue { return cell.NewEmpty() }

in := intern.New()
v, err := formula.Evaluate("=SUM(1,2,3)", 0, emptySource{}, in)
```

`formula.CellSource` is the minimal interface:

```go
type CellSource interface {
    CellAt(coord cell.Coord) cell.CellValue
}
```

---

## 6. Core data model (`cell`)

### 6.1 Coordinates

`cell.Coord` is a 50-bit pure coordinate packed into a `uint64`:

| Bits | Field |
|---|---|
| 63..50 | reserved (must be zero) |
| 49..34 | sheet id (16 bits) |
| 33..14 | row (20 bits) |
| 13..0 | column (14 bits) |

Constants:

| Constant | Value | Meaning |
|---|---|---|
| `MaxRows` | `1 << 20` = 1,048,576 | Excel row limit |
| `MaxCols` | `1 << 14` = 16,384 | Excel column limit |
| `MaxSheets` | `1 << 16` = 65,536 | Sheet-id space |

Functions and methods:

- `MakeCoord(sheet, row, col) Coord` — panics on out-of-bounds input.
- `ParseA1(s, sheet) (Coord, bool)` — accepts `B7`, `$A$1`; rejects sheet qualifiers.
- `ColumnName(col) string`
- `ColumnIndex(name) (uint32, bool)` — case-insensitive, bijective base-26.
- `Coord.Sheet()`, `Coord.Row()`, `Coord.Col()`, `Coord.IsCanonical()`.

### 6.2 Cell values

`cell.CellValue` is a 16-byte pointer-free struct:

| Field | Purpose |
|---|---|
| `Type ValueType` | Discriminant |
| `Err ErrorCode` | Error code when `Type == TypeError` |
| `Bool bool` | Logical payload |
| `Handle uint32` | Interned string id, or a packed slab handle |
| `Num float64` | Numeric payload, including date serials |

Value types:

| `ValueType` | Meaning | Currently used? |
|---|---|---|
| `TypeEmpty` | Blank cell | Yes |
| `TypeNumber` | IEEE-754 number or date serial | Yes |
| `TypeBool` | Logical | Yes |
| `TypeString` | Interned string | Yes |
| `TypeError` | Spreadsheet error | Yes |
| `TypeArray` | Array value | Reserved for v3 |
| `TypeReference` | First-class reference | Reserved |
| `TypeLambda` | Lambda value | Reserved for v3 |
| `TypeEntity` | Rich data entity | Reserved |
| `TypeOmitted` | Omitted argument in lambda frames | Guarded; forbidden in storage |

Constructors and checks:

- `NewEmpty()`, `NewNumber(f)`, `NewBool(b)`, `NewString(id)`, `NewError(code)`,
  `NewSlabValue(type, handle)`
- `CellValue.IsError()`
- `Validate(v) error`, `AssertValid(v)`, `AssertStoredValid(v)`
- `NewNumber` collapses NaN/Inf to `#NUM!`; `NewError(ErrNone)` panics.
- Invariants enforce one active payload field and canonical empty/zero forms.

### 6.3 Error codes

| Constant | Literal |
|---|---|
| `ErrNone` | `""` (`<none>` as `String()`) |
| `ErrNull` | `#NULL!` |
| `ErrDiv0` | `#DIV/0!` |
| `ErrValue` | `#VALUE!` |
| `ErrRef` | `#REF!` |
| `ErrName` | `#NAME?` |
| `ErrNum` | `#NUM!` |
| `ErrNA` | `#N/A` |
| `ErrGettingData` | `#GETTING_DATA` |
| `ErrSpill` | `#SPILL!` |
| `ErrCalc` | `#CALC!` |
| `ErrBlocked` | `#BLOCKED!` |
| `ErrUnknown` | `#UNKNOWN!` |
| `ErrField` | `#FIELD!` |
| `ErrConnect` | `#CONNECT!` |

Helpers: `ErrorCode.Literal()`, `ErrorCode.String()`, `ErrFromLiteral(s)`.

### 6.4 Coercion and operators

`StringResolver` maps interned string ids back to text:

```go
type StringResolver func(id uint32) string
```

Coercion helpers:

- `ToNumber(v, res) (float64, ErrorCode)`
- `ToString(v, res) (string, ErrorCode)` — numbers use General formatting
- `ToBool(v, res) (bool, ErrorCode)`
- `ConcatStrings(a, b, res) (string, ErrorCode)`

Comparison and arithmetic:

- `Equal(a, b, res)` implements Excel's **non-transitive equality**: Empty equals
  `0`, `""`, and `FALSE`, but those three are mutually unequal.
- `Compare(a, b, res)` orders types as Number < Text < Boolean < Error and
  returns `(cmp, errorValue, hasError)`.
- `Add`, `Sub`, `Mul`, `Div`, `Pow`, `Negate`, `Percent`.
  Division by zero yields `#DIV/0!`; non-finite results become `#NUM!`.

`FormatGeneral(f)` is the General-format helper re-exported from `pkg/format`.

### 6.5 Date serials

`cell.DateSystem` is an alias of `internal/xdate.System`:

| Constant | Epoch | Notes |
|---|---|---|
| `Date1900` | serial 1 = 1900-01-01 | Phantom serial 60 = 1900-02-29; dates from 1900-03-01 shift by +1 |
| `Date1904` | serial 0 = 1904-01-01 | No phantom day; 1904-01-01 is a Friday |

- `Serial1904Offset = 1462` days.
- Max serial: 2,958,465 (1900) / 2,957,003 (1904).
- `DateToSerial`, `DateToSerialSys`, `SerialToDate`, `SerialToDateSys`,
  `MaxSerialFor`.
- Years `0..1899` are interpreted as `1900..3799` by `DATE`.
- Invalid constructors return `#VALUE!`; out-of-range results return `#NUM!`.

---

## 7. Storage (`storage`, `intern`)

### 7.1 Tiles

- Tile geometry: **64 × 64 = 4,096 cells** (`TileSize = 64`,
  `CellsPerTile = 4096`).
- `storage.Tile` fields:
  - `Cells [4096]cell.CellValue`
  - `PopulatedMask [64]uint64`
  - `MutationVersion uint64`
- Methods: `Get(row, col)`, `Set(row, col, v)`, `IsPopulated(row, col)`.
- Only `PopulatedMask` exists today; spill-anchor/ghost masks are planned for v3.
- `TileKey` packs `(sheet, row>>6, col>>6)`; accessors `Sheet()`, `TileRow()`,
  `TileCol()`.
- `LocalIndex(row, col)` maps worksheet coordinates into tile-local slots.

### 7.2 Generational object slab

`storage.Handle` is a packed reference:

```text
bits 31..8  slot index (24 bits)
bits 7..0   generation (8 bits)
```

- `NullHandle = 0`; slot 0 is reserved.
- `MakeHandle(slot, gen)`, `Handle.Slot()`, `Handle.Gen()`.
- `Slab`: `NewSlab()`, `Alloc(obj)`, `Get(h)`, `Free(h)`, `Live()`.
- `Get`/`Free` panic on invalid or stale generations (engine invariant
  violation).
- Single-tier slab today; the two-tier Transient/Durable split is a v4
  optimization.

### 7.3 String interner

- `intern.New()` reserves id 0 for the empty string.
- `Intern(s) uint32`, `Get(id) string`, `Len() int`.
- IDs are stable for the interner's lifetime; unknown ids resolve to `""`.
- Safe for concurrent use.

---

## 8. Formula pipeline (`formula`)

### 8.1 Lexer

- Input is canonical **en-US** formula text; a leading `=` is optional.
- Limit: `MaxFormulaChars = 8,192`.
- Tokens (`TokenKind`):
  `EOF`, `Number`, `String`, `Bool`, `Error`, `Ident`, `Ref`, `LParen`,
  `RParen`, `Comma`, `Colon`, `Plus`, `Minus`, `Star`, `Slash`, `Caret`,
  `Percent`, `Amp`, `Eq`, `Neq`, `Lt`, `Lte`, `Gt`, `Gte`.
- Identifiers are uppercased; `TRUE`/`FALSE` become boolean literals unless
  followed by `(`.
- A1 references are parsed by `cell.ParseA1`; `$` markers are accepted.
- Sheet-qualified references are supported:
  - `Sheet2!A1`
  - `'My Sheet'!A1` (embedded apostrophes are doubled)
  - `Sheet2!A1:B2`
- Sheet names resolve through `SheetResolver`; unknown sheets are parse errors.
- Error literals are matched longest-first (`#GETTING_DATA`, `#DIV/0!`,
  `#NAME?`, `#N/A`, …).
- Constructors: `NewLexer(src, sheet)`, `NewLexerWithSheets(src, sheet, sheets)`;
  iteration via `Lexer.Next()`.

### 8.2 Parser

Pratt parser with the following binding powers (higher binds tighter):

| Binding power | Operators | Level |
|---|---|---|
| 1 | `=`, `<>`, `<`, `<=`, `>`, `>=` | comparison |
| 2 | `&` | concatenation |
| 3 | `+`, `-` | additive |
| 4 | `*`, `/` | multiplicative |
| 5 | `^` | power |
| 6 | postfix `%` | percent |
| 7 | prefix `+`, `-` | unary |
| 8 | `:` | range |

Rules and limits:

- `MaxNestingDepth = 64` (parse recursion).
- `:` requires two cell references; a sheet qualifier on either endpoint applies
  to the whole rectangle.
- A bare identifier becomes a defined-name node; identifier followed by `(`
  becomes a built-in call.
- Sheet-qualified function calls are rejected.
- 3D ranges across sheets are rejected at compile time.
- Entry points: `Parse(src, sheet)`, `ParseWithSheets(src, sheet, sheets)`.

AST nodes:

| Node | Meaning |
|---|---|
| `NumberNode` | Numeric literal |
| `StringNode` | Text literal |
| `BoolNode` | `TRUE`/`FALSE` |
| `ErrorNode` | Error literal |
| `RefNode` | Single cell; tracks whether the sheet was explicit |
| `RangeNode` | Rectangular range |
| `NameNode` | Defined name; `Sheet = -1` means current sheet |
| `UnaryNode` | Prefix `+`/`-` |
| `PercentNode` | Postfix `%` |
| `BinaryNode` | Infix operator |
| `CallNode` | Built-in function call |

### 8.3 Compiler and bytecode

`Compile(node) (*Program, error)` validates built-in arity and lowers the AST.

`Program`:

| Field | Contents |
|---|---|
| `Code []Instruction` | Bytecode |
| `Consts []Const` | Literal pool |
| `Refs []cell.Coord` | Single-cell references |
| `Ranges []RangeRect` | Rectangle pool |
| `Thunks []ArgThunk` | Lazy argument code ranges |
| `Names []NameRef` | Defined-name operands |

`Instruction` has `Op`, `A`, `B`, `C` (`uint32` fields).

Opcode set:

`OpPushConst`, `OpLoadCell`, `OpLoadRange`, `OpAdd`, `OpSub`, `OpMul`, `OpDiv`,
`OpPow`, `OpConcat`, `OpEq`, `OpNeq`, `OpLt`, `OpLte`, `OpGt`, `OpGte`,
`OpNegate`, `OpPercent`, `OpJump`, `OpCall`, `OpCallLazy`, `OpCallRef`,
`OpLoadName`, `OpHalt`.

Reference-returning functions (`OFFSET`, `INDIRECT`) use `OpCallRef`; lazy
functions use thunk ranges plus `OpCallLazy`.

### 8.4 Virtual machine

`Value` is a runtime operand:

```go
type Value struct {
    Val cell.CellValue
    Ref *RangeRect // non-nil for a reference operand
}
```

VM interfaces:

- `CellSource`: `CellAt(cell.Coord) cell.CellValue`
- `SheetResolver`: `SheetID(name string) (uint16, bool)`
- `NameResolver`: `ResolveName(sheet uint16, name string) (NameBinding, bool)`
- `NameBinding{Key string, Prog *Program}`

VM methods:

- `NewVM(in, src)`
- `Run(program) (cell.CellValue, error)`
- `EvalThunk(thunk) (Value, error)`
- `SetClock(func() time.Time)`
- `SetInputLocale(format.InputLocale)`
- `SetDateSystem(cell.DateSystem)`
- `SetCurrentCell(cell.Coord)`
- `SetNames(NameResolver)`
- `DateSystem() cell.DateSystem`

Evaluation behavior:

- References are first-class operands; scalar contexts dereference the
  top-left cell.
- Errors propagate through operators and calls.
- Lazy built-ins evaluate only the needed branches/thunks.
- Defined names are compiled to `OpLoadName`; at runtime they are resolved
  local-sheet-first, then workbook scope.
- Name cycles return `#NAME?`; exceeding `MaxNestingDepth` returns `#NUM!`.
- Nested name programs preserve the current-cell context.
- `Evaluate(formula, sheet, src, in)` is a one-shot parse/compile/run helper.
- Locale parsing currently affects `VALUE`/text-to-number input, not the lexer.

---

## 9. Built-in function catalog

The registry lives in `formula/builtins.go`.

`Builtin` fields:

| Field | Meaning |
|---|---|
| `Name` | Canonical name |
| `MinArgs`, `MaxArgs` | Arity (`-1` = variadic) |
| `Lazy` | Thunk-based evaluation |
| `RefArg0` | Keep argument 0 as a reference |
| `Fn` | Eager implementation |
| `RefFn` | Reference-returning implementation |
| `LazyFn` | Lazy implementation |

Registration helpers: `register`, `registerRef`, `registerRefFn`,
`registerLazy`; lookup through `LookupBuiltin(name)`.

**Total registered functions: 134.**

### 9.1 Aggregates (16)

`ABS`(1–1), `AVERAGE`(1–*), `COUNT`(1–*), `COUNTA`(1–*), `COUNTIF`(2–2),
`COUNTIFS`(2–*), `SUMIF`(2–3), `SUMIFS`(3–*), `AVERAGEIF`(2–3),
`AVERAGEIFS`(3–*), `MAX`(1–*), `MIN`(1–*), `SUM`(1–*), `PRODUCT`(0–*),
`SUMPRODUCT`(1–*), `SUBTOTAL`(2–*).

Notes: `SUBTOTAL` supports function numbers 1–11 and 101–111. It does not yet
exclude nested `SUBTOTAL` results. `SUMPRODUCT` requires equal dimensions and
treats text/blanks as 0 and logicals as 1/0.

### 9.2 Statistics (11)

`MEDIAN`(1–*), `MODE.SNGL`(1–*), `STDEV.S`(1–*), `STDEV.P`(1–*), `VAR.S`(1–*),
`VAR.P`(1–*), `LARGE`(2–2), `SMALL`(2–2), `RANK.EQ`(2–3),
`PERCENTILE.INC`(2–2), `QUARTILE.INC`(2–2).

### 9.3 Text (22)

`LEN`(1–1), `LEFT`(2–2), `RIGHT`(2–2), `MID`(3–3), `FIND`(2–3),
`SEARCH`(2–3), `SUBSTITUTE`(3–4), `PROPER`(1–1), `REPT`(2–2), `EXACT`(2–2),
`CHAR`(1–1), `CODE`(1–1), `TRIM`(1–1), `UPPER`(1–1), `LOWER`(1–1),
`CONCAT`(1–*), `CONCATENATE`(1–*), `REPLACE`(4–4), `TEXT`(2–2),
`TEXTJOIN`(3–*), `VALUE`(1–1), `NUMBERVALUE`(1–3).

Notes: text functions count UTF-16 code units. `SEARCH`/criteria matching
support `*`, `?`, and `~` wildcards. `TEXT` uses `pkg/format`. `NUMBERVALUE`
accepts custom decimal/grouping separators and trailing `%` signs.

### 9.4 Logical and information (19)

`AND`(1–*), `OR`(1–*), `XOR`(1–*), `NOT`(1–1), `TRUE`(0–0), `FALSE`(0–0),
`ISBLANK`(1–1), `ISNUMBER`(1–1), `ISTEXT`(1–1), `ISLOGICAL`(1–1),
`ISERROR`(1–1), `ISERR`(1–1), `ISNA`(1–1), `ISEVEN`(1–1), `ISODD`(1–1),
`N`(1–1), `NA`(0–0), `TYPE`(1–1), `ERROR.TYPE`(1–1).

Notes: `TYPE` returns 1 number, 2 text, 4 logical, 16 error, 64 array/reference
rectangle. `ERROR.TYPE` maps `#NULL!`=1 through `#N/A`=7 and
`#GETTING_DATA`=8.

### 9.5 Math (22)

`ROUND`(2–2), `ROUNDUP`(2–2), `ROUNDDOWN`(2–2), `TRUNC`(1–2), `INT`(1–1),
`MOD`(2–2), `POWER`(2–2), `SQRT`(1–1), `SIGN`(1–1), `EXP`(1–1), `LN`(1–1),
`LOG`(1–2), `LOG10`(1–1), `CEILING`(2–2), `CEILING.MATH`(1–3),
`FLOOR`(2–2), `FLOOR.MATH`(1–3), `MROUND`(2–2), `PI`(0–0), `GCD`(1–*),
`LCM`(1–*), `FACT`(1–1).

Notes: rounding uses Excel's 15-significant-digit snapping and half-away-from-
zero behavior. `GCD`/`LCM` truncate operands and reject negatives or overflow.

### 9.6 Date and time (17)

`DATE`(3–3), `YEAR`(1–1), `MONTH`(1–1), `DAY`(1–1), `WEEKDAY`(1–2),
`EDATE`(2–2), `EOMONTH`(2–2), `DAYS`(2–2), `NETWORKDAYS`(2–3),
`WORKDAY`(2–3), `TIME`(3–3), `HOUR`(1–1), `MINUTE`(1–1), `SECOND`(1–1),
`TODAY`(0–0), `NOW`(0–0), `DATEDIF`(3–3).

Notes:

- All honor the workbook date system (1900/1904).
- `TODAY`/`NOW` use an injectable clock (`Workbook.SetClock`, `VM.SetClock`).
- `WEEKDAY` supports return types 1, 2, 3, and 11–17, including the 1900 quirk.
- `EDATE`/`EOMONTH` clamp to month end.
- `DATEDIF` supports `Y`, `M`, `D`, `MD`, `YM`, `YD` and preserves Excel's
  historical negative-`MD` behavior.

### 9.7 Lookup (5)

`MATCH`(2–3), `VLOOKUP`(3–4), `HLOOKUP`(3–4), `XLOOKUP`(3–6), `INDEX`(2–3).

`XLOOKUP` supports exact match, next-smaller/larger, wildcard matching, reverse
search, and a custom not-found value. Search mode `-1` scans last-to-first; all
other search modes currently scan first-to-last as a linear search.

### 9.8 Reference (7)

`ROWS`(1–1), `COLUMNS`(1–1), `ROW`(0–1), `COLUMN`(0–1), `OFFSET`(3–5),
`INDIRECT`(1–2), `ADDRESS`(2–5).

Notes:

- Zero-argument `ROW()`/`COLUMN()` use the VM's current cell.
- `ROW`/`COLUMN` keep a bare reference in argument 0.
- `OFFSET` returns a reference; negative height/width grow up/left.
- `INDIRECT` parses A1 or R1C1 text, optionally sheet-qualified.
- `ADDRESS` supports all four `abs_num` styles and optional sheet text.

### 9.9 Financial (9)

`PMT`(3–5), `FV`(3–5), `PV`(3–5), `NPER`(3–5), `RATE`(3–6), `NPV`(2–*),
`IRR`(1–2), `IPMT`(4–6), `PPMT`(4–6).

Notes:

- Supports end-of-period and beginning-of-period payments (`type` 0/1).
- `RATE`/`IRR` use Newton iteration with a bracketed-bisection fallback and
  return `#NUM!` when no root exists.
- `PMT` with `nper = 0` returns `#NUM!`.
- `IPMT(..., type=1)` reports zero interest for period 1.

### 9.10 Lazy (thunk-based) functions (6)

`IF`(2–3), `IFS`(2–*), `IFERROR`(2–2), `IFNA`(2–2), `CHOOSE`(2–*),
`SWITCH`(3–*).

These evaluate only the selected branch/argument.

### 9.11 Not implemented (deferred)

The following are part of the roadmap but are **not registered** yet:

- `RAND`, `RANDBETWEEN` — wait for the deterministic PRNG/wave clock (v4).
- `CELL` — waits for fuller workbook metadata plumbing.
- `TRANSPOSE`, `FILTER`, `SORT`, `SORTBY`, `UNIQUE`, `SEQUENCE`, `HSTACK`,
  `VSTACK`, `TOCOL`, `TOROW`, `TAKE`, `DROP`, `EXPAND`, `CHOOSECOLS`,
  `CHOOSEROWS` — wait for array/spill support (v3).
- `LET`, `LAMBDA`, `MAP`, `REDUCE`, `SCAN`, `BYROW`, `BYCOL`, `MAKEARRAY` —
  v3.
- `COUNTBLANK` — listed in the v2 scope but not yet implemented.
- Dynamic-array/spill operators (`#`) and CSE array formulas — v3.
- Structured table references (`Table1[[#Headers],[Amount]]`) — not yet.

---

## 10. Workbook engine (`engine`)

### 10.1 Types

| Type | Purpose |
|---|---|
| `Sheet{ID, Name}` | Sheet identity |
| `DefinedName{Name, Sheet, Formula}` | Workbook/sheet-scoped name (`Sheet = -1` global) |
| `MergeRange{R1, C1, R2, C2}` | Inclusive merged rectangle |
| `SheetMeta` | Merges, column widths, row heights, freeze panes |
| `Patch{Cells}` | Sorted recalculation changes |
| `PatchCell{Coord, Old, New}` | One changed cell |
| `Snapshot` | Immutable copy-on-write workbook view |
| `Workbook` | Mutable workbook state |

`Snapshot` exported fields: `Tiles`, `Formulas`, `CellStyles`, `SheetMeta`,
`Sheets`, `Names`, `Date1904`, `StylesXML`, `StyleFormats`, `In`.

### 10.2 Workbook API

Construction:

- `New()` — workbook with `Sheet1`.
- `NewBlank()` — no sheets (importers add them).

Sheets:

- `AddSheet(name) (uint16, error)` — trimmed, non-empty, case-insensitively
  unique, bounded by `MaxSheets`.
- `Sheets() []Sheet`

Cells:

- `SetValue(coord, value) error` — validates stored invariants; clears any
  formula.
- `SetFormula(coord, text) error` — parses and compiles eagerly; clears the
  value until recalculation.
- `Clear(coord) error` — equivalent to storing `NewEmpty`.
- `Get(coord) cell.CellValue`
- `FormulaText(coord) (string, bool)`

Calculation and snapshots:

- `Calculate() (Patch, error)`
- `PublishSnapshot() *Snapshot`

Calculation details:

1. Collect all formula cells.
2. Build a precedence graph from direct refs, ranges, and recursively expanded
   defined names.
3. Run iterative Tarjan SCC; components are emitted dependency-first.
4. Cyclic components are set to `0` (non-iterative Excel mode).
5. Evaluate each remaining cell with one VM, in order.
6. Normalize top-level `TypeOmitted` to empty and `-0.0` to `0`.
7. Sort patch cells by coordinate and publish a fresh snapshot.

The engine recalculates **all** formula cells on each `Calculate`; there is no
incremental dirty-set yet.

Defined names:

- `SetName(DefinedName) error` — validates the name, compiles the body, and
  stores it.
- `DeleteName(name, sheet) bool`
- `Names() []DefinedName`

Name rules:

- Must start with a letter or `_`; later characters may be letters, digits, `_`,
  or `.`.
- Names that look like A1 references are rejected.
- `R`, `C`, `TRUE`, and `FALSE` are reserved.
- Sheet-local names take precedence over workbook names.
- Name cycles return `#NAME?`; nesting overflow returns `#NUM!`.
- Name bodies may reference other names, cells, and sheet-qualified references.
- Names that point at formula cells participate in dependency ordering.

Date, clock, locale:

- `SetDate1904(bool)`, `Date1904() bool`
- `SetClock(func() time.Time)`
- `SetInputLocale(format.InputLocale)`

Styles and layout:

- `SetStyles(xml []byte, formats []string)`
- `SetCellStyle(coord, style) error`, `CellStyle(coord) uint32`
- `NumberFormat(style) string`
- `SetSheetMeta(sheet, SheetMeta) error`, `SheetMeta(sheet) SheetMeta`
- `Merges(sheet) []MergeRange`
- `ColumnWidth(sheet, col) (float64, bool)`
- `RowHeight(sheet, row) (float64, bool)`
- `Freeze(sheet) (rows, cols uint32)`

Strings:

- `Intern(s) uint32`, `String(id) string`

### 10.3 Snapshot API

- `CellAt(coord)` — implements `formula.CellSource`.
- `FormulaText(coord) (string, bool)`
- `CellStyle(coord) uint32`
- `NumberFormat(style) string`
- `Merges(sheet)`, `ColumnWidth`, `RowHeight`, `Freeze`

Snapshots are copy-on-write: writers clone the tile map on mutation, and the
published snapshot remains readable without locking.

---

## 11. XLSX I/O (`xlsx`)

Entry points:

- `Open(path) (*engine.Workbook, error)`
- `Read(readerAt, size) (*engine.Workbook, error)`
- `Save(wb, path) error`
- `Write(wb, writer) error`
- `Marshal(wb) ([]byte, error)`

### 11.1 Supported on read/write

- Multiple worksheets and sheet order.
- Cell values: numbers, inline strings, shared strings, booleans, errors.
- Formulas, with cached values.
- Unsupported formulas fall back to the cached value instead of failing the
  file.
- `<workbookPr date1904="1"/>` (workbook date system).
- `<definedNames>` with workbook and sheet-local scope (`localSheetId`).
- `xl/styles.xml` (preserved verbatim on write).
- Per-cell style indices (`s` attribute).
- Number-format codes per style index (custom `numFmt` plus built-in ids).
- Cell style application via `Workbook.SetCellStyle`.
- Merged-cell ranges.
- Custom column widths.
- Custom row heights (for rows that contain cells).
- Frozen panes (`<pane state="frozen">`).

### 11.2 Writer behavior

- Writes inline strings (not a shared-string table).
- Writes formulas without the leading `=` and includes cached values when
  present.
- Writes imported `styles.xml` verbatim; otherwise emits a minimal default
  stylesheet.
- Emits `s` attributes only for non-default styles.
- Writes layout metadata in OOXML schema order: `sheetViews`, `cols`,
  `sheetData`, `mergeCells`.

### 11.3 Not handled

- Shared-formula masters/slaves.
- `calcChain`, charts, pivot tables, images, comments, sparklines, VBA,
  conditional-formatting/data-validation XML, `<extLst>`, and unknown ZIP parts
  are not preserved.
- 3D references across sheets.
- Structural edits (insert/delete rows/columns/sheets).
- Authoring brand-new styles.
- Hidden rows/columns and outline levels.
- Row heights on completely empty rows.
- Number formats are exposed per style index but not applied automatically when
  reading cell values.

---

## 12. Number and date formatting (`pkg/format`)

Package purpose: render spreadsheet values with Excel number formats.

### 12.1 Entry points

- `General(x) string`
- `Number(x, pattern) (string, error)`
- `NumberWidth(x, pattern, width) (string, error)`
- `Date(serial, pattern) (string, error)`
- `DateLocale(serial, pattern, loc) (string, error)`
- `DateLocaleSystem(serial, pattern, loc, sys) (string, error)`
- `Text(s, pattern) (string, error)`
- `IsDatePattern(pattern) bool`

### 12.2 General

- At most 15 significant digits.
- Switches to scientific notation when the decimal exponent is below -4 or at
  least 11.
- Scientific output keeps 6 significant digits with trailing zeros stripped.
- Negative zero renders as `"0"`.
- NaN/infinity render as `"#NUM!"`.

### 12.3 Number formats

`Number` supports:

- Up to four sections: positive; negative; zero; text.
- Conditional sections (`[>=1000]`, etc.).
- Literals, escapes, and colors.
- Currency symbols.
- Fixed decimals and required digits.
- Thousands grouping.
- Trailing-comma scaling (divide by 1000 per comma).
- Percent scaling.
- Scientific notation.
- Fractions (`# ?/?`, `# ??/??`, fixed denominators).
- Fill/skip placeholders (`*`, `_`).
- Width-aware `*` fill via `NumberWidth`.
- Automatic delegation to `Date` for date/time patterns.

### 12.4 Date formats

Supported tokens:

- `yyyy`, `yy`
- `m`, `mm`, `mmm`, `mmmm`, `mmmmm`
- `d`, `dd`, `ddd`, `dddd`
- `h`, `hh`
- `m`/`mm` as minutes when adjacent to an hour/second token
- `s`, `ss`
- fractional seconds (`.0`, `.00`, …)
- `AM/PM`, `A/P`
- elapsed `[h]`, `[m]`, `[s]`

Behavior:

- Quoted text, escapes, and colors are handled like numeric formats.
- Negative or out-of-range serials render as `"#####"`.
- 1900 and 1904 epochs are supported.
- Localized month/weekday/AM-PM names via `Locale`.

### 12.5 Text section

`Text` uses the fourth section of a format; `@` is replaced by the value.
Formats without a fourth section return the value unchanged.

### 12.6 Locale and input separators

`Locale` fields: `Months`, `MonthsAbbr`, `Weekdays`, `WeekdaysAbbr`, `AM`,
`PM`. Zero-valued fields fall back to English.

`InputLocale{Decimal, Thousands}` controls numeric-text parsing. Samples:

- `InputEN` — `.` decimal, `,` thousands
- `InputDE` — `,` decimal, `.` thousands
- `InputFR` — `,` decimal, space thousands

`DateSystem`: `Date1900` or `Date1904`.

---

## 13. Internal helpers

### 13.1 `internal/xdate`

- `System`: `Sys1900`, `Sys1904`.
- Constants: `MaxSerial = 2,958,465`, `Offset1904 = 1,462`,
  `MaxSerial1904 = 2,957,003`.
- Functions: `DateToSerial`, `DateToSerialSys`, `SerialToDate`,
  `SerialToDateSys`, `MaxSerialFor`.
- Implements the 1900 phantom leap day and 1904 epoch, with `ErrValue`/`ErrNum`
  bounds.

### 13.2 `internal/xnum`

- `Snap(x)` — rounds to 15 significant decimal digits.
- `RoundHalfAway(x, decimals)` — Excel rounding with snapping.

---

## 14. Testing and the oracle

### 14.1 Test suite

- **149** Go test functions across **33** `_test.go` files.
- Packages covered: `cell`, `engine`, `formula`, `intern`, `pkg/format`,
  `storage`, `xlsx`.
- Commands: `go test ./...`, `go test -race ./...`.
- No benchmark or fuzz functions are present yet.
- Appendix A lists every test function by file.

### 14.2 Golden fixtures

Five JSON fixtures under `formula/testdata/`:

| Fixture | Cases | Focus |
|---|---:|---|
| `stats_golden.json` | 21 | Statistics and criteria functions |
| `datetime_golden.json` | 28 | Dates, times, NETWORKDAYS/WORKDAY, DATEDIF, TEXT |
| `v2_golden.json` | 23 | Math, information, text, SUBTOTAL, SUMPRODUCT |
| `financial_golden.json` | 13 | PMT/FV/PV/NPER/RATE/NPV/IRR/IPMT/PPMT |
| `lookup_golden.json` | 12 | HLOOKUP/VLOOKUP/INDEX/MATCH/OFFSET/INDIRECT/ADDRESS |
| **Total** | **97** | |

Fixture shape:

```json
{
  "meta": {
    "source": "libreoffice-headless-24.2.7.2",
    "role": "differential-smoke",
    "generated": "2026-12-13",
    "locale": "en-US",
    "dateSystem": "1900"
  },
  "layout": [
    {"coord": "F1", "kind": "number", "number": 1},
    {"coord": "H1", "kind": "text", "text": "alpha"},
    {"coord": "J1", "kind": "bool", "bool": true}
  ],
  "cases": [
    {
      "id": "pmt",
      "formula": "=PMT(0.08/12,10,10000)",
      "kind": "number",
      "number": -1037.03208935915
    }
  ]
}
```

Supported expectation kinds: `number`, `text`, `bool`, `error`.
Optional per-case `tolerance`; optional fixture `meta.dateSystem` (`1900` or
`1904`).

`TestGoldenFixtures` discovers every `testdata/*_golden.json` automatically, so
a new function family needs a fixture file, not runner changes.

### 14.3 Oracle policy

- **Primary oracle:** Microsoft Excel on a Windows VM, producing checked-in JSON
  fixtures. CI never needs Excel.
- **Secondary oracle:** LibreOffice headless, used for differential smoke tests.
  LibreOffice divergences are excluded from fixtures and remain hand tests.
- **Tolerances:** bit-exact for integers/booleans/strings/dates/errors;
  `1e-12` relative for floating-point and transcendental functions; `1e-7` for
  iterative financial solvers (`RATE`, `IRR`).
- Current fixtures record LibreOffice as their source; the Excel VM can
  regenerate them without changing the runner.

---

## 15. Documentation, decisions, and licensing

### 15.1 Documentation files

| File | Contents |
|---|---|
| `DOCUMENTATION.md` | This complete project reference |
| `README.md` | Project title |
| `AGENTS.md` | graphify knowledge-graph usage rules |
| `CHANGELOG.md` | Keep-a-Changelog history |
| `VERSIONING.md` | SemVer policy and release checklist |
| `VERSION` | Current version (`0.1.0`) |
| `docs/calc-go-engine-architecture.md` | Authoritative architecture/specification |
| `docs/implementation-plan.md` | Plan index and guiding principle |
| `docs/VERSIONS.md` | v1–v5 roadmap and gates |
| `docs/V1-SCOPE.md` | Concrete v1 function/format/I/O boundary |
| `docs/PRODUCT-SCOPE.md` | Engine vs. app two-track model |
| `docs/DECISIONS.md` | Seven architecture decision records |
| `docs/TEST-ORACLE.md` | Golden-fixture and oracle strategy |

### 15.2 Architecture decisions (ADRs)

| ADR | Decision |
|---|---|
| ADR-0001 | Engine↔app transport is an in-process Go library with a serialization-friendly API |
| ADR-0002 | Localized input/output from the start; internal representation stays canonical en-US |
| ADR-0003 | Bug-for-bug Excel parity, including known quirks |
| ADR-0004 | Module path `github.com/The-A-Suite/calc-go-engine` |
| ADR-0005 | PolyForm Internal Use License 1.0.0 |
| ADR-0006 | Latest stable Go, pinned to `1.27.5` |
| ADR-0007 | Excel goldens produced via a Windows VM + PowerShell COM; Graph deferred |

### 15.3 License

PolyForm Internal Use License 1.0.0:

- Free for internal use by individuals and organizations, including commercial
  internal use.
- Third-party distribution is not permitted.
- Not an OSI open-source license.

### 15.4 graphify knowledge graph

`AGENTS.md` requires using `graphify-out/` (god nodes, communities, edges)
before broad code searches. Useful commands:

```bash
graphify query "<question>"
graphify def NAME
graphify callers NAME
graphify callees NAME
graphify path "A" "B"
graphify outline FILE
graphify update .        # after code changes
```

---

## 16. Versioning and roadmap

### 16.1 Versioning rules

- Semantic Versioning 2.0.0.
- Source of truth: `VERSION` (`MAJOR.MINOR.PATCH`).
- Git tags use `v` prefix (`v0.1.0`).
- Pre-1.0: minor releases may contain incompatible changes.
- Major version 2+ requires a `/v2` module-path suffix.
- Release checklist: `go vet`, `go test`, `go test -race`, update `VERSION`,
  move changelog entries, commit, tag, push.

### 16.2 Roadmap-to-release mapping

| Capability level | First release |
|---|---|
| Pre-v1 development | `0.x.y` (current `0.1.0`) |
| v1 — compute core | `1.0.0` |
| v2 — reference breadth & function parity | `1.1.0` |
| v3 — dynamic arrays & modern Excel | `1.2.0` |
| v4 — concurrency & performance | `1.3.0` |
| v5 — file fidelity, structure & what-if | `1.4.0` |
| Production hardening | `1.5.0` |

### 16.3 Roadmap themes

**v1 — Compute core.** Coordinates, values, storage, parser/compiler/VM,
single-threaded recalculation, minimal `.xlsx`, basic functions.

**v2 — Reference breadth & function parity.** Full lexer/locale, R1C1, defined
names, structured references, `_xlfn.` handling, 1904 dates, coercion, array
lifting/broadcasting, wildcard matching, lookup caches, full Tier 1 + Tier 2
functions, formatting core.

**v3 — Dynamic arrays & modern Excel.** Spills/CSE, `FILTER`/`SORT`/`UNIQUE`,
`LET`/`LAMBDA` and combinators, array resource caps.

**v4 — Concurrency & performance.** Multi-threaded calculation, work-stealing,
Tarjan/iterative SCC, two-tier slab, column segments, deterministic PRNG,
cancellation.

**v5 — File fidelity, structure & what-if.** Full OOXML round-trip, shared
formulas, structural edits, copy/paste, undo/redo, goal seek, `.calcbin`,
advanced formats.

**Prod-ready.** All production-readiness blockers green, fuzzing, real-world
corpus round-trips, benchmark targets.

### 16.4 Current status

- Released snapshot: `0.1.0` (2026-12-13).
- `Unreleased` adds: expanded date/time/lookup/reference functions, math/
  information/text gaps, financial functions, defined names, cross-sheet
  references, the 1904 date system, golden fixtures/CI, and style/sheet-layout
  fidelity.
- The project is pre-1.0; the public API may change.

---

## 17. Known limitations

Current documented gaps:

- `INDIRECT` and `OFFSET` resolve references at run time; their targets cannot
  be ordered by the static dependency graph and may lag one recalculation pass.
- `SUBTOTAL` cannot exclude nested `SUBTOTAL` results.
- `RAND`/`RANDBETWEEN` wait for the deterministic PRNG; `CELL` waits for richer
  workbook metadata.
- `TRANSPOSE` and all dynamic-array/LAMBDA/combinator functions wait for v3.
- `COUNTBLANK` is not implemented yet.
- `NUMBERVALUE` defaults to en-US separators; full locale tables are pending.
- `TYPE` reports `64` for a multi-cell reference even though array values are
  not implemented.
- Defined names requiring `LAMBDA`, structured references, or unsupported
  syntax are skipped on `.xlsx` import; names in call position wait for v3.
- Workbook-level names compile unqualified cell references against Sheet1.
- 3D ranges across sheets are rejected.
- Styles are preserved for imported workbooks, but authoring new styles is not
  supported; hidden rows/columns and outline levels are not modeled.
- Row heights round-trip only for rows that contain cells.
- `.xlsx` read/write does not preserve shared formulas, charts, pivots, images,
  comments, VBA, conditional formatting, data validation, `<extLst>`, or
  unknown ZIP parts.
- Structural edits, undo/redo, goal seek, `.calcbin`, and multi-threaded
  calculation are not implemented.
- Formula lexing is canonical en-US; only numeric-text input and date-name
  rendering are locale-aware.

---

## 18. Appendix A — Complete test inventory

### cell

- `cell/coerce_test.go`: `TestToNumberMatrix`, `TestEqualityQuirks`,
  `TestEqualPropagatesError`, `TestCompareTypeOrder`, `TestArithmetic`,
  `TestNegateAndPercent`, `TestConcat`, `TestFormatGeneral`
- `cell/coord_test.go`: `TestCoordRoundTrip`, `TestCoordBounds`,
  `TestColumnName`, `TestColumnIndex`, `TestParseA1`,
  `TestGeneralFormatNegativeZero`
- `cell/date_test.go`: `TestDateToSerial`, `TestDateTwoDigitYearWindow`,
  `TestSerialToDate`, `TestDateSerialRoundTrip`, `TestDate1904System`
- `cell/value_test.go`: `TestCellValueSize`, `TestConstructorsValidate`,
  `TestNewNumberNormalizesNonFinite`, `TestAssertStoredRejectsOmitted`,
  `TestValidateRejectsDirtyEmpty`

### engine

- `engine/engine_test.go`: `TestValueRoundTripAcrossTiles`,
  `TestFormulaDependencyChain`, `TestRangeDependency`,
  `TestCycleBecomesZeroAndDownstreamEvaluates`, `TestSelfReferenceCycle`,
  `TestPatchReportsChangesThenStabilizes`, `TestSnapshotIsolation`,
  `TestFormulaTextAndClear`, `TestSetFormulaRejectsBadInput`,
  `TestInputLocale`, `TestSheetBounds`, `TestSnapshotConcurrentRead`,
  `TestLazyFunctionsInWorkbook`, `TestCriteriaAndLookupInWorkbook`,
  `TestDateFunctionsInWorkbook`, `TestClockInjectionInWorkbook`,
  `TestReferenceFunctionsInWorkbook`
- `engine/names_test.go`: `TestDefinedNameConstantAndRange`,
  `TestDefinedNameComposition`, `TestDefinedNameScopes`,
  `TestDefinedNameCycleAndMissing`, `TestDefinedNameDependencyOrder`,
  `TestCrossSheetReferences`, `TestDefinedNameWithSheetReference`,
  `TestSameFormulaTextOnDifferentSheets`, `TestNameAPI`
- `engine/sheetmeta_test.go`: `TestSheetMetaAPI`
- `engine/styles_test.go`: `TestCellStylesAPI`

### formula

- `criteria_test.go`: `TestCountIf`, `TestSumIf`, `TestCountIfs`,
  `TestSumIfs`, `TestAverageIf`, `TestAverageIfs`
- `date1904_test.go`: `TestDateFunctions1904`, `TestTodayNow1904`
- `date_test.go`: `TestDateConstructor`, `TestDateParts`
- `datetime_test.go`: `TestWeekday`, `TestMonthArithmetic`,
  `TestNetworkDaysWorkday`, `TestTimeParts`, `TestClockFunctions`,
  `TestDateSerialOverflow`
- `eval_test.go`: `TestArithmeticPrecedence`, `TestErrorPropagation`,
  `TestTextAndComparison`, `TestReferencesAndAggregates`,
  `TestEmptyRefArithmetic`, `TestCompileErrors`
- `financial_test.go`: `TestFinancialCore`, `TestFinancialAmortization`,
  `TestIrr`
- `functions_test.go`: `TestTextFunctions`, `TestLogicalFunctions`,
  `TestInfoFunctions`, `TestMathFunctions`
- `golden_test.go`: `TestGoldenFixtures`
- `lazy_test.go`: `TestLazyIF`, `TestIFERRORAndIFNA`,
  `TestIFSChooseSwitch`
- `lookup_extra_test.go`: `TestHLookup`, `TestXLookup`
- `lookup_test.go`: `TestVLookup`, `TestIndex`, `TestMatch`, `TestFind`
- `math_text_more_test.go`: `TestLogExp`, `TestCeilingFloorMRound`,
  `TestRoundSnapping`, `TestCeilingFloorMath`, `TestProperReptExact`,
  `TestCharCode`
- `reference_test.go`: `TestRowsColumns`, `TestRowColumn`, `TestAddress`,
  `TestRowColumnCurrentCell`, `TestOffset`, `TestIndirect`,
  `TestIndirectR1C1`, `TestIndirectSheetQualified`
- `stats_test.go`: `TestMedian`, `TestModeSingle`, `TestStdevVar`,
  `TestLargeSmall`, `TestRankEq`, `TestPercentileQuartile`
- `textfmt_test.go`: `TestTextFunction`
- `text_more_test.go`: `TestRoundDirected`, `TestTextJoin`,
  `TestSubstitute`, `TestSearch`, `TestValueLocale`, `TestValue`
- `v2_functions_test.go`: `TestMoreAggregates`, `TestMoreInformation`,
  `TestReplaceAndNumberValue`, `TestDatedif`

### intern

- `intern/interner_test.go`: `TestInternStableAndReserved`

### pkg/format

- `pkg/format/date_test.go`: `TestDate`, `TestDateErrors`,
  `TestDate1904System`, `TestDateLocale`
- `pkg/format/general_test.go`: `TestGeneral`
- `pkg/format/number_test.go`: `TestNumber`, `TestNumberErrors`,
  `TestNumberWidth`
- `pkg/format/text_test.go`: `TestIsDatePattern`, `TestText`

### storage

- `storage/slab_test.go`: `TestSlabAllocGetFree`,
  `TestSlabReuseBumpsGeneration`, `TestSlabStaleHandlePanics`,
  `TestSlabDoubleFreePanics`
- `storage/tile_test.go`: `TestTileSetGetMaskVersion`, `TestTileClearOnEmpty`,
  `TestTileKeyDistinct`, `TestLocalIndex`

### xlsx

- `xlsx/xlsx_test.go`: `TestRoundTrip`, `TestMarshalContainsRequiredParts`,
  `TestDefinedNamesRoundTrip`, `TestStylesAndNumberFormatsRoundTrip`,
  `TestSheetLayoutRoundTrip`, `TestSaveOpen`, `TestDate1904RoundTrip`,
  `TestReadSharedStringsAndFallback`

---

## 19. Appendix B — Complete file inventory

### Root

`AGENTS.md`, `CHANGELOG.md`, `DOCUMENTATION.md`, `LICENSE`, `README.md`,
`VERSION`, `VERSIONING.md`, `go.mod`, `.gitignore`,
`.github/workflows/ci.yml`.

### `cell/`

`coerce.go`, `coerce_test.go`, `coord.go`, `coord_test.go`, `date.go`,
`date_test.go`, `value.go`, `value_test.go`.

### `engine/`

`engine.go`, `calc.go`, `names.go`, `sheetmeta.go`, `styles.go`,
`engine_test.go`, `names_test.go`, `sheetmeta_test.go`, `styles_test.go`.

### `formula/`

Source:

`ast.go`, `builtins.go`, `builtins_criteria.go`, `builtins_date.go`,
`builtins_datetime.go`, `builtins_extra.go`, `builtins_financial.go`,
`builtins_info_more.go`, `builtins_lazy.go`, `builtins_lookup.go`,
`builtins_lookup_extra.go`, `builtins_math_more.go`,
`builtins_reference.go`, `builtins_stats.go`, `builtins_text_more.go`,
`builtins_textfmt.go`, `bytecode.go`, `compiler.go`, `lexer.go`, `parser.go`,
`token.go`, `vm.go`.

Tests:

`criteria_test.go`, `date1904_test.go`, `date_test.go`, `datetime_test.go`,
`eval_test.go`, `financial_test.go`, `functions_test.go`, `golden_test.go`,
`lazy_test.go`, `lookup_extra_test.go`, `lookup_test.go`,
`math_text_more_test.go`, `reference_test.go`, `stats_test.go`,
`textfmt_test.go`, `text_more_test.go`, `v2_functions_test.go`.

Fixtures:

`testdata/stats_golden.json`, `testdata/datetime_golden.json`,
`testdata/financial_golden.json`, `testdata/lookup_golden.json`,
`testdata/v2_golden.json`.

### `intern/`

`interner.go`, `interner_test.go`.

### `internal/`

`xdate/xdate.go`, `xnum/xnum.go`.

### `pkg/format/`

`conditions.go`, `date.go`, `date_test.go`, `fraction.go`, `general.go`,
`general_test.go`, `locale.go`, `number.go`, `number_test.go`, `text.go`,
`text_test.go`.

### `storage/`

`slab.go`, `slab_test.go`, `tile.go`, `tile_test.go`.

### `xlsx/`

`read.go`, `write.go`, `xlsx.go`, `xlsx_test.go`.

### `docs/`

`calc-go-engine-architecture.md`, `DECISIONS.md`, `implementation-plan.md`,
`PRODUCT-SCOPE.md`, `TEST-ORACLE.md`, `V1-SCOPE.md`, `VERSIONS.md`.

### `graphify-out/` (generated)

`graph.json`, `graph.html`, `GRAPH_REPORT.md`, `manifest.json`, `cache/`.
