// Package std answers `read("bark:<name>")` for core/std.pkl.
package std

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/apple/pkl-go/pkl"
)

// Reader answers bark: reads. Values are fixed for one bark run.
type Reader struct {
	now int64 // unix seconds
}

// New takes the run's values now.
func New() Reader {
	return Reader{now: time.Now().Unix()}
}

func (Reader) Scheme() string                                  { return "bark" }
func (Reader) IsGlobbable() bool                               { return false }
func (Reader) HasHierarchicalUris() bool                       { return false }
func (Reader) ListElements(url.URL) ([]pkl.PathElement, error) { return nil, nil }

func (r Reader) Read(u url.URL) ([]byte, error) {
	switch u.Opaque {
	case "now":
		return []byte(strconv.FormatInt(r.now, 10)), nil
	default:
		return nil, fmt.Errorf("bark:%s: no such value", u.Opaque)
	}
}
