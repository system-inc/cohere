package settings

import (
	"crypto/sha256"
	"path/filepath"
	"testing"
)

// The files the tests below give sets to, by path from the root.
const (
	fingerprintComponent = "source/Button.tsx"
	fingerprintOther     = "source/Other.tsx"
	fingerprintRoute     = "app/page.ts"
	fingerprintLayout    = "app/layout.ts"
	fingerprintServer    = "server/index.ts"
)

// fingerprintedSets is the detected sets' configuration of a project at root whose files in react get cohere:react and
// those in next cohere:next, keeping kept as its settings fingerprint.
func fingerprintedSets(
	test *testing.T,
	root string,
	kept [sha256.Size]byte,
	react []string,
	next []string,
) *Configuration {
	test.Helper()
	detection := DetectedSets{ReactFiles: map[string]bool{}, NextFiles: map[string]bool{}}
	for _, name := range react {
		detection.ReactFiles[filepath.Join(root, name)] = true
	}
	for _, name := range next {
		detection.NextFiles[filepath.Join(root, name)] = true
	}
	loaded, loadError := LoadDetectedSets(filepath.Join(root, "Cohere.ts"), "", "", nil, detection)
	if loadError != nil {
		test.Fatal(loadError)
	}
	loaded.KeepSettingsFingerprint(kept)
	return loaded
}

// A file's settings fingerprint holds the per-file sets the file itself gets and no other file's (#p607bhs): a file
// leaving cohere:react or cohere:next moves its own alone, and the configuration's fingerprint moves every file's.
//
// Not parallel: withDetectedSetsForTest swaps the package-level detected sets for the length of the test.
func TestAFilesFingerprintHoldsItsOwnSetsAlone(test *testing.T) {
	withDetectedSetsForTest(test)
	root := test.TempDir()
	kept := sha256.Sum256([]byte("settings"))
	react, next := []string{fingerprintComponent, fingerprintOther}, []string{fingerprintRoute, fingerprintLayout}
	before := fingerprintedSets(test, root, kept, react, next)
	files := []string{fingerprintComponent, fingerprintOther, fingerprintRoute, fingerprintLayout, fingerprintServer}
	for _, row := range []struct {
		name  string
		after *Configuration
		moved map[string]bool
	}{
		{"nothing", fingerprintedSets(test, root, kept, react, next), map[string]bool{}},
		{"a component left cohere:react", fingerprintedSets(test, root, kept, react[1:], next),
			map[string]bool{fingerprintComponent: true}},
		{"a route left cohere:next", fingerprintedSets(test, root, kept, react, next[1:]),
			map[string]bool{fingerprintRoute: true}},
		{"a settings file's bytes", fingerprintedSets(test, root, sha256.Sum256([]byte("others")), react, next),
			map[string]bool{fingerprintComponent: true, fingerprintOther: true, fingerprintRoute: true,
				fingerprintLayout: true, fingerprintServer: true}},
	} {
		for _, name := range files {
			path := filepath.Join(root, name)
			if moved := before.SettingsFingerprintFor(path) != row.after.SettingsFingerprintFor(path); moved !=
				row.moved[name] {
				test.Errorf("%s changed: %s's fingerprint moved is %t, want %t", row.name, name, moved, row.moved[name])
			}
		}
	}
	unkept := fingerprintedSets(test, root, [sha256.Size]byte{}, react, next)
	if fingerprint := unkept.SettingsFingerprintFor(filepath.Join(root, fingerprintComponent)); fingerprint !=
		[sha256.Size]byte{} {
		test.Errorf("a configuration that kept no fingerprint gives %x, want zero", fingerprint)
	}
}

// A file of a nested repository has the sets that repository's detection gave it, looked up by the path it resolves
// through, absolute, however the asker spells it.
//
// Not parallel: withDetectedSetsForTest swaps the package-level detected sets for the length of the test.
func TestANestedFilesFingerprintHoldsTheSetsItResolvesThrough(test *testing.T) {
	withDetectedSetsForTest(test)
	root := test.TempDir()
	library := filepath.Join(root, "library")
	kept := sha256.Sum256([]byte("settings"))
	run := fingerprintedSets(test, root, kept, nil, nil)
	nested := fingerprintedSets(test, library, kept, []string{fingerprintComponent}, nil)
	run.AttachNested([]NestedRepository{{
		Directory: library, SettingsFile: filepath.Join(library, "Cohere.ts"), Configuration: nested,
	}})
	component, server := "library/"+fingerprintComponent, "library/"+fingerprintServer
	if !run.Resolve(component).Enabled("react/no-danger") || run.Resolve(server).Enabled("react/no-danger") {
		test.Fatal("cohere:react doesn't reach the library's component alone, so this proves nothing")
	}
	if run.SettingsFingerprintFor(component) == run.SettingsFingerprintFor(server) {
		test.Error("the library's component and its server file share a fingerprint, and only one gets cohere:react")
	}
	if run.SettingsFingerprintFor(component) != run.SettingsFingerprintFor(filepath.Join(root, component)) {
		test.Error("the library's component has another fingerprint by its relative path than by its absolute one")
	}
}

// What detection decided for every file alike is no one component's to move: a component leaving a project that keeps
// another says nothing. Whether any file gets a per-file set does, and so does the stylesheet that makes the project
// Tailwind's.
//
// Not parallel: withDetectedSetsForTest swaps the package-level detected sets for the length of the test.
func TestTheDetectionFingerprintNamesNoFileASetAppliesTo(test *testing.T) {
	withDetectedSetsForTest(test)
	root := test.TempDir()
	fingerprint := func(tailwind string, react []string, next []string) string {
		test.Helper()
		loaded := fingerprintedSets(test, root, [sha256.Size]byte{}, react, next)
		loaded.detectedSets.detection.TailwindEntryPoint = tailwind
		return loaded.DetectionFingerprint()
	}
	react, next := []string{fingerprintComponent, fingerprintOther}, []string{fingerprintRoute, fingerprintLayout}
	before := fingerprint("", react, next)
	for _, row := range []struct {
		name  string
		after string
		moved bool
	}{
		{"one component of two left", fingerprint("", react[1:], next), false},
		{"one of Next's two files left", fingerprint("", react, next[1:]), false},
		{"every component left", fingerprint("", nil, next), true},
		{"every file of Next's left", fingerprint("", react, nil), true},
		{"a Tailwind stylesheet was made", fingerprint("app/globals.css", react, next), true},
	} {
		if moved := before != row.after; moved != row.moved {
			test.Errorf("%s: the detection fingerprint moved is %t, want %t", row.name, moved, row.moved)
		}
	}
}
