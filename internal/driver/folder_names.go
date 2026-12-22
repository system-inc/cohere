package driver

import (
	"bufio"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/go_language/go_directories"
	"github.com/system-inc/cohere/internal/rule_names"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// A folder's name spells its words out (#zyq63kk). Kirk, Nov 13: "has a folder called docs, i want it to be
// documentation and have a rule on that." A folder holds no file a rule could report in when it holds only Markdown,
// as a docs/ does, so no language's rules could see it, and the check sits in the one walk that reads every directory a
// repository keeps: discovery's. One check, for TypeScript, Go and Swift projects alike, reported at the folder.
//
// The judgment is internal/text_rules/file_name_words' FolderAbbreviated: the folder's words, cut as a file stem's are,
// judged by policy/NameWords.json alone, with a registered rule's name set aside and a brand read across the folder and
// its parent, so google/docs is Google Docs. Never by the shared vocabulary, whose code meanings read a folder's plain
// words wrongly (Op art, a stage prop): a word judges folders by joining NameWords on its own census. `utils` and
// run-together words are other rules': nexus/consistency-no-utils-folder and
// nexus/consistency-require-separated-folder-words.
//
// Which folders are judged is the walk's own gaps: nothing .gitignore ignores, no node_modules, .build, .cache, .git
// or testdata, and no nested repository or submodule, none of which the walk enters, and beside those no folder the
// root's ignorePatterns take whole, none at or below a folder whose files are someone else's (vendor, Vendor,
// third_party), and no App Router folder, whose punctuation Next.js reads. The root's own name is the checkout's,
// which nobody inside can rename. Only the outermost offending folder is reported, once: renaming it is the moment
// to name what is inside it, and a child of a folder being renamed moves with it.
//
// The same walk makes a second judgment, keyed as settings.PascalCaseTestsFileName (judgeTestsFile): every file
// directly in a `tests` folder, whatever its extension, is named in PascalCase (Kirk, Dec 18). A test's fixtures,
// goldens, recordings and pages, `VerdictCases.json`, `StackGiftAnswers.golden`, `WebBrowserPage.html`, are no file
// any language's rules are handed, and the walk lists every one, so the check costs no rule's cache and its finding
// sits at the file's own path. Its test is nexus/consistency-require-pascal-case-file-name's, one function
// (file_name_words.ReadPascalCaseFileName), with no exemption; a name another system dictates will take an External
// marker once one exists. A `tests` folder Go's build reads as a package is Go's to name, whole, by the structural
// tell the TypeScript folder rules read (isGoPackageFolder). Every file is reported, never only an outermost one:
// each is renamed on its own.
//
// Each judgment is keyed in the root's settings, settings.AbbreviatedFolderName and settings.PascalCaseTestsFileName,
// the chain's top-level setting, so a project turns either off with a reason in its own file. A folder holds no
// comment, and a fixture may hold none, so there is no suppression: the folder or the file is renamed, or the
// judgment is off for the project. It runs only on a run that lints.
//
// A finding has a path and no line, counts as a finding in the footer and fails the run, and prints as a `finding`
// record under `--json` with its own summary, labelled folderCheckLabel. A run with one goes the way a root of
// several projects does, its project checked in its own process and the folders reported by this one, so a project's
// recorded run never holds a folder verdict: each run judges the folders it walked, and a renamed folder is never
// replayed over.

// folderCheckLabel labels the folder check's summary under `--json`, beside each project's, as the format project at
// the root is labelled `. (Formats)`: no directory's label can be it.
const folderCheckLabel = ". (folders)"

// folderFinding is one finding of the folder check: a folder whose name abbreviates a word we spell out, or a
// file directly in a `tests` folder whose name is not PascalCase.
type folderFinding struct {
	// Directory is the folder, or the file when IsFile, relative to the discovery root and slash-separated.
	Directory string
	IsFile    bool
	// Rule is the check's key in the settings, settings.AbbreviatedFolderName or settings.PascalCaseTestsFileName,
	// and Severity its setting, read once the walk ends (withSeverities).
	Rule      string
	Severity  settings.Severity
	MessageId string
	Message   string
}

// folderReasoning is the sentence both folder messages end on.
const folderReasoning = "A folder's name is read on every path and every import below it, so the letters saved when " +
	"it was named are paid back by every reader who has to expand the word themselves and hope they expanded it the " +
	"way the author meant."

// folderRuleNames are every language's rule names, from internal/rule_names, as cohere-go's file-name rule reads
// them, so a folder named for a rule it holds, internal/go_language/rules/no_param_reassign, is not judged on the
// rule's words.
var folderRuleNames = sync.OnceValue(func() file_name_words.RuleNames {
	return file_name_words.NewRuleNames(rule_names.RuleNames())
})

// isForeignToFolders reports whether a folder, and every folder below it, is someone else's: the file-name rules'
// foreign folders and the format walk's Vendor, as cohere-swift reads it.
func isForeignToFolders(name string) bool {
	return file_name_words.IsForeignFolder(name) || name == format_files.VendoredLayer
}

// judgeFolder is the finding for one directory the walk entered, relative to the root, and false when its name
// passes or is not the project's to judge. takenWhole reports whether the root's ignorePatterns take a directory
// whole.
func judgeFolder(relative string, takenWhole func(string) bool) (folderFinding, bool) {
	if relative == "." || takenWhole(relative) {
		return folderFinding{}, false
	}
	segments := strings.Split(relative, "/")
	if slices.ContainsFunc(segments, isForeignToFolders) {
		return folderFinding{}, false
	}
	name := segments[len(segments)-1]
	if next_js.IsRoutingFolder(name) {
		return folderFinding{}, false
	}
	parent := ""
	if len(segments) > 1 {
		parent = segments[len(segments)-2]
	}
	finding, found := file_name_words.FolderAbbreviated(parent, name, folderRuleNames())
	if !found {
		return folderFinding{}, false
	}
	id, values := file_name_words.FolderAdvice(name, finding.Entry)
	// The message names what the word stands for, never the word twice (#13fpvdf): a folder named the word alone,
	// docs/, abbreviates "documentation", and one holding other words, api-docs/, abbreviates it as "docs".
	whole := strings.EqualFold(values["folder"], values["word"])
	expansions := make([]string, len(finding.Entry.Expansions))
	for index, expansion := range finding.Entry.Expansions {
		expansions[index] = strconv.Quote(expansion)
	}
	opening := fmt.Sprintf("Folder name %q abbreviates %s", values["folder"], strings.Join(expansions, " or "))
	if !whole {
		opening += fmt.Sprintf(" as %q", values["word"])
	}
	if len(expansions) > 1 {
		opening += ", whichever it means"
	}
	message := opening + ". " + folderReasoning
	if id == file_name_words.AbbreviatedFolderNameAdvice {
		// A folder named the word alone, vars/, would read `"vars" abbreviates "vars"`, so it says what the name is;
		// one holding other words, env-vars/, still names which word asks for the advice (#xd2q11d).
		opening = fmt.Sprintf("Folder name %q abbreviates %q.", values["folder"], values["word"])
		if whole {
			opening = fmt.Sprintf("Folder name %q is an abbreviation.", values["folder"])
		}
		message = fmt.Sprintf("%s %s %s", opening, values["advice"], folderReasoning)
	}
	return folderFinding{
		Directory: relative,
		Rule:      settings.AbbreviatedFolderName,
		MessageId: id,
		Message:   message,
	}, true
}

// testsFileNameMessageId is the tests-file judgment's one message.
const testsFileNameMessageId = "testsFileNotPascalCase"

// judgeTestsFile is the finding for one file the walk listed in a directory, relative to the root, and false when the
// directory is no `tests` folder, the file is not the project's to judge, or its name passes. The second judgment of
// the folder check (Kirk, Dec 18): every file directly in a `tests` folder, a folder named exactly `tests` on the path
// from the root that Next does not serve as a route (test_material.IsTestsFolder over routes), is named in PascalCase,
// whatever its extension, by the test nexus/consistency-require-pascal-case-file-name asks of a TypeScript file
// (file_name_words.ReadPascalCaseFileName), so `VerdictCases.json` and `WebBrowserPage.html` pass and
// `verdict-cases.json` and `stack_gift.golden` do not. A file in a subfolder of `tests`, named for its contents in
// kebab-case, is that subfolder's, and not judged here.
//
// There is no exemption, the rule's framework and tool names among them: what sits in a `tests` folder is the project's
// own material. A name another system dictates may keep its spelling once it carries an External marker, which does
// not exist yet. A name opening on a dot, `.gitkeep`, has no stem, as the rule reads one, so it is not judged. Which
// files are listed is the walk's to say, as for the folders: nothing .gitignore ignores, nothing the root's
// ignorePatterns take, and nothing at or below a folder whose files are someone else's. It reads only the listing the
// walk already took.
func judgeTestsFile(
	relative string,
	name string,
	takenWhole func(string) bool,
	routes source_name.TestsRoutes,
) (folderFinding, bool) {
	segments := strings.Split(relative, "/")
	if !test_material.IsTestsFolder("/"+relative, routes) || takenWhole(relative) ||
		slices.ContainsFunc(segments, isForeignToFolders) || strings.HasPrefix(name, ".") {
		return folderFinding{}, false
	}
	if file_name_words.ReadPascalCaseFileName(name).Passes() {
		return folderFinding{}, false
	}
	return folderFinding{
		Directory: path.Join(relative, name),
		IsFile:    true,
		Rule:      settings.PascalCaseTestsFileName,
		MessageId: testsFileNameMessageId,
		Message: fmt.Sprintf("File name %q is not PascalCase, and every file in a `tests` folder is, whatever its "+
			"extension: a capital first, then letters and digits only, and the same for each dotted part before the "+
			"extension, as `VerdictCases.json` and `Board.Node.Test.ts` are. A test's fixtures, goldens and pages "+
			"are named as the tests beside them are, so a reader meets one casing in the folder.", name),
	}, true
}

// isGoPackageFolder reports whether a directory, absolute, is a folder Go's build reads as a package
// (go_directories.IsPackageFolder), read from the operating system as the Go side's census reads it. Such a `tests`
// folder is Go's to name, whole, and its files Go's idiom's, `analyzer.go` and `analyzer_test.go`, which cohere's Go
// side judges: cohere's own `internal/go_language/rules/vet/tests/` is vet's `tests` analyzer, no test material. It is
// the structural tell the TypeScript folder rules read, never a list of names.
func isGoPackageFolder(directory string) bool {
	return go_directories.IsPackageFolder(operatingSystemTree{}, filepath.ToSlash(directory))
}

// testsFileFindingsOf are the findings on the files each folder named `tests` holds directly (judgeTestsFile), by the
// folder relative to the root, in the folders' and then the names' order, and none for a folder Next serves as a route
// (routes).
func testsFileFindingsOf(
	testsFolders map[string][]string,
	routes source_name.TestsRoutes,
	takenWhole func(string) bool,
) []folderFinding {
	var findings []folderFinding
	for _, folder := range slices.Sorted(maps.Keys(testsFolders)) {
		for _, name := range testsFolders[folder] {
			if finding, offending := judgeTestsFile(folder, name, takenWhole, routes); offending {
				findings = append(findings, finding)
			}
		}
	}
	return findings
}

// discoveryTestsRoutes are the folders named `tests` that Next serves as routes, each by its path from the walk's root,
// as next_js.TestsRoutes reads them for a program, here from the listing: for each TypeScript project, the `tests`
// folders below it whose files hold a `page` or a `route`, below its app directory, which is `app` when a TypeScript
// file of the project lies under it and `src/app` otherwise. A project nested in another owns its own folders, as its
// tsconfig does.
func discoveryTestsRoutes(
	root string,
	projects []discoveredProject,
	typeScriptFiles map[string]int,
	testsFolders map[string][]string,
) source_name.TestsRoutes {
	var routes source_name.TestsRoutes
	for folder, names := range testsFolders {
		owner, owned := "", false
		for _, project := range projects {
			if project.Kind == projectKindTypeScriptProgram && isBelow(folder, project.Directory) &&
				(!owned || isBelow(project.Directory, owner)) {
				owner, owned = project.Directory, true
			}
		}
		if !owned {
			continue
		}
		projectRoot := filepath.ToSlash(filepath.Join(root, owner))
		fileNames := make([]string, len(names))
		for index, name := range names {
			fileNames[index] = filepath.ToSlash(filepath.Join(root, folder, name))
		}
		hasFileUnder := func(directory string) bool {
			for typeScriptFolder := range typeScriptFiles {
				absolute := filepath.ToSlash(filepath.Join(root, typeScriptFolder)) + "/"
				if strings.HasPrefix(absolute, directory) {
					return true
				}
			}
			return false
		}
		for projectFolder := range next_js.TestsRoutes(projectRoot, fileNames, hasFileUnder) {
			if routes == nil {
				routes = source_name.TestsRoutes{}
			}
			routes["/"+path.Join(owner, strings.TrimPrefix(projectFolder, "/"))] = true
		}
	}
	return routes
}

// withSeverities are the findings whose check the settings turn on, each with its severity, in order; a run that does
// not lint, or whose checks are all off, keeps none.
func withSeverities(findings []folderFinding, severities map[string]settings.Severity) []folderFinding {
	kept := findings[:0:0]
	for _, finding := range findings {
		severity := severities[finding.Rule]
		if severity == settings.SeverityOff {
			continue
		}
		finding.Severity = severity
		kept = append(kept, finding)
	}
	return kept
}

// keptFolders are the findings whose folder holds, at any depth the walk entered, a file the run covers: tracked, or
// untracked and not ignored (#13fpvdf). A folder whose every file is ignored, as a docs/ left holding only Finder's
// .DS_Store after git removed its tracked files at a rename, is no part of the project: no run checks a file in it,
// git does not know it, and no reader meets it on a path or an import. Nor is a folder with no file at all. covered
// is every directory the walk entered holding such a file itself, relative to the root.
func keptFolders(findings []folderFinding, covered map[string]bool) []folderFinding {
	kept := findings[:0:0]
	for _, finding := range findings {
		if covered[finding.Directory] {
			kept = append(kept, finding)
			continue
		}
		for directory := range covered {
			if isBelow(directory, finding.Directory) {
				kept = append(kept, finding)
				break
			}
		}
	}
	return kept
}

// outermostFolders are the findings with every one below another left out, sorted by path, so each offending tree is
// reported once, at its top.
func outermostFolders(findings []folderFinding) []folderFinding {
	slices.SortFunc(findings, func(left folderFinding, right folderFinding) int {
		return strings.Compare(left.Directory, right.Directory)
	})
	outermost := findings[:0:0]
	for _, finding := range findings {
		below := slices.ContainsFunc(outermost, func(above folderFinding) bool {
			return isBelow(finding.Directory, above.Directory)
		})
		if !below {
			outermost = append(outermost, finding)
		}
	}
	return outermost
}

// folderCheckSeverities are the folder check's two settings, settings.AbbreviatedFolderName's and
// settings.PascalCaseTestsFileName's, by key, in the settings governing root (governingSettingsFile), or in the
// lint config the command line named: the chain's top-level one, under zero config the detected sets', and off where it
// is unconfigured. root is the project whose tsconfig recognizes its library.
//
// A chain that does not load is the run's failure, named, never an off: a Go or Swift project's run never loads the
// TypeScript chain, so a root of only those, its settings refused and a docs/ in it, read green (#zyq63kk, proven
// on a scratch Go module before this failed closed).
func folderCheckSeverities(root string, lintConfigFileName string) (map[string]settings.Severity, error) {
	settingsPath := lintConfigFileName
	if settingsPath == "" {
		governingFile, governingSettingsFileError := governingSettingsFile(root)
		if governingSettingsFileError != nil {
			return nil, governingSettingsFileError
		}
		settingsPath = governingFile
	}
	var loaded *settings.Configuration
	var loadError error
	if zero, isZeroConfigurationError := settings.IsZeroConfiguration(
		settingsPath,
		root,
		"",
	); isZeroConfigurationError == nil && zero {
		// The per-file sets' evidence is the program's, which discovery does not build, and a folder is no file, so
		// the stack is read without it: every set reaches cohere:style, where the check is ruled on.
		loaded, loadError = settings.LoadDetectedSets(
			settingsPath,
			root,
			"",
			registeredRuleNames(),
			settings.DetectedSets{},
		)
	} else {
		loaded, loadError = settings.LoadFor(settingsPath, root, "", registeredRuleNames())
	}
	if loadError != nil {
		return nil, fmt.Errorf(
			"reading %s for the folder check, %s, which judges the folders this run walked: %w",
			settingsPath,
			settings.AbbreviatedFolderName,
			loadError,
		)
	}
	severities := map[string]settings.Severity{}
	for _, key := range []string{settings.AbbreviatedFolderName, settings.PascalCaseTestsFileName} {
		// Unconfigured is off, the zero severity.
		severities[key] = loaded.Rules[key].Severity
	}
	return severities, nil
}

// namesOnlyTheRoot reports whether a run's path arguments are its project's root and nothing else, each resolving to
// it, `.`, `./`, the root's absolute path or a symbolic link to it, read from base as the run reads its paths. Such a
// run covers the tree a bare run does, so it judges the same folders (#xd2q11d).
func namesOnlyTheRoot(arguments []string, base string, root string) bool {
	if len(arguments) == 0 {
		return false
	}
	resolvedRoot := resolvedPath(root)
	for _, argument := range arguments {
		if resolvedPath(absoluteFrom(base, argument)) != resolvedRoot {
			return false
		}
	}
	return true
}

// noteFolderCheckSkipped records, for the summary's gaps, that a run naming paths below its project's root skips
// the folder check, when its project turns either of its judgments on (#xd2q11d). A chain that does not load fails
// the run, as the check fails closed everywhere else.
//
// Mutates: invocation why the run's folder check judged nothing is the run's gap, said by its summary
func noteFolderCheckSkipped(invocation *cohereInvocation, location projectLocation) error {
	severities, folderCheckSeveritiesError := folderCheckSeverities(location.Root, location.LintConfigFileName)
	if folderCheckSeveritiesError != nil {
		return folderCheckSeveritiesError
	}
	if slices.ContainsFunc(slices.Collect(maps.Values(severities)), func(severity settings.Severity) bool {
		return severity != settings.SeverityOff
	}) {
		invocation.folderCheckSkipped = "the run named paths below its project's root, and the folder check judges " +
			"a whole project's folders: run with no path, or the root as its path, to judge them"
	}
	return nil
}

// runLints reports whether a run given these flags runs the lint rules, which the folder check is one of: every run
// but one that only formats or only type-checks.
func runLints(given map[string]bool) bool {
	return !given["format-only"] && (given["lint"] || !given["types"])
}

// folderFindingRecord is one folder finding's `--json` line: a `finding` with a path and no line or column, since a
// folder has none.
type folderFindingRecord struct {
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Severity  string `json:"severity"`
	Rule      string `json:"rule"`
	MessageId string `json:"messageId"`
	Message   string `json:"message"`
	// Suggestions is always `[]`, since the folder check offers no repair, and written so every finding has the field.
	Suggestions []findingSuggestion `json:"suggestions"`
}

// printFolderFindings prints each folder finding in the run's view, at the folder's absolute path, or the file's for
// a file in a `tests` folder, and under `--json` the folder check's summary after them, so a reader counting the
// summaries' verdicts reads the fail too.
func printFolderFindings(invocation *cohereInvocation, out *bufio.Writer, found discovery) {
	if len(found.Folders) == 0 {
		return
	}
	for _, finding := range found.Folders {
		severity := finding.Severity.String()
		absolute := filepath.Join(found.Root, filepath.FromSlash(finding.Directory))
		// A folder is printed with its trailing slash, so it reads as one beside a file's path.
		shown := absolute + "/"
		if finding.IsFile {
			shown = absolute
		}
		switch invocation.output.Mode {
		case outputJson:
			writeJsonLine(invocation, out, folderFindingRecord{
				Kind:        "finding",
				Path:        absolute,
				Severity:    severity,
				Rule:        finding.Rule,
				MessageId:   finding.MessageId,
				Message:     finding.Message,
				Suggestions: []findingSuggestion{},
			})
		case outputVerbose:
			fmt.Fprintf(out, "%s - %s %s: %s\n", shown, severity, finding.Rule, finding.Message)
		default:
			styled := invocation.output.Style.dim(severity)
			if finding.Severity == settings.SeverityError {
				styled = invocation.output.Style.red(severity)
			}
			fmt.Fprintf(out, "%s %s %s %s\n", shown, styled, invocation.output.Style.dim(finding.Rule),
				finding.Message)
		}
	}
	if invocation.output.Mode == outputJson {
		writeJsonLine(invocation, out, summaryAsJson(folderSummaryOf(found)))
	}
}

// folderSummaryOf is the folder check as a run's summary: a rule for each judgment that found something, its
// findings, and a warning finding for each whose judgment is set to warn, so it fails only on one set to error.
func folderSummaryOf(found discovery) runSummary {
	summary := runSummary{Label: folderCheckLabel, Findings: len(found.Folders)}
	rules := map[string]bool{}
	for _, finding := range found.Folders {
		rules[finding.Rule] = true
		if finding.Severity == settings.SeverityWarn {
			summary.WarningFindings++
		}
	}
	summary.Rules = max(len(rules), 1)
	return summary
}
