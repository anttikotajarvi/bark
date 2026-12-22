// Package evalbench compares N separate Pkl evaluations against one combined evaluation.
package evalbench

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/apple/pkl-go/pkl"
)

// module makes n properties, each a small computation.
func module(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "p%d = IntSeq(0, 500).map((x) -> x * %d).fold(0, (a, x) -> a + x)\n", i, i+1)
	}
	return b.String()
}

func exprs(n int) []string {
	out := make([]string, n)
	for i := range n {
		out[i] = fmt.Sprintf("p%d", i)
	}
	return out
}

func bench(b *testing.B, n int, many bool) {
	ctx := context.Background()
	ev, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions)
	if err != nil {
		b.Fatal(err)
	}
	defer ev.Close()
	src := pkl.TextSource(module(n))
	es := exprs(n)
	all := "List(" + strings.Join(es, ", ") + ")"

	b.ResetTimer()
	for range b.N {
		if many {
			for _, e := range es {
				var v int
				if err := ev.EvaluateExpression(ctx, src, e, &v); err != nil {
					b.Fatal(err)
				}
			}
			continue
		}
		var vs []int
		if err := ev.EvaluateExpression(ctx, src, all, &vs); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEval(b *testing.B) {
	for _, n := range []int{1, 5, 20, 50} {
		b.Run(fmt.Sprintf("many/n=%d", n), func(b *testing.B) { bench(b, n, true) })
		b.Run(fmt.Sprintf("one/n=%d", n), func(b *testing.B) { bench(b, n, false) })
	}
}
