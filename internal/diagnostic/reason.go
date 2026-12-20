// Package diagnostic carries safe, constant reasons alongside arbitrary errors.
package diagnostic

import "errors"

type failure struct {
	cause  error
	reason string
}

func (f failure) Error() string { return f.cause.Error() }
func (f failure) Unwrap() error { return f.cause }

// WithReason preserves the original error for its caller. Reason must be a
// constant description with no personal values or request data. A nil error
// stays nil.
func WithReason(err error, reason string) error {
	if err == nil {
		return nil
	}
	return failure{cause: err, reason: reason}
}

func Reason(err error) (string, bool) {
	var f failure
	if errors.As(err, &f) {
		return f.reason, true
	}
	return "", false
}
