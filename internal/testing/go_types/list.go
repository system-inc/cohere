// Package go_types loads Go packages with their syntax and types for the tests that read cohere's own source,
// and never compiles a package of cohere's to do it (#qnnnkbf).
//
// golang.org/x/tools/go/packages runs `go list -compiled`, `-export` or `-overlay`, each of which compiles,
// on every load. What a test here reads comes two ways instead. The packages of the module it inspects are
// parsed and type-checked from source, with any overlay read in place of the files it names, which compiles
// nothing. Every other package, the standard library, the TypeScript checker and its shims, the modules they
// need, is read from export data a product holds (product.go), built once per test process by the first test
// that asks for it, or, for a test whose point is to type-check everything from source, type-checked from
// source too.
//
// The only go commands a load runs are `go list -deps -json` and `go env -json`, which read and never build.
// Product.Find alone compiles, with `go list -export`, once per product in a test process, and never a package
// of the module the tests inspect.
package go_types

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/testing/listed_directories"
	"github.com/system-inc/cohere/modules/go_listing"
)

// listedFields are the go_listing.Package fields the loader reads, asked of go list so it computes nothing else.
var listedFields = "ImportPath,Name,Dir,Standard,DepOnly,GoFiles,CgoFiles,IgnoredGoFiles,Imports,ImportMap,Deps," +
	"Module,Error,DepsErrors,TestGoFiles,XTestGoFiles,TestImports,XTestImports"

// listing is one `go list -deps -json` run: every package the patterns name and everything they import, in
// the order go prints them, dependencies first.
type listing struct {
	packages []*go_listing.Package
	byPath   map[string]*go_listing.Package
}

var listings = struct {
	sync.Mutex
	byRequest map[string]*listingOnce
}{byRequest: map[string]*listingOnce{}}

type listingOnce struct {
	once      sync.Once
	listing   *listing
	listError error
}

// list runs go list once per directory, environment and patterns in this process: the tree does not change
// while a test binary runs, and the guards ask for the same listing for each overlay they read. A listing that can be
// stopped is its own caller's alone, never kept, so one stopped partway answers no other load.
func list(stopping context.Context, directory string, environment []string, patterns []string) (*listing, error) {
	if stopping.Done() != nil {
		return runList(stopping, directory, environment, patterns)
	}
	request := strings.Join(
		[]string{directory, strings.Join(environment, "\x00"), strings.Join(patterns, "\x00")},
		"\x01",
	)
	listings.Lock()
	entry := listings.byRequest[request]
	if entry == nil {
		entry = &listingOnce{}
		listings.byRequest[request] = entry
	}
	listings.Unlock()
	entry.once.Do(func() { entry.listing, entry.listError = runList(stopping, directory, environment, patterns) })
	return entry.listing, entry.listError
}

func runList(
	stopping context.Context,
	directory string,
	environment []string,
	patterns []string,
) (*listing, error) {
	// No "--" before the patterns: a runner's stand-in go refuses any flag it does not know, that one too.
	// -pgo=off, as cohere-go's loader lists (internal/go_language/load/listing.go): command/cohere holds the
	// release's default.pgo (#r6sqd2c), and under Go's default -pgo=auto go list prints each package that command
	// imports a second time, as `testing [github.com/system-inc/cohere/command/cohere]`, so the command's own test
	// files resolved against those copies and failed to type-check. Types are the same with or without a profile.
	output, goCommandError := goCommand(
		stopping,
		directory,
		environment,
		append([]string{"list", "-e", "-deps", "-pgo=off", "-json=" + listedFields}, patterns...)...,
	)
	if goCommandError != nil {
		return nil, goCommandError
	}
	packages, decodeError := go_listing.Decode(output)
	if decodeError != nil {
		return nil, decodeError
	}
	result := &listing{byPath: map[string]*go_listing.Package{}}
	for index := range packages {
		result.packages = append(result.packages, &packages[index])
		result.byPath[packages[index].ImportPath] = &packages[index]
	}
	if len(result.packages) == 0 {
		return nil, fmt.Errorf("go list found no packages for %s in %s", strings.Join(patterns, " "), directory)
	}
	// What go list read in its process, read again in this one, so a test that loads packages has its result keyed on
	// them (#cmpsz8p).
	workspace, absolutePathError := filepath.Abs(directory)
	if absolutePathError != nil {
		return nil, absolutePathError
	}
	// The ignored files less the tests': a listing serves a load of the packages alone, and Load opens the roots'
	// ignored test files itself when it reads their tests (openIgnoredTestFiles).
	listed_directories.Open(workspace, patterns, listedReads(result.packages, listed_directories.WithoutTestFiles))
	return result, nil
}

// listedReads is what listed_directories.Open needs of each of packages, with ignored the files of each package's
// IgnoredGoFiles it opens.
func listedReads(packages []*go_listing.Package, ignored func([]string) []string) []listed_directories.Package {
	reads := make([]listed_directories.Package, 0, len(packages))
	for _, listed := range packages {
		each := listed_directories.Package{
			ImportPath:   listed.ImportPath,
			Directory:    listed.Directory,
			Root:         !listed.DepOnly,
			IgnoredFiles: ignored(listed.IgnoredGoFiles),
		}
		if listed.Module != nil && listed.Module.Main {
			each.MainModule, each.MainGoMod = true, listed.Module.GoMod
		}
		reads = append(reads, each)
	}
	return reads
}

// openIgnoredTestFiles opens each root's test files the build constraints leave out, for a load that reads the roots'
// tests: an edit in place that flips one in changes the tests it type-checks (#pp8rm6e).
func openIgnoredTestFiles(directory string, listed *listing, roots map[string]bool) error {
	workspace, absolutePathError := filepath.Abs(directory)
	if absolutePathError != nil {
		return absolutePathError
	}
	var rootPackages []*go_listing.Package
	for _, listedPackage := range listed.packages {
		if roots[listedPackage.ImportPath] {
			rootPackages = append(rootPackages, listedPackage)
		}
	}
	// No patterns: the listing's walks were read when it was listed, and these reads add the test files alone.
	listed_directories.Open(workspace, nil, listedReads(rootPackages, listed_directories.TestFiles))
	return nil
}

// goEnvironment is the environment every go command here runs in: this process's, with environment added
// and without any `-overlay` in `GOFLAGS`. The loader reads an overlay itself, in place of the files it names,
// and an -overlay go saw would only make go list answer for files the loader reads anyway; a runner that
// never builds refuses a go command whose `GOFLAGS` carries one.
func goEnvironment(environment []string) []string {
	result := []string{}
	for _, variable := range append(os.Environ(), environment...) {
		if flags, found := strings.CutPrefix(variable, "GOFLAGS="); found {
			kept := []string{}
			for _, flag := range strings.Fields(flags) {
				if !strings.HasPrefix(flag, "-overlay") && !strings.HasPrefix(flag, "--overlay") {
					kept = append(kept, flag)
				}
			}
			variable = "GOFLAGS=" + strings.Join(kept, " ")
		}
		result = append(result, variable)
	}
	return result
}

// goCommandWait is how long a go command that was stopped is waited on for its output to close, past which the read
// ends, so a process it left holding the pipe never holds the load.
const goCommandWait = 5 * time.Second

// goCommand runs one go command in directory, killed when stopping ends, and returns its standard output, or an error
// carrying its standard error.
func goCommand(
	stopping context.Context,
	directory string,
	environment []string,
	arguments ...string,
) ([]byte, error) {
	absolute, absolutePathError := filepath.Abs(directory)
	if absolutePathError != nil {
		return nil, absolutePathError
	}
	// go changes into the directory itself with -C, its first argument, and the command's Dir stays unset:
	// starting a child in a directory stats that directory in this process, and the test cache keys a stat
	// of the module root on its time, so a test would rerun on any entry added at the root.
	command := exec.CommandContext(stopping, "go", append([]string{"-C", absolute}, arguments...)...)
	command.WaitDelay = goCommandWait
	// PWD names the directory as this process spells it, so go names every file under it the same way and
	// an overlay's paths match go list's, through a symbolic link too (/tmp is /private/tmp on a Mac).
	command.Env = append(goEnvironment(environment), "PWD="+absolute)
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, outputError := command.Output()
	if stopping.Err() != nil {
		return nil, fmt.Errorf("go %s was stopped: %w", arguments[0], context.Cause(stopping))
	}
	if outputError != nil {
		shown := strings.Join(arguments, " ")
		if len(shown) > 300 {
			shown = shown[:300] + "..."
		}
		return nil, fmt.Errorf("go %s: %w\n%s", shown, outputError, strings.TrimSpace(standardError.String()))
	}
	return output, nil
}

// goEnvironmentValues is what go env says of the values that change a package's types, under environment.
func goEnvironmentValues(
	stopping context.Context,
	directory string,
	environment []string,
) (map[string]string, error) {
	output, goCommandError := goCommand(
		stopping,
		directory,
		environment,
		"env",
		"-json",
		"GOVERSION",
		"GOOS",
		"GOARCH",
		"GOEXPERIMENT",
	)
	if goCommandError != nil {
		return nil, goCommandError
	}
	values := map[string]string{}
	if decodeError := json.Unmarshal(output, &values); decodeError != nil {
		return nil, fmt.Errorf("reading go env's output: %w", decodeError)
	}
	if values["GOVERSION"] == "" || values["GOOS"] == "" || values["GOARCH"] == "" {
		return nil, fmt.Errorf("go env named no GOVERSION, GOOS or GOARCH: %v", values)
	}
	return values, nil
}

// Toolchain names the go that a load in directory under environment reads with, and so the standard library it reads:
// its `GOVERSION`, and its `GOEXPERIMENT` when it has one.
func Toolchain(stopping context.Context, directory string, environment []string) (string, error) {
	values, valuesError := goEnvironmentValues(stopping, directory, environment)
	if valuesError != nil {
		return "", valuesError
	}
	return strings.TrimSpace(values["GOVERSION"] + " " + values["GOEXPERIMENT"]), nil
}

// moduleAt is the directory of the go.mod at or above directory and the module path it declares.
func moduleAt(directory string) (root string, path string, moduleAtError error) {
	absolute, absolutePathError := filepath.Abs(directory)
	if absolutePathError != nil {
		return "", "", absolutePathError
	}
	for current := absolute; ; current = filepath.Dir(current) {
		content, readError := os.ReadFile(filepath.Join(current, "go.mod"))
		if readError == nil {
			for _, line := range strings.Split(string(content), "\n") {
				if declared, found := strings.CutPrefix(strings.TrimSpace(line), "module "); found {
					return current, strings.Trim(strings.TrimSpace(declared), `"`), nil
				}
			}
			return "", "", fmt.Errorf("%s names no module", filepath.Join(current, "go.mod"))
		}
		if filepath.Dir(current) == current {
			return "", "", fmt.Errorf("no go.mod at or above %s", absolute)
		}
	}
}

// exportSet is every listed package outside the source module that imports nothing of it, directly or
// not: the packages export data can stand for. A package that imports the source module has to be
// type-checked against the source module's packages as this load reads them, so it is read from source too.
func exportSet(listed *listing, sourceModule string) map[string]bool {
	inSource := map[string]bool{}
	for _, listedPackage := range listed.packages {
		if listedPackage.Module != nil && listedPackage.Module.Path == sourceModule {
			inSource[listedPackage.ImportPath] = true
		}
	}
	exported := map[string]bool{}
	for _, listedPackage := range listed.packages {
		if inSource[listedPackage.ImportPath] {
			continue
		}
		reachesSource := false
		for _, dependency := range listedPackage.Deps {
			reachesSource = reachesSource || inSource[dependency]
		}
		if !reachesSource {
			exported[listedPackage.ImportPath] = true
		}
	}
	return exported
}
