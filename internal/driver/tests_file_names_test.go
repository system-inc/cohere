package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// testsFileFindings are the folder check's findings on files, by path, in the order discovery keeps them.
func testsFileFindings(findings []folderFinding) []string {
	files := []string{}
	for _, finding := range findings {
		if finding.IsFile {
			files = append(files, finding.Directory)
		}
	}
	return files
}

// Every file directly in a `tests` folder is named in PascalCase, whatever its extension (Kirk, Dec 18): a fixture, a
// golden and a page pass in PascalCase, and in any other casing each is reported at its own path, with its own
// finding. The same lowercase names outside a `tests` folder, in a subfolder of one, which is named for its contents,
// in a folder only holding the word, or ignored by .gitignore, are not judged, and neither is a name opening on a dot.
func TestTheFolderCheckReportsAFileInATestsFolderNotNamedInPascalCase(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		".gitignore":                                    "scratch.log\n",
		"go.mod":                                        "module example.com/root\n",
		"source/tests/VerdictCases.json":                "{}\n",
		"source/tests/StackGiftAnswers.golden":          "answers\n",
		"source/tests/WebBrowserPage.html":              "<html></html>\n",
		"source/tests/Run.Test.ts":                      "export const ran = 1;\n",
		"source/tests/verdict-cases.json":               "{}\n",
		"source/tests/stack_gift.golden":                "gift\n",
		"source/tests/checkout.test.ts":                 "export const checkedOut = 1;\n",
		"source/tests/.gitkeep":                         "",
		"source/tests/scratch.log":                      "log\n",
		"source/tests/recorded-streams/stream_one.json": "{}\n",
		"source/fixtures/verdict-cases.json":            "{}\n",
		"source/contests/stack_gift.golden":             "gift\n",
		"source/verdict-cases.json":                     "{}\n",
		"tests/web_browser_page.html":                   "<html></html>\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	want := []string{
		"source/tests/checkout.test.ts",
		"source/tests/stack_gift.golden",
		"source/tests/verdict-cases.json",
		"tests/web_browser_page.html",
	}
	if got := testsFileFindings(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
	for _, finding := range found.Folders {
		name := filepath.Base(finding.Directory)
		if finding.Rule != settings.PascalCaseTestsFileName || finding.MessageId != testsFileNameMessageId ||
			!strings.HasPrefix(finding.Message, `File name "`+name+`" is not PascalCase, and every file in a `+
				"`tests` folder is") {
			test.Errorf("%s reads %s %s %q", finding.Directory, finding.Rule, finding.MessageId, finding.Message)
		}
	}
}

// A `tests` folder Go's build reads as a package is Go's to name, whole: cohere's own `vet/tests/`, vet's `tests`
// analyzer, holding `analyzer.go` and `analyzer_test.go`, is silent, and so is a `tests/` holding Go source beside a
// `.json`. A `tests/` holding only `verdict-cases.json` still reports, and so does a `tests/` whose Go files sit in no
// module, or only in a folder go's walk never enters.
func TestTheTestsFileCheckLeavesAGoPackagesFolderToGo(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"go.mod":                                  "module example.com/root\n",
		"internal/vet/tests/analyzer.go":          "package tests\n",
		"internal/vet/tests/analyzer_test.go":     "package tests\n",
		"internal/mixed/tests/helper.go":          "package tests\n",
		"internal/mixed/tests/verdict-cases.json": "{}\n",
		"internal/data/tests/verdict-cases.json":  "{}\n",
		"internal/testdata/tests/fixture_case.go": "package tests\n",
		"internal/_skipped/tests/stack_gift.go":   "package tests\n",
		"internal/fixtures/tests/_not_source.go":  "package tests\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	// testdata is never walked; `_skipped` is walked, and go's walk never enters it, so its Go file is no package's;
	// `_not_source.go` is no file go reads as source.
	want := []string{
		"internal/_skipped/tests/stack_gift.go",
		"internal/data/tests/verdict-cases.json",
		"internal/fixtures/tests/_not_source.go",
	}
	if got := testsFileFindings(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
}

// A `tests` folder Next serves as a route is product, its files named as Next and the product name them: in a
// TypeScript project, www-connected-app's `app/(main-layout)/tests/page.tsx` is silent. A tests folder inside a route
// folder, one holding tests and no page, and one under a private folder holding a `page.tsx` are tests folders, and
// report their files not named in PascalCase. A project nested in another reads its own app directory.
func TestTheTestsFileCheckLeavesATestsFolderNextServesAsARoute(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"tsconfig.json":                                  "{}\n",
		"app/(main-layout)/tests/page.tsx":               "export default 1;\n",
		"app/(main-layout)/tests/TestsPage.tsx":          "export const page = 1;\n",
		"app/(main-layout)/checkout/page.tsx":            "export default 1;\n",
		"app/(main-layout)/checkout/tests/checkout.json": "{}\n",
		"app/(app-layout)/chat/tests/chat_fixture.json":  "{}\n",
		"app/_components/media/tests/page.tsx":           "export default 1;\n",
		"apps/web/tsconfig.json":                         "{}\n",
		"apps/web/src/app/tests/route.ts":                "export const GET = 1;\n",
		"apps/web/src/app/tests/route_fixture.json":      "{}\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	want := []string{
		"app/(app-layout)/chat/tests/chat_fixture.json",
		"app/(main-layout)/checkout/tests/checkout.json",
		"app/_components/media/tests/page.tsx",
	}
	if got := testsFileFindings(found.Folders); !reflect.DeepEqual(got, want) {
		test.Fatalf("reported %v, want %v", got, want)
	}
}

// A `tests` folder that becomes a route between two runs judges its files again (#cqzwpnc's findings key holds the
// set): the page component's console call is test material's while the folder holds no page, so the first run is
// silent on it, and once `page.ts` is added the component is product, and the warm run reports it as a cold one does,
// never replaying the silence the findings cache recorded for its unchanged bytes.
func TestATestsFolderBecomingANextRouteJudgesItsFilesAgain(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler","incremental":true,`+
		`"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo"},"include":["source","app"]}`)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
		`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
		`"no-debugger":"error","no-var":"error","base/consistency-no-console":"error"}}`))
	fixture.write("app/(main-layout)/tests/TestsPage.ts",
		"export function testsPage(): string {\n    console.log('shown');\n    return 'tests';\n}\n")
	fixture.commit()

	const want = "Do not call 'console.log'"
	// A run over files written this second is not recorded, so the second run records and the third replays.
	fixture.run(true, "--no-fix")
	fixture.establishHit("--no-fix")
	if silent, _ := fixture.run(true, "--no-fix"); strings.Contains(silent, want) {
		test.Fatalf("the page component in a tests folder holding no page was reported, so this proves nothing:\n%s",
			silent)
	}

	fixture.write("app/(main-layout)/tests/page.ts",
		"import { testsPage } from './TestsPage';\n\nexport default function page(): string {\n"+
			"    return testsPage();\n}\n")
	fixture.commit()
	warm, warmExit := fixture.run(true, "--no-fix")
	cold, coldExit := fixture.run(false, "--no-fix")
	if !strings.Contains(cold, want) {
		test.Fatalf("a cold run does not report the page component once the folder is a route:\n%s", cold)
	}
	if !strings.Contains(warm, want) || warmExit != coldExit {
		test.Errorf("the warm run replayed the silence recorded before the folder became a route:\n"+
			"--- warm (exit %d)\n%s\n--- cold (exit %d)\n%s", warmExit, warm, coldExit, cold)
	}
}

// A `tests` folder is a segment of the path from the root: a project whose root sits under a folder named `tests`
// judges none of its files for that, and a `tests` folder the root's ignorePatterns take is not judged.
func TestTheTestsFileCheckReadsThePathFromTheRoot(test *testing.T) {
	test.Parallel()
	root := filepath.Join(test.TempDir(), "tests", "project")
	if createDirectoryError := os.MkdirAll(filepath.Join(root, ".git"), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	writeTree(test, root, map[string]string{
		"go.mod":                          "module example.com/root\n",
		"verdict-cases.json":              "{}\n",
		"source/stack_gift.golden":        "gift\n",
		"refused/tests/stack_gift.golden": "gift\n",
	})
	found, discoverProjectsError := discoverProjects(root, []string{"refused/**"})
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	if got := testsFileFindings(found.Folders); len(got) != 0 {
		test.Errorf("reported %v under a root below a folder named tests, want none", got)
	}
}

// The file judgment takes its own setting, on in cohere:style as an error, and a project turns it off apart from the
// folder judgment: the findings keep only the judgments the settings turn on.
func TestTheTestsFileCheckReadsItsOwnSetting(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	severities, folderCheckSeveritiesError := folderCheckSeverities(root, "")
	if folderCheckSeveritiesError != nil {
		test.Fatal(folderCheckSeveritiesError)
	}
	if severities[settings.PascalCaseTestsFileName] != settings.SeverityError {
		test.Errorf("the house stack sets %s to %v, want error", settings.PascalCaseTestsFileName,
			severities[settings.PascalCaseTestsFileName])
	}
	findings := []folderFinding{
		{Directory: "docs", Rule: settings.AbbreviatedFolderName},
		{Directory: "tests/stack_gift.golden", IsFile: true, Rule: settings.PascalCaseTestsFileName},
	}
	kept := withSeverities(findings, map[string]settings.Severity{
		settings.AbbreviatedFolderName:   settings.SeverityWarn,
		settings.PascalCaseTestsFileName: settings.SeverityOff,
	})
	if len(kept) != 1 || kept[0].Directory != "docs" || kept[0].Severity != settings.SeverityWarn {
		test.Errorf("kept %+v, want docs alone, at warn", kept)
	}
}

// A real run over a TypeScript project with a `tests` folder holding `stack_gift.golden`: the file is printed at its
// own path, with no trailing slash, counted in the footer as a tests file name finding, and fails the run; under
// `--json` it is a `finding` with a path, no line, and its own rule. Renamed `StackGift.golden`, the run is green.
//
// In process; a root of several projects starts each one's run as a child, the built cohere.
func TestARealRunReportsATestsFileNotNamedInPascalCase(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	root := test.TempDir()
	settingsText := "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    extends: 'cohere:typescript',\n} satisfies CohereConfigurationInterface;\n"
	writeTree(test, root, map[string]string{
		".gitignore": ".cache/\n",
		"Cohere.ts":  settingsText,
		"tsconfig.json": "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, " +
			"\"include\": [\"source\"] }\n",
		"source/Tidy.ts":                 "export const tidy = 1;\n",
		"source/tests/stack_gift.golden": "gift\n",
	})
	file := filepath.Join(root, "source", "tests", "stack_gift.golden")
	fileLine := file + " - error " + settings.PascalCaseTestsFileName + ": "
	output, exit := runCohereInProcessAs(test, withChildren, root, "--no-fix")
	if exit != 1 || !strings.Contains(output, fileLine) || !strings.Contains(output, "1 tests file name finding") ||
		strings.Contains(output, "folder finding") {
		test.Fatalf("with stack_gift.golden the run exited %d, want 1 naming the file and counting it:\n%s", exit,
			output)
	}
	records, _ := runCohereInProcessAs(test, withChildren, root, "--no-fix", "--json")
	sawFinding := false
	for _, line := range strings.Split(strings.TrimSpace(records), "\n") {
		var record struct {
			Kind string `json:"kind"`
			Rule string `json:"rule"`
			Path string `json:"path"`
			Line *int   `json:"line"`
		}
		if json.Unmarshal([]byte(line), &record) == nil && record.Rule == settings.PascalCaseTestsFileName {
			sawFinding = record.Kind == "finding" && record.Path == file && record.Line == nil
		}
	}
	if !sawFinding {
		test.Errorf("--json printed no finding for the file at its path:\n%s", records)
	}
	if renameError := os.Rename(file, filepath.Join(root, "source", "tests", "StackGift.golden")); renameError != nil {
		test.Fatal(renameError)
	}
	if green, exit := runCohereInProcessAs(test, withChildren, root, "--no-fix"); exit != 0 ||
		strings.Contains(green, settings.PascalCaseTestsFileName) {
		test.Errorf("with the file renamed the run exited %d, want 0 and no file named:\n%s", exit, green)
	}
}
