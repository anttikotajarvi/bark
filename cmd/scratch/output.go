// The final object of a run, and the stage errors on the way to it.

package main

import "encoding/json"

// Output is a run's final object.
type Output struct {
	Metadata   metadata               `json:"metadata"`
	Projection json.RawMessage        `json:"projection"`
	Result     map[string]checkResult `json:"result"`
}

// stageError is a Pkl error, with the stage that hit it: what was being
// evaluated says whose problem it is.
type stageError struct {
	Stage string // "barkfile", "manifests", "load", "projection"
	Err   error
}

func (e *stageError) Error() string { return e.Stage + ": " + e.Err.Error() }
func (e *stageError) Unwrap() error { return e.Err }

// metadata is what preprocessing found, as postprocess checks see it.
type metadata struct {
	ManifestIndex ManifestIndex `json:"manifestIndex"`
	Errors        []BarkError   `json:"errors"`
}

// checkResult is one check's result. Data is all of it as the check returned
// it, including anything it reports besides errors. EvalError is set instead
// if the check itself failed to evaluate.
type checkResult struct {
	Errors    []BarkError
	Data      json.RawMessage
	EvalError string
}

func (r checkResult) MarshalJSON() ([]byte, error) {
	if r.EvalError != "" {
		return json.Marshal(map[string]string{"evalError": r.EvalError})
	}
	return r.Data, nil
}

func decodeCheckResult(data json.RawMessage) (checkResult, error) {
	var r struct{ Errors []json.RawMessage }
	if err := json.Unmarshal(data, &r); err != nil {
		return checkResult{}, err
	}
	res := checkResult{Data: data}
	for _, e := range r.Errors {
		berr, err := decodeBarkError(e)
		if err != nil {
			return checkResult{}, err
		}
		res.Errors = append(res.Errors, berr)
	}
	return res, nil
}
