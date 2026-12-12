package load

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// headerVerdictFixtureFiles are a module whose directories hold what a directory reader makes of a directory's files
// together: package a's directory holds a second package name, a command that `//go:build ignore` leaves out, and an
// external test package, cgo with `#cgo` lines, an embed of a sibling file, a file go/build skips by its leading
// underscore, and one it builds only for linux and one only for windows, which cohere's settings name as targets: two
// systems, so whatever system the host is, one of them is another and its file needs a second build
// (TestTheFixtureNeedsASecondBuildOnEveryHost);
// package b imports a, so the listings cross directories, and holds no cgo, so the copy of go/build reads its files
// itself, where a directory with a file importing "C" is go/build's own to read (errorCgoFile). Two package names that
// both build are not among them: the in-process lister doubts on go/build's MultiplePackageError (packagesIn,
// readFrom), so the differential stops rather than judging, and no verdict could pass. nested is a module of its own
// that the workspace doesn't use, so go's walk leaves it out and no reader reads its file, which passes read by no
// reader.
var headerVerdictFixtureFiles = map[string]string{
	"go.mod":    "module example.com/verdicts\n\ngo 1.27\n",
	"Cohere.ts": settings_fixture.CohereTypeScript("{\"go\": {\"targets\": [\"linux/amd64\", \"windows/amd64\"]}}"),
	"a/a.go": "package a\n\nimport \"strings\"\n\n// Upper is text in capitals.\n" +
		"func Upper(text string) string { return strings.ToUpper(text) }\n",
	"a/a_test.go": "package a_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/verdicts/a\"\n)\n\n" +
		"func TestUpper(test *testing.T) {\n\tif a.Upper(\"x\") != \"X\" {\n\t\ttest.Fail()\n\t}\n}\n",
	"a/generate.go": "//go:build ignore\n\npackage main\n\nimport \"fmt\"\n\n" +
		"func main() { fmt.Println(\"generated\") }\n",
	"a/cgo.go": "package a\n\n/*\n#cgo CFLAGS: -DFIXTURE=1\n#cgo linux LDFLAGS: -lm\n" +
		"static int fixture(void) { return FIXTURE; }\n*/\nimport \"C\"\n\n// Fixture is the C side's number.\n" +
		"func Fixture() int { return int(C.fixture()) }\n",
	"a/embedded.go": "package a\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar data string\n\n" +
		"// Data is the embedded file.\nfunc Data() string { return data }\n",
	"a/data.txt":     "embedded\n",
	"a/_skipped.go":  "package skipped\n\nfunc Skipped() {}\n",
	"a/a_linux.go":   "package a\n\nimport \"os\"\n\nfunc linuxArguments() []string { return os.Args }\n",
	"a/a_windows.go": "package a\n\nimport \"os\"\n\nfunc windowsArguments() []string { return os.Args }\n",
	"b/b.go": "package b\n\nimport \"example.com/verdicts/a\"\n\n// Shout is b in capitals.\n" +
		"func Shout() string { return a.Upper(\"b\") }\n",
	"b/whisper.go": "package b\n\nimport \"strings\"\n\n// Whisper is b in small letters.\n" +
		"func Whisper() string { return strings.ToLower(\"B\") }\n",
	"nested/go.mod":    "module example.com/nested\n\ngo 1.27\n",
	"nested/nested.go": "package nested\n\n// Nested is read by no reader of the workspace.\nfunc Nested() {}\n",
}

// writeHeaderVerdictFixture writes files below a directory of the test's own, its links resolved, as the go command
// names the directories it lists by the path it runs in, with a repository whose index is every file, as the copy
// writes its index from the tree's, and returns the directory.
func writeHeaderVerdictFixture(test *testing.T, files map[string]string) string {
	test.Helper()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeListingFiles(test, root, files)
	var tracked []git_tree.IndexEntry
	for name := range files {
		tracked = append(tracked, git_tree.IndexEntry{Entry: git_tree.Entry{Path: name}})
	}
	if writeError := written_repository.Write(root, tracked...); writeError != nil {
		test.Fatal(writeError)
	}
	return root
}

// The fixture needs a second build whatever the host is: with each port the toolchain lists standing as the host,
// cohere's census of the fixture needs more than the host's build, so the tests that compare the extra builds'
// listings over it (TestTheHeaderDifferentialsContextHoldsWhatItsVerdictTurnsOn, TestHeaderVerdictsComposeOnAFixture)
// compare on a Linux box as on a Mac, never reading which builds they get off the machine they run on (#szbxyv0). Red
// with the fixture narrowed to one system, its windows file and target left out, which a linux host with cgo on
// needs no second build for.
func TestTheFixtureNeedsASecondBuildOnEveryHost(test *testing.T) {
	test.Parallel()
	root := writeHeaderVerdictFixture(test, headerVerdictFixtureFiles)
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	census, censusError := project.TakeCensus(workspace, settings_file.IgnoreScope{})
	if censusError != nil {
		test.Fatal(censusError)
	}
	ports, portsError := project.ReadPorts(workspace.Root, workspace.Environment())
	if portsError != nil {
		test.Fatal(portsError)
	}
	if len(ports) < 40 {
		test.Fatalf("go tool dist list named %d targets, too few to be the toolchain's", len(ports))
	}
	targets := settingsTargets(test, root, ports)
	// Under each cgo setting, since a host with cgo off needs a build of its own for the fixture's cgo file whatever
	// its targets, and the host a box gives, cgo on, would need none.
	for _, port := range ports {
		for _, cgoEnabled := range []bool{false, true} {
			host := project.Build{OperatingSystem: port.OperatingSystem, Architecture: port.Architecture,
				CgoEnabled: cgoEnabled}
			builds, _, buildsError := project.BuildsFor(census, host, ports, targets, os.ReadFile)
			if buildsError != nil {
				test.Fatal(buildsError)
			}
			if len(builds) < 2 {
				test.Errorf("with %s as the host, the fixture's census needs builds %v, so a test comparing the "+
					"extra builds' listings there would have none", host, builds)
			}
		}
	}
}

// The header differential's verdicts compose per file (#8036dsv): on a fixture holding what a directory reader makes
// of a directory's files together (headerVerdictFixtureFiles), judging every file in one batch and judging each file
// alone, every other file copied whole, give the same verdicts, and each passes, so a verdict the store keeps for one
// file holds whatever batch judged it. The nested module's file alone is said read by no reader. Red with no file said
// so (readByNoReader).
func TestHeaderVerdictsComposeOnAFixture(test *testing.T) {
	test.Parallel()
	root := writeHeaderVerdictFixture(test, headerVerdictFixtureFiles)
	covered, _ := coveredGoFiles(test, root)
	var paths []string
	for _, each := range covered {
		paths = append(paths, each.Path)
	}
	wantPaths := []string{"a/_skipped.go", "a/a.go", "a/a_linux.go", "a/a_test.go", "a/a_windows.go", "a/cgo.go",
		"a/embedded.go", "a/generate.go", "b/b.go", "b/whisper.go", "nested/nested.go"}
	if !slices.Equal(paths, wantPaths) {
		test.Fatalf("covered %v, want %v", paths, wantPaths)
	}
	var together []string
	var togetherUnread []string
	alone := make([][]string, len(covered))
	// Not parallel: the group returns only once every judgement is in, which the comparison below reads.
	test.Run("judgements", func(test *testing.T) {
		test.Run("together", func(test *testing.T) {
			test.Parallel()
			judgement := judgeHeaders(test, root, covered, covered)
			together, togetherUnread = judgement.passed, judgement.unread
		})
		for index, each := range covered {
			test.Run(strings.ReplaceAll(each.Path, "/", "_"), func(test *testing.T) {
				test.Parallel()
				alone[index] = judgeHeaders(test, root, covered, []verdict_store.Covered{each}).passed
			})
		}
	})
	slices.Sort(together)
	everyAlone := slices.Concat(alone...)
	slices.Sort(everyAlone)
	if !slices.Equal(together, everyAlone) || !slices.Equal(together, wantPaths) {
		test.Errorf("judged together %v passed and alone %v, want every covered file %v", together, everyAlone,
			wantPaths)
	}
	if !slices.Equal(togetherUnread, []string{"nested/nested.go"}) {
		test.Errorf("judged together %v passed read by no reader, want nested/nested.go alone", togetherUnread)
	}
}
