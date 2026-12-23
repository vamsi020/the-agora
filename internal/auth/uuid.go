package auth

import (
	"encoding/hex"
	"errors"
	"strings"
)

var ErrUUIDInvalid = errors.New("UUID invalid")

// CanonicalUUID validates the RFC hyphenated ASCII form and returns lowercase
// canonical form. Version and variant restrictions are deliberately not added:
// the API accepts any canonical UUID and does not infer participant identity.
func CanonicalUUID(value string) (string, error) {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return "", ErrUUIDInvalid
	}
	compact := value[:8] + value[9:13] + value[14:18] + value[19:23] + value[24:]
	if len(compact) != 32 {
		return "", ErrUUIDInvalid
	}
	decoded := make([]byte, 16)
	if _, err := hex.Decode(decoded, []byte(compact)); err != nil {
		return "", ErrUUIDInvalid
	}
	return strings.ToLower(value), nil
}
