package registry

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// tailwindPortedOptions are the better-tailwindcss options cohere honors, by rule, keyed by the option
// key a sample sets. The options common to every rule are listed under "*". An option joins this list
// in the commit that ports it, and not before: an option accepted and ignored is worse than one
// refused, because the config loads and the setting silently does nothing (#gj5nm6e).
var tailwindPortedOptions = map[string][]string{
	"*": {"entryPoint", "tailwindConfig", "cwd", "tsconfig", "selectors", "tags"},
	"better-tailwindcss/enforce-canonical-classes": {"collapse", "logical"},
	"better-tailwindcss/enforce-consistent-class-order": {
		"order",
		"unknownClassOrder",
		"unknownClassPosition",
		"componentClassOrder",
		"componentClassPosition",
	},
	"better-tailwindcss/no-unknown-classes":        {"detectComponentClasses"},
	"better-tailwindcss/no-unnecessary-whitespace": {"allowMultiline"},
}

// tailwindAcceptedBefore are the keys cohere's decoders took before any of #gj5nm6e, which a sample
// may set beside a ported one.
var tailwindAcceptedBefore = map[string][]string{
	"*": {"attributes", "callees", "variables"},
	"better-tailwindcss/enforce-canonical-classes":             {"ignore"},
	"better-tailwindcss/no-unknown-classes":                    {"ignore"},
	"better-tailwindcss/enforce-consistent-important-position": {"position"},
	"better-tailwindcss/enforce-consistent-variable-syntax":    {"syntax"},
}

// TestTailwindForwardSamplesLoadOncePorted runs every better-tailwindcss option list that upstream's
// schema accepts (#pd2chkx's forward sweep, which found cohere refusing all of them) through cohere's
// real decoders. A list whose every key is ported (or was accepted before) must load; a list setting
// any option not yet ported must still be refused. The second half is the point as much as the first: it
// is what stops an option from being accepted before it does anything. The lists are option_schema's
// samples, which hold ajv's accepted lists for every rule at the plugin version its generatedFrom names, one set per
// distinct schema with the rules that share it.
func TestTailwindForwardSamplesLoadOncePorted(test *testing.T) {
	test.Parallel()

	data, readError := os.ReadFile(filepath.Join("..", "option_schema", "testdata", "samples.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	// A row is `[elements]` for a list ajv accepts and `[elements, keyword, path]` for one it refuses
	var file struct {
		Sets map[string]struct {
			Rules   []string            `json:"rules"`
			Samples [][]json.RawMessage `json:"samples"`
		} `json:"sets"`
	}
	if decodeError := json.Unmarshal(data, &file); decodeError != nil {
		test.Fatal(decodeError)
	}
	rowsByRule := map[string][][]json.RawMessage{}
	for _, set := range file.Sets {
		for _, ruleName := range set.Rules {
			rowsByRule[ruleName] = set.Samples
		}
	}

	options := OptionsAt(rule.OptionsBase{ConfigurationDirectory: test.TempDir(), ProjectRoot: test.TempDir()})
	loaded, refused := 0, 0
	for ruleName, rows := range rowsByRule {
		if !strings.HasPrefix(ruleName, "better-tailwindcss/") {
			continue
		}
		for _, row := range rows {
			if len(row) != 1 {
				continue
			}
			var elements []json.RawMessage
			if decodeError := json.Unmarshal(row[0], &elements); decodeError != nil {
				test.Fatalf("%s %s: %v", ruleName, row[0], decodeError)
			}
			// The bare severity sets no option, so it says nothing about which are ported
			if len(elements) == 0 {
				continue
			}
			var element map[string]json.RawMessage
			if len(elements) != 1 || json.Unmarshal(elements[0], &element) != nil {
				test.Fatalf("%s %s: each sample is one object element", ruleName, row[0])
			}
			described := ruleName + " " + string(compactJson(test, elements[0]))

			ported := true
			for key := range element {
				ported = ported && isTailwindPorted(ruleName, key)
			}
			_, decodeError := options.Decode(ruleName, elements)
			switch {
			case ported && decodeError != nil:
				test.Errorf("%s: ported, and refused: %v", described, decodeError)
			case !ported && decodeError == nil:
				test.Errorf("%s: not ported, and loaded; it must stay refused until it does what it says", described)
			case ported:
				loaded++
			default:
				refused++
			}
		}
	}
	test.Logf("%d samples load, %d stay refused until their options are ported", loaded, refused)
	if loaded == 0 {
		test.Fatal("no sample loaded, so the ported list is not being exercised")
	}
}

// isTailwindPorted reports whether one rule honors one option key, ported or accepted before.
func isTailwindPorted(ruleName string, key string) bool {
	for _, keys := range []map[string][]string{tailwindPortedOptions, tailwindAcceptedBefore} {
		if slices.Contains(keys["*"], key) || slices.Contains(keys[ruleName], key) {
			return true
		}
	}
	return false
}

// compactJson is a sample's element without whitespace, so a refused value is named one way.
func compactJson(test *testing.T, raw json.RawMessage) []byte {
	test.Helper()
	var compacted bytes.Buffer
	if compactError := json.Compact(&compacted, raw); compactError != nil {
		test.Fatal(compactError)
	}
	return compacted.Bytes()
}
