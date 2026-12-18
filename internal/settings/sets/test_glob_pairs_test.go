package sets_test

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/sets"
)

// rolePairs are each role segment a set's globs name, by its lowercase spelling every house wrote and the PascalCase
// spelling a role segment is spelled as now (#jgqqgmw, #m0o).
var rolePairs = map[string]string{".test.": ".Test.", ".generated.": ".Generated."}

// A set names a test or generated file by both spellings of its role segment while houses hold both (#jgqqgmw).
// Globs match by case, so a list that names one spelling alone would drop every override it carries from a house
// renamed to the other, and the house would go red the moment its rename lands. So every override's `files` list
// naming one spelling names the other beside it, glob for glob. A set holds a `files` list only in its overrides.
func TestEveryRoleGlobInASetNamesBothSpellings(test *testing.T) {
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
				for lower, upper := range rolePairs {
					for spelling, twin := range map[string]string{lower: upper, upper: lower} {
						twinGlob := strings.Replace(glob, spelling, twin, 1)
						if strings.Contains(glob, spelling) && !slices.Contains(override.Files, twinGlob) {
							test.Errorf("%s names %q without %q beside it", path, glob, twinGlob)
						}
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
