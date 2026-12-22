package go_language

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// leftOutFiles are Go and assembly the host's build leaves out, named by what each is: a `noted` file's misplaced build
// line has a //cohere:ignore above it, a `quiet` one's directive has nothing to withhold, and a `bare` one's mistake
// has no directive. The architecture's files are other's build's, and the `ignore` constraint's are no build's.
func leftOutFiles(other string) map[string]string {
	const ignored = "//cohere:ignore buildtag the misplaced line is planted here\n// +build !plan9\n"
	const unused = "//cohere:ignore buildtag,printf nothing is wrong here\n\n"
	const nobodys = "//go:build ignore\n\n"
	return map[string]string{
		"plain/noted_" + other + ".go": ignored + "package plain\n",
		"plain/noted_" + other + ".s":  ignored + "#include \"textflag.h\"\n",
		"plain/noted_tool.go":          nobodys + ignored + "package main\n",
		"plain/quiet_" + other + ".go": unused + "package plain\n",
		"plain/quiet_tool.go":          nobodys + unused + "package main\n",
		"plain/bare_" + other + ".go":  "// +build !plan9\npackage plain\n",
	}
}

// vet's buildtag judges the files a build leaves out, from every build. A //cohere:ignore in one withholds its finding
// in every build that makes it, counted once, whether another build compiles the file or none does. One that withholds
// nothing is a finding, for the rules that judged the file: in a file no build compiles, printf never ran, so a
// directive naming it is neither used nor unused. A run of the host's build alone reads them the same, but for printf
// in the other architecture's file, which that run never judges.
func TestACohereIgnoreInAFileTheHostLeavesOutWithholds(test *testing.T) {
	test.Parallel()
	other := otherArchitecture(test)
	root := assemblyModule(test, leftOutFiles(other))
	const unused = "cohere-go/consistency-no-unused-ignore"
	bare := "bare_" + other + ".go:1:1 cohere-go/buildtag"
	quiet := []string{"quiet_" + other + ".go:1:1 " + unused, "quiet_tool.go:3:1 " + unused}
	for _, run := range []struct {
		name      string
		arguments []string
		want      []string
	}{
		{"every build", nil, append([]string{bare, quiet[0]}, quiet...)},
		{"the host's build alone", []string{"--host-build-only"}, append([]string{bare}, quiet...)},
	} {
		_, stream := runOverRaw(test, root, exitFindings,
			append([]string{"--no-fix", "--no-cache"}, run.arguments...)...)
		found := slices.DeleteFunc(cgoFindings(test, stream), func(each string) bool {
			return !strings.HasSuffix(each, unused) && !strings.HasSuffix(each, "cohere-go/buildtag")
		})
		slices.Sort(run.want)
		if !slices.Equal(found, run.want) {
			test.Errorf("%s on %s found %q, want %q", run.name, runtime.GOARCH, found, run.want)
		}
		if withheld := lintRecordOf(test, stream).WithheldBySuppression["cohere-go/buildtag"]; withheld != 3 {
			test.Errorf("%s withheld %d of buildtag's findings, want the three noted files' once each", run.name,
				withheld)
		}
		for _, finding := range findingRecords(test, stream) {
			if strings.HasSuffix(finding.File, "quiet_tool.go") && strings.Contains(finding.Message, "printf") {
				test.Errorf("%s says of a file printf never judged: %s", run.name, finding.Message)
			}
		}
	}
}

// A run narrowed to a file the host's build leaves out does not analyze its package in that build, which so has nothing
// to hold the file's directives to and withholds nothing, and the build that compiles it does. gofmt, which reads the
// file in no build, says of its layout what it says either way.
func TestALeftOutFileInAPackageNotAnalyzedIsHeldToNothing(test *testing.T) {
	test.Parallel()
	other := otherArchitecture(test)
	root := assemblyModule(test, leftOutFiles(other))
	name := "noted_" + other + ".go"
	want := []string{name + ":1:1 cohere-go/consistency-require-formatting"}
	for _, run := range []struct {
		name         string
		arguments    []string
		wantWithheld int
	}{
		{"every build", nil, 1},
		{"the host's build alone", []string{"--host-build-only"}, 0},
	} {
		arguments := slices.Concat([]string{"--no-fix", "--no-cache"}, run.arguments,
			[]string{filepath.Join(root, "plain", name)})
		_, stream := runOverRaw(test, root, exitFindings, arguments...)
		if found := cgoFindings(test, stream); !slices.Equal(found, want) {
			test.Errorf("%s found %q, want gofmt's finding alone, %q", run.name, found, want)
		}
		withheld := lintRecordOf(test, stream).WithheldBySuppression["cohere-go/buildtag"]
		if withheld != run.wantWithheld {
			test.Errorf("%s withheld %d of buildtag's findings, want %d", run.name, withheld, run.wantWithheld)
		}
	}
}

// The files a build leaves out are those of a package the rules analyze, each once though a package and its test
// variant both leave it out. A package with no file in scope, which a load a rename proved holds beside those the run
// names, was never analyzed, so it has none, and nor is a file outside the paths one.
func TestTheLeftOutFilesAreThoseOfThePackagesAnalyzed(test *testing.T) {
	test.Parallel()
	described := &describedProject{
		inScopeSet:         map[string]bool{"/plain/plain.go": true},
		constrainedInScope: map[string]bool{"/plain/left.go": true, "/other/left.go": true},
	}
	plain := &packages.Package{GoFiles: []string{"/plain/plain.go"},
		IgnoredFiles: []string{"/plain/left.go", "/plain/outside.go"}}
	other := &packages.Package{GoFiles: []string{"/other/other.go"}, IgnoredFiles: []string{"/other/left.go"}}
	leftOut := described.leftOutJudgedIn([]*packages.Package{plain, other, plain})
	if want := []string{"/plain/left.go"}; !slices.Equal(leftOut, want) {
		test.Errorf("the files left out are %q, want %q", leftOut, want)
	}
}
