package settings_file

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/testing/git_index_testing"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// The Swift block reader's walk honours the ignores every reader of the repository honours (#r1wsj43): a Package.swift
// under a folder git's rules leave out, by a .gitignore or the exclude file, or one the governing chain's
// ignorePatterns name, whole or by its own path, justifies no swift block. One the index tracks under an ignored folder
// is git's own file, `git add -f`, and does. The walk names what it listed and each ignore file it asked for,
// the repository's own among them, for the run cache.
func TestTheSwiftBlockReadersWalkHonoursTheRepositorysIgnores(test *testing.T) {
	test.Parallel()
	const manifest = "// swift-tools-version:6.0\n"
	for _, row := range []struct {
		name           string
		files          map[string]string
		ignorePatterns []string
		tracked        []string
		governs        bool
	}{
		{"a package in a plain folder", map[string]string{"tools/Package.swift": manifest}, nil, nil, true},
		{"a package under a folder .gitignore leaves out", map[string]string{
			".gitignore":           "vendor/\n",
			"vendor/Package.swift": manifest,
		}, nil, nil, false},
		{"a package under a folder the exclude file leaves out", map[string]string{
			".git/info/exclude":    "vendor/\n",
			"vendor/Package.swift": manifest,
		}, nil, nil, false},
		{"a package under a folder ignorePatterns take whole", map[string]string{
			"vendor/Package.swift": manifest,
		}, []string{"vendor/**"}, nil, false},
		{"a package ignorePatterns name by its path", map[string]string{
			"tools/Package.swift": manifest,
		}, []string{"tools/Package.swift"}, nil, false},
		{"a package the index tracks under an ignored folder", map[string]string{
			".gitignore":           "vendor/\n",
			"vendor/Package.swift": manifest,
		}, nil, []string{"vendor/Package.swift"}, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			if writeError := written_repository.Write(root); writeError != nil {
				test.Fatal(writeError)
			}
			for name, contents := range row.files {
				path := filepath.Join(root, name)
				if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			if len(row.tracked) > 0 {
				if writeError := git_index_testing.Write(
					filepath.Join(root, ".git"),
					row.tracked...,
				); writeError != nil {
					test.Fatal(writeError)
				}
			}
			search, searchError := SearchSwiftProject(root, row.ignorePatterns)
			if searchError != nil {
				test.Fatal(searchError)
			}
			if search.Found != row.governs {
				test.Errorf("governs %t, want %t", search.Found, row.governs)
			}
			if !slices.Contains(search.Directories, root) {
				test.Errorf("the walk names %v, want the root listed", search.Directories)
			}
			for _, name := range []string{gitignore.IgnoreFileName, gitignore.ExcludeFile, ".git/index"} {
				path := filepath.Join(root, filepath.FromSlash(name))
				if !slices.ContainsFunc(search.IgnoreFiles, func(ignoreFile gitignore.LookedFor) bool {
					return ignoreFile.Path == path && !ignoreFile.NeverAsked
				}) {
					test.Errorf("the walk names %v, want %s as it was found", search.IgnoreFiles, name)
				}
			}
			if len(row.tracked) > 0 && search.Index == "" {
				test.Errorf("the walk read the index, and names none for the run cache to key")
			}
		})
	}
}
