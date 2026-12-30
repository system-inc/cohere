package gitignore

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/disk_reads"
)

// What a matcher looked for is named by what it found then, whatever the disk holds since, and a `.gitignore` it never
// asked for is not named at all: git reads none in a folder a rule already excludes. A listing that shows a folder
// holds no `.gitignore` is an answer as good as a look.
func TestWhatAMatcherLookedForIsNamedAsItFoundIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, contents := range map[string]string{
		".gitignore": "out/\n", ".git/info/exclude": "stray\n", "out/.gitignore": "deep\n", "with/.gitignore": "one\n",
		"without/file": "", "listed/file": "",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	reads := disk_reads.New()
	matcher, newError := NewThrough(reads, root)
	if newError != nil {
		test.Fatal(newError)
	}
	listing := func(directory string) ([]fs.DirEntry, bool) {
		if directory != filepath.Join(root, "listed") {
			return nil, false
		}
		entries, readError := os.ReadDir(directory)
		return entries, readError == nil
	}
	for _, directory := range []string{"out", "with", "without", "listed"} {
		if _, enterError := matcher.WithListing(listing).Enter(directory); enterError != nil {
			test.Fatal(enterError)
		}
	}
	// Moved after the look, each the other way.
	if removeError := os.RemoveAll(filepath.Join(root, ".git", "info")); removeError != nil {
		test.Fatal(removeError)
	}
	if writeError := os.WriteFile(filepath.Join(root, "without", ".gitignore"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	exclude := filepath.Join(root, filepath.FromSlash(ExcludeFile))
	asked := []string{exclude}
	for _, directory := range []string{"", "out", "with", "without", "listed"} {
		asked = append(asked, filepath.Join(root, directory, IgnoreFileName))
	}
	var got []LookedFor
	for _, path := range asked {
		got = AppendLookedFor(got, reads, path)
	}
	want := []LookedFor{
		{Path: exclude, WasThere: true},
		{Path: filepath.Join(root, IgnoreFileName), WasThere: true},
		{Path: filepath.Join(root, "with", IgnoreFileName), WasThere: true},
		{Path: filepath.Join(root, "without", IgnoreFileName)},
		{Path: filepath.Join(root, "listed", IgnoreFileName)},
	}
	if !slices.Equal(got, want) {
		test.Errorf("the matcher looked for %v, want %v", got, want)
	}
}

// A matcher names the files outside the tree its answers rest on, a worktree's in the git directory its `.git` file
// points to, and says so where it gave up before it looked at the index.
func TestAMatcherNamesItsRepositorysOwnFiles(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		files map[string]string
		want  []LookedFor
	}{
		{"no repository", map[string]string{"tree/file": ""}, nil},
		{
			"a clone with neither file",
			map[string]string{"tree/.git/HEAD": ""},
			[]LookedFor{{Path: "tree/.git/info/exclude"}, {Path: "tree/.git/index"}},
		},
		{
			"a worktree",
			map[string]string{
				"tree/.git":                          "gitdir: ../main/.git/worktrees/tree\n",
				"main/.git/worktrees/tree/commondir": "../..\n",
				"main/.git/info/exclude":             "stray\n",
			},
			[]LookedFor{
				{Path: "tree/.git", WasThere: true},
				{Path: "main/.git/info/exclude", WasThere: true},
				{Path: "main/.git/worktrees/tree/index"},
			},
		},
		{
			"a .git file that names no git directory",
			map[string]string{"tree/.git": ""},
			[]LookedFor{{Path: "tree/.git", WasThere: true}},
		},
		{
			"an object format the reader doesn't know",
			map[string]string{"tree/.git/config": "[extensions]\n\tobjectFormat = sha512\n", "tree/.git/index": "DIRC"},
			[]LookedFor{{Path: "tree/.git/info/exclude"}, {Path: "tree/.git/index", NeverAsked: true}},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			base := test.TempDir()
			writeTree(test, base, row.files)
			matcher, newError := NewThrough(disk_reads.New(), filepath.Join(base, "tree"))
			if newError != nil {
				test.Fatal(newError)
			}
			var want []LookedFor
			for _, file := range row.want {
				file.Path = filepath.Join(base, filepath.FromSlash(file.Path))
				want = append(want, file)
			}
			if got := matcher.RepositoryFiles(); !slices.Equal(got, want) {
				test.Errorf("the repository's files are %v, want %v", got, want)
			}
		})
	}
}
