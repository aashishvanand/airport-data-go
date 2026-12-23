package airportdata

import (
	"errors"
	"fmt"
)

// Every error caused by a call's arguments wraps one of these, for use with errors.Is.
var (
	// ErrNotFound means that the arguments are well-formed but match no airport.
	ErrNotFound = errors.New("airport not found")
	// ErrInvalidInput means that an argument has the wrong format or is out of range.
	ErrInvalidInput = errors.New("invalid input")
)

// kindError carries a specific message and unwraps to ErrNotFound or ErrInvalidInput.
type kindError struct {
	kind    error
	message string
}

func (e *kindError) Error() string { return e.message }
func (e *kindError) Unwrap() error { return e.kind }

func notFoundf(format string, args ...any) error {
	return &kindError{ErrNotFound, fmt.Sprintf(format, args...)}
}

func invalidf(format string, args ...any) error {
	return &kindError{ErrInvalidInput, fmt.Sprintf(format, args...)}
}
