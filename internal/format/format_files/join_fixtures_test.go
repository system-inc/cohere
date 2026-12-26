package format_files

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/gitignore"
)

// JoinFixtures admits the program's files under a skipped testdata directory, a nested testdata directory that holds
// one, and nothing else: not a fixture the program does not claim, not a claimed file the walk's rules leave out, and
// not a testdata directory with no program file in it. The main walk's counts are untouched.
func TestJoinFixturesAdmitsOnlyTheProgramsFilesUnderTestdata(test *testing.T) {
	test.Parallel()
	root := writeTree(test, map[string]string{
		"a.ts":                            "export const a = 1;\n",
		"lib/testdata/member.ts":          "export const member = 1;\n",
		"lib/testdata/loose.ts":           "export const loose = 1;\n",
		"lib/testdata/skip.ts":            "export const skip = 1;\n",
		"lib/testdata/.gitignore":         "skip.ts\n",
		"lib/testdata/deep/testdata/b.ts": "export const b = 1;\n",
		"lib/testdata/node_modules/c.ts":  "export const c = 1;\n",
		"other/testdata/unclaimed.ts":     "export const unclaimed = 1;\n",
		"lib/testdata/geometry.a":         "export const geometry = 1;\n",
		"lib/testdata/libfoo.a":           "!<arch>\nnot TypeScript\n",
	})
	handles := func(fileName string) bool { return strings.HasSuffix(fileName, ".ts") }
	enumeration, enumerateError := Enumerate(root, handles)
	if enumerateError != nil {
		test.Fatal(enumerateError)
	}
	countsBefore := enumeration.IgnoredByLayer[FixturesLayer]
	walkedBefore, filesBefore := enumeration.Walked, slices.Clone(enumeration.Files)
	if countsBefore != 2 || len(enumeration.SkippedFixtures) != 2 {
		test.Fatalf(
			"the walk skipped %d testdata directories and named %v",
			countsBefore,
			enumeration.SkippedFixtures,
		)
	}

	program := map[string]struct{}{}
	for _, name := range []string{
		"lib/testdata/member.ts",
		"lib/testdata/skip.ts",
		"lib/testdata/deep/testdata/b.ts",
		"lib/testdata/node_modules/c.ts",
		"lib/testdata/geometry.a",
	} {
		program[filepath.Join(root, filepath.FromSlash(name))] = struct{}{}
	}
	joined, joinError := JoinFixtures(&enumeration, program, handles, nil)
	if joinError != nil {
		test.Fatal(joinError)
	}

	want := []string{
		filepath.Join(root, "lib/testdata/deep/testdata/b.ts"),
		filepath.Join(root, "lib/testdata/member.ts"),
	}
	geometry, libfoo := filepath.Join(root, "lib/testdata/geometry.a"), filepath.Join(root, "lib/testdata/libfoo.a")
	if !slices.Equal(joined, append(slices.Clone(want), geometry)) {
		test.Errorf("joined %v, want %v and the claimed .a file", joined, want)
	}
	if !slices.Equal(enumeration.Files, slices.Concat(filesBefore, want)) {
		test.Errorf("Files is %v", enumeration.Files)
	}
	if !slices.Equal(enumeration.Adamic, []string{geometry}) || slices.Contains(joined, libfoo) {
		test.Errorf("Adamic is %v: the claimed .a file joins it and the unclaimed one never does", enumeration.Adamic)
	}
	if enumeration.Walked != walkedBefore || enumeration.IgnoredByLayer[FixturesLayer] != countsBefore {
		test.Errorf(
			"the join moved the main walk's counts: walked %d, testdata %d",
			enumeration.Walked,
			enumeration.IgnoredByLayer[FixturesLayer],
		)
	}
	if !slices.ContainsFunc(enumeration.IgnoreFiles, func(ignoreFile gitignore.LookedFor) bool {
		return ignoreFile.Path == filepath.Join(root, "lib/testdata/.gitignore")
	}) ||
		!slices.Contains(enumeration.Directories, filepath.Join(root, "lib/testdata/deep/testdata")) {
		test.Errorf("the entered directories and their ignore files were not recorded: %v %v",
			enumeration.Directories, enumeration.IgnoreFiles)
	}
}
