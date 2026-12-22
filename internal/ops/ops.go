// Package ops: bark operations as data. Mirrors core/Ops.pkl; JSON is the wire format.
package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Kind names an operation; it is the wire discriminator.
type Kind string

const KindAdd Kind = "add"

// Op is one operation. Sealed: only this package's kinds implement it.
type Op interface {
	Kind() Kind
	validate() error
}

// head is the discriminator every kind embeds.
type head struct {
	Op Kind `json:"op"`
}

func (h head) Kind() Kind { return h.Op }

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
	case KindAdd:
		o = &AddOp{}
	default:
		return nil, fmt.Errorf("unknown op %q", h.Op)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(o); err != nil {
		return nil, err
	}
	return o, o.validate()
}
