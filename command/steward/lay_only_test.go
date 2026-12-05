package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/repository"
)

// layOnlyFixture is a tree at a temporary top with the files layOnlyPaths stats: the root module's, a workspace module
// holding a go.sum, and one without, which lays its go.mod alone.
func layOnlyFixture(test *testing.T) string {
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

// layOnlyStandIn stands in for go: `list -m` answers modules, `list -deps` answers packages, each a directory a line.
func layOnlyStandIn(modules []string, packages []string) goListed {
	return func(_ string, _ []string, arguments ...string) ([]byte, error) {
		if slices.Contains(arguments, "-m") {
			return []byte(strings.Join(modules, "\n") + "\n"), nil
		}
		return []byte(strings.Join(packages, "\n") + "\n"), nil
	}
}

func TestTheLayOnlyListLaysEachPackageDirectoryOnceAndEveryModulesFiles(test *testing.T) {
	test.Parallel()
	top := layOnlyFixture(test)
	paths, pathsError := layOnlyPaths(top, nil, layOnlyStandIn(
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

func TestTheLayOnlyListIsTheUnionOverEveryPlatformARunnerBuildsOn(test *testing.T) {
	test.Parallel()
	top := layOnlyFixture(test)
	var asked []string
	paths, pathsError := layOnlyPaths(top, []string{"GOOS=windows", "GOARCH=386"},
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

// integrateFactsPath is the facts file Loom reads an integrate job's facts from, layOnly among them.
const integrateFactsPath = ".loom/workflows/Integrate.jsonc"

func TestTheFactsFilesLayOnlyIsTheListStewardGenerates(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	// go list reads what the build reads in its own process, which Go's test cache never sees; recording it here
	// keys this result on them, so an import added to steward's build reruns the test. A file of another platform's
	// build is among those recorded, so an import added there reruns it too.
	build_inputs.Record(test, root, layOnlyBuilt)
	contents, readError := settings_file.Read(repository.Path(test, integrateFactsPath))
	if readError != nil {
		test.Fatalf("reading %s: %v", integrateFactsPath, readError)
	}
	var facts struct {
		LayOnly []string `json:"layOnly"`
	}
	if decodeError := json.Unmarshal(contents, &facts); decodeError != nil {
		test.Fatalf("reading %s: %v", integrateFactsPath, decodeError)
	}
	generated, generatedError := layOnlyPaths(root, os.Environ(), runGoListed)
	if generatedError != nil {
		test.Fatal(generatedError)
	}
	if !slices.Equal(facts.LayOnly, generated) {
		encoded, encodeError := json.MarshalIndent(generated, "    ", "    ")
		if encodeError != nil {
			test.Fatal(encodeError)
		}
		test.Fatalf("%s's layOnly isn't the list steward generates, so a runner would lay a tree steward can't "+
			"build or one wider than it needs. Paste `go run ./command/steward %s` into it:\n    \"layOnly\": %s,\n"+
			"only in the file: %q\nonly generated: %q", integrateFactsPath, layOnlyVerb, encoded,
			layOnlyMissing(facts.LayOnly, generated), layOnlyMissing(generated, facts.LayOnly))
	}
}

// layOnlyMissing is every path of these that others doesn't hold.
func layOnlyMissing(these []string, others []string) []string {
	var missing []string
	for _, path := range these {
		if !slices.Contains(others, path) {
			missing = append(missing, path)
		}
	}
	return missing
}

func TestTheLayOnlyListRefusesAPackageAtTheTopAndAModuleWithoutItsGoMod(test *testing.T) {
	test.Parallel()
	top := layOnlyFixture(test)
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
			_, pathsError := layOnlyPaths(top, nil, layOnlyStandIn(row.modules, row.packages))
			if pathsError == nil || !strings.Contains(pathsError.Error(), row.says) {
				test.Fatalf("the list's error is %v, want one saying %q", pathsError, row.says)
			}
		})
	}
}

func TestTheLayOnlyListIsHeldToTheRunnersGrammar(test *testing.T) {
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
			if refusal := layOnlyRefusal(row.paths); (refusal == nil) != row.takes {
				test.Fatalf("the refusal of %q is %v, want taken %v", row.paths, refusal, row.takes)
			}
		})
	}
}

func TestVerifyRefusesAsUnlaidReadWhenTheLayLeftOutWhatItReads(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	record := func(contents string) string {
		file, createError := os.CreateTemp(directory, "unlaid-*.json")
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
	if refusal := unlaidReadRefusal(""); refusal != nil {
		test.Fatalf("a job laid whole is refused: %v", refusal)
	}
	if refusal := unlaidReadRefusal(record(`{"layOnly":[".gitmodules","go.mod"],"absent":[]}`)); refusal != nil {
		test.Fatalf("a lay naming .gitmodules is refused: %v", refusal)
	}
	refusal := unlaidReadRefusal(record(`{"layOnly":["go.mod","command/steward"],"absent":[]}`))
	if refusal == nil || !strings.HasPrefix(refusal.Error(), "UnlaidRead .gitmodules:") ||
		!strings.Contains(refusal.Error(), "go.mod, command/steward") {
		test.Fatalf("a lay leaving out .gitmodules is refused with %v, want UnlaidRead naming it and the list",
			refusal)
	}
	if refusal := unlaidReadRefusal(filepath.Join(directory, "missing.json")); refusal == nil {
		test.Fatal("a record that can't be read passes")
	}
	if refusal := unlaidReadRefusal(record(`{"absent":[]}`)); refusal == nil {
		test.Fatal("a record naming no list passes")
	}
}
