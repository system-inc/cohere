package go_language

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An assembly file whose build constraint go cannot read is left out by go, which loads its package all the same, so
// the run goes on: buildtag's finding on the line is written, and the file is a gap that says why.
func TestAnUnreadableConstraintInAssemblyIsAFindingAndNotARefusal(test *testing.T) {
	test.Parallel()
	other := otherArchitecture(test)
	file := "frame_" + runtime.GOARCH + ".s"
	root := assemblyModule(test, map[string]string{
		"frame/" + file: "//go:build " + runtime.GOARCH + "\n//go:build !plan9\n\n" + clobbers[runtime.GOARCH],
	})
	broken := file + ":2 cohere-go/buildtag unexpected extra //go:build line"
	hostAlone := []string{broken, plainFinding(runtime.GOARCH)}
	for _, run := range []struct {
		name      string
		arguments []string
		want      []string
	}{
		{"every build", nil, slices.Concat(hostAlone, frameFindings(other), []string{plainFinding(other)})},
		{"the host's build alone", []string{"--host-build-only"}, hostAlone},
	} {
		_, stream := runOverRaw(test, root, exitFindings,
			append([]string{"--no-fix", "--no-cache"}, run.arguments...)...)
		slices.Sort(run.want)
		if found := assemblyFindings(test, stream); !slices.Equal(found, run.want) {
			test.Errorf("%s found %q in assembly, want %q", run.name, found, run.want)
		}
		want := "go cannot read its build constraint, so no build compiles it"
		if reason := excludedReason(test, stream, file); reason != want {
			test.Errorf("%s says %s is %q, want %q", run.name, file, reason, want)
		}
	}
}

// besideFiles are a package only windows compiles, whose assembly no constraint holds, and one whose Go file only the
// host compiles beside assembly only thirdPlatform would, so no build compiles the two together.
func besideFiles() map[string]string {
	return map[string]string{
		"native/native_windows.go": "// Package native is windows' alone.\npackage native\n\n" +
			"// Helper is implemented in assembly.\nfunc Helper(value int64)\n",
		"native/helper.s": "#include \"textflag.h\"\n\nTEXT ·Helper(SB), NOSPLIT, $0-16\n\tRET\n",
		"split/split_" + runtime.GOOS + ".go": "// Package split has its Go file on one platform and its assembly on " +
			"another.\npackage split\n",
		"split/half_" + thirdPlatform() + ".s": "#include \"textflag.h\"\n\nTEXT ·Half(SB), NOSPLIT, $0\n\tRET\n",
	}
}

// Go assembles a file only in a build that compiles a Go file beside it, so only such a build is said to check it. In
// any other the file is a gap that says so, never counted in scope, and it asks for no build that would not read it.
func TestAssemblyIsCheckedOnlyWhereAGoFileBesideItIsCompiled(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	root := assemblyModule(test, besideFiles())
	half := "half_" + thirdPlatform() + ".s"

	_, alone := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	wantReason := "go assembles it only beside a Go file, and none beside it is compiled on " + runtime.GOOS + "/" +
		runtime.GOARCH
	if reason := excludedReason(test, alone, "helper.s"); !strings.HasPrefix(reason, wantReason) {
		test.Errorf("the host's build says helper.s is %q, want %q", reason, wantReason)
	}
	if !strings.Contains(alone, `"assemblyInScope":2,`) {
		test.Error("the host's build does not count the two assembly files it compiles, and those alone")
	}

	pipeline, every := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	if reason := excludedReason(test, every, "helper.s"); reason != "checked by the windows/"+runtime.GOARCH+" build" {
		test.Errorf("the run says helper.s is %q, want it checked by the windows build", reason)
	}
	helper := "helper.s:3 cohere-go/asmdecl [" + runtime.GOARCH + "] Helper: wrong argument size 16; expected $...-8"
	if found := assemblyFindings(test, every); !slices.Contains(found, helper) {
		test.Errorf("the run found %q in assembly, want the windows build's %q among them", found, helper)
	}
	want := "go assembles it only beside a Go file, and no build compiles one beside it"
	if reason := excludedReason(test, every, half); reason != want {
		test.Errorf("the run says %s is %q, want %q", half, reason, want)
	}
	if len(pipeline.buildRuns) != 3 {
		test.Errorf("the run checked %d builds, want the host's, the target's and windows", len(pipeline.buildRuns))
	}

	_, narrowed := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", "--host-build-only",
		filepath.Join(root, "native", "helper.s"))
	if strings.Contains(narrowed, `"assemblyInScope"`) || lintRecordOf(test, narrowed).FilesWalked != 0 {
		test.Error("a run narrowed to assembly its build never reads counts it in scope or as checked")
	}
}

// The inputs record names every assembly file the description read to choose the run's builds, one no build loads
// included, and the Go files beside it, one the project leaves out too, so an edit to any of them misses the replay.
func TestTheInputsRecordNamesAssemblyNoBuildLoads(test *testing.T) {
	test.Parallel()
	otherArchitecture(test)
	files := besideFiles()
	files[".gitignore"] = "/native/native_plan9.go\n"
	files["native/native_plan9.go"] = "package native\n"
	root := assemblyModule(test, files)
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	var inputs contract.InputsRecord
	for line := range strings.Lines(stream) {
		if strings.HasPrefix(line, `{"kind":"inputs"`) {
			if decodeError := json.Unmarshal([]byte(line), &inputs); decodeError != nil {
				test.Fatal(decodeError)
			}
		}
	}
	for _, name := range []string{"native/helper.s", "native/native_plan9.go", "split/half_" + thirdPlatform() + ".s"} {
		if path := filepath.Join(root, filepath.FromSlash(name)); !slices.Contains(inputs.Files, path) {
			test.Errorf("the inputs record does not name %s", name)
		}
	}
}

// framepointer judges linux and darwin alone, so it says nothing of another architecture's file in a windows build,
// which asmdecl judges there: the operating system it reads is the build's too.
func TestFramepointerReadsTheBuildsOperatingSystem(test *testing.T) {
	test.Parallel()
	other := otherArchitecture(test)
	root := assemblyModule(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"go": {"rules": {}, "targets": ["windows/` + other + `"]}}`),
	})
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache")
	want := slices.Concat(frameFindings(runtime.GOARCH), frameFindings(other)[:1],
		[]string{plainFinding(runtime.GOARCH), plainFinding(other)})
	slices.Sort(want)
	if found := assemblyFindings(test, stream); !slices.Equal(found, want) {
		test.Errorf("the run found %q in assembly, want %q", found, want)
	}
}

// The host's build is the one go env answers, which a `GOARCH` set after cohere-go was built moves and the process's
// own platform does not, so its assembly is judged by go env's.
//
// Not parallel: it sets the process's `GOARCH`.
func TestTheHostsAssemblyIsJudgedByGoEnvironmentsPlatform(test *testing.T) {
	other := otherArchitecture(test)
	test.Setenv("GOARCH", other)
	root := assemblyModule(test, nil)
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := append(frameFindings(other), plainFinding(other))
	slices.Sort(want)
	if found := assemblyFindings(test, stream); !slices.Equal(found, want) {
		test.Errorf("the run found %q in assembly, want %q", found, want)
	}
}
