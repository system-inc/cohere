//go:build unix

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"

	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The preflight holds the merge's module sums to what the integrate job's build will need of them (#xg8w9hk,
// preflightOnlySums): #491 passed every test and went red after 40 minutes, since the job's build wrote four lines
// into go.work.sum and its tree guard refused a tree that moved. A replace by a directory never touches a sum, so the
// fixture's module requires a dependency a module proxy of the test's own serves, read once to fill a module cache of
// the test's own, and the preflight runs offline against that cache.

// preflightOnlyDependency is the module the sums fixtures require.
var preflightOnlyDependency = module.Version{Path: "example.com/dependency", Version: "v1.0.0"}

// preflightOnlyServed is the dependency as a test's proxy served it: the proxy's directory written as a `GOPROXY` file
// tree, a module cache it filled whole, and the two lines a go.sum holds of it, its zip's and its go.mod's.
type preflightOnlyServed struct {
	proxy    string
	cache    string
	zipSum   string
	goModSum string
}

// servedDependency writes a module proxy of the dependency as files, `<module>/@v/list` and the version's `.info`,
// `.mod` and `.zip`, the zip written from its source by golang.org/x/mod/zip, and fills a module cache of the test's
// own from it with goPath, no checksum database asked, its files writable so the test's cleanup removes them.
func servedDependency(test *testing.T, goPath string) preflightOnlyServed {
	test.Helper()
	directory := test.TempDir()
	goMod := "module " + preflightOnlyDependency.Path + "\n\ngo 1.21\n"
	source := filepath.Join(directory, "source")
	writeFiles(test, source, map[string]string{"go.mod": goMod,
		"dependency.go": "// Package dependency is the fixture's dependency.\npackage dependency\n\n" +
			"// Word is its word.\nconst Word = \"dependency\"\n"})
	served := preflightOnlyServed{proxy: filepath.Join(directory, "proxy"), cache: filepath.Join(directory, "modules")}
	versions := filepath.Join(served.proxy, filepath.FromSlash(preflightOnlyDependency.Path), "@v")
	version := preflightOnlyDependency.Version
	writeFiles(test, versions, map[string]string{"list": version + "\n",
		version + ".info": "{\"Version\":\"" + version + "\",\"Time\":\"2026-01-01T00:00:00Z\"}\n",
		version + ".mod":  goMod})
	archive, createError := os.Create(filepath.Join(versions, version+".zip"))
	if createError != nil {
		test.Fatal(createError)
	}
	zipError := zip.CreateFromDir(archive, preflightOnlyDependency, source)
	if closeError := archive.Close(); zipError != nil || closeError != nil {
		test.Fatalf("writing the dependency's zip: %v, %v", zipError, closeError)
	}
	downloading := exec.Command(goPath, "mod", "download", "-json", preflightOnlyDependency.String())
	downloading.Dir = test.TempDir()
	downloading.Env = own_go_cache.Environment([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + scratchHome(test),
		"GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=file://" + filepath.ToSlash(served.proxy),
		"GOSUMDB=off", "GOMODCACHE=" + served.cache, "GOFLAGS=-modcacherw"}, test.TempDir())
	output, downloadError := downloading.Output()
	if downloadError != nil {
		test.Fatalf("go mod download of the dependency from the test's proxy: %v\n%s", downloadError, output)
	}
	var downloaded struct {
		Sum      string
		GoModSum string
	}
	if decodeError := json.Unmarshal(output, &downloaded); decodeError != nil || downloaded.Sum == "" ||
		downloaded.GoModSum == "" {
		test.Fatalf("go mod download said no sums (%v):\n%s", decodeError, output)
	}
	served.zipSum = preflightOnlyDependency.Path + " " + version + " " + downloaded.Sum
	served.goModSum = preflightOnlyDependency.Path + " " + version + "/go.mod " + downloaded.GoModSum
	return served
}

// preflightOnlyOffline is what a preflight's go runs in against cache: goPath's directory first on the path, no go
// env file of the account's, the local toolchain, cache as the module cache and a Go cache of the test's own. The
// preflight turns the proxy and the checksum database off itself.
func preflightOnlyOffline(test *testing.T, goPath string, cache string) []string {
	test.Helper()
	return own_go_cache.Environment([]string{"PATH=" + filepath.Dir(goPath) + string(os.PathListSeparator) +
		os.Getenv("PATH"), "GOENV=off", "GOTOOLCHAIN=local", "GOMODCACHE=" + cache}, test.TempDir())
}

// requiringDependency are a head's files making the fixture's module a workspace that requires the dependency, its
// go.sum holding sums, and a package that imports it.
func requiringDependency(sums ...string) map[string]string {
	return map[string]string{
		"go.work": "go 1.27\n\nuse .\n",
		"go.mod": "module example.com/fixture\n\ngo 1.27\n\nrequire " + preflightOnlyDependency.Path + " " +
			preflightOnlyDependency.Version + "\n",
		"go.sum": strings.Join(sums, "\n") + "\n",
		"beta/beta.go": "package beta\n\nimport \"" + preflightOnlyDependency.Path + "\"\n\n" +
			"// Said is the dependency's word.\nconst Said = dependency.Word\n",
	}
}

// A merge whose go.sum lacks the zip sum of a module a package imports is refused, as #491 would have been, naming
// go.work.sum, which go wrote it into, and the line it wrote, with the fix, exiting 1 before go vet runs; one whose
// go.sum holds every sum passes, the type-check's line saying the sums held.
func TestThePreflightAloneHoldsTheMergesModuleSums(test *testing.T) {
	test.Parallel()
	goPath := needs.Tool(test, "go", "the sums check runs go list itself")
	for _, row := range []struct {
		name     string
		complete bool
	}{
		{"a zip sum the merge lacks", false},
		{"every sum", true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			served := servedDependency(test, goPath)
			fixture := newIntegrateJobFixture(test)
			sums := []string{served.goModSum}
			if row.complete {
				sums = append(sums, served.zipSum)
			}
			fixture.commitOn(fixture.worktree("a"), requiringDependency(sums...),
				"base: the fixture requires a dependency")
			head := fixture.git(fixture.repository, "rev-parse", "a")
			ran := fixture.preflightOnly(preflightOnlyOffline(test, goPath, served.cache),
				fixture.preflightOnlyArguments(head, preflightOnlyTitle)...)
			if row.complete {
				if ran.exit != 0 || !strings.HasPrefix(ran.output, "preflight clean onto ") ||
					strings.Contains(ran.output, "unchecked") {
					test.Fatalf("the preflight exited %d and said %q, want 0, clean, nothing unchecked:\n%s", ran.exit,
						ran.output, ran.errors)
				}
				if want := "steward: preflight-only type-check: go vet passed in "; !strings.Contains(ran.errors,
					want) || !strings.Contains(ran.errors, ", its module sums held in ") {
					test.Errorf("the preflight doesn't say %q and the sums held:\n%s", want, ran.errors)
				}
				return
			}
			if ran.exit != 1 || ran.output != "" {
				test.Fatalf("the preflight exited %d and said %q, want 1 and nothing:\n%s", ran.exit, ran.output,
					ran.errors)
			}
			for _, want := range []string{"steward: the merge's module sums are incomplete: ",
				"\n  go.work.sum, which the merge doesn't hold, gained:\n    " + served.zipSum + "\n",
				"under the `go.work` area for go.work.sum"} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the preflight doesn't say %q:\n%s", want, ran.errors)
				}
			}
			if strings.Contains(ran.errors, "go vet passed") {
				test.Errorf("the preflight vetted a merge it refused:\n%s", ran.errors)
			}
		})
	}
}

// A module this machine's cache lacks leaves the sums unchecked, never refused (#xg8w9hk): main requires the
// dependency, with every sum, and a package imports it, and the head changes another package; the cache holds the
// dependency's go.mod and not its zip, so go vet of the package the head changes passes and the sums check's listing
// of every package can't load the importer. The clean line says the sums unchecked here and names the module.
func TestThePreflightAloneSaysTheModuleSumsUncheckedWhereTheCacheLacksAModule(test *testing.T) {
	test.Parallel()
	goPath := needs.Tool(test, "go", "the sums check runs go list itself")
	served := servedDependency(test, goPath)
	fixture := newIntegrateJobFixture(test)
	fixture.commitOn(fixture.worktree("a"), requiringDependency(served.goModSum, served.zipSum),
		"base: the fixture requires a dependency")
	fixture.landedMain()
	candidate := fixture.candidateFromMain("c")
	fixture.commitOn(candidate, map[string]string{"alpha/alpha.go": "// Package alpha is the fixture's own.\n" +
		"package alpha\n"}, "alpha: a file of its own")
	// The cache's download directory is written as a proxy's is: the version's list, its .info and .mod, and no zip.
	partial := filepath.Join(test.TempDir(), "modules")
	versions := filepath.Join(served.proxy, filepath.FromSlash(preflightOnlyDependency.Path), "@v")
	copied := map[string]string{}
	for _, name := range []string{"list", preflightOnlyDependency.Version + ".info",
		preflightOnlyDependency.Version + ".mod"} {
		copied[name] = string(readMaybeMissing(test, filepath.Join(versions, name)))
	}
	writeFiles(test, filepath.Join(partial, "cache", "download", filepath.FromSlash(preflightOnlyDependency.Path),
		"@v"), copied)
	ran := fixture.preflightOnly(preflightOnlyOffline(test, goPath, partial),
		fixture.preflightOnlyArguments(fixture.git(fixture.repository, "rev-parse", "c"), preflightOnlyTitle)...)
	unchecked := "; unchecked here: the module sums (this machine's module cache lacks " +
		preflightOnlyDependency.String() + ")\n"
	if ran.exit != 0 || !strings.HasPrefix(ran.output, "preflight clean onto ") ||
		!strings.HasSuffix(ran.output, unchecked) {
		test.Fatalf("the preflight exited %d and said %q, want 0 and clean ending %q:\n%s", ran.exit, ran.output,
			unchecked, ran.errors)
	}
	for _, want := range []string{"go vet passed in ", ", its module sums unchecked\n",
		"steward: preflight-only type-check: the module sums (this machine's module cache lacks " +
			preflightOnlyDependency.String() + ") unchecked here\n"} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the preflight doesn't say %q:\n%s", want, ran.errors)
		}
	}
}
