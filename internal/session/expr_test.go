package session

import (
	"context"
	"reflect"
	"testing"

	"github.com/apple/pkl-go/pkl"
)

func TestEvalAll(t *testing.T) {
	ctx := context.Background()
	ev, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions)
	if err != nil {
		t.Fatal(err)
	}
	defer ev.Close()
	s := &Session{ev: ev}
	mod := pkl.TextSource(`
name = "bark"
nums = List(1, 2, 3)
m = new Mapping { ["a"] = 1; ["b"] = 2 }
`)
	name := &Expr[string]{Src: "name"}
	keys := &Expr[[]int]{Src: "nums.map((x) -> x * 2)"}
	m := &Expr[map[string]int]{Src: "m"}
	if err := s.EvalAll(ctx, mod, name, keys, m); err != nil {
		t.Fatal(err)
	}
	if name.Val != "bark" || !reflect.DeepEqual(keys.Val, []int{2, 4, 6}) || !reflect.DeepEqual(m.Val, map[string]int{"a": 1, "b": 2}) {
		t.Fatalf("got %v %v %v", name.Val, keys.Val, m.Val)
	}
}
