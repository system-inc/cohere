package load

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/load/tree_tests"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// targetedModuleFiles are a module whose listing turns on the target: a file for each of three operating systems and
// one for an architecture, each importing a package of its own so a file matched to the wrong target changes the
// imports as well as the files, a file for unix alone, a file only a custom tag builds, and a command, whose walk
// takes the linker's dependencies on the target.
var targetedModuleFiles = map[string]string{
	"go.mod":              "module example.com/targeted\n\ngo 1.27\n",
	"targeted.go":         "package targeted\n\nimport \"os\"\n\n// Name is the program's name.\nfunc Name() string { return os.Args[0] }\n",
	"targeted_windows.go": "package targeted\n\nimport _ \"container/list\"\n",
	"targeted_linux.go":   "package targeted\n\nimport _ \"container/ring\"\n",
	"targeted_freebsd.go": "package targeted\n\nimport _ \"container/heap\"\n",
	"targeted_arm64.go":   "package targeted\n\nimport _ \"unicode/utf16\"\n",
	"unix.go":             "//go:build unix\n\npackage targeted\n\nimport _ \"text/tabwriter\"\n",
	"tagged.go":           "//go:build cohere_listing_tag\n\npackage targeted\n\nimport _ \"hash/crc32\"\n",
	"command/tool/main.go": "package main\n\nimport \"example.com/targeted\"\n\n" +
		"func main() { _ = targeted.Name() }\n",
}

// The in-process listing is go list's on every target the toolchain lists, file for file and import for import,
// a command's linker dependencies among them, and a target whose every command links externally is doubted, so go
// list answers it: the extra builds a run checks beside the host's list in this process as the host's does (#37vy8cm).
func TestInProcessListingIsGoListsAnswerOnEveryTarget(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, targetedModuleFiles)
	ports, portsError := project.ReadPorts(directory, []string{"GOWORK=off"})
	if portsError != nil {
		test.Fatal(portsError)
	}
	if len(ports) < 40 {
		test.Fatalf("go tool dist list named %d targets, too few to be the toolchain's", len(ports))
	}
	answered := 0
	for index, port := range ports {
		target := port.OperatingSystem + "/" + port.Architecture
		// The tag rides on every other target, so both sides of the tagged file are listed across the targets.
		goFlags := "GOFLAGS="
		if index%2 == 0 {
			goFlags = "GOFLAGS=-tags=cohere_listing_tag"
		}
		environment := []string{"GOWORK=off", "GOOS=" + port.OperatingSystem, "GOARCH=" + port.Architecture,
			"CGO_ENABLED=0", goFlags}
		if linksExternally(port.OperatingSystem, port.Architecture) {
			test.Run(strings.ReplaceAll(target, "/", "_"), func(test *testing.T) {
				test.Parallel()
				requireExternallyLinked(test, directory, environment, "example.com/targeted/command/tool")
			})
			continue
		}
		answered++
		test.Run(strings.ReplaceAll(target, "/", "_"), func(test *testing.T) {
			test.Parallel()
			requireGoListsAnswer(test, directory, environment, []string{"./..."})
		})
	}
	// Every target but the few that link externally is answered, the extra builds' among them.
	if answered < len(ports)-6 {
		test.Errorf("the lister answered %d of %d targets", answered, len(ports))
	}
}

// The same holds for each extra build a run checks at cohere's own root, listed as cohere-go lists it:
// the builds cohere-go reads for cohere's census, each under the workspace's environment and the build's own
// (see cohere-go's extraBuildRun), so no extra build forks go list.
func TestInProcessListingIsGoListsAnswerOnCoheresOtherBuilds(test *testing.T) {
	test.Parallel()
	workspace, builds := coheresBuilds(test)
	for _, extra := range builds[1:] {
		test.Run(strings.NewReplacer("/", "_", " ", "_", ",", "_").Replace(extra.String()), func(test *testing.T) {
			test.Parallel()
			environment := append(workspace.Environment(), extra.Environment()...)
			requireGoListsAnswer(test, workspace.Root, environment, workspace.Patterns())
		})
	}
}

// noGoEnvironmentFile is the entry that has go read no go env file, so a test's answers are never moved by a person's
// (`go env -w`).
var noGoEnvironmentFile = []string{"GOENV=off"}

// coheresRoot is cohere's own root, the one way load's tests reach cohere's tree: the guard holds every function that
// reaches it to the readers the header differential runs (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
// Under -race it fails the test instead: steward keys load's -race run on no file of the tree, so a test there that
// read one would pass green over an edit nothing reran (#8036dsv). The guard makes this the one way to the tree, so
// this is the claim's catch at run time.
//
// Unless tree_tests.Gate is 1 it skips the test (#unexpl1): load's package runs in Tests with the gate unset, under
// go's own key, which holds none of the tree, and steward runs the tests that reach here (tree_tests.Names, which the
// guard holds to them) apart with the gate at 1, keyed by what they read. The race check comes first, so a -race run,
// whose gate is unset too, still fails a test that would read the tree rather than skipping it.
func coheresRoot(test *testing.T) string {
	test.Helper()
	if raceDetector {
		test.Fatal("under -race no load test reads cohere's tree, since steward keys load's -race run on none of " +
			"its files (#8036dsv): this test reads it, so it belongs off load's -race list or on a corpus apart")
	}
	skipUnlessTreeTestsOpen(test, os.Getenv(tree_tests.Gate))
	root, absoluteError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absoluteError != nil {
		test.Fatal(absoluteError)
	}
	return root
}

// skipUnlessTreeTestsOpen skips test unless gate, tree_tests.Gate's value, is 1, which opens load's tree tests
// (coheresRoot, TestTheTreeTestsGateSkipsUnlessItIsOne).
func skipUnlessTreeTestsOpen(test testing.TB, gate string) {
	test.Helper()
	if gate != "1" {
		test.Skip("it reads cohere's whole tree, which steward runs apart with " + tree_tests.Gate + " at 1, keyed " +
			"by what it reads (#unexpl1)")
	}
}

// skipRecorder is a test that records a skip rather than ending there, so a gate's direction reads without a skip.
type skipRecorder struct {
	testing.TB
	skipped bool
}

// Skip records the skip and goes on.
func (recorder *skipRecorder) Skip(...any) { recorder.skipped = true }

// The tree tests' gate opens only at 1 (#unexpl1): unset, or at any other value, it skips its test, so load's Tests run
// reads no file of cohere's tree, and at 1 it lets the test go on to the tree, as steward's keyed run sets it.
func TestTheTreeTestsGateSkipsUnlessItIsOne(test *testing.T) {
	test.Parallel()
	for gate, skips := range map[string]bool{"": true, "0": true, "true": true, "1": false} {
		recorder := &skipRecorder{TB: test}
		skipUnlessTreeTestsOpen(recorder, gate)
		if recorder.skipped != skips {
			test.Errorf("the gate at %q skipped its test: %t, want %t", gate, recorder.skipped, skips)
		}
	}
}

// coheresBuilds is cohere's own workspace and the builds cohere-go checks it under, as a run of every build reads
// them for cohere's census, the host's first: its go block's targets matched to the toolchain's ports, read with no go
// env file.
func coheresBuilds(test *testing.T) (project.Workspace, []project.Build) {
	test.Helper()
	read := coheresBuildsAt(test, coheresRoot(test))
	return read.workspace, read.builds
}

// coheresRead is what coheresBuildsAt reads of a root: its workspace, its census, the builds cohere-go checks it
// under, and the files no build compiles.
type coheresRead struct {
	workspace project.Workspace
	census    project.Census
	builds    []project.Build
	unbuilt   []project.Unbuilt
}

// coheresBuildsAt is coheresBuilds read at root, cohere's or the header differential's laid copy of it, each census
// file read whole from the disk as BuildsFor asks it (TestEveryReaderOfCoheresGoFilesReadsOnlyTheirHeaders).
func coheresBuildsAt(test *testing.T, root string) coheresRead {
	test.Helper()
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	census, censusError := project.TakeCensus(workspace, settings.IgnoreScope{})
	if censusError != nil {
		test.Fatal(censusError)
	}
	ports, portsError := project.ReadPorts(workspace.Root, workspace.Environment())
	if portsError != nil {
		test.Fatal(portsError)
	}
	// With no go env file, so the builds' flags, which each copies from the host's, are never a person's.
	goEnvironment, environmentError := ReadGoEnvironment(workspace.Root,
		slices.Concat(workspace.Environment(), noGoEnvironmentFile), nil, nil)
	if environmentError != nil {
		test.Fatal(environmentError)
	}
	buildContext, goFlags := goEnvironment.Target()
	builds, unbuilt, buildsError := project.BuildsFor(census, project.HostBuild(buildContext, goFlags), ports,
		settingsTargets(test, workspace.Root, ports), os.ReadFile)
	if buildsError != nil {
		test.Fatal(buildsError)
	}
	if len(builds) < 2 {
		test.Fatalf("cohere's census needs %d builds, so no extra build's listing is compared", len(builds))
	}
	return coheresRead{workspace: workspace, census: census, builds: builds, unbuilt: unbuilt}
}

// settingsTargets are the targets the go block of root's Cohere.jsonc adds, as cohere-go reads them
// (settings.parseTargets), matched to their ports. Read through the reader every settings file shares, since the file
// is JSON with comments and trailing commas.
func settingsTargets(test *testing.T, root string, ports []project.Port) []project.Port {
	test.Helper()
	contents, readError := settings_file.Read(filepath.Join(root, "Cohere.jsonc"))
	if readError != nil {
		test.Fatal(readError)
	}
	var settingsFile struct {
		Go struct {
			Targets []string `json:"targets"`
		} `json:"go"`
	}
	if decodeError := json.Unmarshal(contents, &settingsFile); decodeError != nil {
		test.Fatal(decodeError)
	}
	var targets []project.Port
	for _, target := range settingsFile.Go.Targets {
		for _, port := range ports {
			if port.OperatingSystem+"/"+port.Architecture == target {
				targets = append(targets, port)
			}
		}
	}
	return targets
}

// requireDoubted fails unless the in-process lister doubts listing directory's ./... under environment, for a reason
// that holds reason.
func requireDoubted(test *testing.T, directory string, extra []string, reason string) {
	test.Helper()
	goEnvironment := goEnvironmentOf(test, directory, extra)
	listed, doubt := listInProcess(goEnvironment, []string{"./..."}, nil, nil, nil, nil)
	if doubt == "" {
		test.Fatalf("the lister answered with %d packages", len(listed.packages))
	}
	if !strings.Contains(doubt, reason) {
		test.Errorf("the lister doubted %q, not for %q", doubt, reason)
	}
}

// requireExternallyLinked fails unless the lister doubts directory's ./... under environment for its external
// linking and go list, answering instead, reports the command as one that needs it: the doubt is the toolchain's own
// rule, never broader.
func requireExternallyLinked(test *testing.T, directory string, extra []string, command string) {
	test.Helper()
	requireDoubted(test, directory, extra, "links externally")
	goEnvironment := goEnvironmentOf(test, directory, extra)
	goList, listError := listWithGoList(goEnvironment.guard, directory, goEnvironment.fullEnvironment,
		[]string{"./..."}, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	listed := goList.byPath[command]
	if listed == nil || listed.Error == nil ||
		!strings.Contains(listed.Error.Message, "requires external (cgo) linking") {
		test.Errorf("go list listed %s as %+v, not as needing external linking", command, listed)
	}
}
