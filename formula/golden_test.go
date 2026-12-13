package formula

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/intern"
)

// statsGolden mirrors formula/testdata/stats_golden.json. The file follows the
// TEST-ORACLE fixture shape ({id, inputs, expected, meta}) and is currently
// produced by LibreOffice headless, the documented differential-smoke oracle.
// Regenerate it from the Excel VM (ADR-0007) when that becomes available; only
// the meta.source and expected values change.
type statsGolden struct {
	Meta   map[string]any   `json:"meta"`
	Layout []goldenLayout   `json:"layout"`
	Cases  []goldenStatCase `json:"cases"`
}

type goldenLayout struct {
	Coord  string  `json:"coord"`
	Kind   string  `json:"kind"`
	Text   string  `json:"text"`
	Number float64 `json:"number"`
}

type goldenStatCase struct {
	ID        string  `json:"id"`
	Formula   string  `json:"formula"`
	Kind      string  `json:"kind"`
	Number    float64 `json:"number"`
	Error     string  `json:"error"`
	Tolerance float64 `json:"tolerance"`
}

func TestStatsGolden(t *testing.T) {
	data, err := os.ReadFile("testdata/stats_golden.json")
	if err != nil {
		t.Fatalf("read golden fixture: %v", err)
	}
	var g statsGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatalf("parse golden fixture: %v", err)
	}
	if g.Meta["source"] == nil {
		t.Fatal("golden fixture missing meta.source")
	}

	in := intern.New()
	src := mapSource{}
	for _, l := range g.Layout {
		coord, ok := cell.ParseA1(l.Coord, 0)
		if !ok {
			t.Fatalf("bad layout coord %q", l.Coord)
		}
		switch l.Kind {
		case "text":
			src[coord] = cell.NewString(in.Intern(l.Text))
		case "number":
			src[coord] = cell.NewNumber(l.Number)
		default:
			t.Fatalf("bad layout kind %q", l.Kind)
		}
	}

	for _, c := range g.Cases {
		v, err := Evaluate(c.Formula, 0, src, in)
		if err != nil {
			t.Errorf("%s: Evaluate(%q): %v", c.ID, c.Formula, err)
			continue
		}
		switch c.Kind {
		case "number":
			if v.Type != cell.TypeNumber {
				t.Errorf("%s: %q = %s, want number %v", c.ID, c.Formula, v.Type, c.Number)
				continue
			}
			tol := c.Tolerance
			if tol == 0 {
				tol = 1e-12
			}
			if math.Abs(v.Num-c.Number) > tol*math.Max(1, math.Abs(c.Number)) {
				t.Errorf("%s: %q = %v, want %v (tol %g)", c.ID, c.Formula, v.Num, c.Number, tol)
			}
		case "error":
			if v.Type != cell.TypeError || v.Err.Literal() != c.Error {
				t.Errorf("%s: %q = %+v, want error %s", c.ID, c.Formula, v, c.Error)
			}
		default:
			t.Errorf("%s: bad case kind %q", c.ID, c.Kind)
		}
	}
}
