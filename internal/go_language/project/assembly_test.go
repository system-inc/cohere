package project

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// The census holds each `.s` file of a package, and each C file and header, apart from its Go files, judged by the same
// ignore rules: git's leaves one out with the line that did, and an ignorePatterns entry another. One go never reads is
// counted nowhere: with a name that starts with a dot or an underscore, below testdata, or in a directory with no Go
// file.
func TestTakeCensusHoldsAPackagesAssemblyApart(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if writeError := writeFiles(root, map[string]string{
		"go.mod": "module example.com/assembly\n\ngo 1.25\n", ".gitignore": "scratch.s\nscratch.c\n",
		"frame/frame.go": "package frame\n", "frame/frame_arm64.s": "", "frame/frame_amd64.s": "",
		"frame/scratch.s": "", "frame/_draft.s": "", "frame/.draft.s": "", "frame/native.S": "",
		"frame/frame.h": "", "frame/scratch.c": "", "frame/_draft.h": "", "vendored/vendored.h": "",
		"alone/alone.h":             "",
		"frame/testdata/fixture.go": "package testdata\n", "frame/testdata/fixture.s": "",
		"vendored/vendored.go": "package vendored\n", "vendored/vendored.s": "", "alone/alone.s": "",
	}); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	workspace, readError := ReadWorkspace(root)
	if readError != nil {
		test.Fatal(readError)
	}
	settingsFile := filepath.Join(root, "Cohere.ts")
	census, censusError := TakeCensus(workspace, settings_file.IgnoreScope{From: root, File: settingsFile,
		Entries: []settings_file.IgnoreEntry{{Pattern: "vendored/*.s", Kind: settings_file.IgnoreKindThirdParty},
			{Pattern: "vendored/*.h", Kind: settings_file.IgnoreKindThirdParty}}})
	if censusError != nil {
		test.Fatal(censusError)
	}
	inRoot := func(names ...string) []string {
		paths := make([]string, 0, len(names))
		for _, name := range names {
			paths = append(paths, filepath.Join(root, filepath.FromSlash(name)))
		}
		return paths
	}
	if want := inRoot("frame/frame.go", "vendored/vendored.go"); !slices.Equal(census.Files, want) {
		test.Errorf("the Go files are %q, want %q", census.Files, want)
	}
	want := inRoot("frame/frame_amd64.s", "frame/frame_arm64.s", "frame/scratch.s", "vendored/vendored.s")
	if !slices.Equal(census.Assembly.Files, want) {
		test.Errorf("the assembly is %q, want %q", census.Assembly.Files, want)
	}
	if ours := inRoot("frame/frame_amd64.s", "frame/frame_arm64.s"); !slices.Equal(census.Assembly.Ours, ours) {
		test.Errorf("the assembly that is ours is %q, want %q", census.Assembly.Ours, ours)
	}
	excluded := []Exclusion{
		{File: inRoot("frame/scratch.s")[0], Reason: IgnoredByGit, Source: ".gitignore:1"},
		{File: inRoot("vendored/vendored.s")[0], Reason: "excluded by ignorePatterns, ThirdParty",
			Source: `Cohere.ts "vendored/*.s"`},
	}
	if !slices.Equal(census.Assembly.Excluded, excluded) {
		test.Errorf("the assembly left out is %v, want %v", census.Assembly.Excluded, excluded)
	}
	if !census.Assembly.Holds(want[2]) || census.Assembly.Holds(census.Files[0]) {
		test.Error("the assembly census holds a Go file, or not a file it counts")
	}
	foreign := inRoot("frame/frame.h", "frame/native.S", "frame/scratch.c", "vendored/vendored.h")
	if !slices.Equal(census.Foreign.Files, foreign) || !slices.Equal(census.Foreign.Ours, foreign[:2]) {
		test.Errorf("the C files and headers are %q, ours %q, want %q, ours the first two", census.Foreign.Files,
			census.Foreign.Ours, foreign)
	}
	foreignExcluded := []Exclusion{
		{File: foreign[2], Reason: IgnoredByGit, Source: ".gitignore:2"},
		{File: foreign[3], Reason: "excluded by ignorePatterns, ThirdParty", Source: `Cohere.ts "vendored/*.h"`},
	}
	if !slices.Equal(census.Foreign.Excluded, foreignExcluded) {
		test.Errorf("the C files and headers left out are %v, want %v", census.Foreign.Excluded, foreignExcluded)
	}
}

// An assembly file asks for a build that compiles it as a Go file does, by its name or by the constraint at its head,
// past a block comment too, and one only another architecture compiles is unbuilt. So is one no build compiles beside a
// Go file of its package, which an external test package's is not, and one whose constraint go cannot read, neither of
// which asks for a build.
func TestBuildsForCompilesAssemblyToo(test *testing.T) {
	test.Parallel()
	const assembly = "TEXT ·Frame(SB), 4, $0\n\tRET\n"
	census := censusOf(test, map[string]string{
		"frame/frame.go":            "package frame\n",
		"frame/frame_linux.s":       assembly,
		"frame/calls.s":             "// Calls into windows.\n\n//go:build windows\n\n" + assembly,
		"frame/licensed.s":          "/* A licence\n   of two lines. */\n\n//go:build freebsd\n\n" + assembly,
		"frame/frame_amd64.s":       assembly,
		"frame/late.s":              assembly + "\n//go:build openbsd\n",
		"frame/unreadable.s":        "//go:build netbsd\n//go:build !plan9\n\n" + assembly,
		"native/native_windows.go":  "package native\n",
		"native/helper.s":           assembly,
		"split/split_darwin.go":     "package split\n",
		"split/half_android.s":      assembly,
		"outside/outside_test.go":   "package outside_test\n",
		"outside/outside.s":         assembly,
		"inside/inside_test.go":     "package inside\n",
		"inside/inside_from_test.s": assembly,
	})
	builds, unbuilt := buildsFor(test, census, testHost, testPorts)
	want := []string{"darwin/arm64 cgo", "linux/arm64", "windows/arm64", "freebsd/arm64"}
	if got := labels(builds); !slices.Equal(got, want) {
		test.Errorf("the builds are %q, want %q", got, want)
	}
	const noGoFile = "go assembles it only beside a Go file, and no build compiles one beside it"
	wantUnbuilt := map[string]string{
		"frame_amd64.s":  "only another architecture than the host's arm64 builds it",
		"unreadable.s":   "go cannot read its build constraint, so no build compiles it",
		"half_android.s": noGoFile, "outside.s": noGoFile,
	}
	for _, each := range unbuilt {
		reason, isWanted := wantUnbuilt[filepath.Base(each.File)]
		if !isWanted || !strings.HasPrefix(each.Reason, reason) {
			test.Errorf("%s is unbuilt: %q, want %q", each.File, each.Reason, reason)
		}
		delete(wantUnbuilt, filepath.Base(each.File))
	}
	if len(wantUnbuilt) > 0 {
		test.Errorf("not unbuilt: %v", wantUnbuilt)
	}
}

// Assembly no constraint holds, whose package only a platform no file of ours names compiles, is unbuilt for the Go
// file beside it, which its reason says rather than quote the assembly's own name.
func TestUnbuiltAssemblyIsNamedForTheGoFileBesideIt(test *testing.T) {
	test.Parallel()
	census := censusOf(test, map[string]string{
		"pane/pane_windows.go": "package pane\n", "pane/pane.s": "TEXT ·Pane(SB), 4, $0\n\tRET\n",
	})
	ours := slices.DeleteFunc(slices.Clone(census.Ours), func(file string) bool {
		return filepath.Ext(file) == ".go"
	})
	census.Ours = ours
	builds, unbuilt := buildsFor(test, census, testHost, testPorts)
	const want = "no target platform compiles it: only windows/arm64 compiles a Go file beside it"
	if len(builds) != 1 || len(unbuilt) != 1 || unbuilt[0].Reason != want {
		test.Errorf("the builds are %q and unbuilt %v, want the host's alone and pane.s for %q", labels(builds),
			unbuilt, want)
	}
}
