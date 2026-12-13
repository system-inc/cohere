package go_language

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
)

// A run that keeps a system cache runs its lister's go commands in a Go cache beside it, kept across runs
// (load.Children.ListerGoCache): once the description's early start has fetched the host's lister state, the folder
// holds go's cache. A run under `--no-system-cache` keeps no folder there, and its commands each make a temporary
// cache of their own.
func TestARunKeepsItsListersGoCacheBesideTheSystemCache(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		name  string
		extra []string
		keeps bool
	}{
		{name: "a system cache", keeps: true},
		{name: "no system cache", extra: []string{"--no-system-cache"}},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			root := copyFixture(test, filepath.Join("testdata", "other-builds"))
			arguments := append([]string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-cache",
				"--types"}, each.extra...)
			request, parseError := parseInvocation(arguments)
			if parseError != nil {
				test.Fatal(parseError)
			}
			request.standardLibrary.systemCacheRoot = test.TempDir()
			described, describeError := describeProject(request)
			if describeError != nil {
				test.Fatal(describeError)
			}
			described.awaitStarted()
			// go writes a README into every cache it opens.
			_, statError := os.Stat(filepath.Join(listerGoCacheDirectory(request.standardLibrary.systemCacheRoot),
				"README"))
			if kept := statError == nil; kept != each.keeps {
				test.Errorf("the lister's Go cache is beside the system cache: %t, want %t (%v)", kept, each.keeps,
					statError)
			}
		})
	}
}
