package scrub

import (
	"context"
	"net"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

var (
	emailPattern = regexp.MustCompile("(?i)[\\pL\\pN.!#$%&'*+/=?^_`{|}~-]+@[\\pL\\pN](?:[\\pL\\pN-]{0,62}[\\pL\\pN])?(?:\\.[\\pL\\pN](?:[\\pL\\pN-]{0,62}[\\pL\\pN])?)+")
	urlPattern   = regexp.MustCompile(`(?i)\bhttps?://[^\s<>]+`)
	ipToken      = regexp.MustCompile(`(?i)[0-9a-f:.]+(?:%[0-9a-z_.-]+)?`)
	phonePattern = regexp.MustCompile("(?:\\+[1-9\\p{Nd}][\\p{Nd} ()-.\\x{00a0}\\x{202f}]{5,24}[\\p{Nd}]|(?:^|[^\\p{Nd}])(0\\p{Nd}[\\p{Nd} ()-.\\x{00a0}\\x{202f}]{4,22}[\\p{Nd}]))")
)

type contactRecognizer struct{}

func (contactRecognizer) Recognize(ctx context.Context, text string) ([]Match, error) {
	var matches []Match
	if err := appendRegexMatches(ctx, &matches, Email, text, emailPattern, validEmail); err != nil {
		return nil, err
	}
	if err := appendRegexMatches(ctx, &matches, URL, text, urlPattern, validURL); err != nil {
		return nil, err
	}
	if err := appendRegexMatches(ctx, &matches, IP, text, ipToken, func(value string) bool { return validIP(value) }); err != nil {
		return nil, err
	}
	for index, span := range phonePattern.FindAllStringIndex(text, -1) {
		if index%32 == 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			default:
			}
		}
		candidate := text[span[0]:span[1]]
		if !strings.HasPrefix(candidate, "+") {
			candidate = strings.TrimLeftFunc(candidate, func(r rune) bool { return !unicode.IsDigit(r) })
			span[0] = span[1] - len(candidate)
		}
		if validPhone(candidate) {
			matches = append(matches, Match{Start: span[0], End: span[1], Category: Phone})
		}
	}
	return matches, nil
}

func appendRegexMatches(ctx context.Context, matches *[]Match, category Category, text string, pattern *regexp.Regexp, valid func(string) bool) error {
	for index, span := range pattern.FindAllStringIndex(text, -1) {
		if index%32 == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
		}
		if category == URL {
			span[1] = trimURLCandidate(text, span[0], span[1])
		}
		candidate := text[span[0]:span[1]]
		if span[0] < span[1] && valid(candidate) && (category != IP || isTokenBoundary(text, span[0], span[1])) {
			*matches = append(*matches, Match{Start: span[0], End: span[1], Category: category})
		}
	}
	return nil
}

func validEmail(value string) bool {
	return utf8.ValidString(value) && len(value) <= 254 && strings.Count(value, "@") == 1
}

func trimURLCandidate(text string, start, end int) int {
	candidate := text[start:end]
	for {
		original := candidate
		candidate = strings.TrimRightFunc(candidate, func(r rune) bool { return strings.ContainsRune(".,;:!?`\"'", r) })
		if strings.HasSuffix(candidate, ")") && strings.Count(candidate, "(") < strings.Count(candidate, ")") {
			candidate = strings.TrimSuffix(candidate, ")")
		}
		if strings.HasSuffix(candidate, "]") && strings.Count(candidate, "[") < strings.Count(candidate, "]") {
			candidate = strings.TrimSuffix(candidate, "]")
		}
		if candidate == original {
			break
		}
	}
	return start + len(candidate)
}

func validURL(value string) bool {
	u, err := url.ParseRequestURI(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || strings.ContainsAny(u.Host, "\r\n\t") {
		return false
	}
	hostname := u.Hostname()
	if hostname == "" {
		return false
	}
	if ip := net.ParseIP(hostname); ip != nil {
		if ip.To4() == nil && !strings.HasPrefix(u.Host, "[") {
			return false
		}
		if ip.To4() != nil && strings.HasPrefix(u.Host, "[") {
			return false
		}
	} else {
		ascii, asciiErr := idna.Lookup.ToASCII(hostname)
		if asciiErr != nil || ascii == "" || len(ascii) > 253 || strings.Contains(ascii, ":") {
			return false
		}
	}
	if port := u.Port(); port != "" && (!allASCIIDigits(port) || len(port) > 5 || parsePort(port) > 65535) {
		return false
	}
	return true
}

func parsePort(value string) int {
	result := 0
	for _, r := range value {
		result = result*10 + int(r-'0')
	}
	return result
}
func allASCIIDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return value != ""
}

func validIP(value string) bool {
	if zone := strings.LastIndexByte(value, '%'); zone >= 0 {
		return zone > 0 && zone < len(value)-1 && net.ParseIP(value[:zone]) != nil
	}
	return net.ParseIP(value) != nil
}
func isTokenBoundary(text string, start, end int) bool {
	if start > 0 {
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsLetter(before) || unicode.IsDigit(before) {
			return false
		}
	}
	if end < len(text) {
		after, _ := utf8.DecodeRuneInString(text[end:])
		if unicode.IsLetter(after) || unicode.IsDigit(after) {
			return false
		}
	}
	return true
}

func validPhone(value string) bool {
	digits := strings.Builder{}
	for _, r := range value {
		switch {
		case unicode.IsDigit(r):
			d := decimalDigit(r)
			if d < 0 {
				return false
			}
			digits.WriteByte(byte('0' + d))
		case unicode.IsSpace(r), strings.ContainsRune("-.()", r):
		case r == '+' && digits.Len() == 0:
		default:
			return false
		}
	}
	length := digits.Len()
	if length < 7 || length > 15 {
		return false
	}
	return !strings.HasPrefix(value, "+") || digits.String()[0] != '0'
}

func decimalDigit(r rune) int {
	for _, table := range unicode.Digit.R16 {
		if r >= rune(table.Lo) && r <= rune(table.Hi) {
			return (int(r) - int(table.Lo)) / int(table.Stride) % 10
		}
	}
	for _, table := range unicode.Digit.R32 {
		if r >= rune(table.Lo) && r <= rune(table.Hi) {
			return (int(r) - int(table.Lo)) / int(table.Stride) % 10
		}
	}
	return -1
}
