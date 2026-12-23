package scrub

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	wordPattern             = regexp.MustCompile(`\pL+(?:['’]\pL+)?`)
	streetNumberPrefix      = regexp.MustCompile(`(?i)\b[0-9]+[a-z]?(?:-[0-9]+[a-z]?)?\s+`)
	placeAfterStreetPattern = regexp.MustCompile(`^,?\s+[A-Z][a-z]+(?:\s+[A-Z][a-z]+)?`)
	contextWords            = map[string]bool{"said": true, "shared": true, "wrote": true, "called": true, "emailed": true, "told": true}
)

type dictionaryRecognizer struct{}
type dictionary struct{ values map[string]bool }

func loadDictionary(source string) dictionary {
	values := map[string]bool{}
	for _, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(strings.ToLower(line))
		if line != "" && !strings.HasPrefix(line, "#") {
			values[line] = true
		}
	}
	return dictionary{values: values}
}

func compileDictionaryPattern(values dictionary) *regexp.Regexp {
	ordered := dictionaryValues(values)
	if len(ordered) == 0 {
		return regexp.MustCompile(`a\b`)
	}
	for i := range ordered {
		ordered[i] = regexp.QuoteMeta(ordered[i])
	}
	return regexp.MustCompile(`(?i)\b(?:` + strings.Join(ordered, "|") + `)\b`)
}

func dictionaryValues(values dictionary) []string {
	ordered := make([]string, 0, len(values.values))
	for value := range values.values {
		ordered = append(ordered, value)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i]) != len(ordered[j]) {
			return len(ordered[i]) > len(ordered[j])
		}
		return ordered[i] < ordered[j]
	})
	return ordered
}

var (
	givenNames          = loadDictionary(embeddedGivenNames)
	streetSuffixes      = loadDictionary(embeddedStreetSuffixes)
	honorifics          = loadDictionary(embeddedHonorifics)
	streetSuffixPattern = compileDictionaryPattern(streetSuffixes)
)

func (dictionaryRecognizer) Recognize(ctx context.Context, text string) ([]Match, error) {
	matches, err := addressMatches(ctx, text)
	if err != nil {
		return nil, err
	}
	people, err := personMatches(ctx, text)
	if err != nil {
		return nil, err
	}
	return append(matches, people...), nil
}

func addressMatches(ctx context.Context, text string) ([]Match, error) {
	prefixes := streetNumberPrefix.FindAllStringIndex(text, -1)
	matches := make([]Match, 0, len(prefixes))
	for index, prefix := range prefixes {
		if index%16 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		tailStart := prefix[1]
		lineEnd := len(text)
		if newline := strings.IndexByte(text[tailStart:], '\n'); newline >= 0 {
			lineEnd = tailStart + newline
		}
		suffix := streetSuffixPattern.FindAllStringIndex(text[tailStart:lineEnd], -1)
		for _, relative := range suffix {
			absoluteStart, absoluteEnd := tailStart+relative[0], tailStart+relative[1]
			between := text[tailStart:absoluteStart]
			if between != "" && (strings.Count(between, " ") > 3 || strings.ContainsAny(between, ".;:!?()") || strings.Count(between, "\t") > 1) {
				continue
			}
			if suffixLooksProductOrMeasurement(text, prefix[0], absoluteStart, absoluteEnd) || !hasAddressContext(text, tailStart, absoluteStart, absoluteEnd) {
				continue
			}
			lastWord := relative[1]
			end := absoluteEnd
			baseEnd := end
			if tail := placeAfterStreetPattern.FindStringIndex(text[baseEnd:]); tail != nil && tail[0] == 0 {
				end += tail[1]
			}
			if streetSuffixes.values[strings.ToLower(text[absoluteStart:absoluteEnd])] && lastWord > 0 {
				matches = append(matches, Match{Start: prefix[0], End: end, Category: Address})
				break
			}
		}
	}
	return matches, nil
}

func hasAddressContext(text string, streetStart, suffixStart, suffixEnd int) bool {
	streetName := strings.TrimSpace(text[streetStart:suffixStart])
	if streetName != "" && wordPattern.MatchString(streetName) {
		if suffixEnd < len(text) && text[suffixEnd] == ',' {
			return true
		}
		if tail := strings.TrimSpace(text[suffixEnd:]); tail == "" || tail == "." {
			return true
		}
	}
	return false
}

func suffixLooksProductOrMeasurement(text string, start, suffixStart, suffixEnd int) bool {
	prefix := strings.ToLower(strings.TrimSpace(text[max(0, start-16):start]))
	after := strings.TrimSpace(text[suffixEnd:])
	if strings.HasSuffix(prefix, "version") || strings.HasSuffix(prefix, "model") || strings.HasSuffix(prefix, "route") || strings.HasSuffix(prefix, "metre") || strings.HasSuffix(prefix, "meter") {
		return true
	}
	if suffixStart > start && strings.HasPrefix(after, "model ") {
		return true
	}
	return false
}

func personMatches(ctx context.Context, text string) ([]Match, error) {
	words := wordPattern.FindAllStringIndex(text, -1)
	matches := []Match{}
	for i, span := range words {
		if i%32 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		value := strings.ToLower(text[span[0]:span[1]])
		if i > 0 && hasHonorificBefore(text, span[0]) {
			start := honorificStart(text, span[0])
			end := personNameEnd(text, words, i)
			matches = append(matches, Match{Start: start, End: end, Category: Person})
			continue
		}
		if !givenNames.values[value] || !startsUpper(text[span[0]:span[1]]) {
			continue
		}
		if i+1 < len(words) && onlyNameWhitespace(text[span[1]:words[i+1][0]]) {
			next := text[words[i+1][0]:words[i+1][1]]
			if givenNames.values[strings.ToLower(next)] && startsUpper(next) {
				matches = append(matches, Match{Start: span[0], End: words[i+1][1], Category: Person})
				continue
			}
		}
		if personContextAfter(text, span[1]) {
			matches = append(matches, Match{Start: span[0], End: span[1], Category: Person})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Start == matches[j].Start {
			return matches[i].End > matches[j].End
		}
		return matches[i].Start < matches[j].Start
	})
	return matches, nil
}

func personNameEnd(text string, words [][]int, i int) int {
	end := words[i][1]
	for j := i + 1; j < len(words) && j <= i+2; j++ {
		if !onlyNameWhitespace(text[end:words[j][0]]) || personContextAfter(text, end) {
			break
		}
		candidate := text[words[j][0]:words[j][1]]
		if !startsUpper(candidate) {
			break
		}
		if j == i+1 || givenNames.values[strings.ToLower(candidate)] {
			end = words[j][1]
			continue
		}
		break
	}
	return end
}

func startsUpper(value string) bool {
	for _, r := range value {
		return unicode.IsUpper(r)
	}
	return false
}
func onlyNameWhitespace(value string) bool           { return strings.Trim(value, " \t") == "" }
func hasHonorificBefore(text string, start int) bool { return honorificStart(text, start) < start }
func honorificStart(text string, start int) int {
	prefix := strings.TrimSpace(text[:start])
	lastSpace := strings.LastIndexAny(prefix, " \t\n")
	startWord := lastSpace + 1
	word := strings.TrimSuffix(prefix[startWord:], ".")
	if honorifics.values[strings.ToLower(word)] {
		return startWord
	}
	return start
}
func personContextAfter(text string, end int) bool {
	word := wordPattern.FindStringIndex(text[end:])
	if word == nil || strings.TrimSpace(text[end:end+word[0]]) != "" {
		return false
	}
	return contextWords[strings.ToLower(text[end+word[0]:end+word[1]])]
}
