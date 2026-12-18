package formula

import (
	"context"
	"testing"
	"time"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/intern"
)

func FuzzFormulaParseEval(f *testing.F) {
	seeds := []string{
		"=SUM(A1:A3)",
		"=1+2*3",
		"=IF(A1>0,\"yes\",\"no\")",
		"=LET(x,2,x*x)",
		"=SUM(A:A)",
		"=(A1:B2,C1:D2)",
		"=INDEX(A1:C3,2,2)",
		"=R1C1",
		"=#REF!",
		"=TEXT(A1,\"0.00\")",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 1024 {
			return
		}
		n, err := Parse(src, 0)
		if err != nil {
			_ = err.Error()
			return
		}
		prog, err := Compile(n)
		if err != nil {
			return
		}
		in := intern.New()
		srcMap := mapSource{
			cell.MakeCoord(0, 0, 0): cell.NewNumber(2),
			cell.MakeCoord(0, 1, 0): cell.NewNumber(3),
			cell.MakeCoord(0, 0, 1): cell.NewString(in.Intern("x")),
		}
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		vm := NewVM(in, srcMap)
		vm.SetContext(ctx)
		_, _ = vm.Run(prog)
	})
}
