package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/git_index_testing"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// folderDirectories are the findings' folders, in the order discovery keeps them.
func folderDirectories(findings []folderFinding) []string {
	directories := []string{}
	for _, finding := range findings {
		directories = append(directories, finding.Directory)
	}
	return directories
}

// The walk judges every folder it enters, not only those holding a checked file, so a docs/ of Markdown alone is
// reported, at the folder, and only the outermost offending folder is, once: a docs/ below a reported docs/ is not
// reported again (#zyq63kk). documentation/ and the formatter's internal/format/doc/ pass, and google/docs is Google
// Docs. Folders are judged by policy/NameWords.json alone, so src/docs/ reports docs, and a folder of plain words the
// shared vocabulary reads as code, Op art and a stage prop, passes: judging by the shared vocabulary turns this red.
func TestTheFolderCheckReportsTheOutermostAbbreviatedFolder(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"go.mod":                            "module example.com/root\n",
		"docs/README.md":                    "# Documentation\n",
		"docs/api/docs/inner.md":            "# Inner\n",
		"source/docs/guide.md":              "# Guide\n",
		"src/docs/guide.md":                 "# Guide\n",
		"documentation/README.md":           "# Documentation\n",
		"internal/format/doc/printer.md":    "# Printer\n",
		"modules/google/docs/GoogleDocs.md": "# Google Docs\n",
		"modules/api-docs/README.md":        "# Api\n",
		"styles/op-art-one/README.md":       "# Op art\n",
		"universes/stage-prop/README.md":    "# Stage prop\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	want := []string{"docs", "modules/api-docs", "source/docs", "src/docs"}
	if got := folderDirectories(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
	// The message names what the word stands for, never the word twice (#13fpvdf): a folder named the word alone
	// abbreviates the expansion, and one holding other words abbreviates it as the word.
	opening := map[string]string{
		"docs":             `Folder name "docs" abbreviates "documentation". A folder's name is read on every path`,
		"modules/api-docs": `Folder name "api-docs" abbreviates "documentation" as "docs". A folder's name is read`,
		"source/docs":      `Folder name "docs" abbreviates "documentation". `,
		"src/docs":         `Folder name "docs" abbreviates "documentation". `,
	}
	for _, finding := range found.Folders {
		if finding.MessageId != "abbreviatedFolderName" ||
			!strings.HasPrefix(finding.Message, opening[finding.Directory]) {
			test.Errorf("%s/ reads %s %q", finding.Directory, finding.MessageId, finding.Message)
		}
	}
}

// A folder is judged only when it holds, at any depth the walk enters, a file the run covers: tracked, or untracked
// and not ignored (#13fpvdf). Kirk's root read red over a docs/ left holding only Finder's ignored .DS_Store after git
// removed its tracked files at a rename. So a docs/ holding only an ignored file passes, and so does one whose only
// content is a folder of ignored files, or a folder with no file at all; the same docs/ with one untracked file that
// is not ignored, or one tracked file the ignore rules would otherwise match, fails. A docs/ holding a covered file
// only deeper down, in a docs/ of its own, qualifies by it, and is the one reported, outermost. The index is the claim
// for the tracked one, so it is recorded as `git add --force tracked/docs/.DS_Store` leaves it, written without git.
func TestTheFolderCheckJudgesOnlyFoldersHoldingAFileTheRunCovers(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		".gitignore":                      ".DS_Store\nscratch/\n",
		"go.mod":                          "module example.com/root\n",
		"stray/docs/.DS_Store":            "finder\n",
		"nested/docs/scratch/notes.md":    "# Notes\n",
		"untracked/docs/README.md":        "# Documentation\n",
		"tracked/docs/.DS_Store":          "finder\n",
		"above/docs/.DS_Store":            "finder\n",
		"above/docs/inner/docs/README.md": "# Inner\n",
		"documentation/README.md":         "# Documentation\n",
	})
	if createDirectoryError := os.MkdirAll(filepath.Join(root, "empty", "docs"), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := git_index_testing.Write(filepath.Join(root, ".git"), "tracked/docs/.DS_Store"); writeError != nil {
		test.Fatalf("writing the index: %v", writeError)
	}
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	// above/docs holds a covered file only below its own docs/ child, so it qualifies, and is the outermost.
	want := []string{"above/docs", "tracked/docs", "untracked/docs"}
	if got := folderDirectories(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
}

// `vars` is judged in a folder's name, whole, as a prefix and as a segment, as policy/NameWords.json holds it beside
// the shared vocabulary (#1ykwdb9): Loom's wire/vars/ is the folder Kirk saw. It asks rather than spells out, since it
// can mean JavaScript's var keyword, and variables/ passes.
func TestTheFolderCheckReportsTheVariablesAbbreviation(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"go.mod":                               "module example.com/root\n",
		"wire/vars/README.md":                  "# Wire\n",
		"modules/env-vars/README.md":           "# Environment\n",
		"modules/vars-reader/README.md":        "# Reader\n",
		"modules/variables/README.md":          "# Variables\n",
		"environment-variables/README.md":      "# Environment\n",
		"modules/hoisted-var-scoped/README.md": "# Hoisted\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	want := []string{"modules/env-vars", "modules/vars-reader", "wire/vars"}
	if got := folderDirectories(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
	// A folder named the word alone says the name is an abbreviation, rather than naming the word twice, and one
	// holding other words names which word asks for the advice (#xd2q11d).
	advice := `Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`
	opening := map[string]string{
		"wire/vars":           `Folder name "vars" is an abbreviation. `,
		"modules/env-vars":    `Folder name "env-vars" abbreviates "vars". `,
		"modules/vars-reader": `Folder name "vars-reader" abbreviates "vars". `,
	}
	for _, finding := range found.Folders {
		if finding.MessageId != "abbreviatedFolderNameAdvice" ||
			!strings.HasPrefix(finding.Message, opening[finding.Directory]+advice) {
			test.Errorf("%s/ reads %s %q", finding.Directory, finding.MessageId, finding.Message)
		}
	}
}

// `cert` and `certs` are judged in a folder's name, whole, as a prefix, a suffix and a segment, as
// policy/NameWords.json holds them beside the shared vocabulary (#k1ngcz8): api's workers/apple/cert/ is the folder the
// census found. Each spells its one expansion, and certificates/, concert/ and uncertain-results/ pass, since every
// form needs a word boundary after the word.
func TestTheFolderCheckReportsTheCertificateAbbreviation(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"go.mod":                                "module example.com/root\n",
		"workers/apple/cert/README.md":          "# Apple\n",
		"modules/ssl-certs/README.md":           "# Secure\n",
		"modules/certificates/README.md":        "# Certificates\n",
		"venues/concert/README.md":              "# Concert\n",
		"analysis/uncertain-results/README.md":  "# Uncertain\n",
		"modules/certificate-renewal/README.md": "# Renewal\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	want := []string{"modules/ssl-certs", "workers/apple/cert"}
	if got := folderDirectories(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
	opening := map[string]string{
		"workers/apple/cert": `Folder name "cert" abbreviates "certificate". `,
		"modules/ssl-certs":  `Folder name "ssl-certs" abbreviates "certificates" as "certs". `,
	}
	for _, finding := range found.Folders {
		if finding.MessageId != "abbreviatedFolderName" ||
			!strings.HasPrefix(finding.Message, opening[finding.Directory]) {
			test.Errorf("%s/ reads %s %q", finding.Directory, finding.MessageId, finding.Message)
		}
	}
}

// `temp` and `temps` are judged in a folder's name as policy/NameWords.json holds them beside the shared vocabulary
// (#zv6sc9v), each naming both its meanings and asking which, and templates/, temporary/, temperatures/ and attempts/
// pass, since every form needs a word boundary after the word.
func TestTheFolderCheckReportsTheTemporaryOrTemperatureAbbreviation(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"go.mod":                           "module example.com/root\n",
		"uploads/temp/README.md":           "# Uploads\n",
		"sensors/cpu-temps/README.md":      "# Sensors\n",
		"emails/templates/README.md":       "# Templates\n",
		"uploads/temporary/README.md":      "# Temporary\n",
		"sensors/temperatures/README.md":   "# Temperatures\n",
		"network/retry-attempts/README.md": "# Attempts\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	want := []string{"sensors/cpu-temps", "uploads/temp"}
	if got := folderDirectories(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
	opening := map[string]string{
		"uploads/temp": `Folder name "temp" abbreviates "temporary" or "temperature", whichever it means. `,
		"sensors/cpu-temps": `Folder name "cpu-temps" abbreviates "temporaries" or "temperatures" as "temps", ` +
			`whichever it means. `,
	}
	for _, finding := range found.Folders {
		if finding.MessageId != "abbreviatedFolderName" ||
			!strings.HasPrefix(finding.Message, opening[finding.Directory]) {
			test.Errorf("%s/ reads %s %q", finding.Directory, finding.MessageId, finding.Message)
		}
	}
}

// `int` and `ints` are judged in a folder's name as policy/NameWords.json holds them beside the shared vocabulary
// (#hgf0d5c), each giving its advice, since a name may mean an interrupt, and internal/, interfaces/, intervals/ and
// hints/ pass, since every form needs a word boundary after the word and a suffix or a segment its capital, as does
// big-int-math/, which quotes JavaScript's BigInt, an allowed segment.
func TestTheFolderCheckReportsTheIntegerAbbreviation(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"go.mod":                         "module example.com/root\n",
		"parsers/int/README.md":          "# Parsers\n",
		"columns/sorted-ints/README.md":  "# Columns\n",
		"engine/internal/README.md":      "# Internal\n",
		"engine/interfaces/README.md":    "# Interfaces\n",
		"timers/intervals/README.md":     "# Intervals\n",
		"editor/hints/README.md":         "# Hints\n",
		"numbers/big-int-math/README.md": "# Numbers\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	want := []string{"columns/sorted-ints", "parsers/int"}
	if got := folderDirectories(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
	opening := map[string]string{
		"parsers/int": `Folder name "int" is an abbreviation. ` +
			`Use "Integer" for an integer, or a name saying it means an interrupt. `,
		"columns/sorted-ints": `Folder name "sorted-ints" abbreviates "ints". ` +
			`Use "Integers" for integers, or a name saying it means interrupts. `,
	}
	for _, finding := range found.Folders {
		if finding.MessageId != "abbreviatedFolderNameAdvice" ||
			!strings.HasPrefix(finding.Message, opening[finding.Directory]) {
			test.Errorf("%s/ reads %s %q", finding.Directory, finding.MessageId, finding.Message)
		}
	}
}

// The folder check keeps the walk's gaps: nothing .gitignore ignores, no node_modules, .build, .cache, testdata, or
// nested repository, none of which the walk enters, and beside them nothing the root's ignorePatterns take whole,
// nothing at or below vendor, Vendor or third_party, and no App Router folder. The control lifts the walk's own
// refusals, and the folders it never entered are then reported, so their silence above proves the gap.
//
// Not parallel: its control swaps the package's neverDescended and newIgnoreScope, which every discovery reads.
func TestTheFolderCheckKeepsTheWalksGaps(test *testing.T) {
	root := newRepository(test, map[string]string{
		"go.mod":                          "module example.com/root\n",
		".gitignore":                      "generated/\n",
		"generated/docs/a.md":             "# a\n",
		"node_modules/package/docs/a.md":  "# a\n",
		".build/docs/a.md":                "# a\n",
		"internal/testdata/docs/a.md":     "# a\n",
		"clone/docs/a.md":                 "# a\n",
		"refused/docs/a.md":               "# a\n",
		"vendor/module/docs/a.md":         "# a\n",
		"Vendor/Library/docs/a.md":        "# a\n",
		"third_party/library/docs/a.md":   "# a\n",
		"app/(docs)/page.md":              "# a\n",
		"app/[docs]/page.md":              "# a\n",
		"app/@docs/page.md":               "# a\n",
		"web/_docs/page.md":               "# a\n",
		"source/parameter-reading/a.md":   "# a\n",
		"source/consistency_no_var/a.md":  "# a\n",
		"source/docstrings/a.md":          "# a\n",
		"source/doc/a.md":                 "# a\n",
		"source/documentation/guide/a.md": "# a\n",
	})
	if createDirectoryError := os.Mkdir(filepath.Join(root, "clone", ".git"), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	found, discoverProjectsError := discoverProjects(root, []string{"refused/**"})
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	// A private folder's name after its underscore is the project's, as the separated-words rule reads it.
	want := []string{"web/_docs"}
	if got := folderDirectories(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}

	// The control: with nothing never-descended and nothing ignored, the walk enters what it refused.
	previousNames, previousScope := neverDescended, newIgnoreScope
	test.Cleanup(func() { neverDescended, newIgnoreScope = previousNames, previousScope })
	neverDescended = map[string]bool{".git": true}
	newIgnoreScope = func(string) (ignoreScope, error) { return ignoresNothing{}, nil }
	lifted, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	reported := map[string]bool{}
	for _, finding := range lifted.Folders {
		reported[finding.Directory] = true
	}
	// node_modules is foreign to the check as well as never entered, so it stays silent here too.
	for _, planted := range []string{"generated/docs", ".build/docs", "refused/docs"} {
		if !reported[planted] {
			test.Errorf("with the refusals lifted, %s was still not reported, so its silence above proves nothing",
				planted)
		}
	}
}

// The setting is the chain's top-level one: an error where the sets leave it, as cohere:style turns it on for every
// carried set that reaches it, and the project's own file warns or turns it off, under zero config as under a chain
// naming its sets. A chain that does not load is an error naming the file, never an off.
func TestTheFolderCheckReadsTheRootsSetting(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		settings string
		want     settings.Severity
	}{
		"no settings file, the detected sets' error": {"", settings.SeverityError},
		"a chain naming its sets, cohere:style's error": {
			`{"extends": "cohere:typescript"}`,
			settings.SeverityError,
		},
		"zero config with the project's own file on top": {
			`{"rules": {"` + settings.AbbreviatedFolderName + `": "off"}, "reasons": {"` +
				settings.AbbreviatedFolderName + `": "This project keeps its folder names as they are."}}`,
			settings.SeverityOff,
		},
		"a chain naming its sets, warned by the project": {
			`{"extends": "cohere:typescript", "rules": {"` + settings.AbbreviatedFolderName + `": "warn"}}`,
			settings.SeverityWarn,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			if testCase.settings != "" {
				writeTree(
					test,
					root,
					map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(testCase.settings)},
				)
			}
			severities, folderCheckSeveritiesError := folderCheckSeverities(root, "")
			got := severities[settings.AbbreviatedFolderName]
			if folderCheckSeveritiesError != nil || got != testCase.want {
				test.Errorf("severity %v (%v), want %v", got, folderCheckSeveritiesError, testCase.want)
			}
		})
	}
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules": {"` + settings.AbbreviatedFolderName + `": "error", ` +
				`"nexus/no-such-rule": "error"}}`,
		),
	})
	if _, refused := folderCheckSeverities(root, ""); refused == nil ||
		!strings.Contains(refused.Error(), filepath.Join(root, "Cohere.ts")) {
		test.Errorf("a chain that does not load read %v, want an error naming the file", refused)
	}
}

// Only a run that lints reports a folder: one that only formats or only type-checks does not.
func TestTheFolderCheckRunsOnlyWhenTheRunLints(test *testing.T) {
	test.Parallel()
	for given, want := range map[string]bool{
		"":            true,
		"no-fix":      true,
		"lint":        true,
		"types":       false,
		"types lint":  true,
		"format-only": false,
	} {
		flags := map[string]bool{}
		for _, name := range strings.Fields(given) {
			flags[name] = true
		}
		if got := runLints(flags); got != want {
			test.Errorf("--%s: lints %t, want %t", given, got, want)
		}
	}
}

// folderRun is one real run's output and exit, read as its view prints it.
type folderRun struct {
	output string
	exit   int
}

// A real run over a TypeScript project with a docs/ of Markdown, the check on in the project's settings: the folder
// is printed at its path, counted in the footer as a finding, and fails the run; under `--json` it is a `finding`
// with a path and no line, and the folder check's summary fails, so a reader of the verdicts reads it too. Renaming
// the folder between two runs gives the next run a fresh verdict, green, and renaming it back red, though the
// project's own run between them is replayed from the run cache: a project's recorded run never holds the folders'
// verdict, which each run judges from its own walk. With the check off in the project's settings, the folder passes.
//
// In process; a root of several projects starts each one's run as a child, the built cohere.
func TestARealRunReportsAnAbbreviatedFolderAndRenamingItIsAFreshVerdict(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	// Each settings file in the standard format, so the formatter has nothing to say.
	settingsText := "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    extends: 'cohere:typescript',\n    rules: {\n        '" +
		settings.AbbreviatedFolderName + "': 'error',\n    },\n} satisfies CohereConfigurationInterface;\n"
	writeTree(test, root, map[string]string{
		".gitignore": ".cache/\n",
		"Cohere.ts":  settingsText,
		// Formatted, as every file here is, so the only finding is the folder's.
		"tsconfig.json": "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, " +
			"\"include\": [\"source\"] }\n",
		"source/tidy.ts": "export const tidy = 1;\n",
		"docs/README.md": "# Documentation\n",
	})
	run := func(arguments ...string) folderRun {
		output, exit := runCohereInProcessAs(test, withChildren, root, append([]string{"--no-fix"}, arguments...)...)
		return folderRun{output: output, exit: exit}
	}
	rename := func(from string, to string) {
		if renameError := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); renameError != nil {
			test.Fatal(renameError)
		}
	}
	folderLine := filepath.Join(root, "docs") + "/ - error " + settings.AbbreviatedFolderName + ": "

	red := run()
	if red.exit != 1 || !strings.Contains(red.output, folderLine) || !strings.Contains(red.output, "1 folder finding") {
		test.Fatalf("with docs/ the run exited %d, want 1 naming the folder and counting it:\n%s", red.exit,
			red.output)
	}
	oneLine, exit := runCohereInProcessWithEnvironmentAs(test, withChildren, root, nil, "--no-fix", "--json")
	if exit != 1 {
		test.Errorf("--json exited %d, want 1", exit)
	}
	sawFinding, sawSummary := false, false
	for _, line := range strings.Split(strings.TrimSpace(oneLine), "\n") {
		// Line is a pointer, so a record that carries one, zero or not, is told from one that carries none.
		var record struct {
			Kind     string `json:"kind"`
			Rule     string `json:"rule"`
			Path     string `json:"path"`
			Line     *int   `json:"line"`
			Label    string `json:"label"`
			Verdict  string `json:"verdict"`
			Findings int    `json:"findings"`
		}
		if json.Unmarshal([]byte(line), &record) != nil {
			continue
		}
		if record.Rule == settings.AbbreviatedFolderName {
			sawFinding = record.Kind == "finding" && record.Path == filepath.Join(root, "docs")
			if record.Line != nil {
				test.Errorf("the folder's record has a line: %s", line)
			}
			// The folder check offers no repair, and its record says so as every finding's does.
			if !strings.HasSuffix(line, `,"suggestions":[]}`) {
				test.Errorf("the folder's record does not end in an empty list of suggestions: %s", line)
			}
		}
		if record.Kind == "summary" && record.Label == folderCheckLabel {
			sawSummary = record.Verdict == "fail" && record.Findings == 1
		}
	}
	if !sawFinding || !sawSummary {
		test.Errorf("--json printed the folder finding %t and its failing summary %t, want both:\n%s", sawFinding,
			sawSummary, oneLine)
	}

	rename("docs", "documentation")
	if green := run(); green.exit != 0 || strings.Contains(green.output, settings.AbbreviatedFolderName) {
		test.Fatalf("with docs/ renamed the run exited %d, want 0 and no folder named:\n%s", green.exit,
			green.output)
	}
	// Again, so the project's run is recorded and the next replays it: the folders' verdict must still be fresh.
	if again := run(); again.exit != 0 || !strings.Contains(again.output, "(from the cached run at ") {
		test.Fatalf("the second green run exited %d, want 0 replayed from the run cache:\n%s", again.exit,
			again.output)
	}
	rename("documentation", "docs")
	if back := run(); back.exit != 1 || !strings.Contains(back.output, folderLine) {
		test.Fatalf("with docs/ back the run exited %d, want 1 naming the folder, not a replay of green:\n%s",
			back.exit, back.output)
	}

	writeTree(test, root, map[string]string{
		"Cohere.ts": "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
			"export default {\n    extends: 'cohere:typescript',\n    rules: {\n        '" +
			settings.AbbreviatedFolderName + "': 'off',\n    },\n    reasons: {\n        '" +
			settings.AbbreviatedFolderName +
			"': 'This project keeps its folder names as they are.',\n    },\n} satisfies CohereConfigurationInterface;\n",
	})
	if off := run(); off.exit != 0 || strings.Contains(off.output, settings.AbbreviatedFolderName) {
		test.Errorf("with the check off in the project's settings, the run exited %d naming the folder:\n%s",
			off.exit, off.output)
	}
}

// A root of only a Go module, whose run never loads the TypeScript chain, with a docs/ and settings the loader
// refuses: the folder check fails the run naming the settings, rather than reading its setting as off. Before it
// failed closed, this exact root read green.
func TestAFolderCheckWhoseSettingsDoNotLoadFailsTheRun(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"go.mod":         "module example.com/toy\n\ngo 1.24\n",
		"toy.go":         "package toy\n\n// Toy is one.\nconst Toy = 1\n",
		"docs/README.md": "# Documentation\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(
			"{\n    \"rules\": {\n        \"" + settings.AbbreviatedFolderName +
				"\": \"error\",\n        \"nexus/no-such-rule\": \"error\"\n    }\n}\n",
		),
	})
	output, exit := runCohereInProcess(test, root, "--no-fix")
	// The failure's own words, the settings file and the rule that kept it from loading, so a nonzero exit from
	// anything else reads red.
	settings := filepath.Join(root, "Cohere.ts")
	if exit == 0 || !strings.Contains(output, settings+" for the folder check") ||
		!strings.Contains(output, "nexus/no-such-rule") {
		test.Errorf("the run exited %d, want nonzero naming the settings the folder check could not read:\n%s",
			exit, output)
	}
}

// A run discovery does not apply to still judges its project's folders when it lints the project whole: `--directory`
// into one language's project and `--tsconfig` each read red over a docs/ of Markdown, naming the folder, and green
// once it is renamed, as the discovery path does (#zyq63kk, driver's review). Before, both printed green.
//
// In process; a root of several projects starts each one's run as a child, the built cohere.
func TestANarrowedRunJudgesItsProjectsFolders(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	for name, testCase := range map[string]struct {
		directory string
		arguments []string
	}{
		"--directory into one language's project": {"", []string{"--no-fix", "--directory", "apps/web"}},
		"--tsconfig": {"apps/web", []string{"--no-fix", "--tsconfig", "tsconfig.json"}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				".gitignore": ".cache/\n",
				"apps/web/Cohere.ts": "import type { CohereConfigurationInterface } " +
					"from '@system-inc/cohere/CohereConfiguration';\n\n" +
					"export default {\n    extends: 'cohere:typescript',\n    rules: {\n        '" +
					settings.AbbreviatedFolderName + "': 'error',\n    },\n} satisfies CohereConfigurationInterface;\n",
				"apps/web/tsconfig.json": "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, " +
					"\"include\": [\"source\"] }\n",
				"apps/web/source/tidy.ts": "export const tidy = 1;\n",
				"apps/web/docs/README.md": "# Documentation\n",
			})
			folder := filepath.Join(root, "apps", "web", "docs")
			directory := filepath.Join(root, testCase.directory)
			output, exit := runCohereInProcessAs(test, withChildren, directory, testCase.arguments...)
			if exit != 1 || !strings.Contains(output, folder+"/ - error "+settings.AbbreviatedFolderName) ||
				!strings.Contains(output, "1 folder finding") {
				test.Fatalf("over docs/ the run exited %d, want 1 naming the folder and counting it:\n%s", exit,
					output)
			}
			renamed := filepath.Join(root, "apps", "web", "documentation")
			if renameError := os.Rename(folder, renamed); renameError != nil {
				test.Fatal(renameError)
			}
			output, exit = runCohereInProcessAs(test, withChildren, directory, testCase.arguments...)
			if exit != 0 || strings.Contains(output, settings.AbbreviatedFolderName) {
				test.Errorf("with docs/ renamed the run exited %d, want 0 and no folder named:\n%s", exit, output)
			}
		})
	}
}

// A run given its project's root as its path is the bare run, so it judges the same folders (#xd2q11d): `.`, `./`,
// the root's absolute path and a symbolic link to it each read red over a planted vars/. A path below the root
// narrows the run to its files, and skips the check, saying so: the footer names `folders not checked`, and
// `--json` names the gap, so it never reads as a clean pass. Before, `cohere .` read green and named nothing.
//
// In process; a root of several projects starts each one's run as a child, the built cohere.
func TestARunGivenTheRootAsItsPathJudgesItsFolders(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		".gitignore": ".cache/\n",
		"Cohere.ts":  settings_fixture.CohereTypeScript("{\n    \"extends\": \"cohere:typescript\",\n}\n"),
		"tsconfig.json": "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, " +
			"\"include\": [\"source\"] }\n",
		"source/tidy.ts": "export const tidy = 1;\n",
		"vars/README.md": "# Variables\n",
	})
	link := filepath.Join(test.TempDir(), "linked-root")
	if symbolicLinkError := os.Symlink(root, link); symbolicLinkError != nil {
		test.Fatal(symbolicLinkError)
	}
	folderLine := filepath.Join(root, "vars") + "/ - error " + settings.AbbreviatedFolderName + ": " +
		`Folder name "vars" is an abbreviation.`
	for _, path := range []string{".", "./", root, link} {
		output, exit := runCohereInProcessAs(test, withChildren, root, "--no-fix", path)
		if exit != 1 || !strings.Contains(output, folderLine) || !strings.Contains(output, "1 folder finding") {
			test.Errorf("given %s the run exited %d, want 1 naming vars/ and counting it:\n%s", path, exit, output)
		}
	}

	output, exit := runCohereInProcessAs(test, withChildren, root, "--no-fix", "source")
	if strings.Contains(output, folderLine) || !strings.Contains(output, "⚠ folders not checked") {
		test.Errorf("given source the run exited %d, want the folder check named as skipped:\n%s", exit, output)
	}
	records, _ := runCohereInProcessAs(test, withChildren, root, "--no-fix", "--json", "source")
	named := false
	for _, line := range strings.Split(strings.TrimSpace(records), "\n") {
		var record struct {
			Kind string `json:"kind"`
			Gaps struct {
				FolderCheckSkipped string `json:"folderCheckSkipped"`
			} `json:"gaps"`
		}
		if json.Unmarshal([]byte(line), &record) == nil && record.Kind == "summary" {
			named = strings.Contains(record.Gaps.FolderCheckSkipped, "folder check")
		}
	}
	if !named {
		test.Errorf("given source, --json named no folderCheckSkipped gap:\n%s", records)
	}
}
