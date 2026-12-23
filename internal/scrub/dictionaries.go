package scrub

import _ "embed"

// These are deliberately small, synthetic English recognizer dictionaries, not a
// claim of exhaustive demographic coverage. See PROVENANCE.md before editing.
//
//go:embed data/given_names.txt
var embeddedGivenNames string

//go:embed data/street_suffixes.txt
var embeddedStreetSuffixes string

//go:embed data/honorifics.txt
var embeddedHonorifics string
