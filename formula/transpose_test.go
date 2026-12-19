package formula

import "testing"

func TestTransposeFormula(t *testing.T) {
	resolver := testSheetResolver{}
	cases := []struct {
		name           string
		src            string
		srcRow, srcCol int
		dstRow, dstCol int
		want           string
	}{
		{
			name:   "relative cell swaps offsets",
			src:    "=C3",
			srcRow: 1, srcCol: 1,
			dstRow: 3, dstCol: 5,
			want: "=G5",
		},
		{
			name:   "relative range transposes orientation",
			src:    "=SUM(A1:B1)",
			srcRow: 0, srcCol: 0,
			dstRow: 2, dstCol: 2,
			want: "=SUM(C3:C4)",
		},
		{
			name:   "absolute references stay fixed",
			src:    "=$B$2+$A$1",
			srcRow: 0, srcCol: 0,
			dstRow: 4, dstCol: 4,
			want: "=$B$2+$A$1",
		},
		{
			name:   "whole column becomes whole row",
			src:    "=SUM(A:B)",
			srcRow: 3, srcCol: 2,
			dstRow: 5, dstCol: 4,
			want: "=SUM(4:5)",
		},
		{
			name:   "whole row becomes whole column",
			src:    "=SUM(2:3)",
			srcRow: 3, srcCol: 2,
			dstRow: 5, dstCol: 4,
			want: "=SUM(C:D)",
		},
		{
			name:   "sheet qualifier preserved",
			src:    "='Other Sheet'!A1",
			srcRow: 0, srcCol: 0,
			dstRow: 1, dstCol: 1,
			want: "='Other Sheet'!B2",
		},
	}
	for _, tc := range cases {
		got, err := TransposeFormula(tc.src, 0, resolver, tc.srcRow, tc.srcCol, tc.dstRow, tc.dstCol)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

type testSheetResolver struct{}

func (testSheetResolver) SheetID(name string) (uint16, bool) {
	if name == "Other Sheet" {
		return 1, true
	}
	return 0, false
}
func (testSheetResolver) SheetCount() int { return 2 }
