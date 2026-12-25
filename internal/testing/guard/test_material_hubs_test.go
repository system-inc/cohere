package guard

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/guard_overlay"
)

// testMaterialPackage is the package that says what a test is (#9hrmtjk).
const testMaterialPackage = "github.com/system-inc/cohere/internal/typescript_language/test_material"

// testMaterialHubs are the packages test binaries link whether or not they ask what a test is, by pattern from the
// module root: rule and next_js, which every rule package reaches, the settings file and its reader, which most of
// the module's test binaries link, edit, and the formatter. A change to what a test is reruns every test binary
// linking test_material, so none of these may link it. Measured on 2026-12-19 with `go list -test -deps` over ./...:
// test_material is linked by 19 of 495 test binaries, where the same notions inside source_name, which the settings
// readers import for TreatedAs, were linked by 354 of 494.
var testMaterialHubs = []string{
	"./internal/typescript_language/rule",
	"./internal/typescript_language/ecmascript/next_js",
	"./internal/settings/settings_file",
	"./settings_file_reader",
	"./internal/edit",
	"./internal/format/...",
}

// No hub links test_material, directly or through a package it imports, in its code outside tests (#9hrmtjk): only the
// packages that ask what a test is import it, so a change to that notion reruns their test binaries and not every other
// package's. A rule asks test_material with what its context gives, its file's name, FilePathFromRoot and TestsRoutes,
// so rule never needs it. It reads the hubs as go list does, through the overlay guard_overlay.Variable names when a
// run names one (guardOverlay), so a mutant run through `steward test -overlay` is judged as it would build.
func TestHubPackagesNeverLinkTestMaterial(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..", "..")
	arguments := slices.Clone(testMaterialHubs)
	if overlay := os.Getenv(guard_overlay.Variable); overlay != "" {
		arguments = append([]string{"-overlay=" + overlay}, arguments...)
	}
	hubs := 0
	for _, listed := range build_inputs.Listing(test, root, []string{"ImportPath", "Imports", "Deps", "DepOnly"},
		arguments...) {
		if listed.DepOnly {
			continue
		}
		hubs++
		switch {
		case slices.Contains(listed.Imports, testMaterialPackage):
			test.Errorf("%s imports %s (#9hrmtjk): test binaries that never ask what a test is link this package, "+
				"so a change to what a test is would rerun them all; ask test_material from the package that reads "+
				"the notion, a rule or the driver's folder check, and hand this package plain data such as "+
				"source_name.TestsRoutes", listed.ImportPath, testMaterialPackage)
		case slices.Contains(listed.Deps, testMaterialPackage):
			test.Errorf("%s links %s through a package it imports (#9hrmtjk): test binaries that never ask what a "+
				"test is link this package, so a change to that would rerun them all; find the import with "+
				"`go list -deps` and move the notion's use to the package that reads it", listed.ImportPath,
				testMaterialPackage)
		}
	}
	if hubs < len(testMaterialHubs) {
		// A pattern that matched nothing leaves its hub unguarded and the test passing for the wrong reason.
		test.Fatalf("go list matched %d packages for %d hub patterns, so a hub moved and is unguarded", hubs,
			len(testMaterialHubs))
	}
}
