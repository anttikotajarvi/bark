package session

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/apple/pkl-go/pkl"
	"github.com/vmihailenco/msgpack/v5"
)

// Expr is a Pkl expression and the Go value it decodes into.
type Expr[T any] struct {
	Src string
	Val T
}

// AnyExpr is an Expr of any T, so EvalAll can take a mixed list.
type AnyExpr interface {
	src() string
	out() any // *T
}

func (e *Expr[T]) src() string { return e.Src }
func (e *Expr[T]) out() any    { return &e.Val }

// EvalAll evaluates every expr inside mod in one pass and decodes each into its Val.
func (s *Session) EvalAll(ctx context.Context, mod *pkl.ModuleSource, exprs ...AnyExpr) error {
	var src strings.Builder
	src.WriteString("new Dynamic {\n")
	for i, e := range exprs {
		fmt.Fprintf(&src, "e%d = (%s)\n", i, e.src())
	}
	src.WriteString("}")

	raw, err := s.ev.EvaluateExpressionRaw(ctx, mod, src.String())
	if err != nil {
		return err
	}
	vals, err := splitDynamic(raw)
	if err != nil {
		return err
	}
	for i, e := range exprs {
		if err := pkl.Unmarshal(vals[fmt.Sprintf("e%d", i)], e.out()); err != nil {
			return fmt.Errorf("%s: %w", e.src(), err)
		}
	}
	return nil
}

// splitDynamic returns the encoded value of each property of an encoded Dynamic.
func splitDynamic(raw []byte) (map[string]msgpack.RawMessage, error) {
	dec := msgpack.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.DecodeArrayLen(); err != nil { // [code, name, moduleUri, members]
		return nil, err
	}
	if _, err := dec.DecodeInt(); err != nil {
		return nil, err
	}
	for range 2 { // name, moduleUri
		if _, err := dec.DecodeString(); err != nil {
			return nil, err
		}
	}
	n, err := dec.DecodeArrayLen()
	if err != nil {
		return nil, err
	}
	vals := make(map[string]msgpack.RawMessage, n)
	for range n { // [code, name, value]
		if _, err := dec.DecodeArrayLen(); err != nil {
			return nil, err
		}
		if _, err := dec.DecodeInt(); err != nil {
			return nil, err
		}
		name, err := dec.DecodeString()
		if err != nil {
			return nil, err
		}
		if vals[name], err = dec.DecodeRaw(); err != nil {
			return nil, err
		}
	}
	return vals, nil
}

// ========================================================
// Evaluation cache
// ========================================================

type EvalCache struct {
	done map[AnyExpr]struct{}
}

// NewEvalCache is called by run after EvalAll.
func NewEvalCache(exprs ...AnyExpr) *EvalCache {
	c := &EvalCache{done: make(map[AnyExpr]struct{}, len(exprs))}
	for _, e := range exprs {
		c.done[e] = struct{}{}
	}
	return c
}

// Get returns e's value, or an error if e was not in the evaluated batch.
func Get[T any](c *EvalCache, e *Expr[T]) (T, error) {
	if _, ok := c.done[e]; !ok {
		var zero T
		return zero, fmt.Errorf("expression %q was not evaluated", e.Src)
	}
	return e.Val, nil
}
