package driver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
)

// The settings files of these fixtures. restatingSettings turned no-debugger on before the file it extends did, with a
// departure saying so, and restatesNothing is it with both taken out, as the fix leaves it.
const (
	settingsHead = "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    extends: './NexusCohere.jsonc',\n"
	settingsTail      = "} satisfies CohereConfigurationInterface;\n"
	restatingSettings = settingsHead +
		"    departures: {\n        'no-debugger': 'This project already reads 0.',\n    },\n" +
		"    rules: {\n        // On since July.\n        'no-debugger': 'error',\n" +
		"        'no-var': 'error',\n    },\n" + settingsTail
	restatesNothing = settingsHead + "    rules: {\n        'no-var': 'error',\n    },\n" + settingsTail
	// settingsBelow is the file they extend, once it says no-debugger too.
	settingsBelow = `{"format":{"ignore":[]},"rules":{"no-debugger":"error"}}`
	restatedWords = "NexusCohere.jsonc already sets no-debugger this way, so this departure and its row under rules " +
		"change nothing: remove both"
)

// requireSettingsFindings fails unless the findings about settings a `--json` run printed are want, in order, each as
// path:line:column and its message, with the path relative to root. A temporary directory can be reached through a
// link, as macOS's is, and a run names a file above its own project by the real path, so either spelling of root will
// do.
func requireSettingsFindings(test *testing.T, root string, output string, want ...string) {
	test.Helper()
	requireSettingsFindingsAs(test, restatedRuleId, root, output, want...)
}

// requireSettingsFindingsAs is requireSettingsFindings for the findings of one message id, the only one there may be.
func requireSettingsFindingsAs(test *testing.T, messageId string, root string, output string, want ...string) {
	test.Helper()
	realRoot, realPathError := filepath.EvalSymlinks(root)
	if realPathError != nil {
		test.Fatal(realPathError)
	}
	var found []string
	for line := range strings.SplitSeq(output, "\n") {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var finding struct {
			Path      string `json:"path"`
			Line      int    `json:"line"`
			Column    int    `json:"column"`
			Severity  string `json:"severity"`
			Rule      string `json:"rule"`
			MessageId string `json:"messageId"`
			Message   string `json:"message"`
		}
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatalf("a finding line that does not decode (%v): %s", decodeError, line)
		}
		if finding.Rule != restatedSettingsRule {
			continue
		}
		if finding.Severity != "error" || finding.MessageId != messageId {
			test.Errorf("reported as %s %s, want error %s", finding.Severity, finding.MessageId, messageId)
		}
		path := relativeWhereBelow(realRoot, relativeWhereBelow(root, finding.Path))
		found = append(found, fmt.Sprintf("%s:%d:%d %s", path, finding.Line, finding.Column, finding.Message))
	}
	if !slices.Equal(found, want) {
		test.Errorf("found\n%s\nwant\n%s\nin\n%s", strings.Join(found, "\n"), strings.Join(want, "\n"), output)
	}
}

// requireContents fails unless the file at path holds want.
func requireContents(test *testing.T, path string, want string) {
	test.Helper()
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(contents) != want {
		test.Errorf("%s holds\n%s\nwant\n%s", filepath.Base(path), contents, want)
	}
}

// A project that had a rule on before its set turned it on loads, and its run reports the departure at its line, says
// --fix would mend the file, and still checks everything else: the type error beside it is reported too. --fix then
// takes the departure, the row and the comment over it out and leaves nothing to report, whether the settings file is
// in the program or not (#mjh873q).
func TestAProjectAheadOfItsSetLoadsAndIsMended(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, tsconfig string }{
		{"a settings file outside the program", dispatchTsconfig},
		{"a settings file in the program", fixScopeTsconfig},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeSettingsRepository(test, "{}", map[string]string{
				"tsconfig.json":     row.tsconfig,
				"NexusCohere.jsonc": settingsBelow,
				"Cohere.ts":         restatingSettings,
				"Broken.ts":         "export const broken: string = 1;\n",
			})
			output, code := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json")
			requireSettingsFindings(test, root, output, "Cohere.ts:6:9 "+restatedWords)
			if code != 1 || !strings.Contains(output, `"rule":"TS2322"`) ||
				!strings.Contains(output, `"wouldChange":1`) || !strings.Contains(output, `"findings":1`) {
				test.Errorf("exit %d, want 1 with the type error, one file to change and one finding:\n%s", code,
					output)
			}
			requireContents(test, filepath.Join(root, "Cohere.ts"), restatingSettings)

			writeTree(test, root, map[string]string{"Broken.ts": "export const mended = 1;\n"})
			fixed, fixedCode := runInProcess(test, root, nil, "--fix", "--no-format", "--json")
			requireSettingsFindings(test, root, fixed)
			requireContents(test, filepath.Join(root, "Cohere.ts"), restatesNothing)
			if fixedCode != 0 {
				test.Errorf("--fix exits %d, want 0 over a mended project:\n%s", fixedCode, fixed)
			}
			after, afterCode := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json")
			requireSettingsFindings(test, root, after)
			if afterCode != 0 {
				test.Errorf("the run after --fix exits %d, want 0:\n%s", afterCode, after)
			}
		})
	}
}

// A nested repository's settings are reported on and mended by the run that judges its files, as the rest of what it
// holds is, and a run started inside it reports the same line and leaves the root's settings to the root's run.
func TestANestedRepositoryAheadOfItsSetIsReportedAndMended(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, "{}", "", map[string]string{
		"NexusCohere.jsonc":         settingsBelow,
		"Cohere.ts":                 restatingSettings,
		"Root.ts":                   "export const root = 1;\n",
		"library/NexusCohere.jsonc": settingsBelow,
		"library/Cohere.ts":         restatingSettings,
		"library/Thing.ts":          "export const thing = 1;\n",
	})
	const library = "library/Cohere.ts:6:9 " + restatedWords
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json")
	requireSettingsFindings(test, root, output, "Cohere.ts:6:9 "+restatedWords, library)

	inside, _ := runInProcess(test, filepath.Join(root, "library"), nil, "--no-fix", "--no-format", "--json")
	requireSettingsFindings(test, root, inside, library)

	mended, code := runInProcess(test, root, nil, "--fix", "--no-format", "--json")
	requireSettingsFindings(test, root, mended)
	requireContents(test, filepath.Join(root, "library", "Cohere.ts"), restatesNothing)
	requireContents(test, filepath.Join(root, "Cohere.ts"), restatesNothing)
	if code != 0 {
		test.Errorf("--fix exits %d, want 0:\n%s", code, mended)
	}
}

// A submodule whose files the root ignores governs nothing the run checks, so its settings are not the run's to report.
func TestASubmoduleTheRootIgnoresIsNotReportedOn(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{},`+
		`"ignorePatterns":[{"pattern":"library/**","reason":"Judged by its own run.","kind":"Input"}]}`, "",
		map[string]string{
			"Root.ts":                   "export const root = 1;\n",
			"library/NexusCohere.jsonc": settingsBelow,
			"library/Cohere.ts":         restatingSettings,
			"library/Thing.ts":          "export const thing = 1;\n",
		})
	output, code := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json")
	requireSettingsFindings(test, root, output)
	if code != 0 {
		test.Errorf("exit %d, want 0:\n%s", code, output)
	}
}

// A file of JSON between the project and its set is reported on at its line and left as it is, and the run fails until
// a person takes the entries out: with the last one gone, a comma would be left that JSON's other readers refuse.
func TestAJsonBaseThatRestatesIsReportedAndLeftAsItIs(test *testing.T) {
	test.Parallel()
	const between = "{\n    \"extends\": \"./NexusCohere.jsonc\",\n" +
		"    \"rules\": {\n        \"no-debugger\": \"error\"\n    },\n" +
		"    \"departures\": {\n        \"no-debugger\": \"Ahead of the set.\"\n    }\n}\n"
	root := writeSettingsRepository(test, `{"extends":"./Between.json"}`, map[string]string{
		"tsconfig.json":     dispatchTsconfig,
		"NexusCohere.jsonc": settingsBelow,
		"Between.json":      between,
		"Root.ts":           "export const root = 1;\n",
	})
	for _, mode := range []string{"--no-fix", "--fix"} {
		output, code := runInProcess(test, root, nil, mode, "--no-format", "--json")
		requireSettingsFindings(test, root, output, "Between.json:7:9 "+restatedWords)
		if code != 1 {
			test.Errorf("%s exits %d, want 1:\n%s", mode, code, output)
		}
		requireContents(test, filepath.Join(root, "Between.json"), between)
	}
}

// A row with no departure is a person's own word, so one that says what a set they named says is no finding, and --fix
// leaves it where it is.
func TestARowOfAPersonsOwnIsLeftAlone(test *testing.T) {
	test.Parallel()
	own := "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    extends: 'cohere:typescript',\n    rules: {\n        '" +
		settings.AbbreviatedFolderName + "': 'error',\n    },\n" + settingsTail
	root := writeSettingsRepository(test, "{}", map[string]string{
		"tsconfig.json": dispatchTsconfig,
		"Cohere.ts":     own,
		"Tidy.ts":       "export const tidy = 1;\n",
	})
	// The set does say it, or the row would be left alone for another reason.
	set, loadError := settings.Load("cohere:typescript")
	if loadError != nil || set.Rules[settings.AbbreviatedFolderName].Severity != settings.SeverityError {
		test.Fatalf("cohere:typescript sets %s to %+v (%v), want error", settings.AbbreviatedFolderName,
			set.Rules[settings.AbbreviatedFolderName], loadError)
	}
	for _, mode := range []string{"--no-fix", "--fix"} {
		output, code := runInProcess(test, root, nil, mode, "--no-format", "--json")
		requireSettingsFindings(test, root, output)
		if code != 0 {
			test.Errorf("%s exits %d, want 0:\n%s", mode, code, output)
		}
		requireContents(test, filepath.Join(root, "Cohere.ts"), own)
	}
}

// A run that names a file is about that file, so it reports nothing of the settings, and one that names the settings
// file reports on it.
func TestANamedRunReportsOnTheSettingsItNames(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test, "{}", map[string]string{
		"tsconfig.json":     fixScopeTsconfig,
		"NexusCohere.jsonc": settingsBelow,
		"Cohere.ts":         restatingSettings,
		"Root.ts":           "export const root = 1;\n",
	})
	another, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "Root.ts")
	requireSettingsFindings(test, root, another)
	itself, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "Cohere.ts")
	requireSettingsFindings(test, root, itself, "Cohere.ts:6:9 "+restatedWords)
}

// A replay says what the run it replays said, and an edit that takes the two lines out by hand is a miss that says
// nothing.
func TestARestatedRuleComesBackOnAReplay(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test, "{}", map[string]string{
		".gitignore":        ".cache/\n",
		"tsconfig.json":     dispatchTsconfig,
		"NexusCohere.jsonc": settingsBelow,
		"Cohere.ts":         restatingSettings,
		"Tidy.ts":           "export const tidy = 1;\n",
	})
	for _, isReplay := range []bool{false, true} {
		output, code := runInProcess(test, root, nil, "--no-fix", "--no-format", "--verbose")
		if isRunCacheReplay(output) != isReplay || code != 1 ||
			!strings.Contains(output, restatedWords+" [settings/restated-rule]") {
			test.Errorf("exit %d, want 1 and %q, from a replay %t:\n%s", code, restatedWords, isReplay, output)
		}
	}
	writeTree(test, root, map[string]string{"Cohere.ts": restatesNothing})
	mended, code := runInProcess(test, root, nil, "--no-fix", "--no-format", "--verbose")
	if isRunCacheReplay(mended) || code != 0 || strings.Contains(mended, "[settings/restated-rule]") {
		test.Errorf("exit %d, want 0 from a run of its own that says nothing of the settings:\n%s", code, mended)
	}
}

// A settings file that governs several projects is reported on once, by one project's run, on a replay too.
func TestSettingsSeveralProjectsShareAreReportedOnOnce(test *testing.T) {
	test.Parallel()
	children := buildCohere(test)
	const projectTsconfig = `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`
	root := writeSettingsRepository(test, "{}", map[string]string{
		".gitignore":        ".cache/\n",
		"NexusCohere.jsonc": settingsBelow,
		"Cohere.ts":         restatingSettings,
		"web/tsconfig.json": projectTsconfig,
		"web/Web.ts":        "export const web = 1;\n",
		"app/tsconfig.json": projectTsconfig,
		"app/App.ts":        "export const app = 1;\n",
	})
	for _, attempt := range []string{"cold", "again"} {
		output, code := runInProcessAs(test, inProcessRun{children: children}, root, nil, "--no-fix", "--no-format",
			"--json")
		requireSettingsFindings(test, root, output, "Cohere.ts:6:9 "+restatedWords)
		// The one that reports it can't write outside its own directory, so it names no change it wouldn't make.
		if code != 1 || strings.Contains(output, "would-change") {
			test.Errorf("%s: exit %d, want 1 and no file said to change:\n%s", attempt, code, output)
		}
	}
}

// A rule the settings restate and nobody can point at in the file is reported at its start rather than dropped, and one
// the file held when the run began and holds no more was taken out, so it isn't reported.
func TestARestatedRuleNobodyCanPointAtIsReportedAtTheFilesStart(test *testing.T) {
	test.Parallel()
	file := restatedSettings{path: "Cohere.ts", text: restatesNothing, rules: []settings.RestatedRule{
		{File: "Cohere.ts", Name: "a-rule", SaidBy: "NexusCohere.jsonc", HasRow: true}}}
	found := file.restatedFindings(restatesNothing)
	if len(found) != 1 || found[0].Line != 1 || found[0].Column != 1 {
		test.Errorf("found %+v, want one at 1:1", found)
	}
	file.text = restatingSettings
	if left := file.restatedFindings(restatesNothing); len(left) != 0 {
		test.Errorf("found %+v in a file that writes it no more, want none", left)
	}
}

// The run that reports on a repository's own settings is the TypeScript project at its root, or the first where the
// root holds none, and never one that reads no TypeScript settings.
func TestOneProjectsRunReportsOnTheRootsSettings(test *testing.T) {
	test.Parallel()
	typeScript := func(directory string) discoveredProject {
		return discoveredProject{Kind: projectKindTypeScriptProgram, Directory: directory}
	}
	folder := discoveredProject{Kind: projectKindFolder, Directory: "."}
	for _, row := range []struct {
		name     string
		projects []discoveredProject
		want     int
	}{
		{"none", nil, -1},
		{"a root with no program", []discoveredProject{folder}, -1},
		{"the root after another", []discoveredProject{folder, typeScript("app"), typeScript(".")}, 2},
		{"two at the root", []discoveredProject{typeScript("."), typeScript(".")}, 0},
		{"none at the root", []discoveredProject{folder, typeScript("app"), typeScript("web")}, 1},
	} {
		if got := settingsReporter(row.projects); got != row.want {
			test.Errorf("%s: %d reports, want %d", row.name, got, row.want)
		}
	}
	if (projectYield{RootSettings: true}).yieldsNothing() {
		test.Error("a run that leaves the root's settings to another reads as one that leaves nothing")
	}
}

// One settings file two chains hold is one file's findings, each rule once.
func TestAFileTwoChainsHoldIsReportedOnOnce(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, `{"extends":"./library/Cohere.ts"}`, "", map[string]string{
		"Root.ts":                   "export const root = 1;\n",
		"library/NexusCohere.jsonc": settingsBelow,
		"library/Cohere.ts":         restatingSettings,
		"library/Thing.ts":          "export const thing = 1;\n",
	})
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json")
	requireSettingsFindings(test, root, output, "library/Cohere.ts:6:9 "+restatedWords)
}

// A run whose yield leaves the root's settings to another project's run reports on none of its own, and still on a
// nested repository's, which no other run may load.
func TestARunLeavesTheRootsSettingsToAnother(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, "{}", "", map[string]string{
		"NexusCohere.jsonc":         settingsBelow,
		"Cohere.ts":                 restatingSettings,
		"Root.ts":                   "export const root = 1;\n",
		"library/NexusCohere.jsonc": settingsBelow,
		"library/Cohere.ts":         restatingSettings,
		"library/Thing.ts":          "export const thing = 1;\n",
	})
	yieldFile, writeError := writeProjectYield(projectYield{RootSettings: true}, test.TempDir())
	if writeError != nil {
		test.Fatal(writeError)
	}
	output, _ := runInProcess(test, root, []string{projectYieldVariable + "=" + yieldFile}, "--no-fix", "--no-format",
		"--json")
	requireSettingsFindings(test, root, output, "library/Cohere.ts:6:9 "+restatedWords)
}

// A project below the settings that govern it writes nothing outside its own directory, so its run reports them, names
// no change it wouldn't make, and leaves them as they are under --fix, which says what it didn't apply.
func TestSettingsAboveAProjectAreReportedAndLeftAsTheyAre(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test, "{}", map[string]string{
		"NexusCohere.jsonc": settingsBelow,
		"Cohere.ts":         restatingSettings,
		"app/tsconfig.json": `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`,
		"app/App.ts":        "export const app = 1;\n",
	})
	checked, _ := runInProcess(test, filepath.Join(root, "app"), nil, "--no-fix", "--no-format", "--json")
	requireSettingsFindings(test, root, checked, "Cohere.ts:6:9 "+restatedWords)
	if strings.Contains(checked, "would-change") {
		test.Errorf("a check names a file --fix would leave alone:\n%s", checked)
	}
	fixed, code := runInProcess(test, filepath.Join(root, "app"), nil, "--fix", "--no-format", "--verbose")
	if code != 1 || !strings.Contains(fixed, "1 fix not applied") {
		test.Errorf("exit %d, want 1 and the fix it didn't apply named:\n%s", code, fixed)
	}
	requireContents(test, filepath.Join(root, "Cohere.ts"), restatingSettings)
}
