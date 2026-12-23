package go_language

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/go_directories"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// misplacedBuildLine opens a file with a `// +build` line go reads as an ordinary comment, since no blank line ends it.
const misplacedBuildLine = "// +build !plan9\n#define WIDE 1\n"

// misplaced is what go vet says of misplacedBuildLine at line of the file named name.
func misplaced(name string, line string) string {
	return name + ":" + line + ":1 cohere-go/buildtag"
}

// foreignFindings are the stream's findings in C files, headers and the like, as cgoFindings gives them.
func foreignFindings(test *testing.T, stream string) []string {
	test.Helper()
	return slices.DeleteFunc(cgoFindings(test, stream), func(found string) bool {
		name, _, _ := strings.Cut(found, ":")
		return !go_directories.ReadsForeign(name)
	})
}

// A mistaken build line in a header, in a C file only another platform compiles, or in assembly for the C compiler,
// which a package without cgo leaves out, is written once, at its line, though both of the run's builds judge it, cold
// and from the findings cache alike. None of these files is counted as in scope, checked or excluded.
func TestAMistakenBuildLineInAForeignFileIsReportedOnce(test *testing.T) {
	test.Parallel()
	elsewhere := "zero_" + thirdPlatform() + ".c"
	root := assemblyModule(test, map[string]string{
		"plain/shape.h": misplacedBuildLine, "plain/" + elsewhere: misplacedBuildLine,
		"plain/raise.S": "//go:debug panicnil=1\n",
	})
	want := []string{"raise.S:1:1 cohere-go/directive", misplaced("shape.h", "1"), misplaced(elsewhere, "1")}
	slices.Sort(want)
	for _, run := range []string{"cold", "warm"} {
		pipeline, stream := runOverRaw(test, root, exitFindings, "--no-fix")
		if len(pipeline.buildRuns) != 2 {
			test.Fatalf("the %s run checked %d builds, want the host's and the target's", run, len(pipeline.buildRuns))
		}
		if found := foreignFindings(test, stream); !slices.Equal(found, want) {
			test.Errorf("the %s run found %q, want %q", run, found, want)
		}
		if !strings.Contains(stream, `"filesInScope":2,"assemblyInScope":2,`) {
			test.Errorf("the %s run's project record counts a file beyond two of Go and two of assembly in scope", run)
		}
		if walked := lintRecordOf(test, stream).FilesWalked; walked != 4 {
			test.Errorf("the %s run walked %d files, want the two of Go and two of assembly", run, walked)
		}
		if reason := excludedReason(test, stream, elsewhere); reason != "" {
			test.Errorf("the %s run says %s is excluded, %q, though its build line was judged", run, elsewhere, reason)
		}
	}
}

// A C file the package's cgo compiles is judged as a header is.
func TestAMistakenBuildLineInACompiledCFileIsReported(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, nativeSource, map[string]string{"wide.c": misplacedBuildLine})
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	if found := foreignFindings(test, stream); !slices.Equal(found, []string{misplaced("wide.c", "1")}) {
		test.Errorf("the run found %q, want wide.c's one finding", found)
	}
}

// A header git or the settings ignore, or one outside the named paths, keeps its findings to itself, in every build.
func TestAForeignFileNotOursOrNotNamedIsNotReported(test *testing.T) {
	test.Parallel()
	root := assemblyModule(test, map[string]string{
		".gitignore": "/plain/scratch.h\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"ignorePatterns": [{"pattern": "plain/vendored.h", ` +
			`"reason": "Kept byte for byte.", "kind": "ThirdParty"}], "go": {"rules": {}, "targets": ["linux/` +
			otherArchitecture(test) + `"]}}`),
		"plain/scratch.h": misplacedBuildLine, "plain/vendored.h": misplacedBuildLine,
		"plain/shape.h": misplacedBuildLine,
	})
	own := []string{misplaced("shape.h", "1")}
	for _, run := range []struct {
		paths []string
		want  []string
	}{
		{nil, own}, {[]string{filepath.Join(root, "plain")}, own},
		{[]string{filepath.Join(root, "plain", "plain.s")}, nil},
	} {
		for _, builds := range [][]string{nil, {"--host-build-only"}} {
			arguments := slices.Concat([]string{"--no-fix", "--no-cache"}, builds, run.paths)
			_, stream := runOverRaw(test, root, exitFindings, arguments...)
			if found := foreignFindings(test, stream); !slices.Equal(found, run.want) {
				test.Errorf("%q found %q, want %q", arguments, found, run.want)
			}
		}
	}
}

// A run narrowed to headers alone checks nothing: a header never makes its package one to check, so neither its build
// line nor the directive in another is judged.
func TestAHeaderAloneIsNothingToCheck(test *testing.T) {
	test.Parallel()
	root := assemblyModule(test, map[string]string{
		"plain/shape.h": misplacedBuildLine, "plain/sound.h": "//cohere:ignore buildtag nothing is wrong here\n",
	})
	_, stream := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", filepath.Join(root, "plain", "shape.h"),
		filepath.Join(root, "plain", "sound.h"))
	if found := foreignFindings(test, stream); len(found) != 0 {
		test.Errorf("a run narrowed to two headers found %q, want nothing", found)
	}

	// A load that analyzes every package, as a rename's does, holds the headers' package too.
	described := &describedProject{foreignInScope: map[string]bool{"/plain/sound.h": true}}
	plain := &packages.Package{GoFiles: []string{"/plain/plain.go"}, OtherFiles: []string{"/plain/sound.h"}}
	if judged := described.foreignJudgedIn([]*packages.Package{plain}); len(judged) != 0 {
		test.Errorf("%q are judged in a package the rules never analyze", judged)
	}
	described.inScopeSet = map[string]bool{"/plain/plain.go": true}
	if judged := described.foreignJudgedIn([]*packages.Package{plain, plain}); !slices.Equal(judged, plain.OtherFiles) {
		test.Errorf("%q are judged in a package the rules analyze, want sound.h once", judged)
	}
}

// A //cohere:ignore in a header covers its line in every build that judges the header, counted once, and one that
// withholds nothing is a finding. So does one in a C file no build of the run compiles, which each judges all the same.
// A header beside Go no build of the run checks is judged by none, so its directive is not called unused.
func TestACohereIgnoreInAHeaderWithholdsAndIsHeldToUse(test *testing.T) {
	test.Parallel()
	ignored := "//cohere:ignore buildtag the misplaced line is planted here\n" + misplacedBuildLine
	root := assemblyModule(test, map[string]string{
		"plain/shape.h":                        ignored,
		"plain/sound.h":                        "//cohere:ignore buildtag nothing is wrong here\n#define WIDE 1\n",
		"native/native_windows.go":             "// Package native is windows' alone.\npackage native\n",
		"native/window.h":                      ignored,
		"plain/zero_" + thirdPlatform() + ".c": ignored,
	})
	for _, run := range []struct {
		name         string
		arguments    []string
		wantWithheld int
	}{{"every build", nil, 3}, {"the host's build alone", []string{"--host-build-only"}, 2}} {
		_, stream := runOverRaw(test, root, exitFindings,
			append([]string{"--no-fix", "--no-cache"}, run.arguments...)...)
		found := foreignFindings(test, stream)
		if want := "sound.h:1:1 cohere-go/consistency-no-unused-ignore"; !slices.Equal(found, []string{want}) {
			test.Errorf("%s found %q, want sound.h's unused directive alone", run.name, found)
		}
		withheld := lintRecordOf(test, stream).WithheldBySuppression["cohere-go/buildtag"]
		if withheld != run.wantWithheld {
			test.Errorf("%s withheld %d of buildtag's findings, want %d", run.name, withheld, run.wantWithheld)
		}
	}
}
