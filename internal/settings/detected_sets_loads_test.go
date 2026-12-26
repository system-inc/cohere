package settings

import (
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
)

// countedSetFiles is set files that count how often each is read.
type countedSetFiles struct {
	fs.ReadFileFS
	reads map[string]int
}

func (files countedSetFiles) ReadFile(name string) ([]byte, error) {
	files.reads[name]++
	return files.ReadFileFS.ReadFile(name)
}

// A project with detected sets is loaded once for each kind of file it can hold, and the sets are read once for all of
// them. What each key reaches is looked up once too, but every configuration then keeps a memo of its own: it fills it
// under a lock of its own, so two files resolved at once by two of them would otherwise write one map together.
//
// Not parallel: it swaps the set files, which every test that reads a set would see.
func TestTheLoadsOfOneProjectShareWhatTheyReadAndNoMemo(test *testing.T) {
	files := countedSetFiles{ReadFileFS: fstest.MapFS{
		"typescript.json": {Data: []byte(`{"rules": {"no-var": "error"}}`)},
		"react.json":      {Data: []byte(`{"extends": "cohere:typescript", "rules": {"react/no-danger": "error"}}`)},
		"next.json": {Data: []byte(
			`{"extends": "cohere:typescript", "rules": {"@next/next/no-img-element": "error"}}`)},
		"tailwind.json": {Data: []byte(
			`{"extends": "cohere:typescript", "rules": {"better-tailwindcss/no-unknown-classes": "error"}}`)},
	}, reads: map[string]int{}}
	settings_chain.ReplaceSetFilesForTest(test, files)
	root := test.TempDir()
	registered := []string{"no-var", "react/no-danger", "@next/next/no-img-element", "no-alert",
		"better-tailwindcss/no-unknown-classes"}
	whole, loadError := LoadDetectedSets(filepath.Join(root, "Cohere.ts"), "", "", registered, DetectedSets{})
	if loadError != nil {
		test.Fatal(loadError)
	}
	for _, set := range []string{"react.json", "next.json", "tailwind.json"} {
		if files.reads[set] != 1 {
			test.Errorf("%s was read %d times for one project, want once", set, files.reads[set])
		}
	}

	configurations := []*Configuration{whole}
	for _, variant := range whole.detectedSets.variants {
		configurations = append(configurations, variant)
	}
	if len(configurations) != 5 {
		test.Fatalf("the project has %d configurations, want the whole one and four kinds of file", len(configurations))
	}
	for index, configuration := range configurations {
		if len(configuration.reach.byKey) == 0 {
			test.Errorf("configuration %d kept nothing of what the load looked up", index)
		}
		if _, isHeld := configuration.reach.byKey["nexus/no-alert"]; isHeld {
			test.Errorf("configuration %d holds a key only another one asked for, so they share a memo", index)
		}
		configuration.reach.of("nexus/no-alert")
	}
}
