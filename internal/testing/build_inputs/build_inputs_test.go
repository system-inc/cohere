package build_inputs

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// refusal is what a stoppingTest panics with when OutsideModule fails it, so the call ends where a real test's
// would and the case reads the message.
type refusal struct{ message string }

// stoppingTest is a test whose Fatal and Fatalf stop the call that made them, as a real test's do, and keep the
// message, so OutsideModule's refusal can be watched without failing this test.
type stoppingTest struct{ testing.TB }

func (stopping stoppingTest) Helper() {
	// No frame is ever reported from a stand-in, so none needs marking.
}

func (stopping stoppingTest) Fatal(arguments ...any) { panic(refusal{fmt.Sprint(arguments...)}) }

func (stopping stoppingTest) Fatalf(format string, arguments ...any) {
	panic(refusal{fmt.Sprintf(format, arguments...)})
}

// outsideModule runs OutsideModule on directory and returns what it returned, or the message it refused with.
func outsideModule(test *testing.T, directory string) (returned string, refused string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			stopped, isRefusal := recovered.(refusal)
			if !isRefusal {
				panic(recovered)
			}
			refused = stopped.message
		}
	}()
	return OutsideModule(stoppingTest{test}, directory), ""
}

// Record opens the files a build constraint leaves out too, so an edit that compiles one in is a miss: a Go file
// under `//go:build never` (IgnoredGoFiles) and an assembly file for another system (IgnoredOtherFiles). The
// fixture is a module of one package, so what Record opens is exactly its directory, its compiled file, those two
// files and its go.mod; it has no go.sum, and no workspace is read.
//
// Not parallel: it sets `GOWORK` and `GOFLAGS`, which are the process's, so the fixture is listed as a module of its
// own whatever workspace and flags the test runs under.
func TestRecordOpensTheFilesABuildConstraintLeavesOut(test *testing.T) {
	test.Setenv("GOWORK", "off")
	test.Setenv("GOFLAGS", "")
	test.Setenv("GOPROXY", "off")
	module := test.TempDir()
	for name, content := range map[string]string{
		"go.mod":      "module example.com/fixture\n\ngo 1.21\n",
		"lib.go":      "package fixture\n",
		"other.go":    "//go:build never\n\npackage fixture\n",
		"asm_plan9.s": "// assembled for plan9 alone\n",
	} {
		if writeError := os.WriteFile(filepath.Join(module, name), []byte(content), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if opened := Record(test, OutsideModule(test, module), "."); opened != 5 {
		test.Errorf(
			"Record read %d paths, want 5: the directory, lib.go, other.go, asm_plan9.s and go.mod",
			opened,
		)
	}
}

// Listing names a package's directory as the path it was given, not with its symbolic links resolved: go is told the
// directory with -C, and names it as given only when `PWD` names it too, so a caller that compares Dir with its own
// path, as steward's link check does, matches in a checkout reached through a link.
//
// Not parallel: it sets `GOWORK` and `GOFLAGS`, which are the process's, so the fixture is listed as a module of its
// own whatever workspace and flags the test runs under.
func TestListingNamesADirectoryReachedThroughALinkAsGiven(test *testing.T) {
	test.Setenv("GOWORK", "off")
	test.Setenv("GOFLAGS", "")
	test.Setenv("GOPROXY", "off")
	fixture := test.TempDir()
	module := filepath.Join(fixture, "module")
	if makeError := os.Mkdir(module, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for name, content := range map[string]string{
		"go.mod": "module example.com/fixture\n\ngo 1.21\n",
		"lib.go": "package fixture\n",
	} {
		if writeError := os.WriteFile(filepath.Join(module, name), []byte(content), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	link := filepath.Join(fixture, "link")
	if symlinkError := os.Symlink(module, link); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	directories := []string{}
	for _, listed := range Listing(test, OutsideModule(test, link), nil, ".") {
		directories = append(directories, listed.Directory)
	}
	if !slices.Equal(directories, []string{link}) {
		test.Errorf("Listing named the fixture's package directories %q, want %q, the path as given", directories, link)
	}
}

// recordChildVariable, set, makes TestRecordStatsAPackagesDirectoryAndOpensItsFiles a child that records the module
// the variable names and ends, so its test log says how Record read each path.
const recordChildVariable = "COHERE_BUILD_INPUTS_RECORD_CHILD"

// Record stats a package's directory and opens the files in it the build reads (#pp8rm6e): Go keys a stat on the
// directory's own size, mode and time, which an added, removed or renamed file moves, and an open on every entry's
// time, so an edit to a file the build never reads, a package's test file, reran every test that recorded the
// package. The test reads the test log Go would key a child of this binary on: the directory is a stat line and no
// open line, and lib.go an open.
func TestRecordStatsAPackagesDirectoryAndOpensItsFiles(test *testing.T) {
	test.Parallel()
	if module := os.Getenv(recordChildVariable); module != "" {
		Record(test, module, ".")
		return
	}
	module, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	for name, content := range map[string]string{
		"go.mod":         "module example.com/fixture\n\ngo 1.21\n",
		"lib.go":         "package fixture\n",
		"lib_test.go":    "package fixture\n",
		"notes/notes.md": "not a package\n",
	} {
		path := filepath.Join(module, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(content), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	logPath := filepath.Join(test.TempDir(), "testlog")
	child := exec.Command(os.Args[0], "-test.run=^TestRecordStatsAPackagesDirectoryAndOpensItsFiles$",
		"-test.testlogfile="+logPath)
	child.Env = append(os.Environ(), recordChildVariable+"="+OutsideModule(test, module), "GOWORK=off", "GOFLAGS=",
		"GOPROXY=off")
	if output, childError := child.CombinedOutput(); childError != nil {
		test.Fatalf("the recording child: %v\n%s", childError, output)
	}
	log, logError := os.ReadFile(logPath)
	if logError != nil {
		test.Fatal(logError)
	}
	lines := strings.Split(string(log), "\n")
	for _, want := range []string{"stat " + module, "open " + filepath.Join(module, "lib.go")} {
		if !slices.Contains(lines, want) {
			test.Errorf("the child's test log lacks %q:\n%s", want, log)
		}
	}
	if slices.Contains(lines, "open "+module) {
		test.Errorf("Record opened the package's directory, so every entry's time keys it:\n%s", log)
	}
}

// recordForChildVariable, set, makes TestRecordForOpensWhatOnlyThatPlatformsBuildImports a child that records, for
// the platform the variable names first, `linux/amd64`, the module it names after a space, and ends.
const recordForChildVariable = "COHERE_BUILD_INPUTS_RECORD_FOR_CHILD"

// RecordFor records the build of the platform it is given (#2dg96q1): a package only a `_linux.go` file imports is
// opened for linux/amd64 and not for darwin/arm64, and one only a `_darwin.go` file imports the other way round, read
// from the test log Go would key a child of this binary on. Each platform is named rather than read from the host, so
// the test reads the same on a Mac and on a Linux box.
func TestRecordForOpensWhatOnlyThatPlatformsBuildImports(test *testing.T) {
	test.Parallel()
	if named := os.Getenv(recordForChildVariable); named != "" {
		platform, module, _ := strings.Cut(named, " ")
		operatingSystem, architecture, _ := strings.Cut(platform, "/")
		RecordFor(test, Platform{OperatingSystem: operatingSystem, Architecture: architecture}, module, ".")
		return
	}
	module, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	for name, content := range map[string]string{
		"go.mod":                   "module example.com/fixture\n\ngo 1.21\n",
		"lib.go":                   "package fixture\n",
		"lib_linux.go":             "package fixture\n\nimport _ \"example.com/fixture/linuxonly\"\n",
		"lib_darwin.go":            "package fixture\n\nimport _ \"example.com/fixture/darwinonly\"\n",
		"linuxonly/linuxonly.go":   "package linuxonly\n",
		"darwinonly/darwinonly.go": "package darwinonly\n",
	} {
		path := filepath.Join(module, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(content), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	linuxOnly := "open " + filepath.Join(module, "linuxonly", "linuxonly.go")
	darwinOnly := "open " + filepath.Join(module, "darwinonly", "darwinonly.go")
	for platform, opens := range map[string][2]string{
		"linux/amd64":  {linuxOnly, darwinOnly},
		"darwin/arm64": {darwinOnly, linuxOnly},
	} {
		logPath := filepath.Join(test.TempDir(), "testlog")
		child := exec.Command(os.Args[0], "-test.run=^TestRecordForOpensWhatOnlyThatPlatformsBuildImports$",
			"-test.testlogfile="+logPath)
		child.Env = append(os.Environ(), recordForChildVariable+"="+platform+" "+OutsideModule(test, module),
			"GOWORK=off", "GOFLAGS=", "GOPROXY=off")
		if output, childError := child.CombinedOutput(); childError != nil {
			test.Fatalf("the recording child for %s: %v\n%s", platform, childError, output)
		}
		log, logError := os.ReadFile(logPath)
		if logError != nil {
			test.Fatal(logError)
		}
		lines := strings.Split(string(log), "\n")
		if !slices.Contains(lines, opens[0]) {
			test.Errorf("recording for %s, the child's test log lacks %q:\n%s", platform, opens[0], log)
		}
		if slices.Contains(lines, opens[1]) {
			test.Errorf("recording for %s, the child's test log holds %q, another platform's:\n%s", platform,
				opens[1], log)
		}
	}
}

// OutsideModule passes a directory of the test's own and refuses this package's, and one that only reaches this
// package through a symbolic link, since what go reads there is the module's code (#h1e0b8b).
func TestOutsideModuleRefusesADirectoryInsideTheModule(test *testing.T) {
	test.Parallel()
	fixture := test.TempDir()
	if returned, refused := outsideModule(test, fixture); refused != "" || returned != fixture {
		test.Errorf("a temporary directory was refused or changed: returned %q, refused %q", returned, refused)
	}
	if _, refused := outsideModule(test, "."); !strings.Contains(refused, "is inside the module") {
		test.Errorf("this package's own directory was not refused as inside the module: %q", refused)
	}
	here, workingDirectoryError := os.Getwd()
	if workingDirectoryError != nil {
		test.Fatal(workingDirectoryError)
	}
	link := filepath.Join(fixture, "link")
	if symlinkError := os.Symlink(here, link); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	if _, refused := outsideModule(test, link); !strings.Contains(refused, "is inside the module") {
		test.Errorf("a link into the module was not refused: %q", refused)
	}
}

// A module's own go.mod brings the go.sum beside it, and a module cache's `<version>.mod` brings none, since its
// download directory never holds one and an open of it would be a read of a path no module has.
func TestAModuleCachesGoModBringsNoGoSum(test *testing.T) {
	test.Parallel()
	for goMod, want := range map[string][]string{
		"/repository/go.mod": {"/repository/go.mod", "/repository/go.sum"},
		"/repository/modules/inner/go.mod": {"/repository/modules/inner/go.mod",
			"/repository/modules/inner/go.sum"},
		"/modules/cache/download/golang.org/x/sync/@v/v0.23.0.mod": {
			"/modules/cache/download/golang.org/x/sync/@v/v0.23.0.mod"},
	} {
		if got := moduleFiles(goMod); !slices.Equal(got, want) {
			test.Errorf("%s brings %q, want %q", goMod, got, want)
		}
	}
}
