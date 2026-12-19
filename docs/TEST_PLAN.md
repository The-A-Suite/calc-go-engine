# Test Plan + Test Cases

This document defines how `calc-go-engine` is verified and inventories the
test cases, fixtures, fuzzing, benchmarks, and release-gate evidence.

Related documents:

- [PROJECT_SPECIFICATIONS.md](PROJECT_SPECIFICATIONS.md) — requirements.
- [ARCHITECTURE_AND_STRUCTURE.md](ARCHITECTURE_AND_STRUCTURE.md) — design.
- [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) — roadmap and gates.
- [PROJECT_DOCUMENTATION.md](PROJECT_DOCUMENTATION.md) — API reference.

---

## 1. Test strategy and scope

The project is a Go library with a strict Excel-parity and file-fidelity
contract. Verification is layered:

| Layer | Tool / command | Purpose |
|---|---|---|
| Static checks | `gofmt -l .`, `go vet ./...` | Formatting, compile/lint correctness |
| Unit tests | `go test ./...` | Package-level semantics and APIs |
| Race tests | `go test -race ./...` | Concurrency/snapshot safety, deterministic workers |
| Golden parity | `TestGoldenFixtures`, `TestGoldenCorpusSize` | Excel ground-truth formula semantics (648 cases) |
| Corpus round-trip | `TestCorpusRoundTrip`, `TestRealWorldCorpusRoundTrip` | Two-pass `.xlsx` round-trip idempotence (12 + 21 files) |
| Excel reopen | `tools/oracle/reopen.sh` | Desktop Excel opens exported workbooks without repair (33/33) |
| Optional LibreOffice reopen | `CALC_XLSX_CORPUS_REOPEN=1 go test ./xlsx` | Headless LibreOffice conversion smoke check |
| Fuzzing | `go test -fuzz=...` | Parser/VM/VM-engine/stream/OOXML/archive robustness |
| Benchmarks | `go test -bench=... -run '^$'` | §12.2 latency/throughput, memory/GC, blocker baselines |
| Benchmark sign-off | `go run ./tools/benchsignoff` | Pinned `GOMAXPROCS`, multi-trial stats, hardware/governor/thermal context, target checks |
| CI | GitHub Actions | Runs gofmt/vet/test/race on Linux with Go from `go.mod` |

Coverage scope includes all public packages: `cell`, `engine`, `formula`,
`intern`, `pkg/format`, `storage`, `xlsx`, plus internal helpers and tooling.

---

## 2. Oracle and golden-fixture strategy

### 2.1 Primary oracle: desktop Microsoft Excel

Only Excel can validate bug-for-bug quirks (1900 phantom leap day, midpoint
bisection on unsorted lookups, `DATEDIF`, non-transitive equality, floating
point rounding). Excel is the authority.

- **Environment:** Windows VM with licensed desktop Excel, driven through
  WinApps/FreeRDP RemoteApp from Linux and PowerShell COM
  (`Excel.Application`, `Formula2`, `CalculateFullRebuild`, `.Value2`/`.Text`).
- **Implementation:** `tools/oracle/` (`main.go`, `oracle.ps1`, `run.sh`).
  `oracle emit` builds a manifest; `oracle merge` writes Excel values and
  provenance metadata back to `formula/testdata/*_golden.json`.
- **Current fixture provenance:** `source: desktop-vm`, Excel `16.0 (build
  20625)`, locale `en-US`, date system `1900`.
- **CI independence:** checked-in JSON fixtures are consumed by Go tests on
  Linux; CI never needs Excel, Windows, or a license.

### 2.2 Secondary oracle: LibreOffice Calc

Headless LibreOffice (`soffice --convert-to`) is used only for gross
differential smoke checks and file reopen checks. It is never the authority;
Excel wins on disagreements, and known LibreOffice divergences are excluded
from fixtures.

### 2.3 Tertiary corpora (breadth + fidelity)

Checked-in `.xlsx` corpora under `xlsx/testdata/`:

- `corpus/`: 12 synthetic workbooks (values, formulas, styles/formatting,
  merges/layout, cross-sheet refs/defined names, rich text/hyperlinks, dates,
  errors, large grid, Unicode/whitespace, tables, data validation).
- `corpus_real/`: 21 Apache POI workbooks (Apache-2.0, provenance in
  `SOURCES.json`) covering charts/chart sheets, drawings, pivots, tables,
  comments, data validations, conditional formatting, shared formulas,
  hyperlinks, Unicode sheet names, newline formulas, dates, dynamic arrays,
  and formula-evaluation matrices. Files that desktop Excel cannot open at all
  (for example historical `123233_charts.xlsx`) are excluded.

Both corpora run two-pass round-trip idempotence tests; the combined 33
workbooks are exported and opened in desktop Excel by `tools/oracle/reopen.sh`.

### 2.4 Hand-authored tests

High-risk cases (production readiness blockers, spill ordering, structural
rewrites, locale/calendar formatting, slab generations, concurrency) are
covered by named Go tests in addition to golden fixtures.

### 2.5 Tolerance policy

- **Bit-exact:** integers, booleans, strings, dates, error codes, spill
  boundaries, structural/document equality.
- **`1e-12` relative:** floating-point and transcendental functions
  (`NORM.DIST`, `STDEV.S`, `PERCENTILE`, etc.).
- **`1e-7`:** iterative financial solvers (`IRR`, `XIRR`, `RATE`,
  `GoalSeek`) plus exact discrete index parity for bisection fallthrough.

Fixture JSON records expectation kind (`number`/`text`/`bool`/`error`) and
optional per-case tolerance; fixtures record `meta.source`, `excelVersion`,
`generated`, `locale`, and `dateSystem`.

---

## 3. Golden corpus

Fourteen fixtures under `formula/testdata/` total **648 cases**; a fixture file
may define a `layout` of input cells used by formulas.

| Fixture | Cases | Focus |
|---|---:|---|
| `stats_golden.json` | 21 | Statistics and criteria functions |
| `datetime_golden.json` | 28 | Dates, times, workday/networkdays, DATEDIF, TEXT |
| `v2_golden.json` | 23 | Math, information, text, SUBTOTAL, SUMPRODUCT |
| `financial_golden.json` | 13 | PMT/FV/PV/NPER/RATE/NPV/IRR/IPMT/PPMT |
| `lookup_golden.json` | 12 | HLOOKUP/VLOOKUP/INDEX/MATCH/OFFSET/INDIRECT/ADDRESS |
| `extended_golden.json` | 69 | Distributions, depreciation, extended v2, Tier 1 helpers |
| `math_golden.json` | 134 | Rounding, log/exp, combinatorics, trig/hyperbolic |
| `stats_extra_golden.json` | 70 | Descriptive stats, ranking, percentiles, regression |
| `criteria_golden.json` | 33 | COUNTIF/SUMIF/AVERAGEIF/MAXIFS/MINIFS/wildcards |
| `text_golden.json` | 65 | Text extraction, search, join, TEXT format classes |
| `date_extra_golden.json` | 51 | Date/time arithmetic, DATEDIF, YEARFRAC, workdays |
| `lookup_extra_golden.json` | 43 | LOOKUP, MATCH modes, INDEX, ADDRESS, INDIRECT, OFFSET |
| `financial_extra_golden.json` | 34 | Financial functions, MIRR/XNPV/XIRR, depreciation |
| `info_logical_golden.json` | 52 | IF/IFS/SWITCH, IS* predicates, TYPE, ERROR.TYPE |
| **Total** | **648** | Gated at ≥500 by `TestGoldenCorpusSize` |

Example fixture shape:

```json
{
  "meta": {
    "source": "desktop-vm",
    "role": "ground truth (Microsoft Excel desktop via Windows VM, ADR-0007)",
    "excelVersion": "16.0 (build 20625)",
    "generated": "2026-12-18",
    "locale": "en-US",
    "dateSystem": "1900"
  },
  "layout": [
    {"coord": "F1", "kind": "number", "number": 1},
    {"coord": "H1", "kind": "text", "text": "alpha"}
  ],
  "cases": [
    {"id": "pmt", "formula": "=PMT(0.08/12,10,10000)", "kind": "number", "number": -1037.03208935915}
  ]
}
```

`TestGoldenFixtures` discovers every `testdata/*_golden.json` automatically.
Cases outside the Excel corpus (environment-dependent or unsupported) remain
covered by hand tests (for example `INFO("system")`, `XLOOKUP`/`XMATCH`,
`NETWORKDAYS.INTL`/`WORKDAY.INTL`, `DAYS`, text-shaping family).

---

## 4. Test-category matrix and key cases

### 4.1 Core value/coercion/date cases

| Area | Key test cases / assertions |
|---|---|
| Coordinate packing/bounds | `TestCoordRoundTrip`, `TestCoordBounds`, `TestSheetBounds` |
| A1/column math | `TestColumnName`, `TestColumnIndex`, `TestParseA1` |
| Value layout/invariants | `TestCellValueSize` (16 bytes), `TestConstructorsValidate`, `TestNewNumberNormalizesNonFinite`, `TestAssertStoredRejectsOmitted`, `TestValidateRejectsDirtyEmpty` |
| Coercion/equality | `TestToNumberMatrix`, `TestEqualityQuirks` (non-transitive `Empty==0`/`Empty==""`/`Empty==FALSE` vs `0==""` false), `TestEqualPropagatesError`, `TestCompareTypeOrder`, `TestArithmetic`, `TestNegateAndPercent`, `TestConcat` |
| Date serials | `TestDateToSerial`, `TestSerialToDate`, `TestDateSerialRoundTrip`, `TestDate1904System`, `TestDateTwoDigitYearWindow` |
| General/negative zero | `TestFormatGeneral`, `TestGeneralFormatNegativeZero` |

### 4.2 Formula language / parser / VM cases

| Area | Key test cases |
|---|---|
| Precedence/operators | `TestArithmeticPrecedence` (`-2^2`, `2^3^2`, unary chains), `TestCompileErrors` |
| Errors/empty refs | `TestErrorPropagation`, `TestEmptyRefArithmetic` |
| Array constants/lifting | `TestArrayConstantsAndLifting`, `TestArrayIFAndErrorLifting`, `TestArrayConstantParseErrors`, `TestArrayAwareAggregatesAndFunctions` |
| Lazy functions | `TestLazyIF`, `TestIFERRORAndIFNA`, `TestIFSChooseSwitch` |
| LET/LAMBDA/combinators | `TestLetAndLambda`, `TestCombinators`, `TestReduceLargeSequence`, `TestDefinedNameLambdaRecursion`, `TestNestedArrayAndLambdaRejectedAtCommit` |
| Spill refs/dynamic arrays | `TestDynamicArraySpillAndSpillRef`, `TestSpillRefOnArrayExpressions`, `TestSpillRefOnFootprintRange`, `TestSpillRefOnScalarIsRefError`, `TestImplicitIntersectionOnSpillRef` |
| Tables/structured refs | `TestStructuredReferences`, `TestStructuredReferenceParseErrors`, `TestStructuredReferenceNode` |
| Names/cross-sheet | `TestDefinedNameConstantAndRange`, `TestDefinedNameComposition`, `TestDefinedNameScopes`, `TestDefinedNameCycleAndMissing`, `TestCrossSheetReferences`, `TestSameFormulaTextOnDifferentSheets` |
| Rewriting/compat | `TestRewriteInsertRows`, `TestRewriteDeleteRowsAndCols`, `TestRewriteDeleteSheet`, `TestRewriteMoveCrossSheet`, `TestRestoreFuturePrefixes`, `TestShiftFormula`, `TestImplicitIntersection` |
| Localization/R1C1 | `TestTranslateLocalized`, `TestLocalizedRoundTrip`, `TestToR1C1`, `TestFromR1C1`, `TestR1C1RoundTrip` |
| Function families | `TestTextFunctions`, `TestLogicalFunctions`, `TestInfoFunctions`, `TestMathFunctions`, `TestFinancialCore`, `TestProbabilityDistributions`, `TestDepreciationFunctions`, `TestVLookup`, `TestXLookup`, `TestIndex`, `TestMatch` |
| Whole refs/unions/CELL | `TestUX3WholeColumnRowEvaluation`, `TestUX3AreasUnionReferences`, `TestUX3IndirectWholeReferences`, `TestUX3CellFilename`, `TestUX3ParseErrors`, `TestUX3LocalizedErrorsAndAliases` |

### 4.3 Dependency graph, recalculation, concurrency

| Area | Key test cases |
|---|---|
| Chains/ranges/cycles | `TestFormulaDependencyChain`, `TestRangeDependency`, `TestCycleBecomesZeroAndDownstreamEvaluates`, `TestSelfReferenceCycle` |
| Patches/snapshots | `TestPatchReportsChangesThenStabilizes`, `TestSnapshotIsolation`, `TestSnapshotConcurrentRead`, `TestEngineStatsAndPatchMetadata` |
| Dynamic deps/clock | `TestDynamicDependencies`, `TestDynamicDependencyCycleZeroed`, `TestWaveClockFrozen`, `TestDynamicDepRecording` |
| Deterministic PRNG | `TestRandomDeterminismAndEpoch`, `TestRandomStableAcrossDynamicPasses`, `TestRandAndRandBetween` |
| Incremental recalc | `TestIncrementalDirtyClosureMatchesColdRecalc`, `TestIncrementalDefinedNameAndFormulaRewire`, `TestVolatileAndDynamicFormulasIncremental`, `TestDynamicArraySpillInvalidation`, `TestCalcModesManualAutoAndBatch`, `TestIncrementalVolatileAndDynamicDeps`, `TestIncrementalSpillGrowthExpandsReaders`, `TestIncrementalDataTableMarginAndReader`, `TestIncrementalCSEFootprintAndDataTableBodyEdits`, `TestIncrementalBlockedSpillNewBlocker` |
| Iterative cycles | `TestIterativeConvergentCycle`, `TestIterativeNonConvergenceSetsAllMembersNum`, `TestIterativeSettings` |
| Cancellation | `TestCancellationRollsBackWave`, `TestPreCanceledContextReturnsError`, `TestCancellationDuringArrayGeneration` |
| MTC determinism/stats | `TestWorkerDeterminism`, `TestWorkStealingStatsAndDeterminism`, `TestStatsPlumbingForSequentialWave` |
| Closure deps | `TestClosureCaptureDependencyOrdering` |

### 4.4 Dynamic arrays, slabs, segments

| Area | Key test cases |
|---|---|
| Spill lifecycle/ghosts | `TestDynamicArraySpillAndSpillRef`, `TestSpillBlockedAnchor`, `TestSpillBlockedByFormulaCell`, `TestSpillGhostWriteProtection`, `TestSpillDependencyOrdering`, `TestSpillPatchIncludesGhosts`, `TestArrayCriteriaSpill`, `TestCSEArrayFormula` |
| Spill + CSE fixes | `TestUndoOverlappingArrayKeepsOtherFormula`, `TestRedoFormulaAfterStructuralUndoRestoresProgram`, `TestSetArrayFormulaInvalidFormulaPreservesFootprint`, `TestSpillBlockerWithCSEArrayIsOrderIndependent`, `TestSpillCleanupPreservesCSEArrayFootprint` |
| Slabs | `TestSlabAllocGetFree`, `TestSlabReuseBumpsGeneration`, `TestSlabStaleHandlePanics`, `TestSlabDoubleFreePanics`, `TestTransientSlabAllocResetStale`, `TestDurableSlabAllocSetFree`, `TestCopyPromoteHandleSharedGraph`, `TestCopyPromoteHandleCyclicGraph`, `TestCopyPromoteCyclicLambdaClosure`, `TestVMTransientSlabResetPerRun`, `TestDurableSlabSpillPinsAndReclamation` |
| Column segments | `TestColumnSegmentPromotionAndVectorizedStats`, `TestColumnSegmentDemotionAndSpillBlocking`, `TestColumnSegmentStructuralEditsAndUndo`, `TestColumnSegmentColumnAndSheetReindex`, `TestColumnSegmentSnapshotCoWAndUndo`, `TestRangeViewForEachBlockAndSegOffsetInvariant` |

### 4.5 Editing, structure, undo, what-if

| Area | Key test cases |
|---|---|
| Structural edits | `TestInsertDeleteRows`, `TestInsertDeleteColsAndMeta`, `TestDeleteWholeRangeBecomesRef`, `TestSpillReshapesWithStructuralEdit`, `TestDeleteSheetRewritesAndUndo`, `TestUndoDeleteSheetRestoresSpill`, `TestDeleteFirstSheetRemapsIDs` |
| Copy/move/paste/fill | `TestCopyRangeTranslationAndGhostGuard`, `TestMoveRangeRewritesPrecedents`, `TestCrossSheetMoveRange`, `TestPasteSpecialOptions`, `TestFillSeriesModes` |
| Sort/find/clear | `TestSortRangeValuesFormulasAndUndo`, `TestSortBlankLastAndRejectsMerge`, `TestFindReplaceValuesFormulasAndRollback`, `TestClearContentsAndFormats` |
| Undo/redo | `TestUndoRedoHistory`, `TestUndoRedoSpillFootprint`, `TestUndoDisabled`, `TestUndoGroupsAndDepthLimit` |
| Merges/visibility/protection | `TestMergedCellWriteSemantics`, `TestHiddenRowsSubtotalAggregateAndVisibility`, `TestProtectionSemanticsAndCalcBin`, `TestProtectionPasswordHashes`, `TestProtectionPasswordHashXMLRoundTrip`, `TestModernProtectionHashXMLRoundTrip`, `TestProtectionOptionsAndWorkbookLocksRoundTrip`, `TestVisibilityHiddenRowsColsProtectionRoundTrip` |
| What-if/display | `TestGoalSeekConvergesAndRollsBack`, `TestUX4GoalSeekOptions`, `TestUX4DataTableColumnAndRow`, `TestUX4DataTableTwoDimensional`, `TestUX4DataTableCalcAutoExceptTables`, `TestDataTableXMLRoundTrip`, `TestDataTableXMLOneDimensionalRoundTrip`, `TestUX4Scenarios`, `TestScenariosCalcBinRoundTrip`, `TestScenarioXMLRoundTrip`, `TestUX4DisplayAPI` |

### 4.6 Formatting

| Area | Key test cases |
|---|---|
| General/number/date/text | `TestGeneral`, `TestNumber`, `TestNumberErrors`, `TestNumberWidth`, `TestDate`, `TestDateErrors`, `TestDate1904System`, `TestDateLocale`, `TestText`, `TestIsDatePattern` |
| Locale/calendars | `TestLocaleTablesAndDefaults`, `TestCJKTagsAndWeekdayTokens`, `TestJapaneseEraFormatting`, `TestUX4HijriThaiAndJapaneseCalendars`, `TestUX4TextCalendarSystems`, `TestTextLocaleTagsAndCalendarErrors` |
| Metadata/cache/precision | `TestUX4DisplayMetadataAndCompiledCache`, `TestRoundToFormat` |

### 4.7 File I/O, fidelity, corpora

| Area | Key test cases |
|---|---|
| Basic round-trip | `TestRoundTrip`, `TestSaveOpen`, `TestMarshalContainsRequiredParts`, `TestDefinedNamesRoundTrip`, `TestStylesAndNumberFormatsRoundTrip`, `TestSheetLayoutRoundTrip`, `TestDate1904RoundTrip`, `TestReadSharedStringsAndFallback`, `TestSharedFormulas`, `TestTablesRoundTrip`, `TestReadTableParts` |
| Dynamic arrays | `TestRoundTripDynamicArraySpill`, `TestRoundTripBlockedSpillAndCalcError` |
| UX fidelity | `TestPackagePassthroughAndOOXMLText`, `TestFuturePrefixRestoreAndControlChars`, `TestSharedFormulaSurvivesStructuralEdit`, `TestUnsupportedFormulaPreservedRoundTrip`, `TestRichTextStringsRoundTrip`, `TestTableXMLPreservedAndPatched`, `TestPrecisionAsDisplayedCalcPrRoundTrip` |
| Streaming/compression | `TestUX5StreamingLargeWorksheet`, `TestUX5SharedFormulaWriteCompression`, `TestUX5ShortFormulasNotShared`, `TestUX5OOXMLTextRoundTripEdge`, `TestUX5StreamingMalformedXML` |
| Corpus round-trip | `TestCorpusRoundTrip` (12), `TestRealWorldCorpusRoundTrip` (21, requires ≥10) |
| Desktop Excel reopen | `tools/oracle/reopen.sh`: writes round-tripped 33 workbooks to `.oracle-tmp/exported`, opens each in Excel via `reopen.ps1`, and validates results; **33/33 clean** on Excel 16.0 build 20625 |
| LibreOffice reopen | `TestCorpusLibreOfficeReopen` (opt-in `CALC_XLSX_CORPUS_REOPEN=1`) |

### 4.8 CalcBin/persistence

`TestCalcBinRoundTrip`, `TestCalcBinOpaqueAndRichRoundTrip`,
`TestCalcBinPrecisionRoundTrip`, `TestIterativeSettingsRoundTrip`.

### 4.9 Serialization-friendly viewport/patch cases

| Area | Key test cases / assertions |
|---|---|
| Patch projection | `TestEncodePatchJSON`: `EncodePatch` resolves number/bool/string/error values, old→new patch values, refs/coords, metadata parity, JSON has no `Handle` field, workbook/snapshot projections match |
| Viewport projection | `TestViewportCells`: sparse row-major cells (non-empty or styled), General and `0.00` format display, bool/error/string/number rendering, workbook/snapshot parity, invalid sheet/inverted/out-of-bounds range errors, JSON contains display/ref and no handles |

### 4.10 Columnar analytics cases

| Area | Key test cases / assertions |
|---|---|
| Columns/builders | `TestBuildersAndColumnAccess`: builders, nulls, empty/all-null columns, typed accessors, out-of-range behavior |
| Tables/ops | `TestTableValidationSelectFilterTakeSort`: validation, Select, Filter, Take (duplicates/error), stable SortBy asc/desc with nulls last, string sorting |
| Aggregates | `TestColumnAggregates`: Sum/Min/Max/Mean/Count with nulls, empty/non-numeric behavior |
| Grouping | `TestGroupBy`: multi-aggregate grouping, first-seen order, default output names, global aggregation, empty table, null group key preservation, error cases |
| Engine bridge | `TestSnapshotColumnarTable`, `TestSnapshotColumnarTableFromTable`: range type inference (number/bool/string/mixed/error/null), default headers, validation errors, Excel table data rows (header/totals excluded, case-insensitive name, table name preserved) |

### 4.11 Gap-closure and follow-up cases (transpose, dataTable, scenarios, protection, pivots, incremental)

| Area | Key test cases / assertions |
|---|---|
| Formula transpose | `TestTransposeFormula`: relative offsets swapped across axes, range orientation, absolute refs fixed, whole-column ↔ whole-row conversion, sheet qualifiers preserved; `TestPasteSpecialOptions`: transposed formula rewrite and recalculation |
| OOXML data tables | `TestDataTableXMLRoundTrip`, `TestDataTableXMLOneDimensionalRoundTrip`: `<f t="dataTable">` with `ref`/`dt2D`/`dtr`/`r1`/`r2` on the body top-left cell, corner formula, cached values, reload metadata and recalculation |
| Scenario persistence | `TestScenariosCalcBinRoundTrip`, `TestScenarioXMLRoundTrip`: `.calcbin` and `<scenarios>`/`<scenario>`/`<inputCells>` round-trip including number/string/bool values, `comment`/`user`/`locked`/`hidden`, schema ordering |
| Protection hashes/options | `TestProtectionPasswordHashes`, `TestProtectionPasswordHashXMLRoundTrip`, `TestModernProtectionHashXMLRoundTrip`: legacy 16-bit and SHA-512 salted/spun hash verification, sheet/workbook hash APIs, `.xlsx` and `.calcbin` round-trip; `TestProtectionOptionsAndWorkbookLocksRoundTrip`: per-permission `SheetProtectionOptions` defaults/round-trip and `lockStructure`/`lockWindows`/`lockRevision` |
| Pivots / `GETPIVOTDATA` | `TestGetPivotDataWorkbook`: pivot name and anchor lookup, field/item filters, aggregations, error cases, `.calcbin` round-trip; `TestPivotTableSampleLoadsModels`: OOXML pivot cache/definition loading from `ExcelPivotTableSample.xlsx` |
| Incremental dynamic/volatile | `TestIncrementalVolatileAndDynamicDeps`: volatile and dynamic formulas recompute only their dirty closure; `TestIncrementalSpillGrowthExpandsReaders`: spill growth retries with expanded readers; `TestIncrementalDataTableMarginAndReader`: margin edits dirty corner/body/readers; `TestIncrementalCSEFootprintAndDataTableBodyEdits`: edits inside CSE footprints and data-table bodies dirty their owners and are overwritten on the next wave; `TestIncrementalBlockedSpillNewBlocker`: a new earlier blocker updates a `#SPILL!` anchor's blocker incrementally; fuzz parity seeds cover overlapping footprints/SCCs |

---

## 5. Production-readiness blocker test coverage

| Blocker | Covering tests / evidence |
|---|---|
| Dynamic deps (`INDEX`/`OFFSET`/`INDIRECT`) dirty dependents | `TestDynamicDependencies`, `TestDynamicDepRecording`, `TestUX3IndirectWholeReferences`, `TestIncrementalVolatileAndDynamicDeps` |
| Volatile memo per top-level cell; `NOW()` per wave | `TestWaveClockFrozen`, `TestRandomStableAcrossDynamicPasses`, `TestClockFunctions` |
| `INDEX` zero index/sub-array semantics | `TestIndex`, golden `lookup*` fixtures, Excel-oracle parity (`POWER(0,0)`/`INDEX`) |
| `SUMPRODUCT`/`MMULT` dimension errors | `TestArrayAwareAggregatesAndFunctions`, `TestMoreAggregates` |
| Lookup bisection parity | `TestVLookup`, `TestXLookup`, `TestLookupHashCache`, `TestLookupCacheFallsBackForErrorsAndEmpty` |
| Non-transitive equality | `TestEqualityQuirks`, `TestEqualPropagatesError` |
| Round half-away + snapping; negative zero | `TestRoundSnapping`, `TestRoundDirected`, `TestGeneralFormatNegativeZero` |
| Interner ceiling/epoch sweep | `TestInternerCeilingErrors`, `TestInternerCeilingEpochAndSweep`, `TestInternerCeilingReturnsNumError`, `TestInternerEpochSweep`, `TestInternerSweepPinsSnapshots` |
| `TEXT()` parity | `TestTextFunction`, `TestText`, golden `text*`/`datetime*` cases |
| Spill ghost consistency / `#SPILL!` ghosts | `TestDynamicArraySpillAndSpillRef`, `TestSpillBlockedAnchor`, `TestSpillBlockedByFormulaCell`, `TestSpillGhostWriteProtection`, `TestSpillBlockerWithCSEArrayIsOrderIndependent` |
| Closure capture dirtying | `TestClosureCaptureDependencyOrdering` |
| `PrecisionAsDisplayed` consistency | `TestPrecisionAsDisplayedRounding`, `TestPrecisionAsDisplayedCalcPrRoundTrip`, `TestCalcBinPrecisionRoundTrip` |
| Lambda recursion/LET parity | `TestLetAndLambda`, `TestDefinedNameLambdaRecursion` |
| `REDUCE`/`SCAN` omitted initial values; combinators | `TestCombinators`, `TestReduceLargeSequence` |
| Array/tail/nesting caps | `TestSequenceAndShaping`, `TestArrayShapingFunctions`, `TestNestedArrayAndLambdaRejectedAtCommit`, `TestReduceLargeSequence` |
| Slab generation safety | `TestSlabStaleHandlePanics`, `TestSlabDoubleFreePanics`, `TestSlabReuseBumpsGeneration`, `TestCopyPromoteHandleCyclicGraph` |
| Cancellation snapshot consistency | `TestCancellationRollsBackWave`, `TestPreCanceledContextReturnsError`, `TestCancellationDuringArrayGeneration` |
| MTC deterministic patches | `TestWorkerDeterminism`, `TestWorkStealingStatsAndDeterminism`, `FuzzFormulaEngine` |
| Iterative SCC `#NUM!` all members | `TestIterativeNonConvergenceSetsAllMembersNum`, `TestIterativeConvergentCycle` |
| 1M cells heap/GC | `BenchmarkMemory_1M`, `BenchmarkColumnarSum_1M` |
| Real-world `.xlsx` ZIP parts/fidelity | `TestRealWorldCorpusRoundTrip`, `TestPackagePassthroughAndOOXMLText`, `TestRoundTripBlockedSpillAndCalcError`, desktop Excel reopen (33/33) |
| Shared formulas survive structural edits | `TestSharedFormulaSurvivesStructuralEdit`, `TestSharedFormulas`, `TestUX5SharedFormulaWriteCompression` |
| 1904 dates / `_xlfn.` / `_xHHHH_` / `xml:space` | `TestDate1904RoundTrip`, `TestFuturePrefixRestoreAndControlChars`, `TestPackagePassthroughAndOOXMLText`, `TestUX5OOXMLTextRoundTripEdge` |
| Unknown ZIP parts/`extLst` passthrough | `TestPackagePassthroughAndOOXMLText`, `TestUnsupportedFormulaPreservedRoundTrip` |
| Undo sheet delete/redo pins/truncation | `TestUndoDeleteSheetRestoresSpill`, `TestDeleteSheetRewritesAndUndo`, `TestDurableSlabSpillPinsAndReclamation`, `TestUndoOverlappingArrayKeepsOtherFormula` |
| `FORMULATEXT` rewritten formulas | `TestUX3WholeRefStructuralRewrite`, `TestFormulaTextAndClear`, `TestRewrite*` |
| Resource limits/OOM/hang | `TestNestedArrayAndLambdaRejectedAtCommit`, `TestReduceLargeSequence`, `TestPreCanceledContextReturnsError`, fuzz campaigns |

---

## 6. Fuzzing

| Target | Package | Primary risks exercised |
|---|---|---|
| `FuzzFormulaEngine` | `engine` | Random formula/edit/spill/undo/redo sequences on 1-worker and 8-worker workbooks; outcome/state equality; fixed-seed RNG/clock reproducibility; incremental-vs-cold parity |
| `FuzzFormulaParseEval` | `formula` | Parser/compiler/VM robustness, malformed formulas, recursion/limits |
| `FuzzStreamWorksheet` | `xlsx` | Streaming worksheet XML decoder |
| `FuzzOOXMLTextRoundTrip` | `xlsx` | `_xHHHH_`/`xml:space` encode/decode round-trip |
| `FuzzReadArchive` | `xlsx` | Malformed ZIP/XML archives |

Campaign gate: `go test -fuzz=FuzzFormulaEngine -fuzztime=1h` with zero panics
and zero invariant violations. Latest recorded campaign: **31,087,949
executions**, zero failures.

---

## 7. Benchmarks and performance tests

| Benchmark | Package | Target / baseline |
|---|---|---|
| `BenchmarkLinearChain_100k` | `engine` | < 25 ms on the 6-core/14 GB gate (`GOMAXPROCS=6`); historical 8-core/16 GB measurement ~20.2 ms |
| `BenchmarkFanOut_100k` | `engine` | < 20 ms; measured ~11.8 ms |
| `BenchmarkColumnarSum_1M` | `engine` | < 5 ms; measured ~1.25 ms |
| `BenchmarkVLookupTable_50k` | `formula` | < 25 ms; measured ~1.7 µs/query baseline |
| `BenchmarkDynamicArraySpill_10k` | `engine` | < 15 ms; measured ~9.4 ms |
| `BenchmarkMemory_1M` | `engine` | < 45 MB heap, < 1 ms GC pause; measured ~18.03 MB / 0.02 ms |
| `BenchmarkCancellationLatency` | `engine` | < 500 µs; measured ~11–43 µs |
| `BenchmarkUndoRedoStackTruncation` | `engine` | Reclaim pins on redo truncation (~264 KB growth over 10k cycles) |
| `BenchmarkInternerGrowth` | `engine` | ~80 KB under 128 KB ceiling across 1M edits |
| `BenchmarkCellValueAlloc` | `cell` | Allocation baseline; pointer-free value |
| `BenchmarkTileGet` | `storage` | Tile access baseline |
| `BenchmarkObjSlabAlloc` | `storage` | Slab allocation baseline |

Reference note: historical local results were measured on an 8-core/16-thread
Ryzen 7 7730U (15 W class) at `GOMAXPROCS=8`; the Prod-ready release gate is
defined for 6-core/14 GB reference hardware at `GOMAXPROCS=6`. Formal
production sign-off should record that reference hardware, pin
`GOMAXPROCS=6`, and capture power/thermal conditions.
The harness has already shown environment sensitivity: in `powersave` governor
at ~68–70 °C, `BenchmarkLinearChain_100k` measured ~36–39 ms (failing the
25 ms worst-trial check) while other targets still passed. Run formal sign-off
in a performance power profile or on the reference desktop hardware;
`tools/benchsignoff` deliberately runs packages with `-p 1` to avoid
cross-package benchmark contention.

Repeatable sign-off harness:

```bash
go run ./tools/benchsignoff                         # all benchmarks, 5 trials, GOMAXPROCS=6
go run ./tools/benchsignoff -count 3 -benchtime 1s  # explicit trial count/time
go run ./tools/benchsignoff -json -out report.json  # machine-readable output
go run ./tools/benchsignoff -bench BenchmarkLinearChain_100k
```

The harness parses `ns/op`, allocation metrics, and custom metrics
(`live-MB/1M`, `gc-pause-ms`, `cancel-ns/op`, `heap-growth-bytes`,
`interned-bytes`), computes min/median/mean/max across trials, fails when any
trial exceeds its target (worst-trial check), and records Go version, OS/arch,
CPU model, memory, cpufreq governor, and thermal-zone temperature when
available. Self-tests cover output parsing, statistics, target failures, and
missing benchmarks.

---

## 8. Running tests

```bash
# Static and unit gates
gofmt -l .
go vet ./...
go test ./...
go test -race ./...

# Focused
go test ./xlsx -run 'TestCorpus|TestRealWorld|TestRoundTrip'
go test ./formula -run 'TestGolden'

# Optional LibreOffice reopen
CALC_XLSX_CORPUS_REOPEN=1 go test ./xlsx -run TestCorpusLibreOfficeReopen

# Excel oracle / reopen (requires WinApps + desktop Excel)
./tools/oracle/run.sh
./tools/oracle/reopen.sh

# Fuzzing
go test ./formula -fuzz=FuzzFormulaParseEval -fuzztime=30s
go test ./engine -fuzz=FuzzFormulaEngine -fuzztime=5m
go test ./xlsx -fuzz=FuzzStreamWorksheet -fuzztime=30s
go test ./xlsx -fuzz=FuzzOOXMLTextRoundTrip -fuzztime=30s
go test ./xlsx -fuzz=FuzzReadArchive -fuzztime=30s

# Benchmarks
go test ./engine ./formula ./cell ./storage -run '^$' -bench . -benchmem
```

CI runs on every push/PR with `go-version-file: go.mod`:
gofmt check, `go vet ./...`, `go test ./...`, `go test -race ./...`. CI does
not require Excel, LibreOffice, Windows, or a license.

---

## 9. Test inventory (current)

368 `Test*` functions, 5 `Fuzz*` targets, and 12 `Benchmark*` functions across
102 `_test.go` files:

- `cell/bench_test.go`: `BenchmarkCellValueAlloc`
- `cell/coerce_test.go`: `TestToNumberMatrix`, `TestEqualityQuirks`, `TestEqualPropagatesError`, `TestCompareTypeOrder`, `TestArithmetic`, `TestNegateAndPercent`, `TestConcat`, `TestFormatGeneral`
- `cell/coord_test.go`: `TestCoordRoundTrip`, `TestCoordBounds`, `TestColumnName`, `TestColumnIndex`, `TestParseA1`, `TestGeneralFormatNegativeZero`
- `cell/date_test.go`: `TestDateToSerial`, `TestDateTwoDigitYearWindow`, `TestSerialToDate`, `TestDateSerialRoundTrip`, `TestDate1904System`
- `cell/value_test.go`: `TestCellValueSize`, `TestConstructorsValidate`, `TestNewNumberNormalizesNonFinite`, `TestAssertStoredRejectsOmitted`, `TestValidateRejectsDirtyEmpty`
- `columnar/columnar_test.go`: `TestBuildersAndColumnAccess`, `TestTableValidationSelectFilterTakeSort`, `TestColumnAggregates`, `TestGroupBy`
- `engine/arrays_test.go`: `TestArrayFormulasInWorkbook`
- `engine/columnar_test.go`: `TestSnapshotColumnarTable`, `TestSnapshotColumnarTableFromTable`
- `engine/dynamic_test.go`: `TestDynamicDependencies`, `TestDynamicDependencyCycleZeroed`, `TestWaveClockFrozen`
- `engine/engine_test.go`: `TestValueRoundTripAcrossTiles`, `TestFormulaDependencyChain`, `TestRangeDependency`, `TestCycleBecomesZeroAndDownstreamEvaluates`, `TestSelfReferenceCycle`, `TestPatchReportsChangesThenStabilizes`, `TestSnapshotIsolation`, `TestFormulaTextAndClear`, `TestSetFormulaRejectsBadInput`, `TestInputLocale`, `TestSheetBounds`, `TestSnapshotConcurrentRead`, `TestLazyFunctionsInWorkbook`, `TestCriteriaAndLookupInWorkbook`, `TestDateFunctionsInWorkbook`, `TestClockInjectionInWorkbook`, `TestReferenceFunctionsInWorkbook`
- `engine/fuzz_test.go`: `FuzzFormulaEngine`
- `engine/incremental_dynamic_test.go`: `TestIncrementalVolatileAndDynamicDeps`, `TestIncrementalSpillGrowthExpandsReaders`, `TestIncrementalDataTableMarginAndReader`, `TestIncrementalCSEFootprintAndDataTableBodyEdits`, `TestIncrementalBlockedSpillNewBlocker`
- `engine/interner_test.go`: `TestInternerEpochSweep`, `TestInternerSweepPinsSnapshots`, `TestInternerCeilingReturnsNumError`
- `engine/locale_test.go`: `TestLocalizedFormulaInput`
- `engine/meta_test.go`: `TestMetaFunctionsInWorkbook`
- `engine/names_test.go`: `TestDefinedNameConstantAndRange`, `TestDefinedNameComposition`, `TestDefinedNameScopes`, `TestDefinedNameCycleAndMissing`, `TestDefinedNameDependencyOrder`, `TestCrossSheetReferences`, `TestDefinedNameWithSheetReference`, `TestSameFormulaTextOnDifferentSheets`, `TestNameAPI`
- `engine/pivot_test.go`: `TestGetPivotDataWorkbook`
- `engine/protection_test.go`: `TestProtectionPasswordHashes`
- `engine/prod_bench_test.go`: `BenchmarkCancellationLatency`, `BenchmarkMemory_1M`, `BenchmarkUndoRedoStackTruncation`, `BenchmarkInternerGrowth`
- `engine/random_test.go`: `TestRandomDeterminismAndEpoch`, `TestRandomStableAcrossDynamicPasses`
- `engine/scenario_persist_test.go`: `TestScenariosCalcBinRoundTrip`
- `engine/serialize_test.go`: `TestEncodePatchJSON`, `TestViewportCells`
- `engine/sheetmeta_test.go`: `TestSheetMetaAPI`
- `engine/spills_test.go`: `TestDynamicArraySpillAndSpillRef`, `TestSpillBlockedAnchor`, `TestSpillGhostWriteProtection`, `TestSpillDependencyOrdering`, `TestSpillBlockedByFormulaCell`, `TestNestedArrayAndLambdaRejectedAtCommit`, `TestDefinedNameLambdaRecursion`, `TestSpillPatchIncludesGhosts`, `TestArrayCriteriaSpill`, `TestCSEArrayFormula`, `TestSpillRefOnFootprintRange`, `TestSpillRefOnScalarIsRefError`, `TestImplicitIntersectionOnSpillRef`, `BenchmarkDynamicArraySpill_10k`
- `engine/styles_test.go`: `TestCellStylesAPI`
- `engine/tables_test.go`: `TestTableAPI`, `TestStructuredReferencesWorkbook`
- `engine/v4_bench_test.go`: `BenchmarkLinearChain_100k`, `BenchmarkFanOut_100k`, `BenchmarkColumnarSum_1M`
- `engine/v4_full_test.go`: `TestColumnSegmentPromotionAndVectorizedStats`, `TestColumnSegmentDemotionAndSpillBlocking`, `TestColumnSegmentStructuralEditsAndUndo`, `TestColumnSegmentColumnAndSheetReindex`, `TestColumnSegmentSnapshotCoWAndUndo`, `TestRangeViewForEachBlockAndSegOffsetInvariant`, `TestDurableSlabSpillPinsAndReclamation`, `TestWorkStealingStatsAndDeterminism`, `TestStatsPlumbingForSequentialWave`
- `engine/v4_test.go`: `TestIterativeConvergentCycle`, `TestIterativeNonConvergenceSetsAllMembersNum`, `TestIterativeSettings`, `TestCancellationRollsBackWave`, `TestPreCanceledContextReturnsError`, `TestRangeStatsFastPathParity`, `TestClosureCaptureDependencyOrdering`, `TestWorkerDeterminism`
- `engine/v5_prod_test.go`: `TestCancellationDuringArrayGeneration`, `TestUndoOverlappingArrayKeepsOtherFormula`, `TestRedoFormulaAfterStructuralUndoRestoresProgram`, `TestSetArrayFormulaInvalidFormulaPreservesFootprint`, `TestSpillBlockerWithCSEArrayIsOrderIndependent`, `TestSpillCleanupPreservesCSEArrayFootprint`
- `engine/v5_stats_test.go`: `TestEngineStatsAndPatchMetadata`, `TestCalcBinRoundTrip`
- `engine/v5_structure_test.go`: `TestInsertDeleteRows`, `TestDeleteWholeRangeBecomesRef`, `TestInsertDeleteColsAndMeta`, `TestSpillReshapesWithStructuralEdit`, `TestDeleteSheetRewritesAndUndo`, `TestUndoDeleteSheetRestoresSpill`, `TestDeleteFirstSheetRemapsIDs`, `TestCopyRangeTranslationAndGhostGuard`, `TestMoveRangeRewritesPrecedents`, `TestUndoRedoHistory`, `TestUndoRedoSpillFootprint`, `TestUndoDisabled`, `TestGoalSeekConvergesAndRollsBack`
- `engine/v5_ux0_test.go`: `TestOpaqueFormulaRoundTripAndUndo`, `TestRichTextMetadataLifecycle`, `TestCalcBinOpaqueAndRichRoundTrip`
- `engine/v5_ux1_test.go`: `TestIncrementalDirtyClosureMatchesColdRecalc`, `TestIncrementalDefinedNameAndFormulaRewire`, `TestVolatileAndDynamicFormulasIncremental`, `TestDynamicArraySpillInvalidation`, `TestCalcModesManualAutoAndBatch`, `TestPrecisionAsDisplayedRounding`, `TestCalcBinPrecisionRoundTrip`
- `engine/v5_ux2_test.go`: `TestPasteSpecialOptions`, `TestClearContentsAndFormats`, `TestFillSeriesModes`, `TestSortRangeValuesFormulasAndUndo`, `TestFindReplaceValuesFormulasAndRollback`, `TestCrossSheetMoveRange`, `TestUndoGroupsAndDepthLimit`, `TestMergedCellWriteSemantics`, `TestHiddenRowsSubtotalAggregateAndVisibility`, `TestProtectionSemanticsAndCalcBin`, `TestSortBlankLastAndRejectsMerge`
- `engine/v5_ux3_test.go`: `TestUX3WholeColumnRowRecalcAndDiagnostics`, `TestUX3WholeRefStructuralRewrite`, `TestUX3SpillBlockerDiagnostics`, `TestUX3CellFilenameAndParseError`, `TestUX3LocalizedErrorLiteralsInWorkbook`
- `engine/v5_ux4_test.go`: `TestUX4DisplayAPI`, `TestUX4GoalSeekOptions`, `TestUX4DataTableColumnAndRow`, `TestUX4DataTableTwoDimensional`, `TestUX4DataTableCalcAutoExceptTables`, `TestUX4Scenarios`
- `formula/arrays_test.go`: `TestArrayConstantsAndLifting`, `TestArrayIFAndErrorLifting`, `TestArrayAwareAggregatesAndFunctions`, `TestArrayConstantParseErrors`
- `formula/builtins_v4_extra_test.go`: `TestMathParityExtensions`, `TestStatsTextAndLookupExtensions`
- `formula/compat_test.go`: `TestFutureFunctionPrefix`, `TestImplicitIntersection`, `TestShiftFormula`
- `formula/criteria_test.go`: `TestCountIf`, `TestSumIf`, `TestCountIfs`, `TestSumIfs`, `TestAverageIf`, `TestAverageIfs`
- `formula/date1904_test.go`: `TestDateFunctions1904`, `TestTodayNow1904`
- `formula/date_test.go`: `TestDateConstructor`, `TestDateParts`
- `formula/datetime_test.go`: `TestWeekday`, `TestMonthArithmetic`, `TestNetworkDaysWorkday`, `TestTimeParts`, `TestClockFunctions`, `TestDateSerialOverflow`
- `formula/distributions_test.go`: `TestProbabilityDistributions`, `TestDepreciationFunctions`
- `formula/dynamic_test.go`: `TestDynamicDepRecording`
- `formula/eval_test.go`: `TestArithmeticPrecedence`, `TestErrorPropagation`, `TestTextAndComparison`, `TestReferencesAndAggregates`, `TestEmptyRefArithmetic`, `TestCompileErrors`, `TestInternerCeilingErrors`
- `formula/financial_test.go`: `TestFinancialCore`, `TestFinancialAmortization`, `TestIrr`
- `formula/functions_test.go`: `TestTextFunctions`, `TestLogicalFunctions`, `TestInfoFunctions`, `TestMathFunctions`
- `formula/fuzz_test.go`: `FuzzFormulaParseEval`
- `formula/golden_test.go`: `TestGoldenCorpusSize`, `TestGoldenFixtures`
- `formula/lazy_test.go`: `TestLazyIF`, `TestIFERRORAndIFNA`, `TestIFSChooseSwitch`
- `formula/locale_test.go`: `TestTranslateLocalized`, `TestLocalizedRoundTrip`, `TestLocaleNumberValueAndCase`
- `formula/lookup_cache_test.go`: `TestLookupHashCache`, `TestLookupCacheFallsBackForErrorsAndEmpty`, `BenchmarkVLookupTable_50k`
- `formula/lookup_extra_test.go`: `TestHLookup`, `TestXLookup`
- `formula/lookup_test.go`: `TestVLookup`, `TestIndex`, `TestMatch`, `TestFind`
- `formula/math_text_more_test.go`: `TestLogExp`, `TestCeilingFloorMRound`, `TestRoundSnapping`, `TestCeilingFloorMath`, `TestProperReptExact`, `TestCharCode`
- `formula/meta_test.go`: `TestMetaFunctions`, `TestCellFormatCode`
- `formula/r1c1_test.go`: `TestToR1C1`, `TestFromR1C1`, `TestR1C1RoundTrip`
- `formula/random_test.go`: `TestRandAndRandBetween`
- `formula/reference_test.go`: `TestRowsColumns`, `TestRowColumn`, `TestAddress`, `TestRowColumnCurrentCell`, `TestOffset`, `TestIndirect`, `TestIndirectR1C1`, `TestIndirectSheetQualified`
- `formula/rewrite_test.go`: `TestRewriteInsertRows`, `TestRewriteDeleteRowsAndCols`, `TestRewriteDeleteSheet`, `TestRewriteMove`, `TestRewriteMoveCrossSheet`, `TestRestoreFuturePrefixes`, `TestFuncTableMetadata`
- `formula/slab_v4_test.go`: `TestCopyPromoteArrayHandleSharedGraph`, `TestCopyPromoteCyclicLambdaClosure`, `TestVMTransientSlabResetPerRun`
- `formula/stats_test.go`: `TestMedian`, `TestModeSingle`, `TestStdevVar`, `TestLargeSmall`, `TestRankEq`, `TestPercentileQuartile`
- `formula/structured_test.go`: `TestStructuredReferences`, `TestStructuredReferenceParseErrors`, `TestStructuredReferenceNode`
- `formula/text_more_test.go`: `TestRoundDirected`, `TestTextJoin`, `TestSubstitute`, `TestSearch`, `TestValueLocale`, `TestValue`
- `formula/textfmt_test.go`: `TestTextFunction`
- `formula/tier1_extra_test.go`: `TestAggregateFunction`, `TestAggregateSkipsNested`, `TestReferenceAndInfoHelpers`
- `formula/transpose_test.go`: `TestTransposeFormula`
- `formula/v2_functions_test.go`: `TestMoreAggregates`, `TestMoreInformation`, `TestReplaceAndNumberValue`, `TestDatedif`
- `formula/v2_more_test.go`: `TestTextAndInfoV2More`, `TestDateTimeV2More`, `TestStatsV2More`, `TestFinancialAndLookupV2More`
- `formula/v3_test.go`: `TestLetAndLambda`, `TestSequenceAndShaping`, `TestArrayShapingFunctions`, `TestTextShapingFunctions`, `TestCombinators`, `TestSpillRefOnArrayExpressions`, `TestArrayCriteriaLifting`, `TestRandArray`, `TestReduceLargeSequence`
- `formula/v5_format_test.go`: `TestTextLocaleTagsAndCalendarErrors`
- `formula/v5_ux3_test.go`: `TestUX3WholeColumnRowEvaluation`, `TestUX3WholeColumnRowRewritingAndShift`, `TestUX3ParseErrors`, `TestUX3LocalizedErrorsAndAliases`, `TestUX3AreasUnionReferences`, `TestUX3IndirectWholeReferences`, `TestUX3CellFilename`
- `formula/v5_ux4_test.go`: `TestUX4TextCalendarSystems`
- `intern/interner_test.go`: `TestInternStableAndReserved`, `TestInternerCeilingEpochAndSweep`
- `pkg/format/date_test.go`: `TestDate`, `TestDateErrors`, `TestDate1904System`, `TestDateLocale`
- `pkg/format/general_test.go`: `TestGeneral`
- `pkg/format/locale_test.go`: `TestLocaleTablesAndDefaults`
- `pkg/format/number_test.go`: `TestNumber`, `TestNumberErrors`, `TestNumberWidth`
- `pkg/format/precision_test.go`: `TestRoundToFormat`
- `pkg/format/text_test.go`: `TestIsDatePattern`, `TestText`
- `pkg/format/v5_test.go`: `TestCJKTagsAndWeekdayTokens`, `TestJapaneseEraFormatting`
- `pkg/format/v5_ux4_test.go`: `TestUX4HijriThaiAndJapaneseCalendars`, `TestUX4DisplayMetadataAndCompiledCache`
- `storage/bench_test.go`: `BenchmarkTileGet`, `BenchmarkObjSlabAlloc`
- `storage/slab_test.go`: `TestSlabAllocGetFree`, `TestSlabReuseBumpsGeneration`, `TestSlabStaleHandlePanics`, `TestSlabDoubleFreePanics`
- `storage/slab_v4_test.go`: `TestTransientSlabAllocResetStale`, `TestDurableSlabAllocSetFree`, `TestCopyPromoteHandleSharedGraph`, `TestCopyPromoteHandleCyclicGraph`
- `storage/tile_test.go`: `TestTileSetGetMaskVersion`, `TestTileClearOnEmpty`, `TestTileKeyDistinct`, `TestLocalIndex`
- `xlsx/corpus_test.go`: `TestCorpusRoundTrip`, `TestRealWorldCorpusRoundTrip`, `TestCorpusLibreOfficeReopen`
- `xlsx/datatable_test.go`: `TestDataTableXMLRoundTrip`, `TestDataTableXMLOneDimensionalRoundTrip`
- `xlsx/fuzz_test.go`: `FuzzStreamWorksheet`, `FuzzOOXMLTextRoundTrip`, `FuzzReadArchive`
- `xlsx/pivot_test.go`: `TestPivotTableSampleLoadsModels`
- `xlsx/protection_hash_test.go`: `TestProtectionPasswordHashXMLRoundTrip`, `TestModernProtectionHashXMLRoundTrip`
- `xlsx/protection_options_test.go`: `TestProtectionOptionsAndWorkbookLocksRoundTrip`
- `xlsx/scenario_test.go`: `TestScenarioXMLRoundTrip`
- `xlsx/v5_test.go`: `TestPackagePassthroughAndOOXMLText`, `TestFuturePrefixRestoreAndControlChars`, `TestSharedFormulaSurvivesStructuralEdit`
- `xlsx/v5_ux0_test.go`: `TestUnsupportedFormulaPreservedRoundTrip`, `TestRichTextStringsRoundTrip`, `TestTableXMLPreservedAndPatched`
- `xlsx/v5_ux1_test.go`: `TestPrecisionAsDisplayedCalcPrRoundTrip`
- `xlsx/v5_ux2_test.go`: `TestVisibilityHiddenRowsColsProtectionRoundTrip`
- `xlsx/v5_ux5_test.go`: `TestUX5StreamingLargeWorksheet`, `TestUX5SharedFormulaWriteCompression`, `TestUX5ShortFormulasNotShared`, `TestUX5OOXMLTextRoundTripEdge`, `TestUX5StreamingMalformedXML`
- `xlsx/xlsx_test.go`: `TestIterativeSettingsRoundTrip`, `TestRoundTripDynamicArraySpill`, `TestRoundTripBlockedSpillAndCalcError`, `TestRoundTrip`, `TestMarshalContainsRequiredParts`, `TestDefinedNamesRoundTrip`, `TestStylesAndNumberFormatsRoundTrip`, `TestSheetLayoutRoundTrip`, `TestSharedFormulas`, `TestTablesRoundTrip`, `TestReadTableParts`, `TestSaveOpen`, `TestDate1904RoundTrip`, `TestReadSharedStringsAndFallback`
- `tools/benchsignoff/main_test.go`: `TestParseAndSummarizeBenchmarkOutput`, `TestBuildResultsDetectsTargetFailures`, `TestSummarizeValuesMedian`

---

## 10. Known test gaps and limitations

- Golden fixtures cover 648 targeted Excel cases; less common functions
  (`INFO("system")`, `XLOOKUP`/`XMATCH` edge modes, `NETWORKDAYS.INTL`/
  `WORKDAY.INTL`, `DAYS`, text-shaping family) use hand tests or limited cases.
- Excel reopen verification requires WinApps/FreeRDP + desktop Excel and is a
  manual/developer gate (`tools/oracle/reopen.sh`), not a CI job.
- LibreOffice reopen verification is opt-in (`CALC_XLSX_CORPUS_REOPEN=1`).
- Fuzz campaigns are time-boxed; the release gate requires a 1-hour
  `FuzzFormulaEngine` run.
- Performance numbers vary with thermals/power limits on 15 W mobile CPUs;
  release sign-off must pin the 6-core/14 GB reference hardware
  (`GOMAXPROCS=6`) and power/thermal conditions.
- Known functional limitations (see
  [PROJECT_DOCUMENTATION.md §17](PROJECT_DOCUMENTATION.md#17-known-limitations))
  remain documented rather than tested as supported behavior.
