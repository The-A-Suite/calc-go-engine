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
| Built-in functions | **224** registered functions |
| Go test functions | **231** across **57** `_test.go` files |
| Golden fixture cases | **166** across 6 JSON fixtures |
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
| `TypeArray` | Array value | Yes (dynamic arrays) |
| `TypeReference` | First-class reference | Reserved |
| `TypeLambda` | Lambda value | Yes (LET/LAMBDA) |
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
  - `SpillGhostMask [64]uint64`
  - `MutationVersion uint64`
- Methods: `Get(row, col)`, `Set(row, col, v)`, `IsPopulated(row, col)`,
  `SetGhost(row, col)`, `ClearGhost(row, col)`, `IsGhost(row, col)`.
- `SpillGhostMask` marks active dynamic-array spill ghost cells for write
  protection and footprint cleanup; it is preserved by copy-on-write tile
  clones.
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

- `intern.New()` reserves id 0 for the empty string and defaults the byte
  ceiling to `intern.MaxInternedBytes` (512 MB).
- `Intern(s) uint32`, `TryIntern(s) (uint32, bool)`, `Get(id) string`,
  `Len() int`, `Bytes() int64`, `MaxBytes() int64`,
  `SetMaxBytes(limit int64)`, `NeedsSweep() bool`.
- `TryIntern` reports `ok = false` when allocating a new string would exceed
  the byte ceiling; existing entries always resolve.
- IDs are stable while the string is live; unknown or swept ids resolve to
  `""`. Swept ids are tombstoned and never reused.
- Epoch tracking: `SetEpoch(epoch)`, `Epoch()`, `LastSeen(id)`, and
  `SweepEpoch(epoch, live func(id uint32) bool)`. The callback marks entries
  seen in the epoch and keeps them; unmarked entries are removed from the map,
  their string payload is released, and byte accounting is reduced.
- `NeedsSweep` reports when allocated bytes reach 85% of the ceiling.
- Safe for concurrent use.

---

## 8. Formula pipeline (`formula`)

### 8.1 Lexer

- Input is canonical **en-US** formula text; a leading `=` is optional.
- Limit: `MaxFormulaChars = 8,192`.
- Tokens (`TokenKind`):
  `EOF`, `Number`, `String`, `Bool`, `Error`, `Ident`, `Ref`, `LParen`,
  `RParen`, `Comma`, `Colon`, `Plus`, `Minus`, `Star`, `Slash`, `Caret`,
  `Percent`, `Amp`, `Eq`, `Neq`, `Lt`, `Lte`, `Gt`, `Gte`, `At`, `StructRef`,
  `LBrace`, `RBrace`, `Semi`.
- Identifiers are uppercased; `TRUE`/`FALSE` become boolean literals unless
  followed by `(`.
- `@` is lexed as `TokAt` and parsed as the prefix implicit-intersection
  operator.
- In call position, Excel future-function prefixes `_xlfn.`,
  `_xlfn._xlws.`, and `_xlws.` are stripped case-insensitively (e.g.
  `_xlfn.XLOOKUP(...)` resolves to `XLOOKUP`).
- Structured table references are scanned as one `TokStructRef` token
  (`Table1[Amount]`, `Table1[[#Headers],[Amount]]`, `Table1[@Qty]`, and
  unqualified `[@Qty]`). Brackets are balanced, spaces are allowed inside
  column names, and an apostrophe escapes the following character.
- Array constants use `{` ... `}`, comma for columns, and semicolon for rows
  (for example `{1,2;3,4}`); `TokLBrace`, `TokRBrace`, and `TokSemi` are
  lexed as punctuation.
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
| 7 | prefix `+`, `-`, `@` | unary |
| 8 | `:` | range |

Rules and limits:

- `MaxNestingDepth = 64` (parse recursion).
- `:` requires two cell references; a sheet qualifier on either endpoint applies
  to the whole rectangle.
- Structured references support column names, `[#All]`/`[#Data]`/`[#Headers]`/
  `[#Totals]`/`[#This Row]`, `@` shorthand, and `[Col1]:[Col2]` column ranges.
- Array constants must be rectangular and non-empty; ragged rows and trailing
  semicolons are parse errors.
- A bare identifier becomes a defined-name node (which also resolves to a
  table's data body at runtime); identifier followed by `(` becomes a
  built-in call.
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
| `StructRefNode` | Structured table reference (table, column(s), item) |
| `ArrayNode` | Rectangular array constant (rows, cols, row-major elements) |
| `UnaryNode` | Prefix `+`/`-` |
| `PercentNode` | Postfix `%` |
| `ImplicitNode` | Prefix `@` implicit intersection |
| `BinaryNode` | Infix operator |
| `CallNode` | Built-in function call, LET/LAMBDA special form, or name in call position |
| `OmittedNode` | Omitted function argument (`F(,x)`) |
| `OptionalParamNode` | Bracketed optional LAMBDA parameter (`[y]`) |
| `SpillNode` | Postfix `#` spill reference operator (`A1#`) |
| `InvokeNode` | Postfix closure invocation (`LAMBDA(...)(x)`) |

### 8.3 Compiler and bytecode

`Compile(node) (*Program, error)` validates built-in arity and lowers the AST.
`CompileWithNames(node, callable)` additionally permits calls to names for
which `callable(name)` reports true (lambda-valued defined names).

`Program`:

| Field | Contents |
|---|---|
| `Code []Instruction` | Bytecode |
| `Consts []Const` | Literal pool |
| `Refs []cell.Coord` | Single-cell references |
| `Ranges []RangeRect` | Rectangle pool |
| `Thunks []ArgThunk` | Lazy argument code ranges |
| `Names []NameRef` | Defined-name operands |
| `StructRefs []StructRef` | Structured-reference operands |
| `Locals []string` | LET binding names (`OpBindLocal`) |
| `Lambdas []LambdaDef` | Compiled `LAMBDA` parameter/body definitions |

`Instruction` has `Op`, `A`, `B`, `C` (`uint32` fields).

Opcode set:

`OpPushConst`, `OpLoadCell`, `OpLoadRange`, `OpAdd`, `OpSub`, `OpMul`, `OpDiv`,
`OpPow`, `OpConcat`, `OpEq`, `OpNeq`, `OpLt`, `OpLte`, `OpGt`, `OpGte`,
`OpNegate`, `OpPercent`, `OpJump`, `OpCall`, `OpCallLazy`, `OpCallRef`,
`OpLoadName`, `OpLoadStructRef`, `OpMakeArray`, `OpIntersect`,
`OpPushOmitted`, `OpEnterScope`, `OpLeaveScope`, `OpBindLocal`,
`OpMakeLambda`, `OpCallClosure`, `OpSpillRef`, `OpHalt`.

Reference-returning functions (`OFFSET`, `INDIRECT`) use `OpCallRef`; lazy
functions use thunk ranges plus `OpCallLazy`. `LET` enters a lexical scope and
binds values sequentially; `LAMBDA` emits a closure definition; closure calls
use `OpCallClosure` (with a tail-position flag in `B` for trampolining).
`OpSpillRef` implements `A1#` through the optional `SpillResolver` source
interface.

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
- `TableResolver`: `ResolveTable(name string) (TableBinding, bool)` and
  `TableAt(sheet uint16, row, col uint32) (TableBinding, bool)`
- `TableBinding{Key, Sheet, R1, C1, R2, C2, HeaderRows, TotalsRows, Columns}`
- `StructRef{Table, Column, Column2, Item}` (`StructData`, `StructAll`,
  `StructHeaders`, `StructTotals`, `StructThisRow`)
- Optional `RangeVersionSource`: `RangeVersion(sheet, r1, c1, r2, c2 uint32) uint64`
  — enables per-`(RangeRect, version)` exact-match lookup hash caching.
- Optional `MetaResolver`: `SheetCount() int`,
  `FormulaText(coord) (string, bool)`,
  `ColumnWidth(sheet, col) (float64, bool)`, and `CellFormat(coord) string`
  — powers `SHEET`/`SHEETS`/`FORMULATEXT`/`ISFORMULA`/`CELL`. Both the engine
  live source and `Snapshot` implement it.
- Optional `SpillResolver`: `SpillRange(coord) (RangeRect, bool)` — powers the
  `#` spill reference operator; implemented by the engine live source and
  `Snapshot` (covering active spills and CSE array footprints).
- Optional `RangeScanner`: `ScanRange(sheet, r1, c1, r2, c2, visit)` — scans a
  rectangle directly over tile storage in row-major order (including empty
  cells) instead of per-cell map lookups.
- Optional `RangeStatsSource`: `RangeStats(sheet, r1, c1, r2, c2) RangeStats` —
  numeric aggregation fast path (`Sum`, `Count`, `Min`, `Max`, first error) used
  by single-range `SUM`/`COUNT`/`AVERAGE`/`MIN`/`MAX`. Both the engine live
  source and `Snapshot` implement `RangeScanner` and `RangeStatsSource`.
- `ArrayMatrix{Rows, Cols, Data}` — intermediate row-major array whose
  `CellValue` elements are pointer-free; `MaxArrayCells = 1 << 22` bounds a
  matrix allocation. Array and lambda handles are local to one `VM.RunRaw`.
- `LambdaParam{Name, Optional}` / `LambdaDef{Params, Body}` — compiled
  parameter and body templates for `LAMBDA`.

VM methods:

- `NewVM(in, src)`
- `Run(program) (cell.CellValue, error)` — executes and scalarizes the result
- `RunRaw(program) (Value, error)` — preserves top-level reference/array/lambda
  handles for the engine's spill commit
- `Resolve(value) cell.CellValue` — scalarizes references/arrays; rejects bare
  lambdas with `#VALUE!` and nested arrays with `#CALC!`
- `ArrayMatrixOf(cv) *ArrayMatrix`
- `SetContext(context.Context)` — cooperative cancellation: the bytecode loop
  polls every 1,024 instructions, tail-call loops every 64 iterations, and
  array/combinator loops every 64–256 elements; cancellation unwinds with the
  context error.
- `EnableLocalInterning()` / `ResetLocalStrings()` / `LocalStrings()` — worker
  VMs allocate new string handles in a private table (high-bit tagged);
  `CanonicalizeString` lets the coordinator intern results into the shared
  interner in deterministic coordinate order.
- `EvalThunk(thunk) (Value, error)`
- `SetClock(func() time.Time)`
- `SetInputLocale(format.InputLocale)` — localized numeric parsing,
  `NUMBERVALUE` defaults, and locale-aware `UPPER`/`LOWER` casing
- `SetDateSystem(cell.DateSystem)`
- `SetCurrentCell(cell.Coord)`
- `SetNames(NameResolver)`
- `SetTables(TableResolver)`
- `SetMeta(MetaResolver)`
- `SetRandomSeed(seed, epoch uint64)` — configure deterministic RNG streams
- `SetWaveNow(time.Time)` — pin `TODAY`/`NOW` across subsequent `Run` calls
- `DynamicDeps() []RangeRect` — references resolved by the most recent `Run`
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
- `@` implicit intersection (`OpIntersect`) picks the cell from a reference
  that shares the current row (single-row range) or current column (single-
  column range), or the current row/column cell for a 2-D range; a scalar
  passes through unchanged and miss/hit outside the range yields `#VALUE!`.
- Structured references (`OpLoadStructRef`) resolve against `TableResolver`:
  unknown tables yield `#NAME?`, unknown columns or missing header/totals/data
  sections yield `#REF!`, and this-row/implicit refs outside the table's data
  rows yield `#VALUE!` (or `#NAME?` when no table contains the cell). Bare
  identifiers fall back from defined names to a table's data body.
  `ResolveStructRef` and `ResolveTableData` expose the same resolution for
  dependency-graph construction.
- `ShiftFormula(formula, baseSheet, sheets, dRow, dCol)` translates relative
  A1 references by a row/column offset, preserving `$` anchors, sheet
  qualifiers, structured references, and string literals; out-of-bounds
  targets become `#REF!`.
- `ToR1C1(formula, sheets, anchor)` converts A1 cell references into R1C1
  notation relative to the anchor cell: absolute `$` components become
  `R<n>`/`C<n>`, relative components become `R[<offset>]`/`C[<offset>]`, and
  zero offsets collapse to bare `R`/`C` (so the anchor cell is `RC`).
  `FromR1C1(formula, anchor)` resolves R1C1 references back to A1, preserving
  absolute markers; out-of-bounds targets become `#REF!`. Both preserve the
  leading `=`, strings, quoted sheet names, structured references, function
  names, and operators. They translate cell/range references only (standalone
  whole-row/column R1C1 shorthand such as `C1` or `R1` is not rewritten).
- Array lifting and broadcasting: array constants (`OpMakeArray`) and
  multi-cell references materialize to `ArrayMatrix` in array contexts.
  Operators and non-array-aware scalar built-ins broadcast element-wise to the
  union shape; `1xN`/`Mx1` vectors broadcast across their opposing axis and
  out-of-range positions become `#N/A`. Errors stay isolated per element.
  Allocations over `MaxArrayCells` or worksheet bounds yield `#NUM!`.
- `IF`/`IFERROR`/`IFNA` broadcast conditions/fallbacks element-wise, while
  `IFS`/`SWITCH` reject array conditions/tests with `#VALUE!`. `AND`/`OR`/`XOR`
  and aggregate/statistical functions iterate array elements as range-like
  values. `SUMPRODUCT` requires identical dimensions; `MMULT` requires
  `array1.Columns == array2.Rows`; `TRANSPOSE` swaps dimensions and converts
  empty range cells to `0`.
- Standalone `Run`/`Evaluate` scalarizes top-level array results to their
  top-left element; the engine uses `RunRaw` so array results spill through the
  engine's dynamic-array lifecycle. Explicit `@` on an array yields `#VALUE!`.
- `LET` evaluates bindings sequentially in fresh lexical scopes (duplicate
  names shadow earlier ones). `LAMBDA` captures visible bindings by value at
  creation, supports bracketed optional parameters (`[y]` binds `TypeOmitted`),
  partial application/currying, and self-recursive LET bindings.
- Closure call depth is bounded by `MaxNestingDepth` (non-tail recursion →
  `#NUM!`); tail-position closure calls (including tail branches of `IF`/`IFS`/
  `SWITCH`/`CHOOSE`/`IFERROR`/`IFNA` and final `LET` expressions) are
  trampolined in place and bounded by `MaxTailIterations = 1 << 20`.
- `MAP`/`BYROW`/`BYCOL` invoke closures per element/row/column; `REDUCE`/`SCAN`
  iterate row-major with omitted-initial-value seeding; `MAKEARRAY` passes
  1-based indices. Multi-cell arrays returned by `BYROW`/`BYCOL` closures yield
  `#CALC!`; nested arrays/lambdas at commit are rejected (`#CALC!`/`#VALUE!`).
- `OpSpillRef` resolves a single-cell anchor through `SpillResolver`; a valid
  spill or CSE footprint yields the covering reference, a multi-cell reference
  is accepted when it exactly names that footprint, an array value passes
  through unchanged (`SEQUENCE(3)#`, `LET(x, SEQUENCE(3), SUM(x#))`), a
  `#SPILL!` anchor propagates `#SPILL!`, and a non-array scalar yields `#REF!`.
- Closure bodies participate in dependency discovery: `Program.Lambdas` bodies
  are scanned recursively for precedents and spill-footprint dependents, so
  `LET`/`LAMBDA` formulas reading external cells order correctly.
- Range scans use `RangeScanner` when available; single-range numeric
  aggregates use `RangeStatsSource` (falling back to `eachCell`/`collectNumbers`
  for custom sources).
- RNG streams are seeded lazily on the first `RAND`/`RANDBETWEEN`/`RANDARRAY`
  call per top-level evaluation, and the volatile memo is cleared per cell.
- Reference-returning calls (`OFFSET`, `INDIRECT`) append their resolved
  rectangles to `VM.DynamicDeps` for the engine's dependency convergence.
  `SetWaveNow` pins `TODAY`/`NOW` across `Run` calls; without it, each `Run`
  captures one local wave timestamp, so repeated calls within a formula agree.
- Exact-match `MATCH`, `VLOOKUP`, `HLOOKUP`, and `XLOOKUP` lazily build a
  value-only hash index cached per `(RangeRect, RangeVersion)` when the cell
  source implements `RangeVersionSource`. Wildcard patterns, empty-equality
  edge cases, and MATCH's error-propagation path fall back to linear scans so
  observable semantics stay identical. The cache is bounded (64 entries,
  cleared when full).
- `RAND`/`RANDBETWEEN` use a per-`Run` ChaCha8 stream seeded from
  `(seed, epoch, anchor cell)`; volatile call results are memoized per call
  site and evaluated-argument hash for the duration of one top-level cell
  evaluation, so repeated passes within a wave are stable. `RANDBETWEEN`
  rounds bottom up and top down and returns `#NUM!` when the interval is empty.
- `Evaluate(formula, sheet, src, in)` is a one-shot parse/compile/run helper.
- Localized formula I/O is an explicit translation layer; the canonical AST
  stays en-US. `TranslateLocalized(src, loc)` converts localized syntax
  (decimal commas, `;` argument separators, localized array separators,
  function/boolean aliases) to canonical en-US text; `ParseLocalized(src,
  sheet, sheets, loc)` parses the translated text; `ToLocalized(src, sheet,
  sheets, loc)` renders canonical formula text back into localized input
  syntax. Strings, quoted sheet names, structured references, and the leading
  `=` are preserved. `NUMBERVALUE` derives omitted decimal/group separators
  from `InputLocale`, `VALUE` recognizes the locale currency symbol in
  addition to `$€£¥`, and `UPPER`/`LOWER` apply Turkish dotted/dotless I rules
  when `InputLocale.CaseLocale` starts with `tr`.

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
| `RefArg1` | Keep argument 1 as a reference (`CELL`) |
| `ArrayAware` | Consume arrays/references natively instead of scalar-lifting |
| `AcceptOmitted` | Preserve `TypeOmitted` args (ISOMITTED/REDUCE/SCAN) |
| `Fn` | Eager implementation |
| `RefFn` | Reference-returning implementation |
| `LazyFn` | Lazy implementation |

Registration helpers: `register`, `registerRef`, `registerRefFn`,
`registerLazy`, `registerAcceptOmitted`; lookup through
`LookupBuiltin(name)`. `LET` and `LAMBDA` are compiler special forms rather
than registry entries.

**Total registered functions: 224.**

### 9.1 Aggregates (20)

`ABS`(1–1), `AVERAGE`(1–*), `COUNT`(1–*), `COUNTA`(1–*), `COUNTBLANK`(1–1),
`COUNTIF`(2–2), `COUNTIFS`(2–*), `SUMIF`(2–3), `SUMIFS`(3–*),
`AVERAGEIF`(2–3), `AVERAGEIFS`(3–*), `MAX`(1–*), `MIN`(1–*), `MINIFS`(3–*),
`MAXIFS`(3–*), `SUM`(1–*), `PRODUCT`(0–*), `SUMPRODUCT`(1–*),
`SUBTOTAL`(2–*), `AGGREGATE`(3–*).

Notes: `SUBTOTAL` supports function numbers 1–11 and 101–111. It does not yet
exclude nested `SUBTOTAL` results. `AGGREGATE` supports reference functions
1–13, array functions 14–19 with required `k`, and options 0–7 including
nested `SUBTOTAL`/`AGGREGATE` skipping (via formula metadata) and error
ignoring; hidden-row options behave like their non-hidden counterparts until
hidden-row metadata is modeled. `SUMPRODUCT` requires equal dimensions and
treats text/blanks as 0 and logicals as 1/0. `COUNTBLANK` counts empty cells
and empty-string cells in ranges and arrays. `MINIFS`/`MAXIFS` require matching
criteria/value shapes and return `0` when nothing matches.
Array criteria arguments array-lift for `COUNTIF`, `SUMIF`, `AVERAGEIF`,
`COUNTIFS`, `SUMIFS`, `AVERAGEIFS`, `MINIFS`, and `MAXIFS`: passing an array or
multi-cell reference in any criteria position returns an array of results
broadcast to the criteria union shape (mismatched axes pad with `#N/A`).

### 9.2 Statistics (30)

`MEDIAN`(1–*), `MODE.SNGL`(1–*), `MODE.MULT`(1–*), `STDEV.S`(1–*),
`STDEV.P`(1–*), `VAR.S`(1–*), `VAR.P`(1–*), `LARGE`(2–2), `SMALL`(2–2),
`RANK.EQ`(2–3), `RANK.AVG`(2–3), `PERCENTILE.INC`(2–2),
`QUARTILE.INC`(2–2), `PERCENTILE.EXC`(2–2), `QUARTILE.EXC`(2–2),
`CORREL`(2–2), `COVARIANCE.P`(2–2), `COVARIANCE.S`(2–2), `SLOPE`(2–2),
`INTERCEPT`(2–2), `RSQ`(2–2), `FORECAST.LINEAR`(3–3),
`NORM.DIST`(4–4), `NORM.INV`(3–3), `NORM.S.DIST`(2–2), `NORM.S.INV`(1–1),
`T.DIST`(3–3), `T.INV`(2–2), `CHISQ.DIST`(3–3), `F.DIST`(4–4).

Notes: `MODE.MULT` returns a vertical array of tied modes (`#N/A` when no value
repeats). `RANK.AVG` averages tied ranks. `PERCENTILE.EXC`/`QUARTILE.EXC`
exclude 0 and 1 endpoints and return `#NUM!` outside the valid position range.
Paired regression functions align ranges by position, propagate errors, ignore
pairs with non-numeric entries, require equal lengths (`#N/A` otherwise), and
return `#DIV/0!` when variance is zero or too few data points exist.
`NORM.DIST`/`NORM.S.DIST` use `erfc` for the CDF and an Acklam approximation
refined with Halley steps for `NORM.INV`/`NORM.S.INV`; `T.DIST`/`T.INV`,
`CHISQ.DIST`, and `F.DIST` use regularized incomplete beta/gamma functions
(Lentz continued fractions) with integer-truncated degrees of freedom and
`#NUM!` validation.

### 9.3 Text (25)

`LEN`(1–1), `LEFT`(2–2), `RIGHT`(2–2), `MID`(3–3), `FIND`(2–3),
`SEARCH`(2–3), `SUBSTITUTE`(3–4), `PROPER`(1–1), `REPT`(2–2), `EXACT`(2–2),
`CHAR`(1–1), `CODE`(1–1), `TRIM`(1–1), `UPPER`(1–1), `LOWER`(1–1),
`CONCAT`(1–*), `CONCATENATE`(1–*), `REPLACE`(4–4), `TEXT`(2–2),
`TEXTJOIN`(3–*), `VALUE`(1–1), `NUMBERVALUE`(1–3), `CLEAN`(1–1),
`UNICHAR`(1–1), `UNICODE`(1–1).

Notes: text functions count UTF-16 code units. `SEARCH`/criteria matching
support `*`, `?`, and `~` wildcards. `TEXT` uses `pkg/format`. `NUMBERVALUE`
accepts custom decimal/grouping separators (omitted separators default from
the active `InputLocale`) and trailing `%` signs. `CLEAN`
strips ASCII control characters 0–31; `UNICHAR`/`UNICODE` convert Unicode code
points (rejecting surrogate code points).

### 9.4 Logical and information (28)

`AND`(1–*), `OR`(1–*), `XOR`(1–*), `NOT`(1–1), `TRUE`(0–0), `FALSE`(0–0),
`ISBLANK`(1–1), `ISNUMBER`(1–1), `ISTEXT`(1–1), `ISNONTEXT`(1–1),
`ISFORMULA`(1–1), `ISLOGICAL`(1–1), `ISERROR`(1–1), `ISERR`(1–1),
`ISNA`(1–1), `ISREF`(1–1), `ISEVEN`(1–1), `ISODD`(1–1), `T`(1–1), `N`(1–1),
`NA`(0–0), `TYPE`(1–1), `ERROR.TYPE`(1–1), `FORMULATEXT`(1–1),
`SHEET`(0–1), `SHEETS`(0–1), `CELL`(1–2), `INFO`(1–1).

Notes: `TYPE` returns 1 number, 2 text, 4 logical, 16 error, 64 array/reference
rectangle. `ERROR.TYPE` maps `#NULL!`=1 through `#N/A`=7 and
`#GETTING_DATA`=8. `T` returns text unchanged, propagates errors, and yields
`""` for non-text values. `FORMULATEXT` returns the source formula with a
leading `=` (`#N/A` when the cell has no formula); `ISFORMULA` reports whether
a reference contains a formula. `SHEET()` returns the current sheet number,
`SHEET(sheet/ref/text)` resolves a sheet name or reference (`#N/A` if unknown),
and `SHEETS()` returns the workbook sheet count (`SHEETS(ref)` returns 1).
`CELL` supports `address`, `col`, `row`, `contents`, `type`, `prefix`,
`protect`, `color`, `parentheses`, `width`, and `format`; `width` uses custom
column widths (default 8.43 rounded) and `format` maps number formats to
Excel's summary code (`G`, `F*`, `C*`, `P*`, `S*`, `D4`). Unsupported info types
(including `filename`) return `#VALUE!`. `ISREF` reports whether its argument is
a reference (including `OFFSET`/`INDIRECT` results). `INFO` supports
`directory`, `numfile`, `origin`, `osversion`, `recalc`, `release`, `system`,
`memavail`, `memused`, and `totmem`; `numfile` uses the workbook sheet count
when available.

### 9.5 Math (26)

`ROUND`(2–2), `ROUNDUP`(2–2), `ROUNDDOWN`(2–2), `TRUNC`(1–2), `INT`(1–1),
`MOD`(2–2), `POWER`(2–2), `SQRT`(1–1), `SIGN`(1–1), `EXP`(1–1), `LN`(1–1),
`LOG`(1–2), `LOG10`(1–1), `CEILING`(2–2), `CEILING.MATH`(1–3),
`FLOOR`(2–2), `FLOOR.MATH`(1–3), `MROUND`(2–2), `PI`(0–0), `GCD`(1–*),
`LCM`(1–*), `FACT`(1–1), `MMULT`(2–2), `MUNIT`(1–1), `RAND`(0–0),
`RANDBETWEEN`(2–2).

Notes: rounding uses Excel's 15-significant-digit snapping and half-away-from-
zero behavior. `GCD`/`LCM` truncate operands and reject negatives or overflow.
`MMULT` requires matching inner dimensions and numeric matrices (blanks become
0, logicals 1/0, text yields `#VALUE!`). `MUNIT` returns an identity array,
bounded by `MaxArrayCells`. `RAND` returns uniform `[0,1)` and `RANDBETWEEN`
returns inclusive integers after rounding bottom up and top down; both draw
from the VM's deterministic `(seed, epoch, anchor)` stream and are stable
within a recalculation wave.

### 9.6 Date and time (25)

`DATE`(3–3), `YEAR`(1–1), `MONTH`(1–1), `DAY`(1–1), `WEEKDAY`(1–2),
`WEEKNUM`(1–2), `ISOWEEKNUM`(1–1), `EDATE`(2–2), `EOMONTH`(2–2),
`DAYS`(2–2), `DAYS360`(2–3), `NETWORKDAYS`(2–3),
`NETWORKDAYS.INTL`(2–4), `WORKDAY`(2–3), `WORKDAY.INTL`(2–4),
`DATEVALUE`(1–1), `TIMEVALUE`(1–1), `YEARFRAC`(2–3), `TIME`(3–3),
`HOUR`(1–1), `MINUTE`(1–1), `SECOND`(1–1), `TODAY`(0–0), `NOW`(0–0),
`DATEDIF`(3–3).

Notes:

- All honor the workbook date system (1900/1904).
- `TODAY`/`NOW` use an injectable clock (`Workbook.SetClock`, `VM.SetClock`),
  frozen to one timestamp per `Calculate` wave (or per standalone `VM.Run`).
- `WEEKDAY` supports return types 1, 2, 3, and 11–17, including the 1900 quirk.
- `WEEKNUM` supports return types 1, 2, 11–17, and ISO 21; `ISOWEEKNUM` is
  ISO 8601.
- `EDATE`/`EOMONTH` clamp to month end.
- `DATEDIF` supports `Y`, `M`, `D`, `MD`, `YM`, `YD` and preserves Excel's
  historical negative-`MD` behavior.
- `DAYS360` supports US/NASD and European methods; `YEARFRAC` supports bases
  0–4.
- `NETWORKDAYS.INTL`/`WORKDAY.INTL` accept weekend codes 1–7 and 11–17 or a
  seven-character `0`/`1` weekend string (Monday-first) plus holidays.
- `DATEVALUE`/`TIMEVALUE` parse ISO or en-US date/time text via the same
  parser as `VALUE`.

### 9.7 Lookup (6)

`MATCH`(2–3), `VLOOKUP`(3–4), `HLOOKUP`(3–4), `XLOOKUP`(3–6), `XMATCH`(2–4),
`INDEX`(2–3).

`XLOOKUP`/`XMATCH` support exact match, next-smaller/larger, wildcard matching,
reverse search, and (for `XLOOKUP`) a custom not-found value. Search mode `-1`
scans last-to-first; all other search modes currently scan first-to-last as a
linear search.

Notes:

- Exact-match searches (`MATCH` type 0, `VLOOKUP`/`HLOOKUP` `range_lookup=FALSE`,
  and `XLOOKUP`/`XMATCH` exact/wildcard modes) use a lazily built, value-only
  hash index cached by `(RangeRect, RangeVersion)` when the source implements
  `RangeVersionSource`. Keys fold Unicode simple-case cycles, so cached text
  equality matches `strings.EqualFold`.
- Index lookups fall back to linear scans for wildcard patterns, lookups that
  interact with empty-cell non-transitive equality, and `MATCH` ranges that
  contain errors (which must propagate if encountered before a match).
- The engine's calculation source combines tile `MutationVersion`s for the
  rectangle, invalidating cached indices whenever a key cell changes.

### 9.8 Reference (11)

`ROWS`(1–1), `COLUMNS`(1–1), `ROW`(0–1), `COLUMN`(0–1), `OFFSET`(3–5),
`INDIRECT`(1–2), `ADDRESS`(2–5), `TRANSPOSE`(1–1), `AREAS`(1–1),
`SINGLE`(1–1), `HYPERLINK`(1–2).

Notes:

- Zero-argument `ROW()`/`COLUMN()` use the VM's current cell.
- `ROW`/`COLUMN` keep a bare reference in argument 0.
- `ROWS`/`COLUMNS` report array dimensions for array constants/values.
- `OFFSET` returns a reference; negative height/width grow up/left.
- `INDIRECT` parses A1 or R1C1 text, optionally sheet-qualified.
- `ADDRESS` supports all four `abs_num` styles and optional sheet text.
- `TRANSPOSE` returns a transposed array; empty range cells become `0`.
- `AREAS` returns `1` for any valid reference (multi-area union references are
  not modeled yet) and `#VALUE!` for non-references.
- `SINGLE` passes scalars and single-cell references through and applies
  implicit intersection to ranges.
- `HYPERLINK` returns the friendly name when provided, else the link location,
  propagating errors from either argument.

### 9.9 Financial (18)

`PMT`(3–5), `FV`(3–5), `PV`(3–5), `NPER`(3–5), `RATE`(3–6), `NPV`(2–*),
`IRR`(1–2), `IPMT`(4–6), `PPMT`(4–6), `SLN`(3–3), `SYD`(4–4),
`DB`(4–5), `DDB`(4–5),
`EFFECT`(2–2), `NOMINAL`(2–2), `MIRR`(3–3), `XNPV`(3–3), `XIRR`(2–3).

Notes:

- Supports end-of-period and beginning-of-period payments (`type` 0/1).
- `RATE`/`IRR`/`XIRR` use Newton iteration with a bracketed-bisection fallback
  and return `#NUM!` when no root exists.
- `PMT` with `nper = 0` returns `#NUM!`.
- `IPMT(..., type=1)` reports zero interest for period 1.
- `XNPV`/`XIRR` require dates not earlier than the first date; `MIRR` requires
  both positive and negative cash flows.

### 9.10 Lazy (thunk-based) functions (6)

`IF`(2–3), `IFS`(2–*), `IFERROR`(2–2), `IFNA`(2–2), `CHOOSE`(2–*),
`SWITCH`(3–*).

These evaluate only the selected branch/argument. `IF`, `IFERROR`, and `IFNA`
broadcast element-wise over arrays; `IFS` and `SWITCH` reject array
conditions/tests with `#VALUE!`.

### 9.11 Dynamic arrays, shaping & lambdas (29)

Sequence/generator: `SEQUENCE`(1–4), `RANDARRAY`(0–5).

Shaping: `FILTER`(2–3), `SORT`(1–4), `SORTBY`(2–*), `UNIQUE`(1–3),
`HSTACK`(1–*), `VSTACK`(1–*), `TOCOL`(1–3), `TOROW`(1–3),
`WRAPCOLS`(2–3), `WRAPROWS`(2–3), `TAKE`(2–3), `DROP`(2–3),
`EXPAND`(2–4), `CHOOSECOLS`(2–*), `CHOOSEROWS`(2–*).

Text shaping: `TEXTSPLIT`(2–6), `TEXTBEFORE`(2–6), `TEXTAFTER`(2–6),
`VALUETOTEXT`(1–2), `ARRAYTOTEXT`(1–2).

Higher-order helpers: `ISOMITTED`(1–1), `MAP`(2–*), `REDUCE`(3–3),
`SCAN`(3–3), `BYROW`(2–2), `BYCOL`(2–2), `MAKEARRAY`(3–3).

Compiler special forms (not registry entries): `LET`, `LAMBDA` (with currying,
optional bracketed parameters, capture-by-value closures, defined-name/LET
recursion, and tail-call trampolining).

Notes:

- `SEQUENCE`/`RANDARRAY`/`MAKEARRAY`/`EXPAND` enforce worksheet bounds and
  `MaxArrayCells`; zero dimensions produce `#CALC!`, negatives `#VALUE!`, and
  oversize requests `#NUM!`. `RANDARRAY` uses the VM's deterministic stream.
- `FILTER` requires a one-dimensional `include` vector matching rows or columns
  and returns `if_empty` (or `#CALC!` with none) when nothing matches.
- `SORT`/`SORTBY` order values Number < Text < Boolean < Error with stable
  ordering and errors grouped last; `UNIQUE` deduplicates all value types
  (case-insensitively for text) and returns `#CALC!` on all-empty input or an
  empty `exactly_once` result.
- `TOCOL`/`TOROW` support ignore codes 0–3; `WRAPCOLS`/`WRAPROWS` pad with the
  supplied pad value (default `#N/A`); `TAKE`/`DROP` accept negative counts from
  the end; `CHOOSECOLS`/`CHOOSEROWS` accept negative indexes; `EXPAND` never
  shrinks.
- `TEXTSPLIT` accepts string or array delimiters, `ignore_empty`, `match_mode`
  0/1, and `pad_with`; `TEXTBEFORE`/`TEXTAFTER` support positive/negative
  instance numbers, case-insensitive matching, `match_end`, and
  `if_not_found` (default `#N/A`); `VALUETOTEXT`/`ARRAYTOTEXT` support concise
  (0) and strict (1) formats.
- `REDUCE`/`SCAN` accept an omitted initial value (`REDUCE(, array, lambda)`),
  seeding from `array[0]`; `MAP` broadcasts its input arrays to the union shape
  with `#N/A` padding; `BYROW`/`BYCOL` pass 1-D slices and reject multi-cell
  results with `#CALC!`.

### 9.12 Not implemented (deferred)

- `#` on a multi-cell reference yields `#REF!` unless the reference exactly
  matches an existing spill/CSE footprint; array-valued expressions pass
  through (`SEQUENCE(3)#`).
- Array/LAMBDA values are not stored in cells beyond spilled scalar values
  (`TYPE` reports `64` for a multi-cell reference or array).

---

## 10. Workbook engine (`engine`)

### 10.1 Types

| Type | Purpose |
|---|---|
| `Sheet{ID, Name}` | Sheet identity |
| `DefinedName{Name, Sheet, Formula}` | Workbook/sheet-scoped name (`Sheet = -1` global) |
| `Table{Name, Sheet, R1, C1, R2, C2, HeaderRows, TotalsRows, Columns}` | Named table (ListObject) definition |
| `MergeRange{R1, C1, R2, C2}` | Inclusive merged rectangle |
| `SheetMeta` | Merges, column widths, row heights, freeze panes |
| `Patch{Cells}` | Sorted recalculation changes |
| `PatchCell{Coord, Old, New}` | One changed cell |
| `Snapshot` | Immutable copy-on-write workbook view |
| `Workbook` | Mutable workbook state |

`Snapshot` exported fields: `Tiles`, `Formulas`, `CellStyles`, `SheetMeta`,
`Sheets`, `Names`, `Tables`, `Date1904`, `StylesXML`, `StyleFormats`, `Spills`,
`ArrayRefs`, `Iterative`, `IterateCount`, `IterateDelta`, `In`.

`ErrSpillProtected` is returned when a write targets an active spill ghost
cell.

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
  formula, rejects active spill ghost cells with `ErrSpillProtected`, and
  clears the spill footprint when targeting a spill anchor.
- `SetFormula(coord, text) error` — stores canonical en-US formula text,
  parses and compiles eagerly, clears the value until recalculation, rejects
  ghost writes, and clears the formula's previous spill footprint.
- `SetLocalizedFormula(coord, text) error` — translates `text` from the
  workbook's current `InputLocale` to canonical en-US, then stores the
  formula like `SetFormula`.
- `SetArrayFormula(coord, text, rows, cols) error` — stores a legacy CSE array
  formula with a fixed footprint anchored at `coord`; it never spills.
- `Clear(coord) error` — equivalent to storing `NewEmpty`.
- `Get(coord) cell.CellValue`
- `FormulaText(coord) (string, bool)`

Calculation and snapshots:

- `Calculate() (Patch, error)` — recalculates with a background context.
- `CalculateContext(ctx context.Context) (Patch, error)` — recalculates with
  cooperative cancellation; cancellation or an internal error rolls the live
  workbook state back to the pre-wave values and leaves the published snapshot
  untouched.
- `PublishSnapshot() *Snapshot`
- `SetIterative(enabled bool, maxIterations int, maxChange float64)` and
  `Iterative() (enabled, maxIterations, maxChange)` — iterative circular
  reference mode (defaults: 100 iterations, 0.001 delta).
- `SetWorkers(n int)` and `Workers() int` — MTC worker goroutines (default
  `GOMAXPROCS(0)`, at least 1); layers smaller than 32 cells run sequentially.

Calculation details:

1. Collect all formula cells and snapshot their pre-calculation values.
2. Build a static precedence graph from direct refs, ranges, structured table
   references, bare table names, and recursively expanded defined names.
3. Increment the workbook epoch, stamp the interner epoch, and sweep
   unreferenced interned strings when allocated bytes reach 85% of the
   configured ceiling. Capture one timestamp for the wave, pin `TODAY`/`NOW`
   to it, and seed the VM's deterministic random stream with
   `(seed, epoch, anchor)`.
4. Cache the static precedence graph and deterministic static schedule until
   formulas, names, or tables change. Each pass runs iterative Tarjan SCC on
   the merged static+dynamic adjacency, then builds ordered tasks: independent
   acyclic layers and cyclic SCC tasks. Acyclic components are set to `0`
   (non-iterative mode) or solved by the iterative solver.
5. Evaluate independent layers using one VM for small layers or a chunked
   worker pool for layers of at least 32 cells. Worker VMs read the pre-layer
   tile state, stage scalar/array results with private string interning, and
   the coordinator canonicalizes strings and commits results in sorted
   coordinate order so 1-worker and N-worker patches are bit-for-bit identical.
   Reference-returning calls record dynamic rectangles (`VM.DynamicDeps`),
   mapped to formula-cell precedents.
   - **Dynamic array results spill:** the anchor stores the top-left value and
     its footprint cells become spill ghosts (`SpillGhostMask`), recorded in
     `spills`. Non-empty cells and formula cells block a spill; overlapping
     anchors resolve deterministically (smaller coordinates win), with blocked
     anchors storing `#SPILL!` and creating no ghosts (their would-be ghosts
     stay `TypeEmpty`). Nested arrays/lambdas are rejected with `#CALC!`/
     `#VALUE!`.
   - **CSE array formulas** (from `SetArrayFormula` or xlsx `t="array"`
     `ref=`) distribute into their fixed footprint; unfilled cells get `#N/A`
     and the anchor never produces `#SPILL!`.
   - Formula cells reading spilled or CSE cells gain dynamic dependency edges
     to the anchor so later passes order them correctly.
   - **Cyclic SCCs in iterative mode** iterate members in sorted coordinate
     order starting from their current cached values until every numeric change
     is within `iterateDelta` or `iterateCount` is exhausted; non-convergence
     sets every SCC member to `#NUM!`.
6. Repeat passes while values, dynamic edges, or spill footprints change
   (bounded by twice the formula-cell count plus 4). Static-only workbooks
   finish in one pass; cyclic dynamic edges are zeroed (non-iterative) or
   iterated and preserved across passes. Spill anchors are recomputed each pass,
   clearing stale ghosts when the footprint shrinks or the result becomes
   scalar.
7. Normalize top-level `TypeOmitted` to empty and `-0.0` to `0`, diff final
   values (including spill ghosts and CSE footprints) against the
   pre-calculation snapshot for the sorted patch, sweep the interner again if
   the ceiling threshold was crossed, and publish a fresh snapshot (copying
   spill and array-footprint maps). Formula results that would exceed the
   interner ceiling become `#NUM!`.
8. Cancellation (`CalculateContext`) is polled between layers, inside VM
   instructions, and in long array/combinator loops; on cancellation the wave
   state (cell values, spill ghosts/masks, spill and CSE maps) is rolled back
   to the pre-wave state and the published snapshot stays unchanged.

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

Tables:

- `SetTable(Table) error` — validates the name/range/columns and stores the
  table; the range includes header and totals rows and `Columns` must match its
  width.
- `DeleteTable(name) bool`
- `Table(name) (Table, bool)`
- `Tables() []Table`
- Snapshot equivalent: `Snapshot.Table(name)` plus the `Snapshot.Tables` slice.

Table rules:

- Names are trimmed, case-insensitively unique, and may contain letters,
  digits, `_`, `.`, or `\`; A1-like names are rejected.
- `HeaderRows` and `TotalsRows` are each at most 1 and must fit in the range.
- Column names must be non-empty and case-insensitively unique.
- Tables resolve formula structured references and participate in dependency
  ordering, including implicit/this-row references in table formulas.
- Table metadata round-trips through `.xlsx` table parts.

Date, clock, random seed, locale:

- `SetDate1904(bool)`, `Date1904() bool`
- `SetClock(func() time.Time)`
- `SetSeed(seed uint64)`, `Epoch() uint64` — deterministic `RAND`/`RANDBETWEEN`
  streams; every `Calculate` increments the epoch so volatile values refresh
  per wave while remaining reproducible for a fixed seed and cell anchor
- `SetInputLocale(format.InputLocale)` — affects `VALUE`/`NUMBERVALUE`
  parsing, locale-aware `UPPER`/`LOWER`, and `SetLocalizedFormula`.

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
- `SetMaxInternedBytes(limit int64)` — configure the interner byte ceiling
  (non-positive restores the 512 MB default).
- `InternedBytes() int64` — live interned string payload bytes.
- `SweepInterner() int` — reclaim strings not reachable from current cells,
  formulas, or still-live published snapshots (pinned weakly), and prune stale
  compiled programs; returns the number of strings freed. `Calculate` performs
  the same sweep automatically before/after recalculation once bytes reach
  85% of the ceiling; formula concatenation/literal/result strings exceeding
  the hard ceiling yield `#NUM!`.

### 10.3 Snapshot API

- `CellAt(coord)` — implements `formula.CellSource` (ghost cells read their
  spilled values).
- `FormulaText(coord) (string, bool)` — ghost cells are not formulas.
- `SpillRange(coord) (formula.RangeRect, bool)` — implements
  `formula.SpillResolver` for `#` references.
- `CellStyle(coord) uint32`
- `NumberFormat(style) string`
- `Merges(sheet)`, `ColumnWidth`, `RowHeight`, `Freeze`
- `Spills` / `ArrayRefs` maps expose active spill and array-formula footprints.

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
- Array formulas (`t="array"`, `ref="A1:C3"`) are imported as fixed CSE
  footprints via `Workbook.SetArrayFormula`, unless the cell's `cm` metadata
  resolves to an `XLDAPR` `fDynamic="1"` record in `xl/metadata.xml`; dynamic
  array anchors are then restored via `SetFormula` and their cached ghost cells
  are skipped so they re-spill dynamically. On write, dynamic spill anchors
  emit `xl/metadata.xml`, a workbook metadata relationship, content-type
  override, and `cm` indices alongside `t="array"`/`ref` so spilled footprints
  round-trip as dynamic arrays.
- Shared formulas (`t="shared"`, `si` groups): slave formulas are translated
  from the master by relative-reference shifting, including masters that
  appear after their slaves.
- `<calcPr iterate="1" iterateCount="..." iterateDelta="..."/>` maps to
  `Workbook.SetIterative`/`Iterative` and is written back on save.
- Unsupported formulas (including unresolvable shared groups) fall back to the
  cached value instead of failing the file.
- `_xlfn.`/`_xlws.` prefixed function names and `@` implicit intersection in
  imported formulas.
- `<workbookPr date1904="1"/>` (workbook date system).
- `<definedNames>` with workbook and sheet-local scope (`localSheetId`).
- Table definitions (`<tableParts>`, worksheet relationship parts, and
  `xl/tables/*.xml`) with name, range, header/totals rows, and column names.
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
  present. Shared-formula slaves are written as ordinary formulas (shared
  groups are expanded by translation on read). Dynamic-array and CSE anchors
  are written as `<f t="array" ref="...">` using the active footprint.
- Writes imported `styles.xml` verbatim; otherwise emits a minimal default
  stylesheet.
- Emits `s` attributes only for non-default styles.
- Writes layout metadata in OOXML schema order: `sheetViews`, `cols`,
  `sheetData`, `mergeCells`, `tableParts`.
- Writes table definitions to `xl/tables/tableN.xml` with matching worksheet
  relationship parts and `[Content_Types].xml` overrides.

### 11.3 Not handled

- `calcChain`, charts, pivot tables, images, comments, sparklines, VBA,
  conditional-formatting/data-validation XML, `<extLst>`, and unknown ZIP parts
  are not preserved.
- 3D references across sheets.
- Structural edits (insert/delete rows/columns/sheets).
- Authoring brand-new styles.
- Hidden rows/columns and outline levels.
- Table styles, filter/sort state, and other table metadata beyond the
  definition (name, range, header/totals rows, column names).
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
`PM`. Zero-valued fields fall back to English. Built-in tables: `English`
(default), `German`, and `French`.

`InputLocale` fields: `Decimal`, `Thousands`, `ArgSep`, `ArrayColSep`,
`ArrayRowSep`, `CurrencySymbol`, `CaseLocale`, and `FuncAliases` (localized
function/boolean aliases to canonical English names). `WithDefaults` fills
zero-valued fields (canonical en-US for point decimals; comma-decimal locales
default to `;` argument, `\` array-column, and `;` array-row separators).
Samples:

- `InputEN` — `.` decimal, `,` thousands, `,` arg sep, `,` array col, `;`
  array row, `$` currency, `en-US`
- `InputDE` — `,` decimal, `.` thousands, `;` arg sep, `\` array col, `;` array
  row, `€` currency, `de-DE`, German function/boolean aliases (`SUMME`→`SUM`,
  `WENN`→`IF`, `WAHR`→`TRUE`, …)
- `InputFR` — `,` decimal, space thousands, `;` arg sep, `\` array col, `;`
  array row, `€` currency, `fr-FR`, French aliases (`SOMME`→`SUM`, `SI`→`IF`,
  `VRAI`→`TRUE`, …)

`formula.TranslateLocalized`, `formula.ParseLocalized`, and
`formula.ToLocalized` convert formula text between canonical en-US and
localized input syntax. `NUMBERVALUE` omitted separators, `VALUE` currency
prefixes, and Turkish `UPPER`/`LOWER` casing use the active `InputLocale`.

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

- **231** Go test functions across **57** `_test.go` files.
- Packages covered: `cell`, `engine`, `formula`, `intern`, `pkg/format`,
  `storage`, `xlsx`.
- Commands: `go test ./...`, `go test -race ./...`.
- Benchmarks: `BenchmarkVLookupTable_50k` (`formula`), `BenchmarkDynamicArraySpill_10k`,
  `BenchmarkLinearChain_100k`, `BenchmarkFanOut_100k`, and
  `BenchmarkColumnarSum_1M` (`engine`); no fuzz functions yet.
- Appendix A lists every test function by file.

### 14.2 Golden fixtures

Six JSON fixtures under `formula/testdata/`:

| Fixture | Cases | Focus |
|---|---:|---|
| `stats_golden.json` | 21 | Statistics and criteria functions |
| `datetime_golden.json` | 28 | Dates, times, NETWORKDAYS/WORKDAY, DATEDIF, TEXT |
| `v2_golden.json` | 23 | Math, information, text, SUBTOTAL, SUMPRODUCT |
| `financial_golden.json` | 13 | PMT/FV/PV/NPER/RATE/NPV/IRR/IPMT/PPMT |
| `lookup_golden.json` | 12 | HLOOKUP/VLOOKUP/INDEX/MATCH/OFFSET/INDIRECT/ADDRESS |
| `extended_golden.json` | 69 | Distributions, depreciation, extended v2 date/stats/financial/text, and Tier 1 helpers (`AGGREGATE`, `ISREF`, `AREAS`, `HYPERLINK`, `INFO("recalc")`) |
| **Total** | **166** | |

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
  references, the 1904 date system, golden fixtures/CI, style/sheet-layout
  fidelity, shared-formula translation, `_xlfn.`/`_xlws.` prefix handling,
  the `@` implicit-intersection operator, structured table references with
  `.xlsx` table-part round-tripping, array constants/lifting/broadcasting with
  `MMULT`, `TRANSPOSE`, and `COUNTBLANK`, dynamic `OFFSET`/`INDIRECT`
  dependency convergence, wave-frozen `TODAY`/`NOW` clocks, versioned
  exact-match lookup hash caching with a 50k-row benchmark baseline, and a
  v2 function-parity batch (`XMATCH`, `MUNIT`, `DAYS360`, `WEEKNUM`,
  `ISOWEEKNUM`, `DATEVALUE`, `TIMEVALUE`, `YEARFRAC`, `NETWORKDAYS.INTL`,
  `WORKDAY.INTL`, `MINIFS`/`MAXIFS`, `MODE.MULT`, `RANK.AVG`,
  `PERCENTILE.EXC`/`QUARTILE.EXC`, `CORREL`, `COVARIANCE.P`/`.S`, `SLOPE`,
  `INTERCEPT`, `RSQ`, `FORECAST.LINEAR`, `SLN`, `SYD`, `EFFECT`, `NOMINAL`,
  `MIRR`, `XNPV`, `XIRR`, `CLEAN`, `UNICHAR`, `UNICODE`, `ISNONTEXT`, `T`),
  plus workbook metadata functions `SHEET`, `SHEETS`, `FORMULATEXT`,
  `ISFORMULA`, and `CELL`, deterministic `RAND`/`RANDBETWEEN` streams with
  per-cell volatile memoization and wave epochs, probability distributions
  (`NORM.DIST`, `NORM.INV`, `NORM.S.DIST`, `NORM.S.INV`, `T.DIST`, `T.INV`,
  `CHISQ.DIST`, `F.DIST`), depreciation functions `DB`/`DDB`, and Tier 1
  helpers `AGGREGATE`, `ISREF`, `INFO`, `AREAS`, `SINGLE`, and `HYPERLINK`,
  plus the interner byte ceiling (`MaxInternedBytes`), epoch sweeping with
  snapshot pinning, `#NUM!` reporting on ceiling overflow, A1↔R1C1 formula
  translation (`ToR1C1`/`FromR1C1`), and localized formula I/O
  (`TranslateLocalized`/`ParseLocalized`/`ToLocalized`, `SetLocalizedFormula`,
  en-US/de-DE/fr-FR separator and function-alias tables, German/French date
  names, locale-aware `NUMBERVALUE`/`VALUE`/`UPPER`/`LOWER`). The golden
  corpus grew to 166 LibreOffice differential-smoke cases across 6 fixtures,
  adding distributions, depreciation, extended v2 functions, and Tier 1
  helpers. The v3 work adds dynamic-array spill lifecycle (`#SPILL!`, ghost
  masks, write protection, `A1#`), CSE array formulas (`SetArrayFormula`),
  array shaping (`FILTER`, `SORT`, `SORTBY`, `UNIQUE`, `SEQUENCE`, `RANDARRAY`,
  `HSTACK`/`VSTACK`, `TOCOL`/`TOROW`, `WRAPCOLS`/`WRAPROWS`, `TAKE`/`DROP`,
  `EXPAND`, `CHOOSECOLS`/`CHOOSEROWS`), text shaping (`TEXTSPLIT`,
  `TEXTBEFORE`, `TEXTAFTER`, `VALUETOTEXT`, `ARRAYTOTEXT`), `LET`/`LAMBDA`
  closures with currying, `ISOMITTED`, tail-call trampolining, combinator
  functions (`MAP`, `REDUCE`, `SCAN`, `BYROW`, `BYCOL`, `MAKEARRAY`), and
  array-formula `.xlsx` round-tripping. The v4 work adds iterative circular
  reference solving (`SetIterative`, xlsx `calcPr`), cooperative cancellation
  with rollback (`CalculateContext`, VM/loop polling), deterministic worker-pool
  layer evaluation (`SetWorkers`), static graph/schedule caching, closure-body
  precedent tracking, and `RangeScanner`/`RangeStatsSource` fast paths for
  range scans and numeric aggregations. The registered function count is 224.
- The project is pre-1.0; the public API may change.

---

## 17. Known limitations

Current documented gaps:

- `INDIRECT`/`OFFSET` dynamic dependencies converge through extra passes capped
  at twice the formula-cell count plus 4; pathological oscillating dynamic
  dependencies stop at the pass cap. Dynamic edges are recomputed on each
  `Calculate`.
- Lookup hash caching requires a `RangeVersionSource`; custom `CellSource`
  implementations without one fall back to linear scans. The cache holds at
  most 64 range/version entries per VM and clears when full.
- `SUBTOTAL` cannot exclude nested `SUBTOTAL` results. `AGGREGATE` skips
  nested `SUBTOTAL`/`AGGREGATE` cells only when a `MetaResolver` provides their
  formula text, and hidden-row options (1/3/5/7) behave like their non-hidden
  counterparts because hidden-row metadata is not modeled yet.
- `AREAS` always reports `1` for a reference; multi-area union references are
  not modeled yet.
- R1C1 translation covers cell and range references with absolute/relative
  row/column parts; standalone whole-column/whole-row R1C1 shorthand (such as
  `C1` or `R1`) and full R1C1 formula parsing are not implemented.
- Interner byte accounting covers string payloads only, not map/slice or
  tombstone-slot overhead; swept IDs are not reused, so slot metadata grows
  with the total number of distinct strings ever interned even though payload
  bytes are reclaimed. Snapshot pinning uses weak references, so strings
  reachable only from snapshots that have been garbage-collected may be swept.
- `RAND`/`RANDBETWEEN` are deterministic from `(workbook seed, epoch, anchor)`
  by design rather than OS entropy; use `Workbook.SetSeed` to vary streams.
  `CELL` covers the common metadata info types above; alignment/protection/
  file-path metadata and `CELL("filename")` are not modeled, and
  `CELL("format")` is a summary code approximation.
- v4 concurrency currently covers deterministic worker-pool evaluation of
  independent ready layers, iterative SCC solving, cooperative cancellation
  with rollback, closure dependency edges, and range numeric scan fast paths.
  Still deferred from the full v4 scope: the two-tier
  `TransientSlab`/`DurableSlab` copy-promotion and pin-set stack, promoted
  `ColumnSegment` storage with `BlockColumnSegment`, `PrecisionAsDisplayed`
  rounding, `CalcManual`/`CalcAutoExceptTables` dirty batching, and
  `EngineStats`/OTel telemetry. The new benchmark baselines
  (`BenchmarkLinearChain_100k`, `BenchmarkFanOut_100k`,
  `BenchmarkColumnarSum_1M`) are recorded, but the architecture's strict
  latency targets are not all met yet.
- Dynamic-array spills, CSE array formulas, `LET`/`LAMBDA`, and combinators are
  evaluated in single-threaded passes or parallel layers depending on the
  ready layer; blocked spill anchors retry on each full `Calculate`. `#`
  accepts single-cell anchors, exact spill/CSE footprints, and array-valued
  expressions; other multi-cell references yield `#REF!`.
- Spilled footprints round-trip through `.xlsx` as dynamic arrays using
  `t="array"`/`ref`, `cm` metadata indices, and `xl/metadata.xml` `XLDAPR`
  `fDynamic="1"` records, restoring dynamic spill semantics on reload. Legacy
  CSE array formulas imported without that metadata keep their fixed footprint
  by design.
- Non-tail closure recursion is bounded by `MaxNestingDepth` (`#NUM!`); tail
  calls are trampolined up to `MaxTailIterations` (`#NUM!` on exhaustion).
- Lambda-valued defined names work in call position when the name exists at
  formula compile time (re-setting a formula after defining a new name
  refreshes compilation).
- Localized formula translation covers the built-in en-US/de-DE/fr-FR
  separator and alias tables plus custom `InputLocale.FuncAliases`;
  localized error literals, locale-specific date/time lexical formats, and
  non-Turkish locale casing beyond Go's Unicode simple case mapping are not
  modeled. Display formatting remains locale-neutral (advanced format v5).
- `TYPE` reports `64` for a multi-cell reference or array; array and lambda
  values themselves are never stored as cell values (spills store scalar
  elements).
- Defined names whose bodies require unsupported syntax are skipped on `.xlsx`
  import.
- Structured references address one table area per reference (no multi-area
  unions). Table styles, filters/sort state, and calculated-column metadata are
  not modeled; table definitions round-trip name, range, header/totals rows,
  and column names.
- Workbook-level names compile unqualified cell references against Sheet1.
- 3D ranges across sheets are rejected.
- Styles are preserved for imported workbooks, but authoring new styles is not
  supported; hidden rows/columns and outline levels are not modeled.
- Row heights round-trip only for rows that contain cells.
- `.xlsx` read/write translates shared formulas into ordinary formulas and does
  not preserve charts, pivots, images, comments, VBA, conditional formatting,
  data validation, `<extLst>`, or unknown ZIP parts.
- Shared formulas whose text cannot be translated fall back to cached values.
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

- `engine/arrays_test.go`: `TestArrayFormulasInWorkbook`
- `engine/dynamic_test.go`: `TestDynamicDependencies`,
  `TestDynamicDependencyCycleZeroed`, `TestWaveClockFrozen`
- `engine/engine_test.go`: `TestValueRoundTripAcrossTiles`,
  `TestFormulaDependencyChain`, `TestRangeDependency`,
  `TestCycleBecomesZeroAndDownstreamEvaluates`, `TestSelfReferenceCycle`,
  `TestPatchReportsChangesThenStabilizes`, `TestSnapshotIsolation`,
  `TestFormulaTextAndClear`, `TestSetFormulaRejectsBadInput`,
  `TestInputLocale`, `TestSheetBounds`, `TestSnapshotConcurrentRead`,
  `TestLazyFunctionsInWorkbook`, `TestCriteriaAndLookupInWorkbook`,
  `TestDateFunctionsInWorkbook`, `TestClockInjectionInWorkbook`,
  `TestReferenceFunctionsInWorkbook`
- `engine/meta_test.go`: `TestMetaFunctionsInWorkbook`
- `engine/interner_test.go`: `TestInternerEpochSweep`,
  `TestInternerSweepPinsSnapshots`, `TestInternerCeilingReturnsNumError`
- `engine/locale_test.go`: `TestLocalizedFormulaInput`
- `engine/names_test.go`: `TestDefinedNameConstantAndRange`,
  `TestDefinedNameComposition`, `TestDefinedNameScopes`,
  `TestDefinedNameCycleAndMissing`, `TestDefinedNameDependencyOrder`,
  `TestCrossSheetReferences`, `TestDefinedNameWithSheetReference`,
  `TestSameFormulaTextOnDifferentSheets`, `TestNameAPI`
- `engine/random_test.go`: `TestRandomDeterminismAndEpoch`,
  `TestRandomStableAcrossDynamicPasses`
- `engine/v4_test.go`: `TestIterativeConvergentCycle`,
  `TestIterativeNonConvergenceSetsAllMembersNum`, `TestIterativeSettings`,
  `TestCancellationRollsBackWave`, `TestPreCanceledContextReturnsError`,
  `TestRangeStatsFastPathParity`, `TestClosureCaptureDependencyOrdering`,
  `TestWorkerDeterminism`
- `engine/v4_bench_test.go`: `BenchmarkLinearChain_100k`,
  `BenchmarkFanOut_100k`, `BenchmarkColumnarSum_1M`
- `engine/spills_test.go`: `TestArrayCriteriaSpill`,
  `TestDynamicArraySpillAndSpillRef`, `TestSpillBlockedAnchor`,
  `TestSpillGhostWriteProtection`, `TestSpillDependencyOrdering`,
  `TestSpillBlockedByFormulaCell`, `TestNestedArrayAndLambdaRejectedAtCommit`,
  `TestDefinedNameLambdaRecursion`, `TestSpillPatchIncludesGhosts`,
  `TestCSEArrayFormula`, `TestSpillRefOnFootprintRange`,
  `TestSpillRefOnScalarIsRefError`, `TestImplicitIntersectionOnSpillRef`,
  `BenchmarkDynamicArraySpill_10k`
- `engine/sheetmeta_test.go`: `TestSheetMetaAPI`
- `engine/styles_test.go`: `TestCellStylesAPI`
- `engine/tables_test.go`: `TestTableAPI`, `TestStructuredReferencesWorkbook`

### formula

- `arrays_test.go`: `TestArrayConstantsAndLifting`,
  `TestArrayIFAndErrorLifting`, `TestArrayAwareAggregatesAndFunctions`,
  `TestArrayConstantParseErrors`
- `compat_test.go`: `TestFutureFunctionPrefix`, `TestImplicitIntersection`,
  `TestShiftFormula`
- `criteria_test.go`: `TestCountIf`, `TestSumIf`, `TestCountIfs`,
  `TestSumIfs`, `TestAverageIf`, `TestAverageIfs`
- `date1904_test.go`: `TestDateFunctions1904`, `TestTodayNow1904`
- `date_test.go`: `TestDateConstructor`, `TestDateParts`
- `datetime_test.go`: `TestWeekday`, `TestMonthArithmetic`,
  `TestNetworkDaysWorkday`, `TestTimeParts`, `TestClockFunctions`,
  `TestDateSerialOverflow`
- `distributions_test.go`: `TestProbabilityDistributions`,
  `TestDepreciationFunctions`
- `dynamic_test.go`: `TestDynamicDepRecording`
- `eval_test.go`: `TestArithmeticPrecedence`, `TestErrorPropagation`,
  `TestTextAndComparison`, `TestReferencesAndAggregates`,
  `TestEmptyRefArithmetic`, `TestCompileErrors`,
  `TestInternerCeilingErrors`
- `financial_test.go`: `TestFinancialCore`, `TestFinancialAmortization`,
  `TestIrr`
- `functions_test.go`: `TestTextFunctions`, `TestLogicalFunctions`,
  `TestInfoFunctions`, `TestMathFunctions`
- `golden_test.go`: `TestGoldenFixtures`
- `lazy_test.go`: `TestLazyIF`, `TestIFERRORAndIFNA`,
  `TestIFSChooseSwitch`
- `locale_test.go`: `TestTranslateLocalized`, `TestLocalizedRoundTrip`,
  `TestLocaleNumberValueAndCase`
- `lookup_cache_test.go`: `TestLookupHashCache`,
  `TestLookupCacheFallsBackForErrorsAndEmpty`, `BenchmarkVLookupTable_50k`
- `lookup_extra_test.go`: `TestHLookup`, `TestXLookup`
- `lookup_test.go`: `TestVLookup`, `TestIndex`, `TestMatch`, `TestFind`
- `math_text_more_test.go`: `TestLogExp`, `TestCeilingFloorMRound`,
  `TestRoundSnapping`, `TestCeilingFloorMath`, `TestProperReptExact`,
  `TestCharCode`
- `meta_test.go`: `TestMetaFunctions`, `TestCellFormatCode`
- `r1c1_test.go`: `TestToR1C1`, `TestFromR1C1`, `TestR1C1RoundTrip`
- `random_test.go`: `TestRandAndRandBetween`
- `reference_test.go`: `TestRowsColumns`, `TestRowColumn`, `TestAddress`,
  `TestRowColumnCurrentCell`, `TestOffset`, `TestIndirect`,
  `TestIndirectR1C1`, `TestIndirectSheetQualified`
- `stats_test.go`: `TestMedian`, `TestModeSingle`, `TestStdevVar`,
  `TestLargeSmall`, `TestRankEq`, `TestPercentileQuartile`
- `structured_test.go`: `TestStructuredReferences`,
  `TestStructuredReferenceParseErrors`, `TestStructuredReferenceNode`
- `tier1_extra_test.go`: `TestAggregateFunction`, `TestAggregateSkipsNested`,
  `TestReferenceAndInfoHelpers`
- `textfmt_test.go`: `TestTextFunction`
- `text_more_test.go`: `TestRoundDirected`, `TestTextJoin`,
  `TestSubstitute`, `TestSearch`, `TestValueLocale`, `TestValue`
- `v2_functions_test.go`: `TestMoreAggregates`, `TestMoreInformation`,
  `TestReplaceAndNumberValue`, `TestDatedif`
- `v2_more_test.go`: `TestTextAndInfoV2More`, `TestDateTimeV2More`,
  `TestStatsV2More`, `TestFinancialAndLookupV2More`
- `v3_test.go`: `TestLetAndLambda`, `TestSequenceAndShaping`,
  `TestArrayShapingFunctions`, `TestTextShapingFunctions`,
  `TestCombinators`, `TestSpillRefOnArrayExpressions`,
  `TestArrayCriteriaLifting`, `TestRandArray`, `TestReduceLargeSequence`

### intern

- `intern/interner_test.go`: `TestInternStableAndReserved`,
  `TestInternerCeilingEpochAndSweep`

### pkg/format

- `pkg/format/date_test.go`: `TestDate`, `TestDateErrors`,
  `TestDate1904System`, `TestDateLocale`
- `pkg/format/general_test.go`: `TestGeneral`
- `pkg/format/locale_test.go`: `TestLocaleTablesAndDefaults`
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

- `xlsx/xlsx_test.go`: `TestIterativeSettingsRoundTrip`, `TestRoundTrip`,
  `TestRoundTripDynamicArraySpill`, `TestMarshalContainsRequiredParts`,
  `TestDefinedNamesRoundTrip`, `TestStylesAndNumberFormatsRoundTrip`,
  `TestSheetLayoutRoundTrip`, `TestSaveOpen`, `TestDate1904RoundTrip`,
  `TestReadSharedStringsAndFallback`, `TestSharedFormulas`,
  `TestTablesRoundTrip`, `TestReadTableParts`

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

`engine.go`, `calc.go`, `mtc.go`, `scan.go`, `spills.go`, `interner.go`,
`names.go`, `sheetmeta.go`, `styles.go`, `tables.go`, `arrays_test.go`,
`dynamic_test.go`, `engine_test.go`, `interner_test.go`, `locale_test.go`,
`meta_test.go`, `names_test.go`, `random_test.go`, `sheetmeta_test.go`,
`spills_test.go`, `styles_test.go`, `tables_test.go`, `v4_bench_test.go`,
`v4_test.go`.

### `formula/`

Source:

`arrays.go`, `ast.go`, `builtins.go`, `builtins_aggregate.go`,
`builtins_array.go`, `builtins_criteria.go`, `builtins_date.go`,
`builtins_datetime.go`, `builtins_datetime_extra.go`,
`builtins_distributions.go`, `builtins_extra.go`, `builtins_financial.go`,
`builtins_financial_extra.go`, `builtins_info_more.go`, `builtins_lazy.go`,
`builtins_lookup.go`, `builtins_lookup_extra.go`, `builtins_math_more.go`,
`builtins_meta.go`, `builtins_misc_extra.go`, `builtins_reference.go`,
`builtins_stats.go`, `builtins_stats_extra.go`, `builtins_text_more.go`,
`builtins_textfmt.go`, `builtins_tier1_extra.go`, `builtins_combinators.go`,
`builtins_v3_arrays.go`, `builtins_v3_text.go`, `bytecode.go`, `compiler.go`,
`lambda.go`, `lexer.go`, `locale.go`, `parser.go`, `r1c1.go`, `random.go`,
`shift.go`, `structured.go`, `token.go`, `vm.go`.

Tests:

`arrays_test.go`, `compat_test.go`, `criteria_test.go`, `date1904_test.go`,
`date_test.go`, `datetime_test.go`, `distributions_test.go`, `dynamic_test.go`,
`eval_test.go`,
`financial_test.go`, `functions_test.go`, `golden_test.go`, `lazy_test.go`,
`locale_test.go`,
`lookup_cache_test.go`, `lookup_extra_test.go`, `lookup_test.go`,
`math_text_more_test.go`, `meta_test.go`, `r1c1_test.go`, `random_test.go`, `reference_test.go`, `stats_test.go`,
`structured_test.go`, `textfmt_test.go`, `text_more_test.go`,
`tier1_extra_test.go`, `v2_functions_test.go`, `v2_more_test.go`,
`v3_test.go`.

Fixtures:

`testdata/stats_golden.json`, `testdata/datetime_golden.json`,
`testdata/financial_golden.json`, `testdata/lookup_golden.json`,
`testdata/v2_golden.json`, `testdata/extended_golden.json`.

### `intern/`

`interner.go`, `interner_test.go`.

### `internal/`

`xdate/xdate.go`, `xnum/xnum.go`.

### `pkg/format/`

`conditions.go`, `date.go`, `date_test.go`, `fraction.go`, `general.go`,
`general_test.go`, `locale.go`, `locale_test.go`, `number.go`,
`number_test.go`, `text.go`, `text_test.go`.

### `storage/`

`slab.go`, `slab_test.go`, `tile.go`, `tile_test.go`.

### `xlsx/`

`read.go`, `write.go`, `xlsx.go`, `xlsx_test.go`.

### `docs/`

`calc-go-engine-architecture.md`, `DECISIONS.md`, `implementation-plan.md`,
`PRODUCT-SCOPE.md`, `TEST-ORACLE.md`, `V1-SCOPE.md`, `VERSIONS.md`.

### `graphify-out/` (generated)

`graph.json`, `graph.html`, `GRAPH_REPORT.md`, `manifest.json`, `cache/`.
