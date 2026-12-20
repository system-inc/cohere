package steward

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/system-inc/cohere/modules/jsonc"
)

// Reference is the reference Measure.jsonc names: its tag, and the commit the tag peels to, which a reader resolves the
// tag against and never trusts the tag for. Steward's measure times it beside every landing, and cohere-pairs checks
// its reference corpus out at it, so a refresh of the reference is one edit, to Measure.jsonc.
type Reference struct {
	Tag    string
	Commit string
}

// measureFileName is the file the reference is read from, as its refusals name it, from the repository's root.
const measureFileName = "steward/Measure.jsonc"

// measureReferenceKeys are the keys Measure.jsonc's reference holds, all of them and nothing else: a key steward
// doesn't know may be one Loom reads, so the file is refused rather than read in part.
var measureReferenceKeys = []string{"tag", "tagObject", "commit", "pins"}

// measureReferenceTag is the reference's tag as Measure.jsonc may name it: performance/ and its version, in letters,
// digits, dots, underscores and dashes, so a script that names it reads it back as one word between its quotes.
var measureReferenceTag = regexp.MustCompile(`^performance/[0-9A-Za-z._-]+$`)

// wholeCommit is a commit as Measure.jsonc names one: all 40 of its hex digits, in lower case, as git prints them.
var wholeCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// measureReference is the embedded Measure.jsonc's reference, read once (measureReferenceOf).
var measureReference = sync.OnceValues(func() (Reference, error) {
	return measureReferenceOf(measureFile)
})

// MeasureReference is the reference steward/Measure.jsonc names, as the binary embeds it. A file that doesn't read is
// an error in its own words, naming what, and every caller refuses on it before it resolves or checks out anything.
func MeasureReference() (Reference, error) {
	return measureReference()
}

// measureReferenceOf reads contents, a Measure.jsonc, into the reference it names: its tag and the commit the tag
// peels to. It reads strictly, as Loom does: the file holds reference alone, the reference exactly
// measureReferenceKeys, its tag measureReferenceTag, its tagObject and commit whole commits, and each of its pins a
// path and a whole commit. Anything else is refused, naming what, never read as a default.
func measureReferenceOf(contents []byte) (Reference, error) {
	refused := func(format string, arguments ...any) (Reference, error) {
		return Reference{}, fmt.Errorf(measureFileName+" doesn't read: "+format, arguments...)
	}
	standard, standardError := jsonc.Standardize(contents)
	if standardError != nil {
		return refused("%v", standardError)
	}
	members, membersError := jsonc.ObjectMembers(standard, "the file")
	if membersError != nil {
		return refused("%v", membersError)
	}
	if _, found := members["reference"]; !found || len(members) != 1 {
		return refused("it holds %s, where it holds reference alone", strings.Join(slices.Sorted(maps.Keys(members)),
			", "))
	}
	reference, referenceError := jsonc.ObjectMembers(members["reference"], "its reference")
	if referenceError != nil {
		return refused("%v", referenceError)
	}
	if keys := slices.Sorted(maps.Keys(reference)); !slices.Equal(keys, slices.Sorted(slices.Values(
		measureReferenceKeys))) {
		return refused("its reference holds %s, where it holds %s", strings.Join(keys, ", "),
			strings.Join(measureReferenceKeys, ", "))
	}
	said := map[string]string{}
	for _, key := range []string{"tag", "tagObject", "commit"} {
		var value string
		if decodeError := json.Unmarshal(reference[key], &value); decodeError != nil {
			return refused("its reference's %s is %s, not a string", key, reference[key])
		}
		said[key] = value
	}
	if !measureReferenceTag.MatchString(said["tag"]) {
		return refused("its reference's tag is %q, where a tag is performance/ and its version", said["tag"])
	}
	for _, key := range []string{"tagObject", "commit"} {
		if !wholeCommit.MatchString(said[key]) {
			return refused("its reference's %s is %q, not a whole commit's 40 hex digits", key, said[key])
		}
	}
	pins, pinsError := jsonc.ObjectMembers(reference["pins"], "its reference's pins")
	if pinsError != nil {
		return refused("%v", pinsError)
	}
	for _, path := range slices.Sorted(maps.Keys(pins)) {
		var pin string
		if decodeError := json.Unmarshal(pins[path], &pin); decodeError != nil || path == "" ||
			!wholeCommit.MatchString(pin) {
			return refused("its reference pins %q at %s, where a pin is a path and a whole commit's 40 hex digits",
				path, pins[path])
		}
	}
	return Reference{Tag: said["tag"], Commit: said["commit"]}, nil
}
