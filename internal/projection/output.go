package projection

import (
	"encoding/json"

	"github.com/anttikotajarvi/bark/internal/coretypes"
)

// Output is a run's final object.
type Output struct {
	Metadata   coretypes.Metadata `json:"metadata"`
	Projection json.RawMessage    `json:"projection"`
	Result     coretypes.Result   `json:"result"`
}
