package xlsx

import (
	"testing"
)

func TestPivotTableSampleLoadsModels(t *testing.T) {
	wb, err := Open("testdata/corpus_real/ExcelPivotTableSample.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	pivots := wb.PivotTables()
	if len(pivots) < 1 {
		t.Fatalf("expected pivot table models, got %+v", pivots)
	}
	var found bool
	for _, p := range pivots {
		if len(p.DataFields) == 0 || len(p.Fields) == 0 || len(p.Records) == 0 {
			continue
		}
		if p.R2 < p.R1 || p.C2 < p.C1 {
			t.Fatalf("invalid pivot range: %+v", p)
		}
		found = true
	}
	if !found {
		t.Fatalf("no populated pivot table model found: %+v", pivots)
	}
}
