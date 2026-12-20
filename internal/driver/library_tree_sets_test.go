package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/library_sets"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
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
	treeNexusDetectedSetsLine = "\nlibraries/nexus sets: cohere:typescript on every file"
	treeBaseSetsLine          = "\nlibraries/base sets: extends cohere:system-inc/base-library, since " +
		"source/foundation/module/BaseModule.ts exports BaseModule and source/api and source/modules are " +
		"directories, and there is no Cohere.ts\n"
)

// treeRootSetsLine is the root's own sets line, the run's first.
var treeRootSetsLine = regexp.MustCompile(`(?m)^sets: .*$`)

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

// A root run recognizes each submodule by its tree, and an edit to nexus's marker that drops its export misses the
// cache and judges nexus's files by the detected sets, while Base and the root keep the sets they had: the warm run
// says what a run with no cache says.
func TestARootRunRecognizesASubmoduleByItsTreeAndAMarkerEditReJudgesItAlone(test *testing.T) {
	test.Parallel()
	fixture := newLibraryTreeFixture(test)
	fixture.write(treeNexusMarkerPath, treeNexusMarker)
	fixture.commit()
	replayed := replayedOnce(test, fixture)
	requireSetsLine(test, replayed, treeNexusSetsLine)
	requireSetsLine(test, replayed, treeBaseSetsLine)
	rootLine := treeRootSetsLine.FindString(replayed)
	if rootLine == "" {
		test.Fatalf("the run gives the root no sets line:\n%s", replayed)
	}

	fixture.write(treeNexusMarkerPath, "export class defineCapability {}\n")
	warm := requireWarmMatchesCold(test, fixture, "nexus's marker stopped exporting defineCapability")
	requireSetsLine(test, warm, treeNexusDetectedSetsLine)
	requireSetsLine(test, warm, treeBaseSetsLine)
	if strings.Contains(warm, treeNexusSetsLine) {
		test.Fatalf("nexus is still judged by its own set though its marker no longer exports defineCapability:\n%s",
			warm)
	}
	if line := treeRootSetsLine.FindString(warm); line != rootLine {
		test.Fatalf("the root's sets moved with nexus's marker, from %q to %q:\n%s", rootLine, line, warm)
	}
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

// A marker written where no program file sits, in a directory the run reads nothing from, misses the cache: the
// marker's absence is an input of the run, so the warm run recognizes the submodule as a run with no cache does.
func TestAMarkerWrittenWhereTheRunReadsNothingMissesTheCache(test *testing.T) {
	test.Parallel()
	fixture := newLibraryTreeFixture(test)
	fixture.commit()
	requireSetsLine(test, replayedOnce(test, fixture), treeNexusDetectedSetsLine)

	fixture.write(treeNexusMarkerPath, treeNexusMarker)
	requireSetsLine(test, requireWarmMatchesCold(test, fixture, "nexus's marker was written"), treeNexusSetsLine)
}

// aliasTsconfig is a project's tsconfig mounting its nexus-project under the alias at target, with files naming every
// file the program holds.
func aliasTsconfig(target string) string {
	return `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","paths":{"@nexus-project/*":["` + target + `"]}},` +
		`"files":["source/a.ts","source/nested/b.ts","libraries/nexus-project/source/Shared.ts"]}`
}

// The sets lines a root run prints for the nexus-project its tsconfig mounts, and for it once the mount moves.
const (
	aliasNexusProjectSetsLine = "\nlibraries/nexus-project sets: extends cohere:system-inc/nexus-project, since the " +
		"enclosing project's tsconfig maps @nexus-project/* here, and there is no Cohere.ts\n"
	aliasNexusProjectDetectedSetsLine = "\nlibraries/nexus-project sets: cohere:typescript on every file"
)

// A root run recognizes the nexus-project its own tsconfig mounts under @nexus-project, a repository keeping no
// tsconfig or settings file of its own (#c8hbhd2), and an edit to the run's `paths` that stops mapping the alias onto
// it misses the cache and judges it by the detected sets, while the root keeps its sets: the warm run says what a run
// with no cache says.
func TestARootRunRecognizesTheNexusProjectItsAliasMountsAndAMappingEditReJudgesIt(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", aliasTsconfig("./libraries/nexus-project/*"))
	fixture.write("libraries/nexus-project/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("libraries/nexus-project/source/Shared.ts", debuggedSource)
	fixture.commit()
	replayed := replayedOnce(test, fixture)
	requireSetsLine(test, replayed, aliasNexusProjectSetsLine)
	rootLine := treeRootSetsLine.FindString(replayed)
	if rootLine == "" {
		test.Fatalf("the run gives the root no sets line:\n%s", replayed)
	}

	fixture.write("tsconfig.json", aliasTsconfig("./elsewhere/*"))
	warm := requireWarmMatchesCold(test, fixture, "the run's tsconfig stopped mapping @nexus-project onto it")
	requireSetsLine(test, warm, aliasNexusProjectDetectedSetsLine)
	if strings.Contains(warm, aliasNexusProjectSetsLine) {
		test.Fatalf("the nexus-project is still judged by its own set though the alias maps elsewhere:\n%s", warm)
	}
	if line := treeRootSetsLine.FindString(warm); line != rootLine {
		test.Fatalf("the root's sets moved with the alias, from %q to %q:\n%s", rootLine, line, warm)
	}
}

// otherProgramTsconfig is the program's tsconfig under --tsconfig: it extends nothing and maps no alias, and names
// every file the program holds, so the run's program never reads tsconfig.json, which says alone what @nexus-project
// maps onto.
const otherProgramTsconfig = `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
	`"moduleResolution":"bundler"},"files":["source/a.ts","source/nested/b.ts",` +
	`"libraries/nexus-project/source/Shared.ts"]}`

// runAsAChildUnderAnotherTsconfig runs cohere as one of discovery's children run with --tsconfig, the one run under
// another tsconfig that the run cache serves (runCacheArguments): `--directory` and `--tsconfig` first, its kind
// variable set, and `--no-fix`, through the cache or with none.
func runAsAChildUnderAnotherTsconfig(fixture *runCacheFixture, cached bool) (string, int) {
	fixture.test.Helper()
	commandLine := []string{"--directory", fixture.root, "--tsconfig", "tsconfig.program.json", "--no-fix", "--verbose",
		"--no-format"}
	if !cached {
		commandLine = append(commandLine, "--no-cache")
	}
	return fixture.runAs(inProcessRun{}, fixture.root,
		[]string{projectKindVariable + "=" + string(projectKindTypeScriptProgram)}, commandLine...)
}

// A child run under --tsconfig naming a file that does not extend tsconfig.json still recognizes the nexus-project
// through tsconfig.json, which its program never reads, so an edit there moving @nexus-project off the repository
// misses the replay and judges it by the detected sets, as a run with no cache does (#c8hbhd2). The root's Cohere.ts
// names its sets, so the root looks up no library through tsconfig.json either, and only the nested repository's
// tree inputs declare it.
func TestUnderAnotherTsconfigAnEditMovingTheAliasMissesTheReplay(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"]}`))
	fixture.write("tsconfig.json", aliasTsconfig("./libraries/nexus-project/*"))
	fixture.write("tsconfig.program.json", otherProgramTsconfig)
	fixture.write("libraries/nexus-project/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("libraries/nexus-project/source/Shared.ts", debuggedSource)
	fixture.commit()
	// A run over files written this second is not recorded, so the second records and the third replays.
	runAsAChildUnderAnotherTsconfig(fixture, true)
	runAsAChildUnderAnotherTsconfig(fixture, true)
	replayed, _ := runAsAChildUnderAnotherTsconfig(fixture, true)
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay:\n%s", replayed)
	}
	requireSetsLine(test, replayed, aliasNexusProjectSetsLine)

	fixture.write("tsconfig.json", aliasTsconfig("./elsewhere/*"))
	warm, warmExit := runAsAChildUnderAnotherTsconfig(fixture, true)
	cold, coldExit := runAsAChildUnderAnotherTsconfig(fixture, false)
	if isRunCacheReplay(warm) {
		test.Fatalf("a run after tsconfig.json stopped mapping @nexus-project onto it replayed:\n%s", warm)
	}
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Fatalf("the warm run disagrees with a run with no cache:\n--- warm\n%s\n--- cold\n%s", warm, cold)
	}
	requireSetsLine(test, warm, aliasNexusProjectDetectedSetsLine)
}
