// Package barkerr: a BarkError is a user error, reported as code and context.
// Any other error is a system error: something broke that shouldn't have.
package barkerr

import "encoding/json"

// BarkError is a user error.
type BarkError interface {
	error
	Code() string
	// Because returns the error with the Go error that caused it.
	Because(cause error) BarkError
}

// errorCtx is a kind's context; its Message is the error's text.
type errorCtx interface {
	Message() string
}

// barkError is one kind of user error: a code bound to a context type T.
type barkError[T errorCtx] struct {
	code  string
	Ctx   T
	cause error // not in JSON; shown in verbose mode
}

func (e barkError[T]) Code() string  { return e.code }
func (e barkError[T]) Error() string { return e.Ctx.Message() }
func (e barkError[T]) Unwrap() error { return e.cause }

func (e barkError[T]) Because(cause error) BarkError {
	e.cause = cause
	return e
}

// JSON: {"code": ..., "ctx": ...}.
func (e barkError[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Code string `json:"code"`
		Ctx  T      `json:"ctx"`
	}{e.code, e.Ctx})
}

// defineError binds code to the context type T and returns the constructor for that kind.
func defineError[T errorCtx](code string) func(T) BarkError {
	return func(ctx T) BarkError { return barkError[T]{code: code, Ctx: ctx} }
}
