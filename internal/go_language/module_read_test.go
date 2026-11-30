package go_language

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sealedVariantRule is the rule whose findings the module-read fixture counts: it judges a switch only over an
// interface sealed in the switching package's own module (#jqmhr86).
const sealedVariantRule = `"rule":"cohere-go/correctness-require-every-sealed-variant"`

// moduleReadRun is the module-read fixture copied and run cold, where top's switch over sealing's Value is no finding,
// sealing being a module of its own, then changed by change and run again: the warm run, its count of the rule's
// findings, and the count under `--no-cache` over the same tree.
func moduleReadRun(test *testing.T, change func(root string)) (warm cachedRun, warmFindings int, uncachedFindings int) {
	test.Helper()
	root := copyFixture(test, filepath.Join("testdata", "module-read"))
	cold := runCached(test, root)
	if found := strings.Count(cold.stream, sealedVariantRule); found != 0 {
		test.Fatalf("want no finding cold, sealing in a module of its own, got %d in %s", found, cold.stream)
	}
	change(root)
	warm = runCached(test, root)
	uncached := runCached(test, root, "--no-cache")
	return warm, strings.Count(warm.stream, sealedVariantRule), strings.Count(uncached.stream, sealedVariantRule)
}

// writeFixtureFile writes contents to the file at relative below root.
func writeFixtureFile(test *testing.T, root string, relative string, contents string) {
	test.Helper()
	if writeError := os.WriteFile(filepath.Join(root, relative), []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing %s: %v", relative, writeError)
	}
}

// Deleting sealing's go.mod moves it into the root module under the same import path, its API and facts as they were,
// so top's own files and every import's output digest are as they were, and top's second key with them. Only the
// module top's rule read of sealing can say its finding changed: sealing's interface is now its own module's, top
// misses, and the run finds the switch as `--no-cache` does.
func TestAModuleReadThatNoLongerHoldsMisses(test *testing.T) {
	test.Parallel()
	warm, warmFindings, uncachedFindings := moduleReadRun(test, func(root string) {
		if removeError := os.Remove(filepath.Join(root, "sealing", "go.mod")); removeError != nil {
			test.Fatalf("deleting sealing's go.mod: %v", removeError)
		}
		writeFixtureFile(test, root, "go.work", "go 1.24\n\nuse .\n")
	})
	if warmFindings != 1 || uncachedFindings != 1 {
		test.Fatalf("want the switch found once sealing is top's module's, warm %d, under --no-cache %d, counts %+v",
			warmFindings, uncachedFindings, warm.counts)
	}
	if warm.counts.Hit != 0 {
		test.Fatalf("want top missed, its read of sealing's module no longer holding, got %+v", warm.counts)
	}
}

// An edit to sealing's Describe that keeps its API moves sealing's first key and leaves its module, so the module top
// read of it holds, and top is restored by its second key, its switch still no finding.
func TestAModuleReadThatHoldsIsRestoredByItsSecondKey(test *testing.T) {
	test.Parallel()
	warm, warmFindings, uncachedFindings := moduleReadRun(test, func(root string) {
		file := filepath.Join(root, "sealing", "sealing.go")
		contents, readError := os.ReadFile(file)
		if readError != nil {
			test.Fatalf("reading %s: %v", file, readError)
		}
		edited := strings.Replace(string(contents), "\treturn \"sealing\"\n", "\treturn \"sealed\"\n", 1)
		if edited == string(contents) {
			test.Fatalf("the fixture's Describe has no body to replace")
		}
		writeFixtureFile(test, root, filepath.Join("sealing", "sealing.go"), edited)
	})
	if warmFindings != 0 || uncachedFindings != 0 {
		test.Fatalf("want no finding, sealing still a module of its own, warm %d, under --no-cache %d", warmFindings,
			uncachedFindings)
	}
	if warm.counts.Hit != 1 || warm.counts.Missed != 1 {
		test.Fatalf("want sealing missed and top restored by its second key, got %+v", warm.counts)
	}
}
