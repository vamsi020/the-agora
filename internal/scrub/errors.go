package scrub

import "errors"

var (
	// ErrInvalidText reports normalized input that violates the reflection contract.
	ErrInvalidText = errors.New("invalid reflection text")
	// ErrOutputTooLarge reports a scrubbed result larger than the 8,000-code-point bound.
	ErrOutputTooLarge = errors.New("scrubbed reflection too large")
	// ErrUnavailable reports a timeout, recognizer failure, or recovered scrubber panic.
	ErrUnavailable = errors.New("scrubber unavailable")
)
