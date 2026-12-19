# How to Use calc-go-engine

A practical, example-driven tutorial for embedding
**`github.com/The-A-Suite/calc-go-engine`** in a Go application.

This guide targets **v1.5.0**, Go **1.27.5**, and the zero-third-party-dependency
standard library build. The public API is pre-2.0 and may change in minor
releases; see [`VERSIONING.md`](VERSIONING.md).

---

## Table of contents

1. [Install and quick start](#1-install-and-quick-start)
2. [Coordinates and cell values](#2-coordinates-and-cell-values)
3. [Writing formulas and recalculating](#3-writing-formulas-and-recalculating)
4. [Snapshots and read-only views](#4-snapshots-and-read-only-views)
5. [Sheets, defined names, and tables](#5-sheets-defined-names-and-tables)
6. [Dynamic arrays, spills, CSE arrays, and lambdas](#6-dynamic-arrays-spills-cse-arrays-and-lambdas)
7. [Editing, clipboard, and undo](#7-editing-clipboard-and-undo)
8. [What-if analysis](#8-what-if-analysis)
9. [Pivot tables and `GETPIVOTDATA`](#9-pivot-tables-and-getpivotdata)
10. [Formatting, layout, and display](#10-formatting-layout-and-display)
11. [Protection and passwords](#11-protection-and-passwords)
12. [Localization, clocks, and deterministic randomness](#12-localization-clocks-and-deterministic-randomness)
13. [Reading and writing files](#13-reading-and-writing-files)
14. [JSON patches, viewports, and columnar analytics](#14-json-patches-viewports-and-columnar-analytics)
15. [Error handling and troubleshooting](#15-error-handling-and-troubleshooting)
16. [Scope limits and further reading](#16-scope-limits-and-further-reading)

---

## 1. Install and quick start

Add the module to your Go project:

```bash
go get github.com/The-A-Suite/calc-go-engine@v1.5.0
```

If you are working from a local checkout, add a `replace` directive instead:

```go
// go.mod
require github.com/The-A-Suite/calc-go-engine v0.0.0

replace github.com/The-A-Suite/calc-go-engine => /path/to/go-calc-engine
```

### Minimal workbook

```go
package main

import (
	"fmt"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
)

func main() {
	wb := engine.New() // creates one sheet named "Sheet1"

	a1 := cell.MakeCoord(0, 0, 0) // sheet 0, row 0, col 0
	a2 := cell.MakeCoord(0, 1, 0) // sheet 0, row 1, col 0

	if err := wb.SetValue(a1, cell.NewNumber(2)); err != nil {
		panic(err)
	}
	if err := wb.SetFormula(a2, "=A1*3"); err != nil {
		panic(err)
	}

	patch, err := wb.Calculate()
	if err != nil {
		panic(err)
	}

	fmt.Println("A2 =", wb.Get(a2).Num)       // 6
	fmt.Println("evaluated:", patch.EvalCount) // 1
}
```

Key ideas:

- `engine.New()` creates a workbook with `Sheet1`. Use `engine.NewBlank()`
  when an importer wants to add every sheet itself.
- `SetValue` stores a constant; `SetFormula` stores a formula. Both clear any
  previous content in the cell.
- `Calculate` runs the dirty closure and returns a deterministic `Patch`.
- Strings are interned. A string `CellValue` stores a `Handle`; resolve it with
  `wb.String(v.Handle)` or `snap.In.Get(v.Handle)`.

### Convenience helpers used in this tutorial

Most examples use these helpers to stay readable:

```go
func at(row, col uint32) cell.Coord {
	return cell.MakeCoord(0, row, col)
}

func setText(wb *engine.Workbook, c cell.Coord, s string) error {
	return wb.SetValue(c, cell.NewString(wb.Intern(s)))
}
```

---

## 2. Coordinates and cell values

### 2.1 Coordinates

`cell.Coord` packs `(sheet, row, col)` into a `uint64`. All coordinates are
zero-based.

```go
c := cell.MakeCoord(0, 6, 1) // Sheet1!B7
fmt.Println(c.Sheet(), c.Row(), c.Col()) // 0 6 1

// Parse A1 notation:
b7, ok := cell.ParseA1("B7", 0) // sheet 0
fmt.Println(b7 == c, ok)        // true true

// Column helpers:
fmt.Println(cell.ColumnName(0))  // A
fmt.Println(cell.ColumnName(25)) // Z
fmt.Println(cell.ColumnName(26)) // AA

idx, ok := cell.ColumnIndex("AA") // 26, true
fmt.Println(idx, ok)

lim := cell.MakeCoord(0, cell.MaxRows-1, cell.MaxCols-1)
fmt.Println(lim.IsCanonical()) // true
```

Notes:

- `MakeCoord` panics on out-of-bounds input.
- `ParseA1` accepts `B7` and `$B$7`, but rejects sheet qualifiers such as
  `Sheet2!B7`. Use `MakeCoord(sheet, ...)` when you already know the sheet id.
- Limits are Excel's: `1,048,576` rows × `16,384` columns and 65,536 sheet ids.

### 2.2 Creating values

```go
empty := cell.NewEmpty()
num := cell.NewNumber(42.5)
flag := cell.NewBool(true)
errVal := cell.NewError(cell.ErrDiv0)
```

Strings need the workbook's interner:

```go
wb := engine.New()
c := at(0, 0)
label := cell.NewString(wb.Intern("Revenue"))
if err := wb.SetValue(c, label); err != nil {
	panic(err)
}
```

Why interning? `cell.CellValue` is a fixed 16-byte, pointer-free struct with no
GC scan cost; strings live in the workbook's concurrent interner and are
referenced by `Handle`. Interned ids are stable while the string is live and
can be reclaimed when the workbook sweeps unreferenced strings.

`NewNumber` collapses `NaN` and infinities into `#NUM!`. Errors are values, not
Go errors: division by zero in a formula stores a `CellValue` with
`Type == cell.TypeError` and `Err == cell.ErrDiv0`.

### 2.3 Reading values

```go
v := wb.Get(c)
if v.IsError() {
	fmt.Println("error:", v.Err.Literal()) // e.g. #DIV/0!
} else {
	switch v.Type {
	case cell.TypeEmpty:
		fmt.Println("empty")
	case cell.TypeNumber:
		fmt.Println("number:", v.Num)
	case cell.TypeBool:
		fmt.Println("bool:", v.Bool)
	case cell.TypeString:
		fmt.Println("text:", wb.String(v.Handle))
	default:
		fmt.Println("type:", v.Type)
	}
}
```

Error constants include `ErrDiv0`, `ErrValue`, `ErrRef`, `ErrName`, `ErrNum`,
`ErrNA`, `ErrSpill`, `ErrCalc`, and others. Use `Err.Literal()` for the Excel
text (`#N/A`, `#SPILL!`, …).

### 2.4 Dates

Dates are stored as serial numbers, just like Excel. The default date system is
1900 with the phantom 1900-02-29; `SetDate1904(true)` selects the 1904 epoch.

```go
serial, code := cell.DateToSerial(2024, 1, 1)
if code != cell.ErrNone {
	panic(code)
}
fmt.Println(serial) // 45292

y, m, d, code := cell.SerialToDate(45292)
fmt.Println(y, m, d, code) // 2024 1 1 <nil>
```

`cell.DateToSerial` returns an `int`, not `float64`; store it with
`cell.NewNumber(float64(serial))` and apply a date number format for display.

---

## 3. Writing formulas and recalculating

### 3.1 Manual calculation (the default)

`CalcManual` is the default mode. Edits mark cells dirty, and nothing evaluates
until you call `Calculate`, `CalculateContext`, or `RecalculateTables`.

```go
wb := engine.New()
a1, b1, c1 := at(0, 0), at(0, 1), at(0, 2)

_ = wb.SetValue(a1, cell.NewNumber(2))
_ = wb.SetFormula(b1, "=A1*3")
_ = wb.SetFormula(c1, "=B1+1")

// Before calculation, B1 is empty (formula has no cached result yet).
fmt.Println(wb.Get(b1).Type) // 0 (TypeEmpty)

patch, err := wb.Calculate()
if err != nil {
	panic(err)
}
fmt.Println(wb.Get(b1).Num, wb.Get(c1).Num) // 6 7
fmt.Println(patch.EvalCount, patch.DirtyCount) // 2 2
```

`Patch.Cells` is coordinate-sorted and contains old and new values for every
changed cell:

```go
for _, pc := range patch.Cells {
	fmt.Printf("%d:%d:%d old=%v new=%v\n", pc.Coord.Sheet(), pc.Coord.Row(), pc.Coord.Col(), pc.Old, pc.New)
}
```

### 3.2 Incremental recalculation

The engine caches a reverse precedence index. After the first calculation, an
edit recalculates only the dirty closure (edited cells, their transitive
readers, volatile formulas, and affected spill/CSE/data-table footprints).

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetValue(at(1, 0), cell.NewNumber(10))
_ = wb.SetFormula(at(0, 1), "=A1*3") // independent of A2
_ = wb.SetFormula(at(1, 1), "=A2*2") // independent of A1
_, _ = wb.Calculate()

_ = wb.SetValue(at(0, 0), cell.NewNumber(5))

// PendingDirtyCount reports the marked closure before the wave runs.
fmt.Println("pending:", wb.Stats().PendingDirtyCount) // 1 (B1 only)

patch, _ := wb.Calculate()
fmt.Println("dirty:", patch.DirtyCount, "evaluated:", patch.EvalCount) // 1 1
fmt.Println(wb.Get(at(0, 1)).Num, wb.Get(at(1, 1)).Num)                // 15 20
```

What participates in the dirty closure:

- direct and range references, whole-row/whole-column references;
- defined names and structured table references;
- spill anchors/ghosts, CSE array footprints, and data-table bodies;
- volatile/dynamic formulas such as `NOW`, `TODAY`, `RAND`, `OFFSET`,
  `INDIRECT`, and blocked `#SPILL!` anchors.

### 3.3 Automatic modes and batching

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 1), "=A1*3")

wb.SetCalcMode(engine.CalcAuto)
_ = wb.SetValue(at(0, 0), cell.NewNumber(4))
fmt.Println(wb.Get(at(0, 1)).Num) // 12 (recalculated automatically)

wb.BeginBatch()
_ = wb.SetValue(at(0, 0), cell.NewNumber(5))
_ = wb.SetFormula(at(0, 2), "=A1+1")
// Nothing recalculates inside the batch.
if err := wb.CommitBatch(); err != nil {
	panic(err)
}
fmt.Println(wb.Get(at(0, 1)).Num, wb.Get(at(0, 2)).Num) // 15 6
```

- `CalcAuto` recalculates on edit commit and before reads.
- `CalcAutoExceptTables` behaves like `CalcAuto`, but defers data-table bodies
  until `RecalculateTables` or an explicit `Calculate`.
- `BeginBatch`/`CommitBatch` are nestable and coalesce edits into one wave when
  the outermost batch closes.
- Switching from manual to auto flushes pending dirty work on the next read.

### 3.4 Diagnostics

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetValue(at(1, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 2), "=SUM(A1:A2)")
_, _ = wb.Calculate()

precedents := wb.Precedents(at(0, 2))
dependents := wb.Dependents(at(0, 0))
fmt.Println(len(precedents), len(dependents)) // 2 1

st := wb.Stats()
fmt.Printf("passes=%d workers=%d evaluated=%d duration=%dns\n",
	st.Passes, st.Workers, st.CellsEvaluated, st.DurationNs)
```

Other useful metadata: `wb.Epoch()`, `patch.DurationNs`, `patch.DirtyCount`,
`patch.EvalCount`, `wb.Stats().PendingDirtyCount`, and per-sheet
`SheetCalcStats`.

### 3.5 Errors and formula parse errors

`SetFormula` parses and compiles eagerly, so syntax errors and unknown functions
surface at edit time as a positioned `*formula.ParseError`.

```go
import (
	"errors"
	"fmt"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
	"github.com/The-A-Suite/calc-go-engine/formula"
)

func setFormulaChecked(wb *engine.Workbook, c cell.Coord, text string) error {
	if err := wb.SetFormula(c, text); err != nil {
		var pe *formula.ParseError
		if errors.As(err, &pe) {
			fmt.Printf("parse error at line %d col %d (pos %d): %s\n",
				pe.Line, pe.Col, pe.Pos, pe.Message)
		}
		return err
	}
	return nil
}
```

Runtime failures become cell error values, not Go errors. Always check both the
Go error returned by an API call and the cell's `Type`/`Err` after calculation.

### 3.6 Workers, cancellation, and iterative calculation

```go
wb := engine.New()
wb.SetWorkers(4) // deterministic across worker counts

// Long calculations can be cancelled cooperatively:
ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
defer cancel()
if _, err := wb.CalculateContext(ctx); err != nil {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		fmt.Println("calculation cancelled; workbook was rolled back")
	}
}
```

Cancellation rolls back the in-progress wave and leaves the published snapshot
unchanged.

Circular references are zeroed by default. Enable iterative solving for
convergent cycles:

```go
wb := engine.New()
wb.SetIterative(true, 100, 0.001)
_ = wb.SetFormula(at(0, 0), "=A1/2+1")
_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 0)).Num) // approaches 2
```

Non-convergent cycles in iterative mode produce `#NUM!`. Iterative settings
round-trip through `.xlsx` and `.calcbin`.

### 3.7 Precision as displayed

```go
wb := engine.New()
wb.SetStyles(nil, []string{"General", "0.00", "0"})
_ = wb.SetCellStyle(at(0, 0), 1) // 0.00
_ = wb.SetCellStyle(at(0, 1), 2) // 0
_ = wb.SetValue(at(0, 0), cell.NewNumber(1.236))
_ = wb.SetFormula(at(0, 1), "=A1*100")

wb.SetPrecisionAsDisplayed(true)
_, _ = wb.Calculate()

fmt.Println(wb.Get(at(0, 0)).Num) // 1.24 (rounded to the format precision)
fmt.Println(wb.Get(at(0, 1)).Num) // 124
```

Precision as displayed rounds numeric inputs, formula results, and spill ghosts
to the cell number format's displayed precision. It round-trips through
snapshots, `.calcbin`, and OOXML `<calcPr precisionAsDisplayed="1">`.

---

## 4. Snapshots and read-only views

`PublishSnapshot` returns an immutable copy-on-write view that readers can use
without locking while writes continue against the live workbook.

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 1), "=A1*3")
_, _ = wb.Calculate()

snap := wb.PublishSnapshot()

v := snap.CellAt(at(0, 1))
fmt.Println(v.Num) // 6

if txt, ok := snap.FormulaText(at(0, 1)); ok {
	fmt.Println(txt) // =A1*3
}

res, err := snap.Display(at(0, 1))
if err == nil {
	fmt.Println(res.Text) // 6
}

cells, err := snap.ViewportCells(0, 0, 0, 2, 4, format.DisplayOptions{})
if err == nil {
	for _, c := range cells {
		fmt.Printf("%s=%q (%s)\n", c.Ref, c.Display, c.Value.Kind)
	}
}
```

Snapshot capabilities:

- `CellAt`, `FormulaText`, `CellStyle`, `CellFormat`, `NumberFormat`.
- `Display`, `DisplayWithOptions`, `ViewportCells`.
- `EncodePatch` for JSON-friendly updates.
- `SpillRange`, `SpillBlocker`, `SheetProtected`,
  `SheetProtectionOptions`, `WorkbookStructureHash`.
- `ColumnarTable`, `ColumnarTableFromTable`.
- Exported maps/fields such as `Spills`, `Formulas`, `Tables`, `Pivots`,
  `Scenarios`, `DataTables`, `ArrayRefs`, `CellStyles`, `Sheets`, `Names`.

For strings from a snapshot, use the snapshot's interner:

```go
v := snap.CellAt(at(0, 0))
if v.Type == cell.TypeString {
	fmt.Println(snap.In.Get(v.Handle))
}
```

Snapshots pin interned strings until the snapshot is no longer referenced, so
in-flight renderers/readers never observe swept ids.

---

## 5. Sheets, defined names, and tables

### 5.1 Multiple sheets

```go
wb := engine.New() // sheet 0: Sheet1
dataID, err := wb.AddSheet("Data")
if err != nil {
	panic(err)
}

_ = wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(10))
_ = wb.SetValue(cell.MakeCoord(dataID, 0, 0), cell.NewNumber(5))
_ = wb.SetFormula(at(0, 1), "=Sheet1!A1*Data!A1")

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 50

for _, s := range wb.Sheets() {
	fmt.Println(s.ID, s.Name, s.Visibility)
}
```

Sheet names are trimmed, non-empty, and unique case-insensitively. Formulas
support `Sheet1!A1`, `'My Sheet'!A1:B2`, and cross-sheet whole-row/column
references such as `Data!A:C`. 3D references (`Sheet1:Sheet3!A1`) are rejected.

### 5.2 Defined names

`Sheet: -1` means workbook scope; otherwise the value is the zero-based sheet
index.

```go
wb := engine.New()
_ = wb.SetName(engine.DefinedName{Name: "Rate", Sheet: -1, Formula: "=0.5"})
_ = wb.SetName(engine.DefinedName{Name: "Double", Sheet: -1, Formula: "=LAMBDA(x, x*2)"})

_ = wb.SetValue(at(0, 0), cell.NewNumber(100))
_ = wb.SetFormula(at(0, 1), "=A1*Rate")
_ = wb.SetFormula(at(0, 2), "=Double(A1)")

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 50
fmt.Println(wb.Get(at(0, 2)).Num) // 200

for _, n := range wb.Names() {
	fmt.Println(n.Name, n.Sheet, n.Formula)
}
```

Defined-name values are re-evaluated on recalculation and participate in the
dependency graph, including lambda bodies and name-based recursion.

### 5.3 Structured tables (ListObjects)

Tables are named rectangles with header rows and optional totals rows.
Structured references such as `Sales[Amount]` and `[@Qty]` resolve against them.

```go
wb := engine.New()

// Header row
_ = setText(wb, at(0, 0), "Item")
_ = setText(wb, at(0, 1), "Qty")
_ = setText(wb, at(0, 2), "Price")
_ = setText(wb, at(0, 3), "Total")

// Data rows
rows := [][2]float64{{2, 3}, {4, 5}, {6, 7}}
for i, row := range rows {
	r := uint32(i + 1)
	_ = setText(wb, at(r, 0), "item")
	_ = wb.SetValue(at(r, 1), cell.NewNumber(row[0]))
	_ = wb.SetValue(at(r, 2), cell.NewNumber(row[1]))
}

if err := wb.SetTable(engine.Table{
	Name:       "Sales",
	Sheet:      0,
	R1:         0,
	C1:         0,
	R2:         3,
	C2:         3,
	HeaderRows: 1,
	Columns:    []string{"Item", "Qty", "Price", "Total"},
}); err != nil {
	panic(err)
}

// This-row structured reference in each data row:
for r := uint32(1); r <= 3; r++ {
	_ = wb.SetFormula(at(r, 3), "=[@Qty]*[@Price]")
}

// Column and body references:
_ = wb.SetFormula(at(0, 5), "=SUM(Sales[Total])")
_ = wb.SetFormula(at(1, 5), `=Sales[[#Headers],[Price]]`)
_ = wb.SetFormula(at(2, 5), "=SUM(Sales)")
_ = wb.SetFormula(at(3, 5), "=SUM(Sales[[#Data],[Qty]:[Price]])")

_, _ = wb.Calculate()

fmt.Println(wb.Get(at(1, 3)).Num) // 6
fmt.Println(wb.Get(at(2, 3)).Num) // 20
fmt.Println(wb.Get(at(3, 3)).Num) // 42
fmt.Println(wb.Get(at(0, 5)).Num) // 68
fmt.Println(wb.String(wb.Get(at(1, 5)).Handle)) // Price
fmt.Println(wb.Get(at(2, 5)).Num) // 95
fmt.Println(wb.Get(at(3, 5)).Num) // 27
```

Supported structured-reference items include `[#All]`, `[#Data]`,
`[#Headers]`, `[#Totals]`, `[#This Row]`, `@` shorthand, and column ranges
`[Qty]:[Price]`. A bare table name (for example `Sales`) refers to the table's
data body. Table names are validated (no cell-like names such as `A1`, no
whitespace, unique case-insensitively).

Delete with `wb.DeleteTable("sales")` (lookup is case-insensitive). Tables and
structured references round-trip through `.xlsx` and `.calcbin`, and structural
edits update their geometry and formulas.

---

## 6. Dynamic arrays, spills, CSE arrays, and lambdas

### 6.1 Dynamic array spills

```go
wb := engine.New()
_ = wb.SetFormula(at(0, 0), "=SEQUENCE(3,2)") // spills A1:B3
_ = wb.SetFormula(at(0, 3), "=SUM(A1#)")       // D1 reads the spill

_, _ = wb.Calculate()

fmt.Println(wb.Get(at(0, 0)).Num, wb.Get(at(0, 1)).Num) // 1 2
fmt.Println(wb.Get(at(1, 0)).Num, wb.Get(at(2, 1)).Num) // 3 6
fmt.Println(wb.Get(at(0, 3)).Num)                       // 21

snap := wb.PublishSnapshot()
rect, ok := snap.SpillRange(at(0, 0))
fmt.Println(ok, rect.R1, rect.R2, rect.C1, rect.C2) // true 0 2 0 1
```

Spill behavior:

- The anchor stores the top-left value; the rest of the rectangle becomes
  spill ghost cells.
- `A1#` refers to the whole spill footprint.
- A non-empty cell or formula in the target rectangle blocks the spill; the
  anchor becomes `#SPILL!` and `SpillBlocker` reports the first blocker.
- Writing to a ghost cell is rejected with `engine.ErrSpillProtected`.
- Overwriting the anchor or shrinking the result clears stale ghost cells.

```go
import "errors"

// Blocked spill:
wb2 := engine.New()
_ = wb.SetValue(at(1, 0), cell.NewNumber(5)) // A2 blocks A1:A3
_ = wb.SetFormula(at(0, 0), "=SEQUENCE(3)")
_, _ = wb.Calculate()

fmt.Println(wb2.Get(at(0, 0)).Err.Literal()) // #SPILL!
if blocker, ok := wb2.PublishSnapshot().SpillBlocker(at(0, 0)); ok {
	fmt.Println(blocker.Row(), blocker.Col()) // 1 0
}

// Writing into a spill ghost:
err := wb.SetValue(at(1, 0), cell.NewNumber(9))
fmt.Println(errors.Is(err, engine.ErrSpillProtected)) // true
```

### 6.2 Shaping and higher-order functions

The engine implements Excel's dynamic-array vocabulary, including `FILTER`,
`SORT`, `SORTBY`, `UNIQUE`, `HSTACK`, `VSTACK`, `TOCOL`, `TOROW`, `WRAPCOLS`,
`WRAPROWS`, `TAKE`, `DROP`, `EXPAND`, `CHOOSECOLS`, `CHOOSEROWS`, `TEXTSPLIT`,
`TEXTBEFORE`, `TEXTAFTER`, `MAP`, `REDUCE`, `SCAN`, `BYROW`, `BYCOL`, and
`MAKEARRAY`.

```go
wb := engine.New()
_ = wb.SetFormula(at(0, 0), "=FILTER(SEQUENCE(6,1),SEQUENCE(6,1)>2)") // 3,4,5,6
_ = wb.SetFormula(at(0, 2), "=SORT(SEQUENCE(4,1),1,-1)")             // 4,3,2,1
_ = wb.SetFormula(at(0, 4), "=UNIQUE({1;2;2;3})")                     // 1,2,3
_ = wb.SetFormula(at(0, 6), "=MAP(SEQUENCE(3,1),LAMBDA(x,x*2))")      // 2,4,6
_ = wb.SetFormula(at(0, 8), "=REDUCE(0,SEQUENCE(10),LAMBDA(a,b,a+b))") // 55

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 8)).Num) // 55
```

### 6.3 `LET` and `LAMBDA`

`LET` and `LAMBDA` are compiler special forms with lexical scoping, capture by
value, optional parameters, recursion, and tail-call trampolining.

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(4))
_ = wb.SetFormula(at(0, 1), "=LET(x,A1+1,x*x)")
_ = wb.SetFormula(at(0, 2), "=LET(f,LAMBDA(x,x*x),f(A1))")
_ = wb.SetFormula(at(0, 3), "=LET(fact,LAMBDA(n,IF(n<=1,1,n*fact(n-1))),fact(5))")

// Named recursive lambda:
_ = wb.SetName(engine.DefinedName{
	Name: "Fact", Sheet: -1, Formula: "=LAMBDA(n, IF(n<=1, 1, n*Fact(n-1)))",
})
_ = wb.SetFormula(at(0, 4), "=Fact(6)")

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 25
fmt.Println(wb.Get(at(0, 2)).Num) // 16
fmt.Println(wb.Get(at(0, 3)).Num) // 120
fmt.Println(wb.Get(at(0, 4)).Num) // 720
```

### 6.4 Fixed CSE array formulas

`SetArrayFormula` installs a legacy CSE array formula with a fixed footprint
anchored at the given cell. It never spills; unfilled cells get `#N/A`, and it
round-trips as an OOXML array formula.

```go
wb := engine.New()
_ = wb.SetArrayFormula(at(0, 0), "=SEQUENCE(2,2)", 2, 2)
_, _ = wb.Calculate()

fmt.Println(wb.Get(at(0, 0)).Num) // 1
fmt.Println(wb.Get(at(1, 1)).Num) // 4

snap := wb.PublishSnapshot()
if r, ok := snap.ArrayRefs[at(0, 0)]; ok {
	fmt.Println(ok, r.R1, r.R2, r.C1, r.C2)
}
```

Interval metadata such as `Spills`, `ArrayRefs`, and spill ghosts is preserved
across `.xlsx` round-trips when writing.

---

## 7. Editing, clipboard, and undo

### 7.1 Structural edits

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetValue(at(1, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 2), "=SUM(A1:A2)")
_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 2)).Num) // 3

if err := wb.InsertRows(0, 0, 1); err != nil {
	panic(err)
}
_, _ = wb.Calculate()

// The values moved down and the formula was rewritten.
fmt.Println(wb.Get(at(1, 0)).Num) // 1
fmt.Println(wb.Get(at(2, 0)).Num) // 2
if txt, ok := wb.FormulaText(at(1, 2)); ok {
	fmt.Println(txt) // =SUM(A2:A3)
}

_ = wb.DeleteRows(0, 0, 1)
_ = wb.InsertCols(0, 0, 1)
_ = wb.DeleteCols(0, 0, 1)
```

Structural edits shift cell contents, styles, metadata (merges, column widths,
row heights, freeze panes), tables, CSE footprints, and data-table metadata,
and rewrite all formulas and defined names. Deleted references become `#REF!`;
ranges shrink or expand as needed. `DeleteSheet` re-indexes later sheet ids and
rewrites references to `#REF!`; it refuses to delete the only sheet.

### 7.2 Copy, move, and Paste Special

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 1), "=A1*3")
_, _ = wb.Calculate()

// Copy/paste:
if err := wb.CopyRange(0, 0, 0, 0, 1, at(2, 0)); err != nil {
	panic(err)
}
// Move/cut:
if err := wb.MoveRange(0, 0, 0, 0, 1, at(6, 0)); err != nil {
	panic(err)
}

// PasteSpecial presets and options:
_ = wb.SetValue(at(4, 0), cell.NewNumber(7))
_ = wb.SetFormula(at(4, 1), "=A5*2")
_, _ = wb.Calculate()

_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(4, 3), engine.PasteValues)
_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(4, 5), engine.PasteFormulas)
_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(4, 7), engine.PasteAll)
_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(4, 9), engine.PasteFormats)

// Transposed paste with values only:
_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(6, 3), engine.PasteOptions{
	Values:    true,
	Transpose: true,
})
```

`PasteOptions` fields are `Values`, `Formulas`, `Formats`, `ColumnWidths`,
`Transpose`, and `SkipBlanks`. Transposing formulas rewrites relative references
across swapped axes; absolute references stay fixed.

### 7.3 FillSeries, sort, find, and clear

```go
// Fill a linear series:
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetValue(at(1, 0), cell.NewNumber(3))
_ = wb.FillSeries(0, 0, 0, 1, 0, at(4, 0), engine.FillOptions{})
// A1:A5 = 1, 3, 5, 7, 9

// Fill weekdays across a date serial:
fri, _ := cell.DateToSerial(2024, 1, 5)
_ = wb.SetValue(at(0, 2), cell.NewNumber(float64(fri)))
_ = wb.FillSeries(0, 0, 2, 0, 2, at(3, 2), engine.FillOptions{Type: engine.FillWeekdays})
```

Series types: `FillAuto` (linear numbers or month names, else copy),
`FillCopy` (with formula translation), `FillLinear`, `FillDays`,
`FillWeekdays`, `FillMonths`, and `FillYears`. `FillOptions.Step` overrides the
derived step.

```go
// Sort a range with a header row:
wb := engine.New()
_ = setText(wb, at(0, 0), "Name")
_ = setText(wb, at(0, 1), "Score")
_ = setText(wb, at(1, 0), "b")
_ = wb.SetValue(at(1, 1), cell.NewNumber(20))
_ = setText(wb, at(2, 0), "a")
_ = wb.SetValue(at(2, 1), cell.NewNumber(10))
_ = setText(wb, at(3, 0), "c")
_ = wb.SetValue(at(3, 1), cell.NewNumber(30))

_ = wb.SortRange(0, 0, 0, 3, 1, engine.SortOptions{
	HasHeader: true,
	Keys:      []engine.SortKey{{Col: 1}},
})

// Search and replace:
matches := wb.FindAll("a", engine.FindOptions{})
fmt.Println(len(matches))
if n, err := wb.FindReplace("a", "A", engine.FindOptions{}); err != nil {
	panic(err)
} else {
	fmt.Println("replaced:", n)
}

// Clear contents (keeps styles) and formats (keeps contents):
_ = wb.ClearContents(0, 1, 0, 1, 1)
_ = wb.ClearFormats(0, 2, 0, 2, 1)
```

### 7.4 Merges and hidden rows/columns

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetValue(at(0, 1), cell.NewNumber(2))

if err := wb.MergeCells(0, 0, 0, 0, 2); err != nil { // A1:C1
	panic(err)
}
// Writing to a non-anchor merged cell redirects to the anchor.
_ = wb.SetValue(at(0, 1), cell.NewNumber(9))
fmt.Println(wb.Get(at(0, 0)).Num) // 9

_ = wb.SetRowHidden(0, 2, true)
_ = wb.SetColHidden(0, 1, true)
fmt.Println(wb.RowHidden(0, 2), wb.ColHidden(0, 1)) // true true
```

### 7.5 Undo and redo

Every API mutation records an undo command. Structural edits, what-if, and
multi-cell operations use copy-on-write snapshots; single-cell edits use sparse
deltas.

```go
wb := engine.New()
wb.BeginUndoGroup("Set up model")
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetFormula(at(0, 1), "=A1+1")
_ = wb.SetValue(at(0, 2), cell.NewNumber(3))
wb.EndUndoGroup() // one command named "Set up model"

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 2

if wb.Undo() {
	fmt.Println(wb.Get(at(0, 0)).Type) // 0 (empty)
}
if wb.Redo() {
	fmt.Println(wb.Get(at(0, 1)).Num) // 2
}

wb.SetUndoDepthLimit(100)
undo, redo := wb.UndoDepth()
fmt.Println(undo, redo)
wb.ClearHistory()
```

Nested undo groups fold into the outermost group. `LastCommand()` reports the
most recent command name. `SetUndoEnabled(false)` disables history recording.

---

## 8. What-if analysis

### 8.1 Goal Seek

`GoalSeek` finds the changing-cell value that makes the target formula reach a
goal, commits the converged value, and recalculates. On failure it restores the
pre-solve state and returns `engine.ErrGoalSeekNoRoot`.

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // changing input A1
_ = wb.SetFormula(at(0, 1), "=A1*A1")        // target B1
_, _ = wb.Calculate()

root, err := wb.GoalSeek(at(0, 1), 100, at(0, 0))
if err != nil {
	panic(err)
}
fmt.Println(root)                        // ~10
fmt.Println(wb.Get(at(0, 0)).Num)        // ~10
fmt.Println(wb.Get(at(0, 1)).Num)        // ~100
```

Use `GoalSeekWithOptions` for tolerances, iteration limits, or an explicit
bracket:

```go
root, err := wb.GoalSeekWithOptions(at(0, 1), 100, at(0, 0), engine.GoalSeekOptions{
	Tolerance:     1e-9,
	MaxIterations: 200,
	UseBracket:    true,
	Lower:         0,
	Upper:         100,
})
if err != nil {
	if errors.Is(err, engine.ErrGoalSeekNoRoot) {
		fmt.Println("no root in the bracket")
	} else {
		panic(err)
	}
}
_ = root
```

### 8.2 Data tables

Excel data tables substitute margin values into one or two input cells and
evaluate a corner formula for every body cell. Place the corner formula at the
top-left of the table, margin values directly above/left of the body, and call
`SetArrayFormula` with `=TABLE(...)` over the body.

**Column-oriented 1D table** (one input, values in the left margin):

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // A1: input
_ = wb.SetFormula(at(0, 4), "=A1*2")         // E1: helper output
_ = wb.SetFormula(at(0, 3), "=E1")           // D1: corner formula

// Left margin C2:C4:
_ = wb.SetValue(at(1, 2), cell.NewNumber(1))
_ = wb.SetValue(at(2, 2), cell.NewNumber(2))
_ = wb.SetValue(at(3, 2), cell.NewNumber(3))

// Body D2:D4; second argument is the column input cell A1.
if err := wb.SetArrayFormula(at(1, 3), "=TABLE(,A1)", 3, 1); err != nil {
	panic(err)
}
_, _ = wb.Calculate()

fmt.Println(wb.Get(at(1, 3)).Num) // 2
fmt.Println(wb.Get(at(2, 3)).Num) // 4
fmt.Println(wb.Get(at(3, 3)).Num) // 6
```

**Row-oriented 1D table** (values in the top margin, first argument is the row
input):

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(6, 2), "=A1*10") // C7: corner formula
for i, v := range []float64{1, 2, 3} {
	_ = wb.SetValue(at(5, uint32(3+i)), cell.NewNumber(v)) // D6:F6
}
_ = wb.SetArrayFormula(at(6, 3), "=TABLE(A1,)", 1, 3)
_, _ = wb.Calculate()
// D7:F7 = 10, 20, 30
```

**2D table** (`=TABLE(rowInput, colInput)`):

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // A1 row input
_ = wb.SetValue(at(0, 1), cell.NewNumber(3)) // B1 col input
_ = wb.SetFormula(at(2, 2), "=A1*10+B1")     // C3 corner

// Row margin D3:E3 and column margin C4:C5:
_ = wb.SetValue(at(2, 3), cell.NewNumber(10))
_ = wb.SetValue(at(2, 4), cell.NewNumber(20))
_ = wb.SetValue(at(3, 2), cell.NewNumber(1))
_ = wb.SetValue(at(4, 2), cell.NewNumber(2))

_ = wb.SetArrayFormula(at(3, 3), "=TABLE(A1,B1)", 2, 2)
_, _ = wb.Calculate()

fmt.Println(wb.Get(at(3, 3)).Num) // 101
fmt.Println(wb.Get(at(4, 4)).Num) // 202

// Inspect or construct the model directly:
for _, dt := range wb.DataTables() {
	fmt.Println(dt.Formula, dt.R1, dt.C1, dt.R2, dt.C2)
}
```

In `CalcAutoExceptTables` mode, data-table bodies are deferred:

```go
wb := engine.New()
wb.SetCalcMode(engine.CalcAutoExceptTables)
// ... set up the table ...
// Table body stays stale until:
_, err := wb.RecalculateTables()
// or an explicit wb.Calculate(), which also flushes deferred table work.
```

### 8.3 Scenarios

Scenarios are named input assignments evaluated without permanently mutating the
workbook.

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(10)) // A1
_ = wb.SetFormula(at(0, 1), "=A1*2")          // B1
_ = wb.SetFormula(at(0, 2), "=B1+1")          // C1
_, _ = wb.Calculate()                         // B1=20, C1=21

_ = wb.SetScenario(engine.Scenario{
	Name:    "Low",
	Comment: "conservative case",
	User:    "analyst",
	Inputs:  []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(2)}},
})
_ = wb.SetScenario(engine.Scenario{
	Name:   "High",
	Inputs: []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(5)}},
})

outputs := []cell.Coord{at(0, 1), at(0, 2)}

// Evaluate a stored scenario and restore the workbook afterwards:
vals, err := wb.ApplyScenario("high", outputs)
if err != nil {
	panic(err)
}
fmt.Println(vals[0].Num, vals[1].Num) // 10 11
fmt.Println(wb.Get(at(0, 0)).Num)     // 10 (restored)

// Evaluate ad-hoc inputs:
vals, _ = wb.EvaluateScenario(
	[]engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(7)}},
	outputs,
)
fmt.Println(vals[0].Num, vals[1].Num) // 14 15

// Evaluate several scenarios in one call:
results, err := wb.EvaluateScenarios([]engine.Scenario{
	{Name: "one", Inputs: []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(1)}}},
	{Name: "three", Inputs: []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(3)}}},
}, outputs)
if err != nil {
	panic(err)
}
for _, r := range results {
	fmt.Println(r.Name, r.Outputs[0].Num, r.Outputs[1].Num)
}
```

Scenario names are case-insensitively addressed (`Scenario("low")`,
`DeleteScenario("LOW")`). Duplicate input coordinates in one scenario are
rejected. Scenario metadata (`Comment`, `User`, `Locked`, `Hidden`) and inputs
round-trip through `.calcbin` and `.xlsx` (with the OOXML per-sheet input
limit noted in the scope limits).

---

## 9. Pivot tables and `GETPIVOTDATA`

Pivot models are read-only cached inputs for `GETPIVOTDATA`. You can load them
from an OOXML pivot cache via `.xlsx` reading or install them directly with
`SetPivotTable`.

```go
wb := engine.New()
str := func(s string) cell.CellValue { return cell.NewString(wb.Intern(s)) }

records := []engine.PivotRecord{
	{"Region": str("East"), "Product": str("Widget"), "Sales": cell.NewNumber(100), "Units": cell.NewNumber(2)},
	{"Region": str("East"), "Product": str("Gadget"), "Sales": cell.NewNumber(50), "Units": cell.NewNumber(1)},
	{"Region": str("West"), "Product": str("Widget"), "Sales": cell.NewNumber(200), "Units": cell.NewNumber(4)},
}

if err := wb.SetPivotTable(engine.PivotTable{
	Name:       "Pivot1",
	Sheet:      0,
	R1:         2, C1: 0, R2: 6, C2: 2, // pivot occupies A3:C7
	Fields:     []string{"Region", "Product", "Sales", "Units"},
	RowFields:  []string{"Region"},
	ColFields:  []string{"Product"},
	DataFields: []engine.PivotDataField{
		{Name: "Sum of Sales", Field: "Sales", Aggregation: "sum"},
		{Name: "Avg Units", Field: "Units", Aggregation: "average"},
		{Name: "Count", Field: "Region", Aggregation: "count"},
		{Name: "Count Units", Field: "Units", Aggregation: "countNums"},
	},
	Records: records,
}); err != nil {
	panic(err)
}

_ = wb.SetFormula(at(9, 0), `=GETPIVOTDATA("Sum of Sales",$A$3)`)
_ = wb.SetFormula(at(9, 1), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","East")`)
_ = wb.SetFormula(at(9, 2), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","East","Product","Widget")`)
_ = wb.SetFormula(at(9, 3), `=GETPIVOTDATA("Sum of Sales","Pivot1","Region","West")`)
_ = wb.SetFormula(at(9, 4), `=GETPIVOTDATA("Avg Units",$A$3,"Region","West")`)

_, _ = wb.Calculate()

fmt.Println(wb.Get(at(9, 0)).Num) // 350 (all regions)
fmt.Println(wb.Get(at(9, 1)).Num) // 150 (East)
fmt.Println(wb.Get(at(9, 2)).Num) // 100 (East + Widget)
fmt.Println(wb.Get(at(9, 3)).Num) // 200 (West via pivot name)
fmt.Println(wb.Get(at(9, 4)).Num) // 4 (average units for West)
```

Supported `Aggregation` values include `sum`, `average`, `count`, and
`countNums`. The second argument can be a cell reference to the pivot's
top-left corner or a pivot name string. `"(All)"` as an item selects the grand
total. Unknown data fields or unknown item values return `#REF!`. Lookups are
case-insensitive for pivot names.

Pivot models round-trip through `.calcbin` and `.xlsx`; refreshing or editing
pivot layout is outside the headless engine's scope.

---

## 10. Formatting, layout, and display

### 10.1 Number formats and styles

Styles are index-addressed. Index 0 is typically `"General"`. Install the format
list with `SetStyles`, then assign styles to cells.

```go
wb := engine.New()
wb.SetStyles(nil, []string{
	"General",
	"0.00;[Red]-0.00",
	"_($* #,##0.00_)",
	"0.0%",
	"yyyy-mm-dd",
})

_ = wb.SetValue(at(0, 0), cell.NewNumber(1234.5))
_ = wb.SetCellStyle(at(0, 0), 1) // 0.00;[Red]-0.00
_ = wb.SetValue(at(1, 0), cell.NewNumber(1234.5))
_ = wb.SetCellStyle(at(1, 0), 2) // accounting
_ = wb.SetValue(at(2, 0), cell.NewNumber(0.125))
_ = wb.SetCellStyle(at(2, 0), 3) // 0.0%

_, _ = wb.Calculate()

for _, c := range []cell.Coord{at(0, 0), at(1, 0), at(2, 0)} {
	res, err := wb.Display(c)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%v -> %q (section=%d color=%q)\n",
		c, res.Text, res.Meta.Index, res.Meta.Color.Name)
}
```

`Display` returns `format.DisplayResult` with rendered `Text`, selected-section
metadata `Meta` (kind, index, color, accounting padding/fill), and parsed format
metadata `Format`.

### 10.2 Display with locale and width options

```go
res, err := wb.DisplayWithOptions(at(1, 0), format.DisplayOptions{
	Width:     16,
	Decimal:   ',',
	Thousands: '.',
	Locale:    format.German,
})
if err == nil {
	fmt.Println(res.Text) // localized accounting text
}
```

`format.DisplayOptions` supports `Width`, `Locale`, `DateSystem`, `Decimal`, and
`Thousands`. Width-aware rendering pads/fills accounting and date fields.

### 10.3 Standalone format package

`pkg/format` is usable without a workbook:

```go
s, err := format.Number(1234.5, "#,##0.00")
fmt.Println(s, err) // 1,234.50 <nil>

d, err := format.Date(45292, "yyyy-mm-dd")
fmt.Println(d, err) // 2024-01-01 <nil>

g := format.General(1234.5)
fmt.Println(g) // 1234.5

res, err := format.DisplayNumber(1234.5, "$#,##0.00", format.DisplayOptions{Width: 14})
fmt.Println(res.Text, err)
```

Other helpers: `NumberWidth`, `Text`, `DateLocale`, `DateLocaleSystem`,
`IsDatePattern`, `RoundToFormat`, `CompileFormat`, `CompileFormatCached`,
`ClearCompiledFormatCache`, and the bounded compiled-format cache APIs. Locale
tables include `English`, `German`, `French`, `Japanese`, `Korean`, `Chinese`,
`ChineseTraditional`, `Thai`, and `Hijri`, plus input locales `InputEN`,
`InputDE`, and `InputFR`.

### 10.4 Layout metadata

```go
wb := engine.New()

if err := wb.SetSheetMeta(0, engine.SheetMeta{
	ColWidths:  map[uint32]float64{0: 24, 1: 12},
	RowHeights: map[uint32]float64{0: 28},
	FreezeRows: 1,
	FreezeCols: 1,
}); err != nil {
	panic(err)
}

if err := wb.MergeCells(0, 2, 0, 2, 2); err != nil { // A3:C3
	panic(err)
}
_ = wb.SetRowHidden(0, 4, true)
_ = wb.SetColHidden(0, 3, true)

// Sheet visibility:
_, _ = wb.AddSheet("Scratch")
_ = wb.SetSheetVisibility(1, engine.SheetHidden)

w, ok := wb.ColumnWidth(0, 0)
fmt.Println(w, ok) // 24 true
rows, cols := wb.Freeze(0)
fmt.Println(rows, cols) // 1 1
```

`SetSheetMeta` replaces the sheet's layout metadata; `SetRowHidden`,
`SetColHidden`, `MergeCells`, `UnmergeCells`, `SetSheetVisibility`, and
`SetSheetProtected` update individual aspects. At least one sheet must remain
visible.

### 10.5 Reading cell formatting from a snapshot

```go
snap := wb.PublishSnapshot()
fmt.Println(snap.CellFormat(at(0, 0))) // e.g. 0.00;[Red]-0.00
fmt.Println(snap.NumberFormat(snap.CellStyle(at(0, 0))))
fmt.Println(string(snap.StylesXML), snap.StyleFormats)
```

Imported `xl/styles.xml` is preserved verbatim, so fonts, fills, borders, and
number formats survive `.xlsx` round-trips without being modeled.

---

## 11. Protection and passwords

### 11.1 Sheet protection

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))

if err := wb.SetSheetProtectionPassword(0, "secret"); err != nil {
	panic(err)
}
if err := wb.SetSheetProtected(0, true); err != nil {
	panic(err)
}

// Edits are rejected while protected:
err := wb.SetValue(at(0, 0), cell.NewNumber(2))
fmt.Println(errors.Is(err, engine.ErrSheetProtected)) // true

// Verify an entered password:
fmt.Println(wb.VerifySheetPassword(0, "secret")) // true
fmt.Println(wb.VerifySheetPassword(0, "nope"))   // false

// Unprotect when appropriate for your UI flow:
_ = wb.SetSheetProtected(0, false)
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // succeeds
```

Legacy and modern password hashes are supported:

```go
legacy := engine.LegacyPasswordHash("secret")
fmt.Println(legacy.Verify("secret")) // true

modern := engine.PasswordHash{
	AlgorithmName: "SHA-512",
	HashValue:     "…base64 digest…",
	SaltValue:     "…base64 salt…",
	SpinCount:     100000,
}
_ = modern.Verify("pwd")
```

`SetSheetProtectionHash` installs a precomputed hash directly. Passing an empty
password clears the hash.

### 11.2 Per-permission protection options

`SheetProtectionOptions` mirrors OOXML `<sheetProtection>` flags. Each bool uses
OOXML's raw protected/prohibited semantics: **`true` blocks the operation;
`false` permits it**.

```go
wb := engine.New()
opts := engine.DefaultSheetProtectionOptions()
opts.FormatCells = false   // allow formatting cells
opts.FormatColumns = false // allow formatting columns
opts.InsertRows = false    // allow inserting rows
opts.Objects = true        // block object edits

_ = wb.SetSheetProtectionOptions(0, &opts)
_ = wb.SetSheetProtected(0, true)

got := wb.SheetProtectionOptions(0)
fmt.Println(got.FormatCells, got.InsertRows, got.Objects) // false false true

snap := wb.PublishSnapshot()
fmt.Println(snap.SheetProtectionOptions(0) != nil) // true
```

A nil options pointer clears the modeled options and keeps the coarse-grained
protection flag behavior.

### 11.3 Workbook structure protection

```go
wb := engine.New()
wb.SetWorkbookStructurePassword("admin")
wb.SetWorkbookStructureProtected(true)
wb.SetWorkbookProtectionOptions(true, true, false) // lockStructure, lockWindows, lockRevision

if _, err := wb.AddSheet("Blocked"); !errors.Is(err, engine.ErrWorkbookProtected) {
	fmt.Println("unexpected:", err)
}
fmt.Println(wb.VerifyWorkbookStructurePassword("admin")) // true

structure, windows, revision := wb.WorkbookProtectionOptions()
fmt.Println(structure, windows, revision) // true true false
```

Protection flags, hashes, per-permission options, and workbook lock flags
round-trip through `.xlsx` and `.calcbin`. Note that fine-grained per-cell
locked/unlocked style enforcement remains coarse in the headless engine (see
scope limits).

---

## 12. Localization, clocks, and deterministic randomness

### 12.1 Localized formula input

Internal formula storage and `.xlsx` output stay canonical en-US. Use
`SetInputLocale` plus `SetLocalizedFormula` to accept localized user input.

```go
wb := engine.New()
wb.SetInputLocale(format.InputDE)

if err := wb.SetLocalizedFormula(at(0, 0), "=SUMME(1,5;2)"); err != nil {
	panic(err)
}
if err := wb.SetLocalizedFormula(at(1, 0), "=WENN(WAHR;1,5;0)"); err != nil {
	panic(err)
}

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 0)).Num) // 3.5

// The stored formula is canonical en-US:
if txt, ok := wb.FormulaText(at(0, 0)); ok {
	fmt.Println(txt, ok) // =SUM(1.5,2) true
}
```

`format.InputLocale` controls decimal/thousands/argument separators, array
separators, currency symbol, case locale, function aliases, and error aliases.

### 12.2 Clock for `TODAY`/`NOW`

```go
wb := engine.New()
fixed := time.Date(2024, 7, 9, 6, 0, 0, 0, time.UTC)
wb.SetClock(func() time.Time { return fixed })

_ = wb.SetFormula(at(0, 0), "=TODAY()")
_ = wb.SetFormula(at(1, 0), "=NOW()")

_, _ = wb.Calculate()
// One timestamp is frozen per Calculate wave; all volatile cells see the same instant.
fmt.Println(wb.Get(at(0, 0)).Num, wb.Get(at(1, 0)).Num)
```

`SetClock` is useful for deterministic tests and audit/replay tooling.

### 12.3 Deterministic random numbers

```go
build := func(seed uint64) *engine.Workbook {
	wb := engine.New()
	wb.SetSeed(seed)
	_ = wb.SetFormula(at(0, 0), "=RAND()")
	_ = wb.SetFormula(at(1, 0), "=RAND()")
	_ = wb.SetFormula(at(0, 1), "=RANDBETWEEN(1,1000)")
	return wb
}

wb1, wb2 := build(123), build(123)
_, _ = wb1.Calculate()
_, _ = wb2.Calculate()
fmt.Println(wb1.Get(at(0, 0)) == wb2.Get(at(0, 0))) // true
```

Randomness is seeded by `(seed, epoch, anchor)`, so:
- same seed + same formula anchors produce identical results;
- different anchors or epochs produce different values;
- each new calculation wave advances the epoch and refreshes volatile random
  functions;
- results are stable across convergence passes within one wave.

`RANDARRAY` uses the same deterministic stream. With `SetWorkers(n)`, results
remain bit-for-bit identical across worker counts.

---

## 13. Reading and writing files

### 13.1 `.xlsx`

```go
package main

import (
	"fmt"

	"github.com/The-A-Suite/calc-go-engine/engine"
	"github.com/The-A-Suite/calc-go-engine/xlsx"
)

func loadRecalcSave(inPath, outPath string) error {
	wb, err := xlsx.Open(inPath)
	if err != nil {
		return err
	}
	if _, err := wb.Calculate(); err != nil {
		return err
	}
	fmt.Println("sheets:", len(wb.Sheets()), "file:", wb.FileName())
	return xlsx.Save(wb, outPath)
}
```

In-memory read/write:

```go
import (
	"bytes"
	"fmt"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
	"github.com/The-A-Suite/calc-go-engine/xlsx"
)

wb := engine.New()
_ = wb.SetFormula(cell.MakeCoord(0, 0, 0), "=SUM(1,2,3)")
_, _ = wb.Calculate()

var buf bytes.Buffer
if err := xlsx.Write(wb, &buf); err != nil { // Write takes an io.Writer
	panic(err)
}

restored, err := xlsx.Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
if err != nil {
	panic(err)
}
if _, err := restored.Calculate(); err != nil {
	panic(err)
}
fmt.Println(restored.Get(cell.MakeCoord(0, 0, 0)).Num) // 6

// Marshal returns the whole package as bytes:
data, err := xlsx.Marshal(wb)
if err != nil {
	panic(err)
}
_ = data
```

What round-trips through `.xlsx`:

- multiple sheets, values, formulas with cached values (shared formulas
  translated on read and compressed on write);
- 1904 date flag, defined names, table definitions, styles/number formats
  (preserved verbatim), merges, column widths, row heights, frozen panes;
- dynamic-array metadata (`cm`/`XLDAPR`), CSE array formulas, data-table
  `<f t="dataTable">`, scenarios, protection flags/options/hashes, workbook
  lock flags;
- `_xHHHH_` escapes, `xml:space="preserve"`, `_xlfn.` prefixes, opaque formulas
  with cached values, rich-text runs;
- unknown ZIP parts, content types, relationships, and unknown worksheet/
  workbook elements via `engine.PackageExtras`.

Formulas the engine cannot compile are preserved as opaque formulas with their
cached values (`SetOpaqueFormula` when authoring them directly):

```go
wb := engine.New()
if err := wb.SetOpaqueFormula(cell.MakeCoord(0, 0, 0), "=WEBSERVICE(A1)", cell.NewNumber(42)); err != nil {
	panic(err)
}
```

(`SetOpaqueFormula` is mainly for importers; the cell is excluded from
recalculation but still reports as a formula.)

### 13.2 `.calcbin` (engine-native persistence)

`.calcbin` is a compact binary snapshot of the full engine state, including
spills, CSE/data-table metadata, scenarios, pivot models, protection hashes,
package extras, and opaque formulas.

```go
wb := engine.New()
_ = wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(10))
_ = wb.SetFormula(cell.MakeCoord(0, 0, 1), "=A1*2")
_, _ = wb.Calculate()

// Bytes:
data, err := engine.MarshalCalcBin(wb)
if err != nil {
	panic(err)
}
restored, err := engine.UnmarshalCalcBin(data)
if err != nil {
	panic(err)
}

// File:
if err := engine.SaveCalcBin(wb, "book.calcbin"); err != nil {
	panic(err)
}
opened, err := engine.OpenCalcBin("book.calcbin")
if err != nil {
	panic(err)
}

fmt.Println(restored.Get(cell.MakeCoord(0, 0, 1)).Num) // 20
fmt.Println(opened.Get(cell.MakeCoord(0, 0, 1)).Num)   // 20
```

Typical uses: fast local autosave, session/undo-independent caching, and
lossless transfer between engine instances without OOXML ambiguity.

---

## 14. JSON patches, viewports, and columnar analytics

### 14.1 JSON-friendly recalc patches

`Patch` contains internal `CellValue`s with handles. `EncodePatch` projects it
into JSON-safe `PatchUpdate`/`CellUpdate` values with interned strings and error
literals resolved.

```go
import (
	"encoding/json"
	"fmt"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/engine"
)

wb := engine.New()
a1 := cell.MakeCoord(0, 0, 0)
b1 := cell.MakeCoord(0, 0, 1)
_ = wb.SetValue(a1, cell.NewNumber(2))
_ = wb.SetFormula(b1, `="hi"`)
_, _ = wb.Calculate()

_ = wb.SetValue(a1, cell.NewNumber(5))
patch, _ := wb.Calculate()

update := wb.EncodePatch(patch)
raw, _ := json.MarshalIndent(update, "", "  ")
fmt.Println(string(raw))

for _, cu := range update.Cells {
	fmt.Printf("%s: %s -> %s\n", cu.Ref, cu.Old.Kind, cu.New.Kind)
}
```

`PatchUpdate` carries schema version, epoch, duration, dirty/eval counts, and
sorted `Cells`; `CellValueData` fields are `Kind`, `Number`, `Bool`, `Text`, and
`Error` — no interned/slab handles leak into transport payloads.

`Snapshot.EncodePatch` produces the same projection from a snapshot and a patch.

### 14.2 UI viewports

`ViewportCells` renders a rectangle in row-major order, omitting empty unstyled
cells. Each `DisplayCell` carries coordinates, A1 `Ref`, raw `Value`, rendered
`Display` text, and presentation `Meta`.

```go
cells, err := wb.ViewportCells(0, 0, 0, 9, 5, format.DisplayOptions{})
if err != nil {
	panic(err)
}
for _, c := range cells {
	fmt.Printf("%s display=%q kind=%s\n", c.Ref, c.Display, c.Value.Kind)
}
```

This is designed for a grid/UI layer that wants ready-to-render rows without
touching internals.

### 14.3 Columnar analytics

The `columnar` package provides a zero-dependency, immutable, nullable typed
column store for analytics alongside the grid. It is optional, in-memory, and
not persisted by `.xlsx`/`.calcbin`.

**From a snapshot range:**

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(10))
_ = wb.SetValue(at(1, 0), cell.NewNumber(20))
_ = setText(wb, at(0, 1), "East")
_ = setText(wb, at(1, 1), "West")
_ = setText(wb, at(2, 1), "East")
_ = wb.SetValue(at(0, 2), cell.NewBool(true))
_ = wb.SetValue(at(1, 2), cell.NewBool(false))
_ = wb.SetValue(at(2, 2), cell.NewBool(true))
_, _ = wb.Calculate()

snap := wb.PublishSnapshot()
tbl, err := snap.ColumnarTable(0, 0, 0, 2, 2, []string{"Amount", "Region", "Active"})
if err != nil {
	panic(err)
}
amount, _ := tbl.Column("Amount")
v, ok := amount.Number(0)
fmt.Println(v, ok) // 10 true
```

**From a defined table** (uses the table name, skips headers/totals rows):

```go
// Given engine.Table{Name: "Sales", ...} set via wb.SetTable:
tbl, err := wb.PublishSnapshot().ColumnarTableFromTable("sales")
if err != nil {
	panic(err)
}
fmt.Println(tbl.Name(), tbl.Len(), tbl.NumColumns())
```

**Building a table directly and grouping:**

```go
import "github.com/The-A-Suite/calc-go-engine/columnar"

region := columnar.NewStringBuilder("Region")
for _, s := range []string{"East", "West", "East", "West", "East"} {
	region.AppendString(s)
}
amount := columnar.NewNumberBuilder("Amount")
amount.AppendNumber(10)
amount.AppendNumber(20)
amount.AppendNumber(5)
amount.AppendNull()
amount.AppendNumber(15)

tbl, err := columnar.NewTable("sales", region.Build(), amount.Build())
if err != nil {
	panic(err)
}

grouped, err := tbl.GroupBy([]string{"Region"}, []columnar.Aggregate{
	{Func: columnar.AggCount},                        // row count -> "count"
	{Func: columnar.AggCount, Column: "Amount"},      // non-null -> "count_Amount"
	{Column: "Amount", Func: columnar.AggSum, Name: "Total"},
	{Column: "Amount", Func: columnar.AggMean},
	{Column: "Amount", Func: columnar.AggMin},
	{Column: "Amount", Func: columnar.AggMax},
})
if err != nil {
	panic(err)
}

total, _ := grouped.Column("Total")
eastTotal, _ := total.Number(0)
westTotal, _ := total.Number(1)
fmt.Println(grouped.Names())            // [Region count count_Amount Total mean_Amount ...]
fmt.Println(eastTotal, westTotal)       // 30 20
```

`Table` operations: `Select`, `Filter`, `Take`, `SortBy`, `GroupBy`, `Len`,
`Names`, `NumColumns`, `Column`, `Columns`, `WithName`. `Column` exposes
`Kind`, `Len`, `NullCount`, `IsNull`, `Number`, `Bool`, `String`, `Sum`, `Mean`,
`Min`, `Max`, `Count`. `GroupBy` preserves first-seen group order.

---

## 15. Error handling and troubleshooting

### 15.1 Go errors vs. cell errors

| Situation | What happens |
|---|---|
| Invalid formula syntax | `SetFormula` returns `*formula.ParseError`; cell is unchanged |
| Division by zero in formula | Cell value is `TypeError` with `ErrDiv0` (`#DIV/0!`) |
| Unknown sheet in formula | Parse error |
| Unknown function/name | `#NAME?` (or parse error for an unknown function name) |
| Blocked dynamic array | Anchor is `#SPILL!`; `SpillBlocker` reports the blocker |
| Write to spill ghost | Go error `engine.ErrSpillProtected` |
| Edit on protected sheet | Go error `engine.ErrSheetProtected` |
| Structural edit with workbook protection | Go error `engine.ErrWorkbookProtected` |
| Goal Seek cannot bracket/converge | Go error `engine.ErrGoalSeekNoRoot`; workbook rolled back |
| Cancelled `CalculateContext` | `context.Canceled` / `context.DeadlineExceeded`; wave rolled back |
| Corrupt/wrong-version `.calcbin` | `engine.ErrCalcBinCorrupt` / `engine.ErrCalcBinVersion` |

### 15.2 Common mistakes and fixes

**"My formula result is empty after setting it."**
Default calculation is `CalcManual`. Call `wb.Calculate()` or switch to
`CalcAuto`.

**"My string cell shows empty."**
A string `CellValue` stores an interned handle. Create it with
`cell.NewString(wb.Intern(s))` and read it with `wb.String(v.Handle)` (or
`snap.In.Get(v.Handle)`). `ViewportCells` resolves strings for you in
`DisplayCell.Value.Text`.

**"I edited a cell inside a spill and got `#SPILL!` / `ErrSpillProtected`."**
Ghost cells are owned by the spill anchor. Edit the anchor formula, clear the
blocker, or write to a different cell.

**"Data table body did not update."**
In `CalcAutoExceptTables`, table bodies are deferred. Call
`wb.RecalculateTables()` or `wb.Calculate()`. In manual mode, remember that
explicit `Calculate` refreshes data tables.

**"Goal Seek changed my workbook even though it failed."**
It should not: on `ErrGoalSeekNoRoot` the workbook is restored to its pre-solve
state. Check your own subsequent edits if state changed.

**"My localized formula fails."**
Call `wb.SetInputLocale(...)` first and use `SetLocalizedFormula`, not
`SetFormula` (which always expects canonical en-US).

**"I need deterministic tests with `TODAY`/`NOW`/`RAND`."**
Use `wb.SetClock(...)` and `wb.SetSeed(...)`. Results are deterministic per
epoch and stable across worker counts.

**"The `.xlsx` output is missing charts/pivot layout."**
Unknown parts are preserved verbatim; charts are not rendered or modeled, and
pivot models are read-only cached inputs for `GETPIVOTDATA`. See the scope
limits.

---

## 16. Scope limits and further reading

The engine is headless and deliberately does not implement UI/grid rendering,
chart authoring, pivot layout editing/refresh, or automatic app-level dialogs.
Other documented limits:

- Legacy CSE array formulas imported without dynamic-array metadata keep a
  fixed footprint; dynamic arrays with `cm`/`XLDAPR` metadata round-trip
  dynamically.
- `CalcAutoExceptTables` defers data-table bodies until `RecalculateTables` or
  an explicit `Calculate`.
- OpenTelemetry span export is not present (zero-dependency guarantee);
  telemetry is exposed via `EngineStats` and `RecalcPatch`.
- `columnar` tables are in-memory analytics views: not formula-addressable and
  not persisted by `.xlsx`/`.calcbin`.
- Protection enforcement is coarse headless protection; fine-grained per-cell
  locked/unlocked style enforcement is not modeled. Per-permission options and
  password hashes do round-trip.
- Pivot tables are read-only models for `GETPIVOTDATA`; pivot refresh and layout
  editing are not modeled.
- OOXML `<scenarios>` groups are per-sheet and limited to inputs on that sheet;
  `.calcbin` preserves cross-sheet scenario inputs.
- `.xlsx` unknown parts and XML elements are preserved verbatim; charts and
  chart sheets are preserved rather than rendered/edited.

Reference documents:

- [README](README.md) — capabilities, build/test commands, quick start.
- [Project Documentation](docs/PROJECT_DOCUMENTATION.md) — complete package,
  API, formula-function, opcode, and test reference.
- [Project Specifications](docs/PROJECT_SPECIFICATIONS.md) — functional and
  non-functional requirements, API contract.
- [Architecture and Structure](docs/ARCHITECTURE_AND_STRUCTURE.md) — internal
  design of tiles, interner, scheduler, VM, dirty index, persistence.
- [Implementation Plan](docs/IMPLEMENTATION_PLAN.md) — roadmap, gates, release
  evidence.
- [Test Plan](docs/TEST_PLAN.md) — oracle, golden/corpus fixtures, fuzzing,
  benchmarks.
- [Contributing](CONTRIBUTING.md) — build/test workflow and conventions.
- [Changelog](CHANGELOG.md) — version history.
