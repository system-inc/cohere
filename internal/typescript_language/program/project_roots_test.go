package program

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A file the config's glob lists can be gone, or unreadable, by the time the program reads it. That is
// routine with many writers sharing the tree, and on 2026-10-03 it panicked a build on a large project with a
// message blaming path casing (3,790 named, 3,789 loaded). These pin what Build does instead.

func TestClassifyMissingRootsTellsTheFiveCasesApart(test *testing.T) {
	test.Parallel()
	states := map[string]rootState{
		"gone.ts":   rootAbsent,
		"locked.ts": rootUnreadable,
		"cased.ts":  rootReadable,
		"Genesis.a": rootUnsupported,
	}
	inspect := func(fileName string) rootState { return states[fileName] }

	cases := []struct {
		name    string
		missing []string
		want    rootsVerdict
	}{
		{"nothing missing", nil, rootsComplete},
		{"every missing root is gone, so the tree moved", []string{"gone.ts"}, rootsMoved},
		{"a missing root exists but cannot be read", []string{"locked.ts"}, rootsUnreadable},
		{"a missing root exists and reads, so it did not match", []string{"cased.ts"}, rootsUnmatched},
		// The order is the order of seriousness: one real mismatch is a defect however much else moved,
		// so it is never retried away.
		{"a mismatch outranks a moved tree", []string{"gone.ts", "cased.ts"}, rootsUnmatched},
		{"an unreadable root outranks a moved tree", []string{"gone.ts", "locked.ts"}, rootsUnreadable},
		{"a missing root of an extension the compiler doesn't take", []string{"Genesis.a"}, rootsUnsupported},
		{"an unsupported root outranks an unreadable one", []string{"locked.ts", "Genesis.a"}, rootsUnsupported},
		{"an unsupported root outranks an unreadable one after it", []string{"Genesis.a", "locked.ts"},
			rootsUnsupported},
		{"a mismatch outranks an unsupported root", []string{"Genesis.a", "cased.ts"}, rootsUnmatched},
	}
	for _, testCase := range cases {
		if got := classifyMissingRoots(testCase.missing, inspect); got != testCase.want {
			test.Errorf("%s: got verdict %d, want %d", testCase.name, got, testCase.want)
		}
	}
}

// The whole path, with no seam: a root the glob lists and the program cannot read. Before this, Build
// returned a graph and ProjectFiles panicked.
func TestBuildRefusesARootItCannotReadInsteadOfPanicking(test *testing.T) {
	test.Parallel()
	directory := writeMismatchFixture(test, map[string]string{
		"tsconfig.json": mismatchFixtureConfiguration,
		"Alpha.ts":      "export const alpha = 1;\n",
		"Locked.ts":     "export const locked = 2;\n",
	})
	locked := filepath.Join(directory, "Locked.ts")
	if changeModeError := os.Chmod(locked, 0o000); changeModeError != nil {
		test.Fatal(changeModeError)
	}
	test.Cleanup(func() {
		// Ignored: the mode is put back only to be tidy, since removing the temporary directory unlinks the
		// file whatever its mode.
		os.Chmod(locked, 0o644)
	})
	if file, openError := os.Open(locked); openError == nil {
		// Ignored: the file was opened read-only, only to learn whether it can be, so closing it loses nothing.
		file.Close()
		test.Skip("this user can read a mode-000 file, so the fixture cannot make a root unreadable")
	}

	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("Build panicked on an unreadable root: %v", recovered)
		}
	}()
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory})
	if buildError == nil {
		test.Fatalf("Build returned a graph of %d project files from a config naming 2, one unreadable",
			len(graph.ProjectFiles()))
	}
	if !strings.Contains(buildError.Error(), "Locked.ts") ||
		!strings.Contains(buildError.Error(), "could not be read") {
		test.Fatalf("the error does not name the unreadable file and why: %v", buildError)
	}
}

// A healthy build returns exactly the files the config named, which is the other direction of the
// guard: a verification that refused everything would pass the test above.
func TestBuildReturnsEveryNamedFileWhenNothingMoved(test *testing.T) {
	test.Parallel()
	directory := writeMismatchFixture(test, map[string]string{
		"tsconfig.json": mismatchFixtureConfiguration,
		"Alpha.ts":      "export const alpha = 1;\n",
		"Beta.ts":       "export const beta = 2;\n",
	})
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	if named, got := len(graph.Configuration.FileNames()), len(graph.ProjectFiles()); named != 2 || got != 2 {
		test.Fatalf("named %d and returned %d project files, want 2 and 2", named, got)
	}
}

// Real concurrency, no seam: files created and deleted while Build runs. Whatever the interleaving, a
// build either returns every file its config named or an error, and never panics.
func TestBuildNeverPanicsWhileTheTreeChangesUnderIt(test *testing.T) {
	test.Parallel()
	directory := writeMismatchFixture(test, map[string]string{
		"tsconfig.json": mismatchFixtureConfiguration,
		"Alpha.ts":      "export const alpha = 1;\n",
	})
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for index := 0; ; index++ {
			select {
			case <-stop:
				return
			default:
			}
			name := filepath.Join(directory, "Churn"+string(rune('A'+index%8))+".ts")
			// Ignored: the churn only has to move the tree under the build, a write or removal that fails is
			// one change fewer, and the test's claim holds for every interleaving.
			os.WriteFile(name, []byte("export const churn = 1;\n"), 0o644)
			// Ignored: as the write above, one change fewer.
			os.Remove(name)
		}
	}()
	defer func() {
		close(stop)
		<-done
	}()

	for attempt := 0; attempt < 40; attempt++ {
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					test.Fatalf("attempt %d: Build panicked while the tree changed: %v", attempt, recovered)
				}
			}()
			graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory})
			if buildError != nil {
				return
			}
			if named, got := len(graph.Configuration.FileNames()), len(graph.ProjectFiles()); named != got {
				test.Fatalf("attempt %d: a successful build named %d files and returned %d", attempt, named, got)
			}
		}()
	}
}

// Genesis's case, whole (#d0m9ewb): a tsconfig naming `.a` files without `"sourceExtensions": [".a"]` is refused
// for their extension, never as the casing defect it once read as ("named 5, 0 matched"), and with it the
// capital-named file is in the program, matched by its canonical path.
func TestARootOfAnExtensionTheCompilerDoesNotTakeIsNamedForIt(test *testing.T) {
	test.Parallel()
	options := `"compilerOptions":{"strict":true,"noEmit":true,"lib":["ES2022"]}`
	files := `"files":["Genesis.a","Index.ts"]}`
	for name, testCase := range map[string]struct {
		configuration string
		wantError     string
	}{
		"without sourceExtensions": {`{` + options + `,` + files, "sourceExtensions"},
		"with sourceExtensions":    {`{` + options + `,"sourceExtensions":[".a"],` + files, ""},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := writeMismatchFixture(test, map[string]string{
				"tsconfig.json": testCase.configuration,
				"Genesis.a":     "export const genesis = 1;\n",
				"Index.ts":      "export const index = 2;\n",
			})
			graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory})
			if testCase.wantError == "" {
				if buildError != nil {
					test.Fatalf("building: %v", buildError)
				}
				if got := len(graph.ProjectFiles()); got != 2 {
					test.Fatalf("the program holds %d of the 2 named files, Genesis.a among them", got)
				}
				return
			}
			if buildError == nil {
				test.Fatal("a tsconfig naming an .a file without sourceExtensions built")
			}
			for _, want := range []string{"Genesis.a", testCase.wantError, "doesn't take as source"} {
				if !strings.Contains(buildError.Error(), want) {
					test.Errorf("the refusal lacks %q: %v", want, buildError)
				}
			}
			if strings.Contains(buildError.Error(), "canonicalization") {
				test.Errorf("the refusal blames casing for an extension: %v", buildError)
			}
		})
	}
}

// A config naming a file that was never there is a config error, told in tsc's words (TS6053), and not the
// race a file deleted mid-run would be: the file is absent at the first read as well as the second.
func TestARootThatWasNeverThereIsAConfigErrorNotARace(test *testing.T) {
	test.Parallel()
	directory := writeMismatchFixture(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true},"files":["main.ts"]}`,
		"main.a":        "x\n",
	})
	_, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory})
	if buildError == nil {
		test.Fatal("a config naming a file that does not exist built")
	}
	for _, want := range []string{"main.ts", "which is not there", "TS6053"} {
		if !strings.Contains(buildError.Error(), want) {
			test.Errorf("the refusal lacks %q: %v", want, buildError)
		}
	}
	if strings.Contains(buildError.Error(), "disappeared") {
		test.Errorf("the refusal reads as a race: %v", buildError)
	}
}
