package sets_test

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/sets"
)

// lowercaseRoleSegments are role segments spelled in lowercase, each with its spelling as its kind (#jgqqgmw, #m0o).
var lowercaseRoleSegments = map[string]string{".test.": ".Test.", ".generated.": ".Generated."}

// A set names a test or generated file by its role segment spelled as its kind, `.Test.` and `.Generated.`, never in
// lowercase (#jgqqgmw). Globs match by case and nothing in cohere reads the lowercase spelling, so a lowercase glob
// would scope its override to names nexus/consistency-require-pascal-case-file-name refuses. A set holds a `files` list
// only in its overrides.
func TestNoSetGlobSpellsARoleSegmentInLowercase(test *testing.T) {
	test.Parallel()
	lists := 0
	walkError := fs.WalkDir(sets.Files, ".", func(path string, entry fs.DirEntry, entryError error) error {
		if entryError != nil || entry.IsDir() || !strings.HasSuffix(path, ".json") {
			return entryError
		}
		contents, readError := fs.ReadFile(sets.Files, path)
		if readError != nil {
			return readError
		}
		var set struct {
			Overrides []struct {
				Files []string `json:"files"`
			} `json:"overrides"`
		}
		if unmarshalError := json.Unmarshal(contents, &set); unmarshalError != nil {
			return unmarshalError
		}
		for _, override := range set.Overrides {
			lists++
			for _, glob := range override.Files {
				for lowercase, spelled := range lowercaseRoleSegments {
					if strings.Contains(glob, lowercase) {
						test.Errorf("%s names %q, a role segment in lowercase: spell it %q", path, glob, spelled)
					}
				}
			}
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if lists == 0 {
		test.Fatal("no set holds an override, so nothing was checked: the embedded tree did not load")
	}
}
