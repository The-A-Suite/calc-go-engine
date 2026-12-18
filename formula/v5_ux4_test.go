package formula

import (
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/intern"
)

func TestUX4TextCalendarSystems(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	cases := []struct {
		formula string
		want    string
	}{
		{`=TEXT(45292,"[$-1070000]yyyy-mm-dd")`, "1445-06-19"},
		{`=TEXT(45292,"[$-1070000]d mmmm yyyy")`, "19 Jumada al-thani 1445"},
		{`=TEXT(45292,"[$-41E]yyyy-mm-dd")`, "2567-01-01"},
		{`=TEXT(45292,"[$-41E]mmmm")`, "มกราคม"},
		{`=TEXT(45292,"[$-411]ggge""年""m""月""d""日""")`, "令和6年1月1日"},
	}
	for _, tc := range cases {
		wantString(t, in, run(t, in, src, tc.formula), tc.want)
	}
	wantErr(t, run(t, in, src, `=TEXT(45292,"[$-1080000]yyyy")`), cell.ErrValue)
}
