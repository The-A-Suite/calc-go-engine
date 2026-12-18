# Architecture

`calc-go-engine` is a headless, embeddable, Excel-compatible calculation engine
written in Go with **zero third-party dependencies**. It is organized as a
layered library: a sparse workbook model in memory, a bytecode formula VM, a
dependency-driven calculation engine, an Excel-compatible formatter, and a
streaming OOXML `.xlsx` reader/writer.

This document summarizes the design; the fuller specification and rationale
live in the project's internal architecture documentation and
[`DOCUMENTATION.md`](DOCUMENTATION.md).

## Package layering

```text
cell            coordinates, typed values, errors, coercion, date serials
  ^
  |-- pkg/format    Excel number/date/text formatting, locale & calendars
  |-- intern        concurrent string interner with byte ceiling
  |-- storage       sparse 64x64 tiles, columnar segments, generational slab
  |-- formula       lexer, parser, bytecode, VM, LET/LAMBDA, built-ins
  |-- engine        workbook model, dependency graph, calculation, editing, undo
  \-- xlsx          streaming .xlsx reader/writer + package fidelity
      \-- tools/oracle   Excel desktop-VM golden oracle & reopen checker

internal/xdate, internal/xnum   shared date/numeric helpers
```

Dependencies point downward only. `engine` composes `cell`, `storage`,
`formula`, `intern`, and `pkg/format`; `xlsx` depends on `engine`, `formula`,
`cell`, and `storage`; `cell` itself depends only on `pkg/format` and
`internal/xdate`.

## Core data model

- **Coordinates** (`cell.Coord`) are a 50-bit value: 16-bit sheet, 20-bit row
  (max 1,048,576), 14-bit column (max 16,384). Columns use bijective base-26
  A1 notation; helpers also cover R1C1 translation and escaped sheet names.
- **Values** (`cell.CellValue`) are pointer-free 16-byte tagged values:
  empty, number, bool, interned string handle, error code, array/reference/
  lambda handles, entity, and omitted. Coercion, comparison, and error
  propagation follow Excel's matrix (including non-transitive equality and
  half-away-from-zero rounding).
- **Sparse storage** (`storage`) is a grid of 64×64 `Tile`s with populated
  masks, plus promoted numeric/empty vertical runs (`ColumnSegment`) for fast
  range scans. Large array/lambda payloads live in a generational object slab
  with transient and durable tiers and copy-promotion/pinning.
- **Strings** are interned through `intern`, a concurrent interner with a
  configurable byte ceiling and epoch sweeping, referenced by handles.
- **Snapshots** (`engine.Snapshot`) are immutable copy-on-write views of the
  workbook. Readers can retain snapshots while writes proceed; tiles and
  column segments are copied lazily on mutation.

## Formula pipeline

1. **Lexer & parser** (`formula`): en-US lexical rules, positioned
   `ParseError`s, Pratt precedence parser, A1/R1C1 references, whole-column/row
   and union references, structured table references, array constants, `@`
   implicit intersection, and `_xlfn.`/`_xlfn._xlws.` prefixes.
2. **Compiler**: emits compact bytecode (`OpCode`) with constant/ref/range
   pools, lazy-argument thunks, reference-producing calls, scopes and closures,
   and spill (`#`) references.
3. **VM**: stack machine with Excel coercion/error semantics, array lifting,
   lazy `IF`-family evaluation, dynamic-dependency recording for
   `INDIRECT`/`OFFSET`/`INDEX`, spill-range resolution, cancellation polling,
   and resource caps (`MaxArrayCells`, `MaxNestingDepth`, `MaxTailIterations`).
4. **Function library**: 245 built-ins registered with min/max arity and
   behavior flags (`volatile`, `memoizable`, `lazy`, reference-aware,
   array-aware). Implementations are split across `formula/builtins*.go`.
5. **LET/LAMBDA**: lexical scopes, capture-by-value closures, currying,
   optional bracket parameters with `ISOMITTED`, named/LET recursion,
   tail-call trampolining, and combinators (`MAP`, `REDUCE`, `SCAN`, `BYROW`,
   `BYCOL`, `MAKEARRAY`).

## Dynamic arrays and recalculation

- Top-level array results spill into ghost cells from an anchor with
  deterministic upper-left-first conflict resolution. Blocked anchors receive
  `#SPILL!` (and report the blocker via `SpillBlocker`/`Snapshot.SpillBlockers`);
  legacy CSE arrays keep a fixed footprint.
- Cell formulas compile to cached programs keyed by formula ID and sheet.
  Dependency state includes direct precedent/dependent edges, range
  subscriptions (spatial index), defined names, structured references,
  closure-captured cells, and dynamic dependencies discovered at runtime.
- Incremental dirty-set recalculation tracks changed inputs through a cached
  reverse precedence index; workbooks containing volatile/dynamic formulas or
  array/spill/data-table footprints fall back to full waves. Calculation modes
  are `CalcManual` (default), `CalcAuto`, and `CalcAutoExceptTables`; batches
  coalesce dirty work and expose `EngineStats.PendingDirtyCount`.
- Deterministic multi-threaded evaluation (`SetWorkers`, default GOMAXPROCS)
  processes ready dependency layers with per-worker state, sorted commit, and
  bit-for-bit determinism for a fixed seed. Optional worker pools are used with
  `CalculateContext` for cancellation and pre-wave rollback.
- Cyclic regions use Tarjan SCCs; iterative calculation converges per the
  workbook `calcPr`, and non-convergent members receive `#NUM!`.
- `NOW`/`TODAY` are frozen to one timestamp per calculation wave; volatile
  memoization is scoped per top-level cell (so `=RAND()+RAND()` differs while
  `MAP(..., LAMBDA(x, RAND()))` repeats within a cell).

## Formatting

`pkg/format` implements a four-section format parser (`positive;negative;zero;text`)
with conditions, colors, accounting padding/fill, fractions, scientific
notation, dates/times, elapsed time, CJK weekday tokens, Japanese era tokens,
arithmetic Hijri, Thai Buddhist, and locale-specific decimal/grouping
separators. Structured display metadata (`FormatMeta`, `SectionMeta`,
`DisplayResult`) is exposed through `Workbook.Display`. Compiled formats are
cached in a bounded LRU (default 256 entries).

## Editing, structure, and what-if

The engine supports structural `InsertRows`/`DeleteRows`/`InsertCols`/
`DeleteCols`/`DeleteSheet` with formula and defined-name rewriting, cross-sheet
copy/cut/paste with relative/absolute translation, `PasteSpecial`, sorted
ranges, find/replace, fill series, merged cells, hidden rows/columns and sheet
visibility, protection flags, and grouped copy-on-write undo/redo with pin
sets and redo-tail reclamation. What-if features include Brent `GoalSeek`
(`GoalSeekWithOptions`), 1D/2D `{=TABLE(...)}` data tables, and named
scenarios.

## File I/O and persistence

- **`.xlsx`** (`xlsx`) is read with a streaming worksheet tokenizer: one pass
  collects sheet metadata, shared-formula masters, dynamic-array anchors
  (`cm` + `xl/metadata.xml` `XLDAPR` records), and table parts; a second pass
  applies cells. Formula text, cached values, styles, row/column metadata,
  defined names, tables, and workbook settings are imported.
- **Fidelity on save** preserves unknown/auxiliary ZIP parts verbatim (charts,
  drawings, comments, validations, pivot parts, custom XML, etc.), content
  types, relationships, chart-sheet relationships/parts, root namespace
  attributes, and unknown workbook/worksheet elements. OOXML schema child
  ordering is enforced for workbook and worksheet XML, and preserved raw
  elements are merged into their schema slots. Blocked spills and dynamic
  `#CALC!` formulas are written as dynamic-array formulas (`cm` + single-cell
  `t="array"` ref + cached `#VALUE!`, matching Excel's own encoding) with a
  `/sheetMetadata` relationship.
- Formulas the engine cannot compile are preserved as opaque formulas with
  their cached values and original text. `_xHHHH_` escapes, `xml:space`, rich
  text runs, and table XML metadata round-trip.
- **`.calcbin`** is a versioned binary snapshot with a function-table hash and
  SHA-256 checksum for cached workbook state.

## Verification and release gates

- **Golden corpus**: 648 Excel-authored cases across 14 fixtures under
  `formula/testdata/*_golden.json`, generated from desktop Microsoft Excel via
  `tools/oracle` (`TestGoldenCorpusSize` enforces 500+).
- **Round-trip corpora**: 12 synthetic workbooks (`xlsx/testdata/corpus/`) and
  21 real-world Apache POI workbooks (`xlsx/testdata/corpus_real/`, with
  `SOURCES.json`) run two-pass round-trip idempotence. `tools/oracle/reopen.sh`
  exports the combined 33 workbooks and opens each in desktop Excel; all 33
  reopen cleanly on Excel 16.0 build 20625.
- **Fuzzing**: `FuzzFormulaEngine`, `FuzzFormulaParseEval`,
  `FuzzStreamWorksheet`, `FuzzOOXMLTextRoundTrip`, and `FuzzReadArchive`; the
  1-hour `FuzzFormulaEngine` campaign completed 31,087,949 executions with zero
  failures.
- **Benchmarks**: §12.2 latency targets are met locally at `GOMAXPROCS=8`
  (`LinearChain_100k` ~20 ms, `FanOut_100k` ~12 ms, `ColumnarSum_1M` ~1.25 ms),
  along with the production-readiness blocker benchmarks (memory, slab,
  cancellation, undo/redo, interner).
- **CI**: `gofmt`, `go vet ./...`, `go test ./...`, `go test -race ./...`.

## Production-readiness status

The v1–v5 and UX-0–UX-5 capabilities and the local hardening work are
delivered. The remaining gate items are an external Production Readiness
sign-off on the reference hardware (8-core, 16 GB) and the final release
decision for `1.5.0`; see [`VERSIONING.md`](VERSIONING.md) and
[`CHANGELOG.md`](CHANGELOG.md).
