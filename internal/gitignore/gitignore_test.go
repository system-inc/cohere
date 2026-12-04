package gitignore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree makes files under root, creating their directories. A name ending in "/" is a directory.
func writeTree(test *testing.T, root string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if createDirectoryError := os.MkdirAll(full, 0o755); createDirectoryError != nil {
				test.Fatal(createDirectoryError)
			}
			continue
		}
		if createDirectoryError := os.MkdirAll(filepath.Dir(full), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(full, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// decide asks the matcher about one path, entering its directory first.
func decide(test *testing.T, matcher *Matcher, relativePath string, isDirectory bool) (bool, Source) {
	test.Helper()
	directory := filepath.ToSlash(filepath.Dir(relativePath))
	if directory == "." {
		directory = ""
	}
	scope, enterError := matcher.Enter(directory)
	if enterError != nil {
		test.Fatalf("entering %q: %v", directory, enterError)
	}
	return scope.Ignored(relativePath, isDirectory)
}

// Each rule gitignore(5) states, decided on one small tree, with the deciding line named.
func TestTheMatcherFollowsGitignoreSemantics(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		".git/info/exclude": "# a comment\nper-repo\nkept-by-gitignore\n",
		".gitignore": strings.Join([]string{
			"*.log",
			"!keep.log",
			"/anchored",
			"build/",
			"docs/generated",
			"\\#literal",
			"\\!bang",
			"trailing   ",
			"escaped\\ ",
			"**/deep/x",
			"vendor/",
			"!vendor/kept",
			"!kept-by-gitignore",
		}, "\n") + "\n",
		"sub/.gitignore":       "!*.log\nlocal\n/rooted\n",
		"sub/inner/.gitignore": "*.tmp\n",
		"build/":               "",
		"sub/build/":           "",
		"vendor/kept":          "",
		"docs/":                "",
		"sub/inner/":           "",
	})
	matcher, newGitignoreError := New(root)
	if newGitignoreError != nil {
		test.Fatal(newGitignoreError)
	}

	cases := []struct {
		path        string
		directory   bool
		wantIgnored bool
		wantSource  string
	}{
		{"app.log", false, true, ".gitignore:1:*.log"},
		{"keep.log", false, false, ".gitignore:2:!keep.log"},
		{"sub/app.log", false, false, "sub/.gitignore:1:!*.log"},
		{"anchored", false, true, ".gitignore:3:/anchored"},
		{"sub/anchored", false, false, ""},
		{"build", true, true, ".gitignore:4:build/"},
		{"build", false, false, ""},
		{"sub/build", true, true, ".gitignore:4:build/"},
		{"docs/generated", false, true, ".gitignore:5:docs/generated"},
		{"sub/docs/generated", false, false, ""},
		{"#literal", false, true, ".gitignore:6:\\#literal"},
		{"!bang", false, true, ".gitignore:7:\\!bang"},
		{"trailing", false, true, ".gitignore:8:trailing"},
		{"escaped ", false, true, ".gitignore:9:escaped\\ "},
		{"deep/x", false, true, ".gitignore:10:**/deep/x"},
		{"a/b/deep/x", false, true, ".gitignore:10:**/deep/x"},
		{"vendor/kept", false, true, ".gitignore:11:vendor/"},
		{"sub/local", false, true, "sub/.gitignore:2:local"},
		{"sub/inner/local", false, true, "sub/.gitignore:2:local"},
		{"sub/rooted", false, true, "sub/.gitignore:3:/rooted"},
		{"sub/inner/rooted", false, false, ""},
		{"sub/inner/a.tmp", false, true, "sub/inner/.gitignore:1:*.tmp"},
		{"sub/a.tmp", false, false, ""},
		{"per-repo", false, true, ".git/info/exclude:2:per-repo"},
		{"sub/per-repo", false, true, ".git/info/exclude:2:per-repo"},
		{"kept-by-gitignore", false, false, ".gitignore:13:!kept-by-gitignore"},
	}
	for _, testCase := range cases {
		ignored, source := decide(test, matcher, testCase.path, testCase.directory)
		gotSource := ""
		if !source.IsZero() {
			gotSource = source.String()
		}
		if ignored != testCase.wantIgnored || gotSource != testCase.wantSource {
			test.Errorf("%s (directory %v): got %v by %q, want %v by %q",
				testCase.path, testCase.directory, ignored, gotSource, testCase.wantIgnored, testCase.wantSource)
		}
	}
}

// A file's byte order mark and each line's carriage return are not part of a pattern.
func TestAByteOrderMarkAndCarriageReturnsAreNotPatternText(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{".gitignore": "\xEF\xBB\xBFfirst\r\nsecond\r\n"})
	matcher, newGitignoreError := New(root)
	if newGitignoreError != nil {
		test.Fatal(newGitignoreError)
	}
	for _, name := range []string{"first", "second"} {
		if ignored, _ := matcher.Ignored(name, false); !ignored {
			test.Errorf("%s is not ignored", name)
		}
	}
}

// What cannot be read faithfully is refused by name, never skipped.
func TestAnIgnoreFileThatCannotBeReadIsRefused(test *testing.T) {
	test.Parallel()
	test.Run("a symbolic link in the tree", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		writeTree(test, root, map[string]string{"patterns": "x\n", "sub/": ""})
		if symlinkError := os.Symlink("../patterns", filepath.Join(root, "sub", ".gitignore")); symlinkError != nil {
			test.Fatal(symlinkError)
		}
		matcher, newGitignoreError := New(root)
		if newGitignoreError != nil {
			test.Fatal(newGitignoreError)
		}
		if _, enterError := matcher.Enter(
			"sub",
		); enterError == nil || !strings.Contains(enterError.Error(), "symbolic link") {
			test.Fatalf("entering a directory whose .gitignore is a link: %v", enterError)
		}
	})
	test.Run("a NUL byte", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		writeTree(test, root, map[string]string{".gitignore": "a\x00b\n"})
		if _, newGitignoreError := New(
			root,
		); newGitignoreError == nil || !strings.Contains(newGitignoreError.Error(), ".gitignore:1") {
			test.Fatalf("a NUL byte: %v", newGitignoreError)
		}
	})
	test.Run("a nested repository", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		writeTree(test, root, map[string]string{"nested/.git/HEAD": "ref: refs/heads/main\n"})
		matcher, newGitignoreError := New(root)
		if newGitignoreError != nil {
			test.Fatal(newGitignoreError)
		}
		if _, enterError := matcher.Enter("nested"); !errors.Is(enterError, ErrorNestedRepository) {
			test.Fatalf("entering a nested repository: %v", enterError)
		}
	})
}

// Asking through the wrong directory's matcher would silently leave out the ignore files between.
func TestAskingOutsideTheMatchersDirectoryPanics(test *testing.T) {
	test.Parallel()
	matcher, newGitignoreError := New(test.TempDir())
	if newGitignoreError != nil {
		test.Fatal(newGitignoreError)
	}
	defer func() {
		if recover() == nil {
			test.Fatal("asking about a/b through the root's matcher did not panic")
		}
	}()
	matcher.Ignored("a/b", false)
}

// A matcher given a listing answers from it only what the listing shows is absent (#g3046x5): a directory
// whose listing holds no `.gitignore` or `.git` is entered without asking the disk, and one whose listing
// names either is read from the disk as before. The disk here disagrees with the listing on purpose, so each
// answer shows which of the two was read.
func TestAListingAnswersOnlyForWhatItShowsAbsent(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"source/.gitignore":     "generated/\n",
		"vendor/.git/HEAD":      "ref: refs/heads/main\n",
		"plain/.gitignore":      "built/\n",
		"plain/deep/.gitignore": "x/\n",
		"unlisted/.gitignore":   "cache/\n",
	})
	listings := map[string][]os.DirEntry{}
	for _, directory := range []string{"source", "vendor", "plain"} {
		entries, readDirectoryError := os.ReadDir(filepath.Join(root, directory))
		if readDirectoryError != nil {
			test.Fatal(readDirectoryError)
		}
		listings[filepath.Join(root, directory)] = entries
	}
	// source's listing and vendor's are read before a `.gitignore` and a `.git` the disk holds: the listing
	// shows neither.
	listings[filepath.Join(root, "source")] = nil
	listings[filepath.Join(root, "vendor")] = nil
	listings[filepath.Join(root, "plain", "deep")] = nil
	plain, newGitignoreError := New(root)
	if newGitignoreError != nil {
		test.Fatal(newGitignoreError)
	}
	listed := plain.WithListing(func(directory string) ([]os.DirEntry, bool) {
		entries, present := listings[directory]
		return entries, present
	})

	if ignored, _ := decide(test, plain, "source/generated", true); !ignored {
		test.Fatal("the fixture's source/.gitignore does not ignore source/generated on disk")
	}
	if ignored, _ := decide(test, listed, "source/generated", true); ignored {
		test.Error("a listing showing source holds no .gitignore was not read: its patterns were applied")
	}
	if _, enterError := plain.Enter("vendor"); !errors.Is(enterError, ErrorNestedRepository) {
		test.Fatalf("the fixture's vendor is not refused on disk: %v", enterError)
	}
	if _, enterError := listed.Enter("vendor"); enterError != nil {
		test.Errorf("a listing showing vendor holds no .git was not read: %v", enterError)
	}
	// Named in its listing, or not listed at all: the disk is asked, as without a listing.
	for _, path := range []string{"plain/built", "unlisted/cache"} {
		if ignored, _ := decide(test, listed, path, true); !ignored {
			test.Errorf(
				"%s: a .gitignore the listing names, or in a directory it does not hold, was not read from the disk",
				path,
			)
		}
	}
	// A matcher Enter makes keeps the listing: plain/deep's `.gitignore` is on disk, and its listing shows none.
	scope, enterError := listed.Enter("plain")
	if enterError != nil {
		test.Fatal(enterError)
	}
	if ignored, _ := decide(test, scope, "plain/deep/x", true); ignored {
		test.Error("a matcher Enter made dropped the listing: plain/deep/.gitignore was read from the disk")
	}
}
