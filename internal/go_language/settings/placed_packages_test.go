package settings

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// placedEntry is a placedPackages entry that parses, which each refusal below changes in one key.
const placedEntry = `{"files": ["oracles/rules/*/oracle.go"], "module": "tool", "as": "placed_oracle", ` +
	`"tags": ["placedoracle", "extra", "placedoracle"], "reason": "Each oracle imports the tool's internals."}`

// A placed package parses as written, its tags sorted and each once, and every entry that would place nothing, place
// it out of the settings file's directory or somewhere ambiguous, or explain nothing is refused by what is wrong
// (#hkd0np1).
func TestAPlacedPackageParsesAndEveryAmbiguousEntryIsRefused(test *testing.T) {
	test.Parallel()
	placed, parseError := parsePlacedPackages(json.RawMessage("[" + placedEntry + "]"))
	if parseError != nil {
		test.Fatal(parseError)
	}
	if len(placed) != 1 || placed[0].Module != "tool" || placed[0].As != "placed_oracle" ||
		!slices.Equal(placed[0].Files, []string{"oracles/rules/*/oracle.go"}) ||
		!slices.Equal(placed[0].Tags, []string{"extra", "placedoracle"}) {
		test.Errorf("parsed %+v", placed)
	}
	changed := func(from string, to string) string {
		return "[" + strings.Replace(placedEntry, from, to, 1) + "]"
	}
	for name, refused := range map[string]struct{ value, says string }{
		"not a list":      {`{}`, "not a list"},
		"an unknown key":  {changed(`"reason"`, `"why": "x", "reason"`), `"why"`},
		"no files":        {changed(`["oracles/rules/*/oracle.go"]`, `[]`), "no files"},
		"a climbing file": {changed(`oracles/rules`, `../oracles/rules`), "climbs out"},
		"an absolute file": {changed(`"oracles/rules/*/oracle.go"`, `"/oracles/oracle.go"`),
			"not a slash path"},
		"an unclean module":  {changed(`"tool"`, `"tool/"`), "not written cleanly"},
		"no module":          {changed(`"module": "tool", `, ``), `no "module"`},
		"a nested as":        {changed(`"placed_oracle"`, `"placed/oracle"`), "one directory"},
		"a tag that is none": {changed(`"extra"`, `"two words"`), "not a build tag's word"},
		"a blank reason":     {changed(`"Each oracle imports the tool's internals."`, `" "`), "gives no reason"},
		"one place twice": {"[" + placedEntry + ", " + placedEntry + "]",
			"place two packages at tool/placed_oracle"},
	} {
		if _, parseError := parsePlacedPackages(json.RawMessage(refused.value)); parseError == nil ||
			!strings.Contains(parseError.Error(), refused.says) {
			test.Errorf("%s was refused with %v, want it to say %q", name, parseError, refused.says)
		}
	}
}
