package settings_file

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// writeGitMarkers writes each `.git` the tree needs, by the slash path of the directory that holds it: a directory for
// a clone, a gitlink file for a submodule. The resolver asks only whether one is there, so neither holds a repository.
func writeGitMarkers(test *testing.T, root string, clones []string, submodules []string) {
	test.Helper()
	for _, clone := range clones {
		if makeError := os.MkdirAll(filepath.Join(root, filepath.FromSlash(clone), ".git"), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	files := map[string]string{}
	for _, submodule := range submodules {
		files[submodule+"/.git"] = "gitdir: ../.git/modules/" + filepath.Base(submodule) + "\n"
	}
	writeFiles(test, root, files)
}

// A directory anywhere in a repository is governed by the Cohere.ts at the repository's root, there or not, and a
// directory below a submodule's root by the submodule's own, never its parent's, whether or not the submodule keeps
// one: a repository with none is judged by cohere's defaults, and inherits nothing.
func TestARepositorysRootGovernsEveryDirectoryInIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeGitMarkers(test, root, []string{"."}, []string{"library", "bare"})
	writeFiles(test, root, map[string]string{
		"Cohere.ts":                typeScriptSettings("{}"),
		"source/deep/Thing.ts":     "export const thing = 1;\n",
		"library/Cohere.ts":        typeScriptSettings("{}"),
		"library/source/Kept.ts":   "export const kept = 1;\n",
		"bare/source/Defaulted.ts": "export const defaulted = 1;\n",
	})
	resolver := NewGoverningResolver(root)
	for _, expectation := range []struct {
		name      string
		directory string
		boundary  string
		present   bool
	}{
		{"the root itself", ".", ".", true},
		{"a folder of the root's repository", "source/deep", ".", true},
		{"a submodule's root", "library", "library", true},
		{"a folder of a submodule that keeps a Cohere.ts", "library/source", "library", true},
		{"a folder of a submodule that keeps none", "bare/source", "bare", false},
	} {
		governing, governingError := resolver.For(filepath.Join(root, filepath.FromSlash(expectation.directory)))
		if governingError != nil {
			test.Fatalf("%s: %v", expectation.name, governingError)
		}
		boundary := filepath.Join(root, filepath.FromSlash(expectation.boundary))
		if governing.Directory != boundary || governing.File != filepath.Join(boundary, FileName) ||
			governing.Present != expectation.present || !governing.Repository || len(governing.Between) != 0 {
			test.Errorf("%s: got %+v, want the boundary %s, present %t, a repository, nothing between",
				expectation.name, governing, boundary, expectation.present)
		}
	}
}

// A settings file in a plain folder, under either name, is met on the way to the repository's root and named, nearest
// first, and the refusal says which file governs in its place and the override that keeps its scope. A settings file
// at a submodule's root is a boundary and never named.
func TestAPlainFoldersSettingsFileIsMetAndRefused(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeGitMarkers(test, root, []string{"."}, []string{"library"})
	writeFiles(test, root, map[string]string{
		"Cohere.ts":                  typeScriptSettings("{}"),
		"tools/Cohere.ts":            typeScriptSettings("{}"),
		"tools/deep/Cohere.jsonc":    "{}",
		"tools/deep/source/Thing.ts": "export const thing = 1;\n",
		"library/Cohere.ts":          typeScriptSettings("{}"),
	})
	resolver := NewGoverningResolver(root)
	governing, governingError := resolver.For(filepath.Join(root, "tools", "deep", "source"))
	if governingError != nil {
		test.Fatal(governingError)
	}
	want := []string{filepath.Join(root, "tools", "deep", "Cohere.jsonc"), filepath.Join(root, "tools", "Cohere.ts")}
	if governing.Directory != root || !slices.Equal(governing.Between, want) {
		test.Fatalf("got %+v, want the root governing and %v between", governing, want)
	}
	refusal := RefusePlainFolders(governing, root)
	if !errors.Is(refusal, ErrorPlainFolderSettings) {
		test.Fatalf("got %v, want a refusal wrapping ErrorPlainFolderSettings", refusal)
	}
	for _, line := range []string{
		`tools/deep/Cohere.jsonc is not at a repository's root, where cohere reads settings: each file is judged by ` +
			`the Cohere.ts at its repository's root (Cohere.ts), so write its rules there as an override for ` +
			`"tools/deep/**", or delete it`,
		`tools/Cohere.ts is not at a repository's root, where cohere reads settings: each file is judged by the ` +
			`Cohere.ts at its repository's root (Cohere.ts), so write its rules there as an override for "tools/**", ` +
			`or delete it`,
	} {
		if !strings.Contains(refusal.Error(), line) {
			test.Errorf("the refusal does not say %q:\n%v", line, refusal)
		}
	}

	library, libraryError := resolver.For(filepath.Join(root, "library"))
	if libraryError != nil {
		test.Fatal(libraryError)
	}
	if len(library.Between) != 0 || RefusePlainFolders(library, root) != nil {
		test.Errorf("a submodule's own Cohere.ts was met as a plain folder's: %+v", library)
	}
}

// Outside every repository the anchor, the run's project root, stands in for the repository's root, and a folder below
// it holding a settings file is a boundary of its own (#r1wsj43): there is no repository root to refuse it against, so
// the nearest settings file governs, as the format resolver reads it. A folder holding none answers as the anchor.
func TestOutsideEveryRepositoryTheAnchorIsTheBoundary(test *testing.T) {
	test.Parallel()
	anchor := filepath.Join(test.TempDir(), "project")
	writeFiles(test, anchor, map[string]string{
		"Cohere.ts":           typeScriptSettings("{}"),
		"sub/Cohere.ts":       typeScriptSettings("{}"),
		"sub/source/Thing.ts": "export const thing = 1;\n",
		"plain/Thing.ts":      "export const thing = 1;\n",
	})
	resolver := NewGoverningResolver(anchor)
	governing, governingError := resolver.For(filepath.Join(anchor, "sub", "source"))
	if governingError != nil {
		test.Fatal(governingError)
	}
	if governing.Directory != filepath.Join(anchor, "sub") || !governing.Present || governing.Repository ||
		len(governing.Between) != 0 {
		test.Fatalf("got %+v, want sub/ governing itself, not a repository, nothing between", governing)
	}
	plain, plainError := resolver.For(filepath.Join(anchor, "plain"))
	if plainError != nil || plain.Directory != anchor || !plain.Present || len(plain.Between) != 0 {
		test.Errorf("got %+v (%v), want the anchor governing plain/", plain, plainError)
	}
}

// A directory outside the anchor's repository, which a run reaches only through a path alias or a link, answers as
// the anchor does: the other repository was never asked to be judged, and its own Cohere.ts is not read. Outside
// every repository, a directory above the anchor answers as the anchor too.
func TestADirectoryOutsideTheAnchorsRepositoryAnswersAsTheAnchor(test *testing.T) {
	test.Parallel()
	base := test.TempDir()
	writeGitMarkers(test, base, []string{"repository", "other"}, nil)
	writeFiles(test, base, map[string]string{
		"repository/Cohere.ts":       typeScriptSettings("{}"),
		"other/Cohere.ts":            typeScriptSettings("{}"),
		"other/source/Shared.ts":     "export const shared = 1;\n",
		"loose/project/Cohere.ts":    typeScriptSettings("{}"),
		"loose/shared/Shared.ts":     "export const shared = 1;\n",
		"repository/source/Thing.ts": "export const thing = 1;\n",
	})
	resolver := NewGoverningResolver(filepath.Join(base, "repository"))
	governing, governingError := resolver.For(filepath.Join(base, "other", "source"))
	if governingError != nil {
		test.Fatal(governingError)
	}
	if governing.Directory != filepath.Join(base, "repository") || len(governing.Between) != 0 {
		test.Errorf("another repository's directory got %+v, want the anchor's repository's answer", governing)
	}

	looseResolver := NewGoverningResolver(filepath.Join(base, "loose", "project"))
	loose, looseError := looseResolver.For(filepath.Join(base, "loose", "shared"))
	if looseError != nil {
		test.Fatal(looseError)
	}
	if loose.Directory != filepath.Join(base, "loose", "project") || !loose.Present {
		test.Errorf("a directory beside an anchor in no repository got %+v, want the anchor's answer", loose)
	}
}

// A boundary cohere can't read for settings, one holding both of its names, is refused for every directory it
// governs, as every reader refuses it, never read for one of the two.
func TestABoundaryHoldingBothNamesIsRefusedBelowIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeGitMarkers(test, root, []string{"."}, nil)
	writeFiles(test, root, map[string]string{
		"Cohere.ts":       typeScriptSettings("{}"),
		"Cohere.jsonc":    "{}",
		"source/Thing.ts": "export const thing = 1;\n",
	})
	if _, governingError := NewGoverningResolver(root).For(
		filepath.Join(root, "source"),
	); !errors.Is(governingError, ErrorBothSettingsFiles) {
		test.Errorf("got %v, want the refusal of both names", governingError)
	}
}

// An answer is kept for the resolver's life, one run, and a new resolver reads the tree again, so a settings file
// created after a run's first answer is seen by the next run.
func TestAResolverKeepsItsAnswersForOneRun(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeGitMarkers(test, root, []string{"."}, nil)
	writeFiles(test, root, map[string]string{"source/Thing.ts": "export const thing = 1;\n"})
	resolver := NewGoverningResolver(root)
	before, beforeError := resolver.For(filepath.Join(root, "source"))
	if beforeError != nil || before.Present {
		test.Fatalf("got %+v and %v, want no settings file yet", before, beforeError)
	}
	writeFiles(test, root, map[string]string{"Cohere.ts": typeScriptSettings("{}")})
	if kept, keptError := resolver.For(filepath.Join(root, "source")); keptError != nil || kept.Present {
		test.Errorf("the same resolver saw a file created after its answer: %+v, %v", kept, keptError)
	}
	if fresh, freshError := NewGoverningResolver(root).For(filepath.Join(root, "source")); freshError != nil ||
		!fresh.Present {
		test.Errorf("a new resolver did not see the file: %+v, %v", fresh, freshError)
	}
}

// Outside every repository, an anchor with no settings file of its own is governed by the nearest one above it, as the
// format walk and the Go census read it before there were boundaries, and the folders between are no plain folders.
func TestOutsideEveryRepositoryTheNearestSettingsAboveTheAnchorGovern(test *testing.T) {
	test.Parallel()
	base := test.TempDir()
	writeFiles(test, base, map[string]string{
		"Cohere.ts":            typeScriptSettings("{}"),
		"tools/bench/go.mod":   "module example.com/bench\n",
		"tools/bench/source/a": "",
	})
	anchor := filepath.Join(base, "tools", "bench")
	governing, governingError := NewGoverningResolver(anchor).For(filepath.Join(anchor, "source"))
	if governingError != nil {
		test.Fatal(governingError)
	}
	if governing.Directory != base || !governing.Present || governing.Repository || len(governing.Between) != 0 {
		test.Errorf("got %+v, want the nearest settings above the anchor, %s, nothing between", governing, base)
	}
}

// A resolver that reads the run's listings answers every folder as one that asks the disk does, and takes a listing's
// word: with the plain folder's settings file left out of its folder's listing, nothing is met there.
func TestAResolverWithListingsAnswersAsTheDiskDoes(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeGitMarkers(test, root, []string{"."}, []string{"library"})
	writeFiles(test, root, map[string]string{
		"Cohere.ts":                  typeScriptSettings("{}"),
		"tools/Cohere.ts":            typeScriptSettings("{}"),
		"tools/deep/Cohere.jsonc":    "{}",
		"tools/deep/source/Thing.ts": "export const thing = 1;\n",
		"library/source/Kept.ts":     "export const kept = 1;\n",
	})
	leftOut := ""
	listing := func(directory string) ([]os.DirEntry, bool) {
		entries, readDirectoryError := os.ReadDir(directory)
		return slices.DeleteFunc(entries, func(entry os.DirEntry) bool {
			return filepath.Join(directory, entry.Name()) == leftOut
		}), readDirectoryError == nil
	}
	for _, folder := range []string{".", "tools", "tools/deep", "tools/deep/source", "library", "library/source"} {
		directory := filepath.Join(root, filepath.FromSlash(folder))
		asked, askedError := NewGoverningResolver(root).For(directory)
		listed, listedError := NewGoverningResolver(root).WithListing(listing).For(directory)
		if askedError != nil || listedError != nil || !reflect.DeepEqual(asked, listed) {
			test.Errorf("%s: %+v, %v from listings and %+v, %v from the disk", folder, listed, listedError, asked,
				askedError)
		}
	}
	leftOut = filepath.Join(root, "tools", "Cohere.ts")
	governing, governingError := NewGoverningResolver(root).WithListing(listing).For(filepath.Join(root, "tools"))
	if governingError != nil || len(governing.Between) != 0 {
		test.Errorf("met %v, %v, though the folder's listing names no settings file", governing.Between, governingError)
	}
	leftOut = filepath.Join(root, "library", ".git")
	governing, governingError = NewGoverningResolver(root).WithListing(listing).For(filepath.Join(root, "library"))
	if governingError != nil || governing.Directory != root {
		test.Errorf("governed from %s, %v, though the folder's listing names no .git", governing.Directory,
			governingError)
	}
}
