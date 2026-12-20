package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/library_sets"
)

// A library's own repository, checked out inside a project with no tsconfig or settings file of its own, is judged by
// its own set, recognized by its tree (#c8hbhd2). These run cohere whole at the project's root, over submodules
// holding stand-ins for nexus's and Base's markers.

// The stand-in markers, at the root of each submodule, and what each says.
const (
	treeNexusMarkerPath = "libraries/nexus/source/capabilities/Capability.ts"
	treeNexusMarker     = "export function defineCapability(): void {}\n"
	treeBaseMarkerPath  = "libraries/base/source/foundation/module/BaseModule.ts"
	treeBaseMarker      = "export class BaseModule {}\n"
)

// The sets lines a root run prints for each submodule, recognized by its tree or on the detected sets, and the root's
// own, which no submodule's outcome reaches.
const (
	treeNexusSetsLine = "\nlibraries/nexus sets: extends cohere:system-inc/nexus, since " +
		"source/capabilities/Capability.ts exports defineCapability, and there is no Cohere.ts\n"
)

// newLibraryTreeFixture is the run cache fixture holding nexus and Base as submodules under libraries, each keeping no
// settings file, and with tsconfig, whose files name every file the program holds, so the compiler lists no
// directory: only what the run declares sees a file created where no program file sits.
func newLibraryTreeFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler"},"files":["source/a.ts","source/nested/b.ts",`+
		`"libraries/nexus/source/other/Other.ts","libraries/base/source/api/Api.ts",`+
		`"libraries/base/source/modules/Modules.ts","`+treeBaseMarkerPath+`"]}`)
	// Clones no .gitmodules declares, so no walk of the declared submodules lists their directories either.
	fixture.write("libraries/nexus/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("libraries/base/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("libraries/nexus/source/other/Other.ts", debuggedSource)
	fixture.write("libraries/base/source/api/Api.ts", debuggedSource)
	fixture.write("libraries/base/source/modules/Modules.ts", "export const modules = 1;\n")
	fixture.write(treeBaseMarkerPath, treeBaseMarker)
	// The directory nexus's marker sits in, empty, so creating the marker changes nothing the program or the walk up
	// from a program file lists.
	if createDirectoryError := os.MkdirAll(
		filepath.Join(fixture.root, "libraries", "nexus", "source", "capabilities"),
		0o755,
	); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	return fixture
}

// A root run's coverage says each rule a submodule's library set turns off by an Offs row, with the row's reason, named
// by the repository whose files it judges: the library keeps no settings file, so its set says the debt and the run
// reads it beside the off (#c16zyyt).
func TestARootRunSaysWhyItsSubmodulesLibrarySetTurnsARuleOff(test *testing.T) {
	test.Parallel()
	const nexusSet = "cohere:system-inc/nexus"
	var offs []library_sets.Off
	for _, off := range library_sets.Offs {
		if slices.Contains(off.Libraries, nexusSet) {
			offs = append(offs, off)
		}
	}
	if len(offs) == 0 {
		test.Skip("no Offs row turns a rule off in " + nexusSet + ", so its coverage has no such off to say")
	}
	fixture := newLibraryTreeFixture(test)
	fixture.write(treeNexusMarkerPath, treeNexusMarker)
	fixture.commit()
	output, _ := fixture.run(false, "--no-fix", "--coverage")
	requireSetsLine(test, output, treeNexusSetsLine)
	for _, off := range offs {
		line := regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(off.Rule) + ` \(.*$`).FindString(output)
		if want := "off for libraries/nexus's files by " + nexusSet + " because " + off.Reason; !strings.Contains(line,
			want) {
			test.Errorf("the run's coverage says %q of %s, and does not say %q:\n%s", line, off.Rule, want, output)
		}
	}
}
