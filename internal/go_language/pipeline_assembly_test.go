package go_language

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// clobbers is, by architecture, assembly for Frame, a func(value int64) int64, whose `TEXT` line, line 3, gives half
// the argument size, and whose line 5 writes the frame pointer before anything saves it.
var clobbers = map[string]string{
	"arm64": "#include \"textflag.h\"\n\nTEXT ·Frame(SB), NOSPLIT, $0-8\n\tMOVD value+0(FP), R0\n" +
		"\tMOVD $0, R29\n\tMOVD R0, ret+8(FP)\n\tRET\n",
	"amd64": "#include \"textflag.h\"\n\nTEXT ·Frame(SB), NOSPLIT, $0-8\n\tMOVQ value+0(FP), AX\n" +
		"\tMOVQ $0, BP\n\tMOVQ AX, ret+8(FP)\n\tRET\n",
}

// otherArchitecture is the architecture of clobbers that is not the test's own.
func otherArchitecture(test *testing.T) string {
	test.Helper()
	switch runtime.GOARCH {
	case "arm64":
		return "amd64"
	case "amd64":
		return "arm64"
	}
	test.Skipf("vet's framepointer judges amd64 and arm64 alone, and this machine is %s", runtime.GOARCH)
	return ""
}

// assemblyModule is a module of two packages: frame, whose Frame each architecture of clobbers implements in a file of
// its own, and plain, whose Plain one file implements for every architecture, naming none, so every build compiles the
// same files of it. Its settings name linux on the other architecture as a target, so a run has a build of it.
func assemblyModule(test *testing.T, files map[string]string) string {
	test.Helper()
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	root := filepath.Join(base, "project")
	written := map[string]string{
		"go.mod": "module example.com/assembly\n\ngo 1.27\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"go": {"rules": {}, "targets": ["linux/` + otherArchitecture(test) + `"]}}`),
		"frame/frame.go": "// Package frame is implemented in assembly.\npackage frame\n\n" +
			"// Frame is value, through assembly.\nfunc Frame(value int64) int64\n",
		"plain/plain.go": "// Package plain is implemented in assembly alike everywhere.\npackage plain\n\n" +
			"// Plain is implemented alike for every architecture.\nfunc Plain(value int64)\n",
		"plain/plain.s": "#include \"textflag.h\"\n\nTEXT ·Plain(SB), NOSPLIT, $0-16\n\tRET\n",
	}
	for architecture, assembly := range clobbers {
		written["frame/frame_"+architecture+".s"] = assembly
	}
	for name, contents := range files {
		written[name] = contents
	}
	writeFixtureFiles(test, root, written)
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	return root
}

// assemblyFindings are the stream's findings in assembly files, each as `file:line rule message`, sorted.
func assemblyFindings(test *testing.T, stream string) []string {
	test.Helper()
	found := []string{}
	for line := range strings.Lines(stream) {
		var finding contract.FindingRecord
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatal(decodeError)
		}
		if strings.HasSuffix(finding.File, ".s") {
			found = append(found, fmt.Sprintf("%s:%d %s %s", filepath.Base(finding.File), finding.Line, finding.Rule,
				finding.Message))
		}
	}
	slices.Sort(found)
	return found
}

// frameFindings are what go vet says of clobbers' file for architecture.
func frameFindings(architecture string) []string {
	file := "frame_" + architecture + ".s"
	return []string{
		file + ":3 cohere-go/asmdecl [" + architecture + "] Frame: wrong argument size 8; expected $...-16",
		file + ":5 cohere-go/framepointer frame pointer is clobbered before saving",
	}
}

// plainFinding is what go vet says of plain.s under architecture, which its name leaves to the build.
func plainFinding(architecture string) string {
	return "plain.s:3 cohere-go/asmdecl [" + architecture + "] Plain: wrong argument size 16; expected $...-8"
}

// excludedReason is the reason the stream's project record gives file, by its base name, empty when it gives none.
func excludedReason(test *testing.T, stream string, name string) string {
	test.Helper()
	for line := range strings.Lines(stream) {
		var project contract.ProjectRecord
		if !strings.HasPrefix(line, `{"kind":"project"`) {
			continue
		}
		if decodeError := json.Unmarshal([]byte(line), &project); decodeError != nil {
			test.Fatal(decodeError)
		}
		for _, excluded := range project.Excluded {
			if filepath.Base(excluded.File) == name {
				return excluded.Reason
			}
		}
	}
	return ""
}

// What asmdecl and framepointer find in an assembly file is written, the host's build's and another architecture's,
// each judged by its own architecture's rules, cold and from the findings cache alike. A file every build compiles is
// judged once for each, never by the host's architecture in another's build. The assembly the host's build compiles is
// counted among the files checked, and among those replayed once the cache answers for it, and the other
// architecture's is said to be checked by its build.
func TestAssemblyFindingsReachTheRunFromEveryBuild(test *testing.T) {
	test.Parallel()
	other := otherArchitecture(test)
	root := assemblyModule(test, nil)
	want := slices.Concat(frameFindings(runtime.GOARCH), frameFindings(other),
		[]string{plainFinding(runtime.GOARCH), plainFinding(other)})
	slices.Sort(want)
	for _, run := range []struct {
		name         string
		wantReplayed int
	}{{"cold", 0}, {"warm", 4}} {
		_, stream := runOverRaw(test, root, exitFindings, "--no-fix")
		if found := assemblyFindings(test, stream); !slices.Equal(found, want) {
			test.Errorf("the %s run found %q in assembly, want %q", run.name, found, want)
		}
		if !strings.Contains(stream, `"filesInScope":2,"assemblyInScope":2,`) {
			test.Errorf("the %s run's project record does not count two Go and two assembly files in scope",
				run.name)
		}
		lint := lintRecordOf(test, stream)
		if lint.FilesWalked != 4 || lint.FilesReplayed == nil || *lint.FilesReplayed != run.wantReplayed {
			test.Errorf("the %s run walked %d files and replayed %v, want 4, two Go files and two of assembly, and %d",
				run.name, lint.FilesWalked, lint.FilesReplayed, run.wantReplayed)
		}
		wantReason := "checked by the linux/" + other + " build"
		if reason := excludedReason(test, stream, "frame_"+other+".s"); reason != wantReason {
			test.Errorf("the %s run says frame_%s.s is %q, want %q", run.name, other, reason, wantReason)
		}
	}
}

// Under `--host-build-only` the other architecture's assembly is a gap the project record names, as its Go files are.
func TestAssemblyNoBuildOfTheRunCompilesIsNamed(test *testing.T) {
	test.Parallel()
	other := otherArchitecture(test)
	root := assemblyModule(test, nil)
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := append(frameFindings(runtime.GOARCH), plainFinding(runtime.GOARCH))
	slices.Sort(want)
	if found := assemblyFindings(test, stream); !slices.Equal(found, want) {
		test.Errorf("the host's build found %q in assembly, want %q", found, want)
	}
	wantReason := "excluded by build constraints on " + runtime.GOOS + "/" + runtime.GOARCH
	if reason := excludedReason(test, stream, "frame_"+other+".s"); reason != wantReason {
		test.Errorf("the run says frame_%s.s is %q, want %q", other, reason, wantReason)
	}
}

// Assembly the project's ignorePatterns or git leave out is withheld and said, by the reason a Go file is, and counted
// nowhere.
func TestAssemblyTheProjectIgnoresIsWithheldAndSaid(test *testing.T) {
	test.Parallel()
	own := "frame_" + runtime.GOARCH + ".s"
	otherArchitecture(test)
	root := assemblyModule(test, map[string]string{
		".gitignore": "/plain/plain.s\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"ignorePatterns": [{"pattern": "frame/` + own +
			`", "reason": "Kept byte for byte.", "kind": "ThirdParty"}], "go": {"rules": {}}}`),
	})
	_, stream := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", "--host-build-only")
	if found := assemblyFindings(test, stream); len(found) != 0 {
		test.Errorf("the run found %q in assembly the project ignores", found)
	}
	for name, want := range map[string]string{
		own: "excluded by ignorePatterns, ThirdParty", "plain.s": "ignored by git",
	} {
		if reason := excludedReason(test, stream, name); reason != want {
			test.Errorf("the run says %s is %q, want %q", name, reason, want)
		}
	}
	if lint := lintRecordOf(test, stream); lint.FilesWalked != 2 {
		test.Errorf("the run walked %d files, want the two Go files alone", lint.FilesWalked)
	}
}

// A //cohere:ignore in assembly covers its line as one in Go does: the findings it names are withheld and counted, in
// the build that compiles the file, and one that withholds nothing is a finding.
func TestACohereIgnoreInAssemblyWithholdsAndIsHeldToUse(test *testing.T) {
	test.Parallel()
	other := otherArchitecture(test)
	ignored := func(architecture string) string {
		lines := strings.SplitAfter(clobbers[architecture], "\n")
		lines = slices.Insert(lines, 4, "\t//cohere:ignore framepointer the caller's frame is planted here\n")
		lines = slices.Insert(lines, 2, "//cohere:ignore asmdecl the half size is planted here\n")
		return strings.Join(lines, "")
	}
	root := assemblyModule(test, map[string]string{
		"frame/frame_" + runtime.GOARCH + ".s": ignored(runtime.GOARCH),
		"frame/frame_" + other + ".s":          ignored(other),
		"plain/plain.s": "#include \"textflag.h\"\n\n//cohere:ignore asmdecl nothing is wrong here\n" +
			"TEXT ·Plain(SB), NOSPLIT, $0-8\n\tRET\n",
	})
	// A run of the host's build alone reads the comments itself, where one of several builds reads them in the merge.
	for _, run := range []struct {
		name         string
		arguments    []string
		wantWithheld int
	}{{"every build", nil, 2}, {"the host's build alone", []string{"--host-build-only"}, 1}} {
		_, stream := runOverRaw(test, root, exitFindings,
			append([]string{"--no-fix", "--no-cache"}, run.arguments...)...)
		found := assemblyFindings(test, stream)
		if len(found) != 1 || !strings.HasPrefix(found[0], "plain.s:3 cohere-go/consistency-no-unused-ignore ") {
			test.Errorf("%s found %q in assembly, want plain.s's unused directive alone", run.name, found)
		}
		withheld := lintRecordOf(test, stream).WithheldBySuppression
		if withheld["cohere-go/asmdecl"] != run.wantWithheld || withheld["cohere-go/framepointer"] != run.wantWithheld {
			test.Errorf("%s withheld %v, want asmdecl's and framepointer's finding in each of %d architectures' files",
				run.name, withheld, run.wantWithheld)
		}
	}
}

// A run narrowed to a path reports the assembly inside it alone, and one narrowed to an assembly file checks its
// package for it.
func TestAssemblyOutsideTheNamedPathsIsNotReported(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	root := assemblyModule(test, map[string]string{
		"other/other.go": "// Package other has no assembly.\npackage other\n",
	})
	_, outside := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", "--host-build-only",
		filepath.Join(root, "other"))
	if found := assemblyFindings(test, outside); len(found) != 0 {
		test.Errorf("a run narrowed to other found %q in assembly outside it", found)
	}
	_, inside := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only",
		filepath.Join(root, "plain", "plain.s"))
	if found := assemblyFindings(test, inside); !slices.Equal(found, []string{plainFinding(runtime.GOARCH)}) {
		test.Errorf("a run narrowed to plain.s found %q, want its one finding", found)
	}
}

// vet's buildtag and directive judge an assembly file's header too, and what they find there is written.
func TestAMistakenAssemblyHeaderIsReported(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	root := assemblyModule(test, map[string]string{
		"plain/plain.s": "// +build !plan9\n//go:debug panicnil=1\n#include \"textflag.h\"\n\n" +
			"TEXT ·Plain(SB), NOSPLIT, $0-8\n\tRET\n",
	})
	if removeError := os.Remove(filepath.Join(root, "frame", "frame_"+runtime.GOARCH+".s")); removeError != nil {
		test.Fatal(removeError)
	}
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := []string{
		"plain.s:1 cohere-go/buildtag misplaced +build comment",
		"plain.s:2 cohere-go/directive //go:debug directive only valid in Go source files",
	}
	if found := assemblyFindings(test, stream); !slices.Equal(found, want) {
		test.Errorf("the run found %q in assembly, want %q", found, want)
	}
}

// Another platform's build checks again only the packages with assembly the rules run on: what they import, the
// standard library's sync/atomic with assembly of its own, has none of their findings and is declined for no platform.
func TestAssemblyKeepsOnlyThePackagesTheRulesRunOnFromReuse(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	root := assemblyModule(test, map[string]string{
		"plain/count.go": "package plain\n\nimport \"sync/atomic\"\n\n// Count is how many values were taken.\n" +
			"var Count atomic.Int64\n",
	})
	coldSystemCacheFor(test)
	pipeline, _ := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	if len(pipeline.buildRuns) != 2 {
		test.Fatalf("the run checked %d builds, want the host's and the target's", len(pipeline.buildRuns))
	}
	if declined := pipeline.buildRuns[1].result.FromHost.DeclinedBy; declined["assemblyPlatform"] != 1 {
		test.Errorf("the target's build declined by %v, want plain alone for its assembly's platform", declined)
	}
}
