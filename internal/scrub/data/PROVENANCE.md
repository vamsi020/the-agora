# Scrubber dictionaries provenance

- Dataset: `agora-scrubber-synthetic-english-v1`
- Release: `2`
- License: repository `LICENSE` terms
- Source: hand-authored fixture vocabulary, not extracted from a public directory, census, identity database, or production/user data
- Format/checksum responsibility: UTF-8, lowercase, one lexical value per line; values are embedded at build time
- Purpose: deterministic English-centric name/address heuristic coverage and false-positive regression testing
- Review rule: additions require synthetic fixture tests, false-positive review, and a release/provenance update

Given names are common English-language lexical examples chosen for balanced heuristic testing, including `Alex`, `Morgan`, `Rowan`, and `Taylor`. Honorifics and street suffixes are conventional English forms and abbreviations. None of the entries identifies a real person or address. The dictionary is deliberately not exhaustive and is not demographic identity evidence.

The address recognizer constructs its suffix pattern from `street_suffixes.txt`; it has no independent hard-coded suffix allowlist.

`golang.org/x/text/unicode/norm` is maintained by the Go team and pinned in `go.mod/go.sum` for Unicode NFC normalization. `golang.org/x/net/idna` is maintained by the Go team and pinned for IDNA hostname validation. Both are dependency source code; neither contacts the network at runtime.
