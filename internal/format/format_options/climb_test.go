package format_options

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// The climb for a folder's options says every file it asked for above a root, as the disk has them: in each folder up
// to the one that ends it, the settings, the `.git` that would end it there, the package.json it reads and each file
// it refuses. A folder at or below the root is the walk's own to say.
func TestTheClimbSaysEachFileItAskedFor(test *testing.T) {
	test.Parallel()
	settings := settings_fixture.CohereTypeScript(`{"format": {"tabWidth": 2}}`)
	asked := []string{"Cohere.ts", ".git", "package.json", "Cohere.jsonc", "CohereSettings.json", ".prettierrc",
		".prettierrc.json", "prettier.config.mjs", ".prettierrc.toml"}
	for _, row := range []struct {
		name  string
		files map[string]string
		// climbed is each folder asked above the root, relative to the tree's top, and there is what of asked is in it.
		climbed map[string][]string
		// goesOn is whether the climb leaves the tree, on up to the top of the disk.
		goesOn bool
	}{
		{"to its repository's root, with no settings", map[string]string{"one/.git/HEAD": "", "one/package.json": "{}"},
			map[string][]string{"one": {".git", "package.json"}, "one/two": nil}, false},
		{"to its repository's settings", map[string]string{"one/.git/HEAD": "", "one/Cohere.ts": settings,
			"one/two/package.json": "{}"},
			map[string][]string{"one": {"Cohere.ts", ".git"}, "one/two": {"package.json"}}, false},
		{"to the nearest settings, in no repository", map[string]string{"one/Cohere.ts": settings},
			map[string][]string{"one": {"Cohere.ts"}, "one/two": nil}, false},
		{"to the top of the disk, with no settings", nil,
			map[string][]string{".": nil, "one": nil, "one/two": nil}, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			top := test.TempDir()
			root := filepath.Join(top, "one", "two", "root")
			if makeError := os.MkdirAll(filepath.Join(root, "source"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			for name, contents := range row.files {
				writeFile(test, filepath.Join(top, filepath.FromSlash(name)), contents)
			}
			resolver := NewResolver()
			// A folder below the root first, whose climb the root's own answer is then remembered from.
			for _, directory := range []string{filepath.Join(root, "source"), root} {
				resolution, resolveError := resolver.Resolve(directory)
				if resolveError != nil {
					test.Fatal(resolveError)
				}
				read, missing := resolution.Climb.LookedForAbove(root)
				var folders []string
				for _, path := range slices.Concat(read, missing) {
					if folder := filepath.Dir(path); !slices.Contains(folders, folder) {
						folders = append(folders, folder)
					}
				}
				for climbed, there := range row.climbed {
					folder := filepath.Join(top, filepath.FromSlash(climbed))
					for _, name := range asked {
						path := filepath.Join(folder, name)
						// A `.git` that is there is said by neither.
						wantRead := slices.Contains(there, name) && name != ".git"
						if slices.Contains(read, path) != wantRead ||
							slices.Contains(missing, path) == slices.Contains(there, name) {
							test.Errorf("from %s, %s is read %t and missing %t, want it as the disk has it", directory,
								path, slices.Contains(read, path), slices.Contains(missing, path))
						}
					}
				}
				if row.goesOn != slices.Contains(folders, filepath.Dir(top)) || !row.goesOn &&
					len(folders) != len(row.climbed) {
					test.Errorf("from %s, the climb asked in %v, want %v and on up %t", directory, folders, row.climbed,
						row.goesOn)
				}
			}
		})
	}
}
