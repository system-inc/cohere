package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/repository"
)

// copyPathsFixture is a tree at a temporary top with the files generatedCopyPaths stats: the root module's, a workspace
// module holding a go.sum, and one without, which lays its go.mod alone.
func copyPathsFixture(test *testing.T) string {
	test.Helper()
	top := test.TempDir()
	for _, name := range []string{"go.mod", "go.sum", "go.work", "go.work.sum", ".gitmodules",
		"modules/kept/go.mod", "modules/kept/go.sum", "modules/unused/go.mod", "command/steward/main.go"} {
		file := filepath.Join(top, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(file, []byte("x\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return top
}

// copyPathsStandIn stands in for go: `list -m` answers modules, `list -deps` answers packages, each a directory a line.
func copyPathsStandIn(modules []string, packages []string) goListed {
	return func(_ string, _ []string, arguments ...string) ([]byte, error) {
		if slices.Contains(arguments, "-m") {
			return []byte(strings.Join(modules, "\n") + "\n"), nil
		}
		return []byte(strings.Join(packages, "\n") + "\n"), nil
	}
}

func TestTheCopyPathsNameEachPackageDirectoryOnceAndEveryModulesFiles(test *testing.T) {
	test.Parallel()
	top := copyPathsFixture(test)
	paths, pathsError := generatedCopyPaths(top, nil, copyPathsStandIn(
		[]string{top, filepath.Join(top, "modules", "kept"), filepath.Join(top, "modules", "unused")},
		[]string{
			filepath.Join(top, "command", "steward"),
			filepath.Join(top, "internal", "format"),
			// Inside a listed directory, laid with it.
			filepath.Join(top, "internal", "format", "css"),
			// Inside a listed module's directory, which lays its go.mod and go.sum with it.
			filepath.Join(top, "modules", "kept"),
			// In the module cache, the laid module set's, never the runner's.
			filepath.Join(filepath.Dir(top), "module-cache", "golang.org", "x", "sys"),
		}))
	if pathsError != nil {
		test.Fatal(pathsError)
	}
	want := []string{".gitmodules", "command/steward", "go.mod", "go.sum", "go.work", "go.work.sum",
		"internal/format", "modules/kept", "modules/unused/go.mod"}
	if !slices.Equal(paths, want) {
		test.Fatalf("the list is %q, want %q", paths, want)
	}
}

// lastValue is the value of name in environment as a child reads it, the last one named, or "".
func lastValue(environment []string, name string) string {
	value := ""
	for _, variable := range environment {
		if named, isNamed := strings.CutPrefix(variable, name+"="); isNamed {
			value = named
		}
	}
	return value
}

func TestTheCopyPathsAreTheUnionOverEveryPlatformARunnerBuildsOn(test *testing.T) {
	test.Parallel()
	top := copyPathsFixture(test)
	var asked []string
	paths, pathsError := generatedCopyPaths(top, []string{"GOOS=windows", "GOARCH=386"},
		func(_ string, environment []string, arguments ...string) ([]byte, error) {
			if slices.Contains(arguments, "-m") {
				return []byte(top + "\n"), nil
			}
			platform := lastValue(environment, "GOOS") + "/" + lastValue(environment, "GOARCH") + " cgo " +
				lastValue(environment, "CGO_ENABLED")
			asked = append(asked, platform)
			packages := []string{filepath.Join(top, "command", "steward")}
			// Imported only from a file of linux's build, so darwin's listing never names it.
			if strings.HasPrefix(platform, "linux/amd64 ") {
				packages = append(packages, filepath.Join(top, "internal", "process_linux"))
			}
			// Imported only from a file of a cgo build.
			if strings.HasSuffix(platform, " cgo 1") {
				packages = append(packages, filepath.Join(top, "internal", "native_calls"))
			}
			return []byte(strings.Join(packages, "\n") + "\n"), nil
		})
	if pathsError != nil {
		test.Fatal(pathsError)
	}
	want := []string{".gitmodules", "command/steward", "go.mod", "go.sum", "go.work", "go.work.sum",
		"internal/native_calls", "internal/process_linux"}
	if !slices.Equal(paths, want) {
		test.Fatalf("the list is %q, want %q", paths, want)
	}
	wantAsked := []string{"darwin/arm64 cgo 0", "darwin/arm64 cgo 1", "linux/amd64 cgo 0", "linux/amd64 cgo 1"}
	if !slices.Equal(asked, wantAsked) {
		test.Fatalf("go was asked for %q, want %q", asked, wantAsked)
	}
}

// copyPathsThroughALinkVariable names the link to the workspace TestCopyPathsThroughALinkChild lists.
const copyPathsThroughALinkVariable = "COHERE_COPY_PATHS_THROUGH_A_LINK_CHILD"

// A top given through a link is listed whole, as go names its directories below the link, and neither the link nor the
// folder it leads to is statted: Go's test cache keys a directory's stat on its size and time, so a stat of the top
// would rerun the test for any entry added there. A child lists it, logging every read its process makes.
func TestTheCopyPathsOfATopGivenThroughALinkNameItsPackagesAndStatNoTop(test *testing.T) {
	test.Parallel()
	folder := test.TempDir()
	workspace := filepath.Join(folder, "workspace")
	for name, contents := range map[string]string{
		"go.work":                   "go 1.27\n\nuse (\n\t.\n\t./modules/kept\n)\n",
		"go.mod":                    "module example.com/top\n\ngo 1.27\n",
		"internal/format/format.go": "package format\n",
		"modules/kept/go.mod":       "module example.com/kept\n\ngo 1.27\n",
		"modules/kept/kept.go":      "package kept\n",
		"command/steward/main.go": "package main\n\nimport (\n\t_ \"example.com/kept\"\n" +
			"\t_ \"example.com/top/internal/format\"\n)\n\nfunc main() {}\n",
	} {
		path := filepath.Join(workspace, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	link := filepath.Join(folder, "link")
	if linkError := os.Symlink("workspace", link); linkError != nil {
		test.Fatal(linkError)
	}
	resolvedWorkspace, resolveError := filepath.EvalSymlinks(workspace)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	// The workspace's own go.work, no flags of the caller's, no proxy to reach and no toolchain to fetch.
	environment := []string{}
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GOFLAGS=") && !strings.HasPrefix(variable, "GOWORK=") {
			environment = append(environment, variable)
		}
	}
	log := filepath.Join(test.TempDir(), "testlog")
	child := exec.Command(os.Args[0], "-test.run=^TestCopyPathsThroughALinkChild$", "-test.testlogfile="+log)
	child.Env = append(environment, "GOPROXY=off", "GOTOOLCHAIN=local", copyPathsThroughALinkVariable+"="+link)
	if output, childError := child.CombinedOutput(); childError != nil {
		test.Fatalf("the child that lists %s failed: %v\n%s", link, childError, output)
	}
	contents, readError := os.ReadFile(log)
	if readError != nil {
		test.Fatal(readError)
	}
	for line := range strings.SplitSeq(string(contents), "\n") {
		if path, isStat := strings.CutPrefix(line, "stat "); isStat &&
			slices.Contains([]string{link, workspace, resolvedWorkspace}, path) {
			test.Errorf("listing the copy paths statted the top, %s, which keys the test on every entry added there",
				path)
		}
	}
}

// TestCopyPathsThroughALinkChild is TestTheCopyPathsOfATopGivenThroughALinkNameItsPackagesAndStatNoTop's child, and
// does nothing in any other run.
// Not parallel: it is the whole of the child's run, which logs everything the process reads.
func TestCopyPathsThroughALinkChild(test *testing.T) {
	link := os.Getenv(copyPathsThroughALinkVariable)
	if link == "" {
		return
	}
	paths, pathsError := generatedCopyPaths(link, os.Environ(), runGoListed)
	if pathsError != nil {
		test.Fatal(pathsError)
	}
	want := []string{".gitmodules", "command/steward", "go.mod", "go.sum", "go.work", "go.work.sum",
		"internal/format", "modules/kept"}
	if !slices.Equal(paths, want) {
		test.Fatalf("the list of a top given through a link is %q, want %q", paths, want)
	}
}

func TestTheFactsFilesCopyPathsCoverTheListStewardGenerates(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	// go list reads what the build reads in its own process, which Go's test cache never sees; recording it here
	// keys this result on them, so an import added to steward's build reruns the test. A file of another platform's
	// build is among those recorded, so an import added there reruns it too.
	build_inputs.Record(test, root, copyPathsBuilt)
	factsPaths, factsError := factsCopyPaths(root)
	if factsError != nil {
		test.Fatal(factsError)
	}
	// A file that names no layOnly has a runner copy the whole tree, which holds every path steward's build reads: the
	// facts file goes without one across Loom's cutover from layOnly to copyPaths, since one server refuses each name
	// (#04r3869).
	if len(factsPaths) == 0 {
		test.Logf("%s names no layOnly, so a runner copies the whole tree", integrateFactsPath)
		return
	}
	generated, generatedError := generatedCopyPaths(root, os.Environ(), runGoListed)
	if generatedError != nil {
		test.Fatal(generatedError)
	}
	// Loom lays the list the base's file holds, so a pull request that adds an import outside it can't build steward
	// on its own integration: the path goes in first, in a pull request of its own (copy_paths.go's opening comment).
	if uncovered := copyPathsUncovered(factsPaths, generated); len(uncovered) != 0 {
		test.Fatalf("%s's layOnly leaves out %q, which steward's build reads on a runner, so this change can't "+
			"build steward on its own integration, which copies the base's list. Add the paths to the file in a pull "+
			"request of its own, and land this change after it", integrateFactsPath, uncovered)
	}
	if unneeded := copyPathsUnneeded(factsPaths, generated); len(unneeded) != 0 {
		test.Logf("%s's layOnly holds %q, which nothing generates now: trim it once no open pull request needs it",
			integrateFactsPath, unneeded)
	}
}

func TestAFactsListCoversTheGeneratedListWhenEachGeneratedPathIsCopied(test *testing.T) {
	test.Parallel()
	generated := []string{".gitmodules", "command/steward", "go.mod", "internal/format/css"}
	for _, row := range []struct {
		name       string
		factsPaths []string
		uncovered  []string
		unneeded   []string
	}{
		{"the generated list itself", generated, nil, nil},
		// The first of the two pull requests: the path added before the import that needs it.
		{"one path more", append(slices.Clone(generated), "internal/next"), nil, []string{"internal/next"}},
		{"a directory holding a generated one", []string{".gitmodules", "command/steward", "go.mod", "internal/format"},
			nil, nil},
		// The second pull request on a base without the first: the import's directory isn't laid.
		{"a generated path left out", []string{".gitmodules", "command/steward", "go.mod"},
			[]string{"internal/format/css"}, nil},
		{"a directory inside a generated one", []string{".gitmodules", "command/steward", "go.mod",
			"internal/format/css/parse"}, []string{"internal/format/css"}, []string{"internal/format/css/parse"}},
		{"a name that only begins like a generated one", []string{".gitmodules", "command/steward", "go.mod",
			"internal/format/cs"}, []string{"internal/format/css"}, []string{"internal/format/cs"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if uncovered := copyPathsUncovered(row.factsPaths, generated); !slices.Equal(uncovered, row.uncovered) {
				test.Fatalf("left out %q, want %q", uncovered, row.uncovered)
			}
			if unneeded := copyPathsUnneeded(row.factsPaths, generated); !slices.Equal(unneeded, row.unneeded) {
				test.Fatalf("unneeded %q, want %q", unneeded, row.unneeded)
			}
		})
	}
}

func TestTheCopyPathsRefuseAPackageAtTheTopAndAModuleWithoutItsGoMod(test *testing.T) {
	test.Parallel()
	top := copyPathsFixture(test)
	for _, row := range []struct {
		name     string
		modules  []string
		packages []string
		says     string
	}{
		{"a package at the top", []string{top}, []string{top}, "the tree's top"},
		{"a module without its go.mod", []string{top, filepath.Join(top, "modules", "missing")}, nil,
			"holds no go.mod"},
		{"a module outside the tree", []string{top, filepath.Dir(top)}, nil, "outside the tree"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			_, pathsError := generatedCopyPaths(top, nil, copyPathsStandIn(row.modules, row.packages))
			if pathsError == nil || !strings.Contains(pathsError.Error(), row.says) {
				test.Fatalf("the list's error is %v, want one saying %q", pathsError, row.says)
			}
		})
	}
}

func TestTheCopyPathsAreHeldToTheRunnersGrammar(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		paths []string
		takes bool
	}{
		{"plain paths", []string{".gitmodules", "internal/format", "go.work.sum"}, true},
		{"a part with a space", []string{"internal/a b"}, false},
		{"a parent part", []string{"internal/../x"}, false},
		{"thirteen parts", []string{strings.Repeat("a/", 12) + "a"}, false},
		{"a path past 128 bytes", []string{strings.Repeat("a", 60) + "/" + strings.Repeat("b", 60) + "/abcdefgh"},
			false},
		{"no path", nil, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if refusal := copyPathsRefusal(row.paths); (refusal == nil) != row.takes {
				test.Fatalf("the refusal of %q is %v, want taken %v", row.paths, refusal, row.takes)
			}
		})
	}
}

func TestVerifyRefusesAsReadOutsideCopyWhenTheCopyLeftOutWhatItReads(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	record := func(contents string) string {
		file, createError := os.CreateTemp(directory, "copy-record-*.json")
		if createError != nil {
			test.Fatal(createError)
		}
		if _, writeError := file.WriteString(contents); writeError != nil {
			test.Fatal(writeError)
		}
		if closeError := file.Close(); closeError != nil {
			test.Fatal(closeError)
		}
		return file.Name()
	}
	if refusal := readOutsideCopyRefusal(""); refusal != nil {
		test.Fatalf("a job copied whole is refused: %v", refusal)
	}
	if refusal := readOutsideCopyRefusal(record(`{"layOnly":[".gitmodules","go.mod"],"absent":[]}`)); refusal != nil {
		test.Fatalf("a copy naming .gitmodules is refused: %v", refusal)
	}
	refusal := readOutsideCopyRefusal(record(`{"layOnly":["go.mod","command/steward"],"absent":[]}`))
	if refusal == nil || !strings.HasPrefix(refusal.Error(), "ReadOutsideCopy .gitmodules:") ||
		!strings.Contains(refusal.Error(), "go.mod, command/steward") {
		test.Fatalf("a copy leaving out .gitmodules is refused with %v, want ReadOutsideCopy naming it and the list",
			refusal)
	}
	if refusal := readOutsideCopyRefusal(filepath.Join(directory, "missing.json")); refusal == nil {
		test.Fatal("a record that can't be read passes")
	}
	if refusal := readOutsideCopyRefusal(record(`{"absent":[]}`)); refusal == nil {
		test.Fatal("a record naming no list passes")
	}
}
