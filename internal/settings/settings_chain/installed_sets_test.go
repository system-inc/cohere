package settings_chain

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// setsPackage holds the sets' bytes, which settings_chain is handed and never links.
const setsPackage = "github.com/system-inc/cohere/internal/settings/sets"

// Not parallel: it reads with no sets installed, which every other test of this package would see, and Go resumes
// the parallel tests only after every test that isn't has ended.
func TestASetReadWithNoSetsInstalledIsRefusedByName(test *testing.T) {
	ReplaceSetFilesForTest(test, nil)
	_, sourceContentsError := SourceContents("cohere:typescript")
	if !errors.Is(sourceContentsError, ErrorNoSetsInstalled) ||
		!strings.Contains(sourceContentsError.Error(), "cohere:typescript") ||
		!strings.Contains(sourceContentsError.Error(), "no sets were installed") {
		test.Errorf("a set read with no sets installed answered %v, want a refusal naming cohere:typescript and "+
			"saying no sets were installed", sourceContentsError)
	}
	names, setNamesError := SetNames()
	if !errors.Is(setNamesError, ErrorNoSetsInstalled) ||
		!strings.Contains(setNamesError.Error(), "no sets were installed") {
		test.Errorf("the sets listed with none installed answered %v and %v, want a refusal saying no sets were "+
			"installed", names, setNamesError)
	}
	// The control: once a set is installed, the same reads answer, so the refusal above is the missing install's.
	ReplaceSetFilesForTest(test, fstest.MapFS{"typescript.json": {Data: []byte(`{"rules": {}}`)}})
	contents, installedError := SourceContents("cohere:typescript")
	if installedError != nil || string(contents) != `{"rules": {}}` {
		test.Errorf("an installed set read as %q and %v, want its bytes", contents, installedError)
	}
	names, setNamesError = SetNames()
	if setNamesError != nil || len(names) != 1 || names[0] != "cohere:typescript" {
		test.Errorf("the installed sets listed as %v and %v, want cohere:typescript alone", names, setNamesError)
	}
}

// settings_chain's build links no set, read from its own listing, the recorded go list -deps of the package: a set's
// bytes linked here would rebuild every test binary that reads a settings file, the Go engine's among them, for an
// edit to a set none of them reads (#fhsb5ay).
func TestSettingsChainLinksNoSet(test *testing.T) {
	test.Parallel()
	listed := build_inputs.Listing(test, ".", []string{"ImportPath"}, ".")
	// The control: the listing names this package, so its dependencies were listed at all.
	sawItself := false
	for _, each := range listed {
		if each.ImportPath == "github.com/system-inc/cohere/internal/settings/settings_chain" {
			sawItself = true
		}
		if each.ImportPath == setsPackage {
			test.Errorf("settings_chain's build links %s; a program hands it the sets with carried_sets.Install "+
				"instead, so only a program that reads a set links them", setsPackage)
		}
	}
	if !sawItself {
		test.Fatalf("the listing of settings_chain's build names no settings_chain among its %d packages, so "+
			"nothing was checked", len(listed))
	}
}
