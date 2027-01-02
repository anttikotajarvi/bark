// Package ops: bark operations as data. Mirrors core/Ops.pkl; JSON is the wire format.
package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/anttikotajarvi/bark/internal/barkerr"
)

// Op is one operation. Sealed: only this package's kinds implement it.
type Op interface {
	validate() error // Run this at op creation.
}

// head is the wire discriminator every op embeds.
type head struct {
	Op string `json:"op"`
}

// Decode reads a JSON list of ops, as `bark apply -` and scripts give them.
func Decode(r io.Reader) ([]Op, error) {
	var raws []json.RawMessage
	if err := json.NewDecoder(r).Decode(&raws); err != nil {
		return nil, err
	}
	ops := make([]Op, len(raws))
	for i, raw := range raws {
		o, err := decodeOp(raw)
		if err != nil {
			return nil, fmt.Errorf("op %d: %w", i, err)
		}
		ops[i] = o
	}
	return ops, nil
}

// decodeOp reads the discriminator, then decodes into that kind.
func decodeOp(raw json.RawMessage) (Op, error) {
	var h head
	if err := json.Unmarshal(raw, &h); err != nil {
		return nil, err
	}
	var o Op
	switch h.Op {
	case "add":
		o = &AddOp{}
	case "insert":
		o = &InsertOp{}
	default:
		return nil, barkerr.UnknownOp(barkerr.UnknownOpCtx{Op: h.Op})
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(o); err != nil {
		return nil, err
	}
	return o, o.validate()
}
