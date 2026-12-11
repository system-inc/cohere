package settings_file

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIgnoredKeyWithoutAReasonIsRefused is the guard on the guard.
//
// The escape hatch for an unimplemented key is to record it as deliberately ignored. That hatch is
// only worth anything if using it costs a sentence of justification -- otherwise the fix for this
// error is to add a name to a map, which is the same silence with one more step.
//
// The map is package state rather than a parameter, so this exercises the check by adding an entry
// with an empty reason and removing it again. That is a mutation of shared state in a test, and it
// is done here rather than by restructuring the maps because the alternative is threading a
// parameter through `ReadLayers` for the sole benefit of this assertion.
// Not parallel: it adds an entry to the package's ignoredTopLevelKeys map, which ReadLayers reads for every
// top-level key it does not parse.
func TestIgnoredKeyWithoutAReasonIsRefused(test *testing.T) {
	const key = "keyRecordedWithNoReason"
	ignoredTopLevelKeys[key] = ""
	test.Cleanup(func() { delete(ignoredTopLevelKeys, key) })

	directory := test.TempDir()
	path := filepath.Join(directory, "Cohere.jsonc")
	contents := `{"rules": {"a-rule": "error"}, "keyRecordedWithNoReason": true}`
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing the config: %v", writeError)
	}

	_, loadError := SourcesOf(path)
	if loadError == nil {
		test.Fatal("a key listed as ignored with no reason loaded successfully; an entry with no " +
			"reason says only that somebody wanted the config to load")
	}
	if !strings.Contains(loadError.Error(), "no reason") {
		test.Errorf("the error does not say the reason is what is missing: %v", loadError)
	}
}

// TestEveryIgnoredKeyCarriesAReason holds the map itself to the standard the guard enforces.
//
// The test above proves an empty reason is refused at load time, which only helps if someone
// actually loads a config carrying that key. This asserts the invariant directly, so an entry added
// with no reason fails immediately rather than whenever a config happens to use it.
func TestEveryIgnoredKeyCarriesAReason(test *testing.T) {
	test.Parallel()
	if len(ignoredTopLevelKeys) == 0 {
		test.Fatal("no ignored keys are recorded, so this test asserts nothing")
	}
	for key, reason := range ignoredTopLevelKeys {
		if strings.TrimSpace(reason) == "" {
			test.Errorf("ignored key %q carries no reason", key)
		}
	}
}

// TestPluginsIsParsedRatherThanIgnored records that one of the three dropped keys is now implemented.
//
// `plugins` was discarded, then recorded as deliberately ignored, and is now parsed and acted on.
// Each of those is a different state and only the last is correct, so this asserts the current one
// rather than leaving the transition implicit. It also documents why `plugins` is absent from the
// known-dirty control below: it left that population by being fixed.
func TestPluginsIsParsedRatherThanIgnored(test *testing.T) {
	test.Parallel()
	if !parsedTopLevelKeys["plugins"] {
		test.Error("`plugins` is not parsed; it was implemented under #0ympke3 and a config declaring " +
			"it would be refused rather than honoured")
	}
	if _, ignored := ignoredTopLevelKeys["plugins"]; ignored {
		test.Error("`plugins` is recorded as deliberately ignored AND parsed; one of the two is stale " +
			"and a reader cannot tell which describes the behaviour")
	}
}

// TestTheThreeRealKeysWouldHaveBeenCaught is the known-dirty control.
//
// The refusal test above uses a synthetic key, which proves the mechanism and not that it would have
// caught the defect that motivated it. This runs the guard against the three keys that were actually
// being discarded from the live config -- `plugins`, `jsPlugins` and `settings` -- with each one
// temporarily removed from the ignored set, so a reader can see the guard produce the finding rather
// than trust that it would have.
//
// Without a control like this, the guard and a guard that fires only on names nobody uses look
// identical from a green suite.
// Not parallel: its subtests delete entries from the package's ignoredTopLevelKeys map, which ReadLayers reads
// for every top-level key it does not parse.
func TestTheThreeRealKeysWouldHaveBeenCaught(test *testing.T) {
	// `plugins` and `settings` were two of these and are no longer: each is implemented now, so it is
	// parsed rather than ignored and the decay guard below correctly refused to keep testing it
	// (`settings` since #gj5nm6e, read for better-tailwindcss). Removed here rather than by weakening
	// the guard, which is the whole point of the guard.
	for _, key := range []string{"jsPlugins"} {
		// Not parallel: each one deletes and restores an entry in the package's ignoredTopLevelKeys map, so
		// two at once would write the same map.
		test.Run(key, func(test *testing.T) {
			reason, recorded := ignoredTopLevelKeys[key]
			if !recorded {
				test.Fatalf("%q is no longer recorded as ignored, so this control is testing a key "+
					"that is not the one that was being dropped; either it was implemented, in "+
					"which case remove it from this list, or the entry was deleted", key)
			}
			delete(ignoredTopLevelKeys, key)
			test.Cleanup(func() { ignoredTopLevelKeys[key] = reason })

			directory := test.TempDir()
			path := filepath.Join(directory, "Cohere.jsonc")
			contents := `{"rules": {"a-rule": "error"}, "` + key + `": ["something"]}`
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatalf("writing the config: %v", writeError)
			}

			_, loadError := SourcesOf(path)
			if loadError == nil {
				test.Fatalf("a config declaring %q loaded successfully with the key unaccounted for; "+
					"this is the exact state the live config was in and nothing reported it", key)
			}
			if !strings.Contains(loadError.Error(), key) {
				test.Errorf("the error does not name %q: %v", key, loadError)
			}
		})
	}
}
