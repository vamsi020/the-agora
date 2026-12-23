package scrub

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	MinInputCodePoints  = 1
	MaxInputCodePoints  = 2000
	MaxOutputCodePoints = 8000
)

// Normalize applies the submission text canonicalization and validates its bounds.
// Raw and returned strings remain process-memory values; this package does no I/O.
func Normalize(text string) (string, error) {
	if !utf8.ValidString(text) {
		return "", ErrInvalidText
	}
	for _, r := range text {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return "", ErrInvalidText
		}
	}
	text = norm.NFC.String(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSpace(text)
	count := utf8.RuneCountInString(text)
	if count < MinInputCodePoints || count > MaxInputCodePoints {
		return "", ErrInvalidText
	}
	for _, r := range text {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return "", ErrInvalidText
		}
	}
	return text, nil
}
