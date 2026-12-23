// Package auth owns request-independent cryptographic payload primitives.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// ErrInvalidPayload means one or more canonical HMAC components were invalid.
var ErrInvalidPayload = errors.New("invalid payload HMAC input")

var canonicalUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var isoRegion = regexp.MustCompile(`^[A-Z]{2}$`)

// Payload identifies the exact canonical components in a submission HMAC.
// Callers must supply already-normalized text and canonical identifier/date/region
// values; this constructor validates the complete canonical contract defensively.
type Payload struct {
	SubmissionID   string
	WeekStart      string
	RegionCode     string
	CatalogVersion int
	NormalizedText string
}

// CanonicalPayload validates and returns the byte-exact UTF-8 preimage frozen by spec 004.
func CanonicalPayload(payload Payload) ([]byte, error) {
	if !validCanonicalPayload(payload) {
		return nil, ErrInvalidPayload
	}
	return []byte("agora-submission-v1:" + payload.SubmissionID + ":" + payload.WeekStart + ":" + payload.RegionCode + ":" + strconv.Itoa(payload.CatalogVersion) + ":" + payload.NormalizedText), nil
}

func validCanonicalPayload(payload Payload) bool {
	if !canonicalUUID.MatchString(payload.SubmissionID) || !isoRegion.MatchString(payload.RegionCode) || payload.CatalogVersion <= 0 || !validNormalizedText(payload.NormalizedText) {
		return false
	}
	parsed, err := time.Parse("2006-01-02", payload.WeekStart)
	return err == nil && payload.WeekStart == parsed.Format("2006-01-02") && parsed.Weekday() == time.Monday && parsed.Location() == time.UTC
}

func validNormalizedText(text string) bool {
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) < 1 || utf8.RuneCountInString(text) > 2000 {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return false
		}
	}
	// HMAC input must be normalization output, not merely superficially valid text.
	return text == norm.NFC.String(text) && text == strings.TrimSpace(text) && !strings.Contains(text, "\r")
}

// PayloadHMAC computes a 32-byte HMAC-SHA256 over the exact canonical preimage.
func PayloadHMAC(secret []byte, payload Payload) ([sha256.Size]byte, error) {
	var result [sha256.Size]byte
	preimage, err := CanonicalPayload(payload)
	if err != nil {
		return result, err
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(preimage)
	copy(result[:], mac.Sum(nil))
	return result, nil
}

// ComparePayloadHMAC performs a constant-time comparison and intentionally
// accepts no serialized/hex representation, avoiding canonicalization ambiguity.
func ComparePayloadHMAC(expected, provided []byte) bool {
	if len(expected) != sha256.Size || len(provided) != sha256.Size {
		return false
	}
	return hmac.Equal(expected, provided)
}
