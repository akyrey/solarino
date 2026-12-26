package fronius

import (
	"errors"
	"fmt"
)

// Status codes from the Solar API manual, table 1.
const (
	StatusTimeout            = 5
	StatusBusRequestError    = 7
	StatusBusRequestTimeout  = 8
	StatusDeviceNotAvailable = 12
)

// StatusError is a failure reported by the inverter itself.
type StatusError struct {
	Code   int
	Reason string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("inverter status %d: %q", e.Code, e.Reason)
}

// temporaryError marks a failure that is worth retrying.
type temporaryError struct{ err error }

func (e *temporaryError) Error() string { return e.err.Error() }
func (e *temporaryError) Unwrap() error { return e.err }

func isTemporary(err error) bool {
	if _, ok := errors.AsType[*temporaryError](err); ok {
		return true
	}
	status, ok := errors.AsType[*StatusError](err)
	if !ok {
		return false
	}
	switch status.Code {
	case StatusTimeout, StatusBusRequestError, StatusBusRequestTimeout:
		return true
	default:
		return false
	}
}
