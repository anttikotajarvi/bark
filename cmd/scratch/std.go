package main

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/apple/pkl-go/pkl"
)

// barkStd answers `read("bark:<name>")` for core/std.pkl.
type barkStd struct {
	now int64 // unix seconds, taken once when the session opens
}

func (barkStd) Scheme() string                                  { return "bark" }
func (barkStd) IsGlobbable() bool                               { return false }
func (barkStd) HasHierarchicalUris() bool                       { return false }
func (barkStd) ListElements(url.URL) ([]pkl.PathElement, error) { return nil, nil }

func (r barkStd) Read(u url.URL) ([]byte, error) {
	switch u.Opaque {
	case "now":
		return []byte(strconv.FormatInt(r.now, 10)), nil
	default:
		return nil, fmt.Errorf("bark:%s: no such value", u.Opaque)
	}

}
