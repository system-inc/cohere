//go:build unix

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// plantedTag is the build tag the planted modules' tagged test files are built with.
const plantedTag = "planted"

// plantedModule writes a module, example.com/planted, holding files, and returns its root and its workspace, the module
// alone.
func plantedModule(test *testing.T, files map[string]string) (string, project.Workspace) {
	test.Helper()
	needs.Tool(test, "go", "go lists the packages the type-check reads")
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeFixtureFile(test, filepath.Join(root, "go.mod"), "module example.com/planted\n\ngo 1.27\n")
	for name, contents := range files {
		writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(name)), contents)
	}
	return root, project.Workspace{Root: root, Modules: []project.Module{{Directory: "."}}}
}

// plantedEnvironment is the environment the planted modules load in: no workspace, and nothing fetched.
var plantedEnvironment = []string{"GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=-trimpath"}

// readPlanted is what readLinuxTypes reads of the module holding files under tags, failing the test when it can't.
func readPlanted(test *testing.T, files map[string]string, tags ...string) linuxTypes {
	test.Helper()
	root, covered := plantedModule(test, files)
	read, readError := readLinuxTypes(test.Context(), root, covered.Patterns(), tags, plantedEnvironment,
		ownedImports(covered))
	if readError != nil {
		test.Fatal(readError)
	}
	return read
}

// darwinHelper is a package's test helper that only darwin builds, as #1463's was.
const darwinHelper = "package reader\n\n// onlyOnDarwin is a helper Linux never builds.\nfunc onlyOnDarwin() int { " +
	"return 1 }\n"

// A test file behind a tag that names a helper only a darwin file declares compiles on a Mac and not on Linux
// (#1463), whether it is in the package or in its external test package: it is refused under that tag alone, naming
// the file and line from the tree's root, the platform, the tag and what that means. The same helper in a file every
// platform builds compiles, and is refused under no tag.
func TestATaggedTestThatNamesADarwinHelperIsRefusedForLinux(test *testing.T) {
	test.Parallel()
	const constraint = "//go:build " + plantedTag + " && unix\n\n"
	inPackage := constraint + "package reader\n\nimport \"testing\"\n\nfunc TestReads(test *testing.T) {\n\t" +
		"test.Log(onlyOnDarwin())\n}\n"
	external := constraint + "package reader_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/planted/reader\"\n)\n" +
		"\nfunc TestReads(test *testing.T) {\n\ttest.Log(reader.OnlyOnDarwin())\n}\n"
	exported := strings.ReplaceAll(darwinHelper, "onlyOnDarwin", "OnlyOnDarwin")
	for _, row := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"in the package", map[string]string{"reader/helper_darwin_test.go": darwinHelper,
			"reader/tagged_test.go": inPackage}, "reader/tagged_test.go:8:11: undefined: onlyOnDarwin"},
		{"in the external test package", map[string]string{"reader/helper_darwin_test.go": exported,
			"reader/tagged_test.go": external}, "reader/tagged_test.go:12:18: undefined: reader.OnlyOnDarwin"},
		{"a helper every platform builds", map[string]string{"reader/helper_test.go": darwinHelper,
			"reader/tagged_test.go": inPackage}, ""},
		{"an exported helper every platform builds", map[string]string{"reader/helper_test.go": exported,
			"reader/tagged_test.go": external}, ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			row.files["reader/reader.go"] = "package reader\n"
			refusal := readPlanted(test, row.files, "race", plantedTag).refusal()
			want := ""
			if row.want != "" {
				want = "this doesn't compile for linux/amd64, 1 error; the landing's own tests run on a Mac, so " +
					"nothing else here would say so\n  " + row.want + " (-tags planted)"
			}
			if refusal != want {
				test.Errorf("the refusal reads\n%s\nwant\n%s", refusal, want)
			}
		})
	}
}

// An error under every tag is listed once, with each tag it is under, and a refusal lists 20 errors and counts the
// rest.
func TestALinuxRefusalListsTwentyErrorsAndCountsTheRest(test *testing.T) {
	test.Parallel()
	source := strings.Builder{}
	source.WriteString("package reader\n\nfunc read() {\n")
	for index := range linuxTypesErrorsShown + 3 {
		fmt.Fprintf(&source, "\tmissing%d()\n", index)
	}
	source.WriteString("}\n")
	refusal := readPlanted(test, map[string]string{"reader/reader_linux.go": source.String()}, "race",
		plantedTag).refusal()
	lines := strings.Split(refusal, "\n")
	if len(lines) != linuxTypesErrorsShown+2 || !strings.Contains(lines[0], ", 23 errors; ") ||
		lines[1] != "  reader/reader_linux.go:4:2: undefined: missing0 (-tags race, -tags planted)" ||
		lines[len(lines)-1] != "  and 3 more" {
		test.Errorf("the refusal reads\n%s\nwant 23 errors, 20 listed under both tags and 3 counted", refusal)
	}
}

// A pass says how many of our packages it checked under each tag, a package only that tag builds among them, and
// counts nothing it only imports.
func TestALinuxPassSaysHowManyPackagesItCheckedUnderEachTag(test *testing.T) {
	test.Parallel()
	read := readPlanted(test, map[string]string{
		"reader/reader.go": "package reader\n\nimport \"strings\"\n\n// Read is text trimmed.\n" +
			"func Read(text string) string { return strings.TrimSpace(text) }\n",
		"writer/writer.go": "package writer\n",
		"tagged/tagged.go": "//go:build " + plantedTag + "\n\npackage tagged\n",
	}, "race", plantedTag)
	if refusal := read.refusal(); refusal != "" {
		test.Fatalf("clean code was refused:\n%s", refusal)
	}
	if want := "our packages type-checked for linux/amd64, 2 under -tags race, 3 under -tags planted"; read.said() !=
		want {
		test.Errorf("the pass says %q, want %q", read.said(), want)
	}
}

// A load that failed is a refusal in go's own words, and so is one that found no package of ours: a check that read
// nothing never passes.
func TestALinuxCheckThatReadNothingIsRefused(test *testing.T) {
	test.Parallel()
	broken, covered := plantedModule(test, map[string]string{"reader/reader.go": "package reader\n"})
	writeFixtureFile(test, filepath.Join(broken, "go.mod"), "module example.com/planted\n\nnot a directive\n")
	if said, checkError := checkLinuxTypes(test.Context(), broken, covered,
		plantedEnvironment); checkError == nil || said != "" ||
		!strings.HasPrefix(checkError.Error(), "the packages couldn't be loaded for linux/amd64, so nothing says they "+
			"compile on Linux: under the tag ") || !strings.Contains(checkError.Error(), "unknown directive: not") {
		test.Errorf("a module go can't read was checked as %q (%v), want a refusal in go's words", said, checkError)
	}
	theirs, theirsCovered := plantedModule(test, map[string]string{"reader/reader.go": "package reader\n"})
	ours := func(string) bool { return false }
	if _, readError := readLinuxTypes(test.Context(), theirs, theirsCovered.Patterns(), []string{plantedTag},
		plantedEnvironment, ours); readError == nil ||
		!strings.Contains(readError.Error(), "name none of our packages") {
		test.Errorf("a load of no package of ours read as %v, want an error saying so", readError)
	}
}

// The errors listed are our own packages' alone. One in a package that isn't ours is never listed, and still refuses,
// naming the package, since ours don't build on what doesn't compile.
func TestALinuxRefusalListsOurOwnPackagesErrorsAlone(test *testing.T) {
	test.Parallel()
	root, covered := plantedModule(test, map[string]string{
		"theirs/theirs_linux.go": "package theirs\n\nfunc broken() { missingInTheirs() }\n",
		"ours/ours.go":           "package ours\n\nimport _ \"example.com/planted/theirs\"\n",
		"ours/ours_linux.go":     "package ours\n\nfunc broken() { missingInOurs() }\n",
	})
	ours := func(importPath string) bool { return importPath == "example.com/planted/ours" }
	read, readError := readLinuxTypes(test.Context(), root, covered.Patterns(), []string{plantedTag},
		plantedEnvironment, ours)
	if readError != nil {
		test.Fatal(readError)
	}
	if refusal := read.refusal(); !strings.Contains(refusal, "ours/ours_linux.go:3:17: undefined: missingInOurs") ||
		strings.Contains(refusal, "missingInTheirs") || !strings.Contains(refusal, ", 1 error; ") {
		test.Errorf("the refusal reads\n%s\nwant our own package's error alone", refusal)
	}
	read.errors = nil
	if want := "a package ours import doesn't compile for linux/amd64, so ours don't either: " +
		"example.com/planted/theirs"; read.refusal() != want {
		test.Errorf("with theirs alone broken the refusal reads %q, want %q", read.refusal(), want)
	}
}

// The two things a compile refuses that a type-check from source doesn't see, as linux_types.go says: a `//go:embed`
// that matches no file, and a function with no body. A type-check that comes to see either makes that comment untrue.
func TestTheTwoCompileErrorsALinuxTypeCheckMisses(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an embed that matches nothing": "package reader\n\nimport _ \"embed\"\n\n//go:embed absent.txt\n" +
			"var absent string\n",
		"a function with no body": "package reader\n\nfunc bodyless() int\n",
	} {
		if refusal := readPlanted(test, map[string]string{"reader/reader_linux.go": source},
			plantedTag).refusal(); refusal != "" {
			test.Errorf("%s is seen now, so linux_types.go's comment is untrue:\n%s", name, refusal)
		}
	}
}

// The landing reads Linux under every tag a tagged job runs with, and under race, each once.
func TestLinuxIsReadUnderEveryTaggedJobsTagAndRace(test *testing.T) {
	test.Parallel()
	tags := linuxTypesTags()
	for _, row := range tagged_tests.Rows {
		if !slices.Contains(tags, row.Tag) {
			test.Errorf("Linux is read under %q, never under %s's tag %s", tags, row.Directory, row.Tag)
		}
	}
	if !slices.Contains(tags, "race") || !slices.IsSorted(tags) ||
		len(slices.Compact(slices.Clone(tags))) != len(tags) {
		test.Errorf("Linux is read under %q, want race among them and each tag once", tags)
	}
}

// The type-check takes a quarter of its share's cores and never fewer than two, its packages and its go commands
// alike, since it runs beside the checks the job is waiting on, and leaves the process as wide as it was.
func TestTheLinuxTypesTakeAQuarterOfTheirSharesCores(test *testing.T) {
	test.Parallel()
	for cores, want := range map[string]int{"": 2, "2": 2, "4": 2, "14": 3, "16": 4} {
		load := linuxTypesLoad("/tree", plantedTag, []string{"GOMAXPROCS=16", coresVariable + "=" + cores})
		if threads := environmentValue(load.Environment, "GOMAXPROCS"); load.Width != want ||
			threads != strconv.Itoa(want) {
			test.Errorf("in a share of %q cores the type-check is %d wide and its go %s, want %d", cores, load.Width,
				threads, want)
		}
	}
}

// The key moves with everything the type-check reads, a Go file of any folder or tag, a file go lists beside them, a
// module file, and the go that answered, and with nothing else, so a landing of documents replays the last pass. A go
// that doesn't answer gives no key.
func TestTheLinuxTypesKeyMovesWithWhatTheyRead(test *testing.T) {
	test.Parallel()
	files := map[string]string{"go.mod": "module example.com/planted\n", "reader/reader.go": "package reader\n",
		"reader/testdata/case.go": "package data\n", "notes.md": "notes\n"}
	keyOf := func(toolchain string, changed map[string]string) string {
		test.Helper()
		held := maps.Clone(files)
		maps.Copy(held, changed)
		root, _ := committedTree(test, held)
		key, inputs, keyError := linuxTypesKey(func() (string, error) { return toolchain, nil })(root)
		if keyError != nil || !replayKeyPattern.MatchString(key) || len(inputs) == 0 {
			test.Fatalf("the tree keyed %q from %q (%v)", key, inputs, keyError)
		}
		return key
	}
	key := keyOf("go1.27.5", nil)
	if same := keyOf("go1.27.5", map[string]string{"notes.md": "other notes\n", "more.txt": "more\n"}); same != key {
		test.Error("a change to documents alone moved the key")
	}
	for name, changed := range map[string]map[string]string{
		"a Go file":           {"reader/reader.go": "package reader\n\nvar Read int\n"},
		"a new tagged test":   {"reader/reader_test.go": "//go:build planted\n\npackage reader\n"},
		"a Go file of a test": {"reader/testdata/case.go": "package other\n"},
		"an assembly file":    {"reader/reader.s": "TEXT\n"},
		"a module file":       {"go.mod": "module example.com/planted\n\ngo 1.27\n"},
	} {
		if moved := keyOf("go1.27.5", changed); moved == key {
			test.Errorf("%s left the key where it was", name)
		}
	}
	if keyOf("go1.27.6", nil) == key {
		test.Error("another go left the key where it was")
	}
	root, _ := committedTree(test, files)
	if answered, _, keyError := linuxTypesKey(func() (string, error) {
		return "", errors.New("no go answered")
	})(root); keyError == nil || answered != "" {
		test.Errorf("a go that doesn't answer keyed %q (%v), want no key", answered, keyError)
	}
}

// A check that was stopped refuses saying so, and never passes.
func TestAStoppedLinuxCheckNeverPasses(test *testing.T) {
	test.Parallel()
	root, covered := plantedModule(test, map[string]string{"reader/reader.go": "package reader\n"})
	stopping, stop := context.WithCancel(test.Context())
	stop()
	if said, checkError := checkLinuxTypes(stopping, root, covered, plantedEnvironment); said != "" ||
		checkError == nil || checkError.Error() != "the types for Linux were stopped before they were read" {
		test.Errorf("a stopped check said %q (%v), want it to say it was stopped", said, checkError)
	}
}
