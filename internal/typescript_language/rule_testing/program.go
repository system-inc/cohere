package rule_testing

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/comment_guard"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// fixtureTsConfiguration is a minimal, self-contained project, detecting modules as moduleDetection
// says.
//
// `types: []` is load-bearing: without it the program tries to resolve @types packages from disk
// and a fixture picks up whatever happens to be installed near the test's temp directory, which
// makes the same fixture pass or fail depending on the machine. lib ES2022 gives Promise and the
// other built-ins a type-aware rule needs to reason about, without pulling in the DOM.
func fixtureTsConfiguration(moduleDetection string) string {
	return `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "` + moduleDetection + `",
		"types": []
	},
	"sourceExtensions": [".a"],
	"include": ["**/*.ts", "**/*.tsx", "**/*.a"]
}`
}

var (
	// defaultTsConfiguration makes every file a module, which is what a file in a real project almost
	// always is, so a fixture without an import or export still reads as one.
	defaultTsConfiguration = fixtureTsConfiguration("force")

	// scriptTsConfiguration is TypeScript's own detection, under which a file with no import or export
	// is a script: its top-level names are global, and it is not strict unless it says so.
	scriptTsConfiguration = fixtureTsConfiguration("auto")
)

// An Adamic `.a` fixture is TypeScript source under its own name (#6mhafvb), so the fixture program
// lists ".a" in "sourceExtensions" and includes it, and a rule's fixture can show `.a` reports as `.ts`
// does (#kwt1htp).

// The include pattern recurses, and it did not until a fixture needed a nested path.
//
// `*.ts` matches only the temp root, so a multi-file fixture writing its files to realistic
// paths silently produced a program with no inputs. That surfaced as `TS18003` from the config
// reader rather than as a wrong finding, which is the good direction, but it also meant any rule
// deciding on directory structure could only be fixtured against flat filenames it would never see
// in the tree. `boundary-no-project-theme-value` gates on `/libraries/structure/source/` and cannot
// be proven at all without real paths.

// FixtureText is the bytes a typed fixture is written as: the source with leading and trailing ASCII
// whitespace removed, and one newline. A test that slices the file by the rule's offsets reads this.
//
// ASCII only, and that is load-bearing. `strings.TrimSpace` also strips Unicode spaces, U+2028 and
// U+2029, vertical tab and form feed, which are exactly what `no-irregular-whitespace` reports, so a
// fixture of `foo\u2028` was written as `foo` and the rule was blamed for missing it: 30 of ESLint's
// corpus rows read as missing for that reason alone (#jjfa7qb). Indentation and blank lines around a
// backquoted fixture are all this trim exists for.
func FixtureText(contents string) string {
	return strings.Trim(contents, " \t\r\n") + "\n"
}

// RunTyped runs a rule against a real type graph, so a rule that asks the checker questions can
// actually be proven.
//
// Run and RunWithOptions parse a file and hand the rule a Context whose Program and TypeChecker are
// nil. That is right for the syntactic majority and wrong in a specific, dangerous way for a
// type-aware rule: every fixture exercises the nil-checker path instead of the logic under test,
// and the suite goes green having proven nothing. It is the vacuous-probe shape one level up, where
// the probe runs perfectly against something that is not the question.
//
// So a rule that reads ctx.TypeChecker must be tested through here. The cost is real, roughly a
// second per call to build the program, which is why this is a separate entry point rather than the
// default: a microsecond parse is the right harness for the rules that only need one.
//
// Identified by @system_cohere_lint_rules, which stopped porting a 1,208-line rule on discovering
// it could be written but not proven, rather than writing fixtures that would have passed
// vacuously.
//
// Runs in one test binary whose files are the same, byte for byte, can share one program and its checker, whatever
// their rule or options, so a row about what an earlier question leaves in the checker needs a source of its own.
//
// The rule runs unconfigured, as a config writing its bare severity runs it.
func RunTyped[Options any](test *testing.T, subject rule.Rule[Options], fileName string, sourceText string) Result {
	test.Helper()
	return RunTypedGiven(test, subject, fileName, sourceText, rule.Given[Options]{})
}

// RunTypedWithOptions is RunTyped for a rule that reads configuration, handed options as a config that wrote
// them would hand them.
func RunTypedWithOptions[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	fileName string,
	sourceText string,
	options Options,
) Result {
	test.Helper()
	return RunTypedGiven(test, subject, fileName, sourceText, rule.Configured(options))
}

// RunTypedGiven is RunTyped with the options exactly as the rule receives them, configured or not, for a table
// whose cases hold both.
func RunTypedGiven[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	fileName string,
	sourceText string,
	options rule.Given[Options],
) Result {
	test.Helper()
	return RunTypedFilesGiven(test, subject, map[string]string{fileName: sourceText}, fileName, options)
}

// RunTypedVerbatimWithOptions is RunTypedWithOptions writing the source exactly as given, with no trim.
//
// For a source whose offsets are someone else's: an ESLint corpus row records where ESLint reported
// in the row's own bytes, and FixtureText's trim moved a finding at the start or end of the file, in
// both directions (#jjfa7qb). Hand-written fixtures keep the trim, which is what lets them be indented
// backquoted literals.
func RunTypedVerbatimWithOptions[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	fileName string,
	sourceText string,
	options Options,
) Result {
	test.Helper()
	return RunTypedVerbatimGiven(test, subject, fileName, sourceText, rule.Configured(options))
}

// RunTypedVerbatimGiven is RunTypedVerbatimWithOptions with the options exactly as the rule receives them,
// configured or not: an upstream corpus holds rows of both.
func RunTypedVerbatimGiven[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	fileName string,
	sourceText string,
	options rule.Given[Options],
) Result {
	test.Helper()
	files := map[string]string{fileName: sourceText}
	bindAt := givenAt(subject, fileName, 0, fixedOptions(options))
	return runTypedFiles(test, bindAt, files, fileName, nil, fixtureForm{verbatim: true}, nil)
}

// RunTypedFiles runs a rule against one file of a multi-file program.
//
// Several type questions can only be asked across a module boundary: whether an imported symbol is
// a class, what a re-exported alias resolves to, whether a factory in another file returns a
// Thenable. A single-file harness cannot pose those questions at all, so a rule that gets them
// wrong would pass every fixture.
//
// subjectFileName selects which file the rule is run against; the rest are there to be resolved.
func RunTypedFiles[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
) Result {
	test.Helper()
	return RunTypedFilesGiven(test, subject, files, subjectFileName, rule.Given[Options]{})
}

// RunTypedFilesWithSetup is RunTypedFiles with a hook that runs against the fixture directory.
//
// The hook is called after the fixture files are written and before the program is built, and it is
// handed the temp directory they were written into. It exists for the one thing a map of file
// contents cannot express: something on disk that is not a file with text in it.
//
// The case that motivated it is a symlink. A rule reading a Tailwind design system finds the
// installed package by walking up from the stylesheet looking for `node_modules/tailwindcss`, and a
// fixture in `test.TempDir()` has nothing above it, so the rule declines before it reads a line of the
// fixture's CSS. Writing an absolute import into the stylesheet does not help, because the rule never
// resolves the import itself. Linking a real package into the fixture does, and it makes the rule
// take the same path it takes on a repository rather than one arranged for the test.
func RunTypedFilesWithSetup[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	setup func(directory string),
) Result {
	test.Helper()
	return RunTypedFilesWithSetupGiven(test, subject, files, subjectFileName, rule.Given[Options]{}, setup)
}

// RunTypedFilesWithSetupAndOptions is RunTypedFilesWithSetup for a rule that also reads
// configuration.
//
// Both axes at once, because a rule can need both and the two existing entry points each drop one.
// `no-unknown-classes` is the case: it needs the symlinked package RunTypedFilesWithSetup exists for
// and its `ignore` option, and without this its ignore-list fixtures would have to run through a
// harness that leaves the Program nil, where the rule declines and every assertion passes vacuously.
func RunTypedFilesWithSetupAndOptions[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	options Options,
	setup func(directory string),
) Result {
	test.Helper()
	return RunTypedFilesWithSetupGiven(test, subject, files, subjectFileName, rule.Configured(options), setup)
}

// RunTypedFilesWithSetupGiven is RunTypedFilesWithSetupAndOptions with the options exactly as the rule receives
// them, configured or not, for a table whose cases hold both.
func RunTypedFilesWithSetupGiven[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	options rule.Given[Options],
	setup func(directory string),
) Result {
	test.Helper()
	bindAt := givenAt(subject, subjectFileName, len(files)-1, fixedOptions(options))
	return runTypedFiles(test, bindAt, files, subjectFileName, setup, fixtureForm{}, nil)
}

// RunTypedFilesWithOptionsFor is RunTypedFilesWithSetup for a rule whose options name the fixture's
// own directory, which no caller knows until the files are written.
//
// A repository root is the case: `import-require-path-alias` makes every path relative to one, and a
// fixture that reads the aliases out of its own tsconfig needs that root to be the directory the
// tsconfig sits in. Passing a fixed root instead would put every fixture file outside it, and the
// rule would decline each one, so the clean cases would pass for the wrong reason.
//
// The fixture is built the setup way, uncached, so its files are on disk, where a rule reading the root its
// options name (import-require-path-alias reads it with the os package) finds them.
func RunTypedFilesWithOptionsFor[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	optionsFor func(directory string) Options,
) Result {
	test.Helper()
	return RunTypedFilesGivenFor(test, subject, files, subjectFileName, func(directory string) rule.Given[Options] {
		return rule.Configured(optionsFor(directory))
	})
}

// RunTypedFilesGivenFor is RunTypedFilesWithOptionsFor with the options exactly as the rule receives them,
// configured or not, for a fixture that runs the rule both ways over one tree.
func RunTypedFilesGivenFor[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	optionsFor func(directory string) rule.Given[Options],
) Result {
	test.Helper()
	bindAt := givenAt(subject, subjectFileName, len(files)-1, optionsFor)
	return runTypedFiles(test, bindAt, files, subjectFileName, func(string) {
		// It writes nothing: a setup at all is what builds the fixture uncached, keeping its own tsconfig.
	}, fixtureForm{}, nil)
}

// fixedOptions is options that do not depend on where the fixture was written.
func fixedOptions[Options any](options rule.Given[Options]) func(directory string) rule.Given[Options] {
	return func(string) rule.Given[Options] {
		return options
	}
}

// RunTypedFilesWithOptions is RunTypedFiles for a rule that reads configuration, handed options as a config
// that wrote them would hand them.
func RunTypedFilesWithOptions[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	options Options,
) Result {
	test.Helper()
	return RunTypedFilesGiven(test, subject, files, subjectFileName, rule.Configured(options))
}

// RunTypedFilesGiven is the full form the cached entry points delegate to: the options exactly as the rule
// receives them, configured or not.
func RunTypedFilesGiven[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFileName string,
	options rule.Given[Options],
) Result {
	test.Helper()
	bindAt := givenAt(subject, subjectFileName, len(files)-1, fixedOptions(options))
	return runTypedFiles(test, bindAt, files, subjectFileName, nil, fixtureForm{}, nil)
}

// RunTypedBound is RunTyped for a rule already bound to its options, as the registry holds it (an Entry's
// Unconfigured) or a registration's Bind returns it, for a test that runs the registered catalog. No case it
// runs is captured for the docs, since its options are not known here to be shown.
func RunTypedBound(test *testing.T, subject rule.Bound, fileName string, sourceText string) Result {
	test.Helper()
	bindAt := func(string) (rule.Bound, *capturedRun) { return subject, nil }
	files := map[string]string{fileName: sourceText}
	return runTypedFiles(test, bindAt, files, fileName, nil, fixtureForm{}, nil)
}

// RunTypedVerbatimBound is RunTypedBound writing the source exactly as given, with no trim, for an upstream
// corpus's rows, whose offsets are their own (see RunTypedVerbatimWithOptions).
func RunTypedVerbatimBound(test *testing.T, subject rule.Bound, fileName string, sourceText string) Result {
	test.Helper()
	bindAt := func(string) (rule.Bound, *capturedRun) { return subject, nil }
	return runTypedFiles(
		test,
		bindAt,
		map[string]string{fileName: sourceText},
		fileName,
		nil,
		fixtureForm{verbatim: true},
		nil,
	)
}

// RunTypedVerbatimFilesBound is RunTypedVerbatimBound for a fixture of several files, each written exactly as
// given, a tsconfig.json among them building the program in place of the default. typescript-eslint's corpus
// runs each row in that project's own fixtures, and this is how cohere builds the same program (#1mcvp3r).
func RunTypedVerbatimFilesBound(
	test *testing.T,
	subject rule.Bound,
	files map[string]string,
	subjectFileName string,
) Result {
	test.Helper()
	return RunTypedVerbatimFilesBoundAt(test, func(string) rule.Bound { return subject }, files, subjectFileName)
}

// RunTypedVerbatimFilesBoundAt is RunTypedVerbatimFilesBound for a rule whose options hold where its project sits.
// bindAt is handed the fixture's directory, which is named for its files and so differs from one edit to the next.
func RunTypedVerbatimFilesBoundAt(
	test *testing.T,
	bindAt func(directory string) rule.Bound,
	files map[string]string,
	subjectFileName string,
) Result {
	test.Helper()
	bind := func(directory string) (rule.Bound, *capturedRun) { return bindAt(directory), nil }
	return runTypedFiles(test, bind, files, subjectFileName, nil, fixtureForm{verbatim: true}, nil)
}

// RunTypedScript is RunTyped for a file TypeScript reads as a script, not a module.
//
// Every other form makes each file a module, as a file in a real project almost always is. A script
// is a different program: its top-level names are global, so a `var` at the top declares a global, and
// it is not strict unless it says so. A rule whose verdict turns on either, `no-implicit-globals` or
// `strict`, can only be proven on a script through here. The file is a script because TypeScript says
// so, detecting modules by their imports and exports, and one it reads as a module fails the test,
// since its run would prove the module case under the script's name.
//
// The rule runs unconfigured, as a config writing its bare severity runs it.
func RunTypedScript[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	fileName string,
	sourceText string,
) Result {
	test.Helper()
	bindAt := givenAt(subject, fileName, 0, fixedOptions(rule.Given[Options]{}))
	return runTypedFiles(
		test,
		bindAt,
		map[string]string{fileName: sourceText},
		fileName,
		nil,
		fixtureForm{script: true},
		nil,
	)
}

// RunTypedVerbatimScriptBound is RunTypedVerbatimBound for a file TypeScript reads as a script (see
// RunTypedScript), for an upstream corpus's rows its authority ran as scripts.
func RunTypedVerbatimScriptBound(test *testing.T, subject rule.Bound, fileName string, sourceText string) Result {
	test.Helper()
	bindAt := func(string) (rule.Bound, *capturedRun) { return subject, nil }
	files := map[string]string{fileName: sourceText}
	return runTypedFiles(test, bindAt, files, fileName, nil, fixtureForm{verbatim: true, script: true}, nil)
}

// givenAt binds subject to the options optionsFor gives for the fixture's directory, and starts the docs
// capture of the case, for runTypedFiles to call once the directory is known.
func givenAt[Options any](
	subject rule.Rule[Options],
	subjectFileName string,
	otherFiles int,
	optionsFor func(directory string) rule.Given[Options],
) func(directory string) (rule.Bound, *capturedRun) {
	return func(directory string) (rule.Bound, *capturedRun) {
		options := optionsFor(directory)
		// Bound as the framework binds a rule, so the fixture runs the rule as the walk would.
		return rule.Bind(subject, options), newCapturedRun(subject.Name, subjectFileName, otherFiles, options)
	}
}

// runTypedFiles is the body every public form shares. bindAt is the rule bound to its options, and the case's
// docs capture, once the fixture's directory is known. ruleSettings is what the rule is told about other rules, nil
// for every rule off, as a Context built by hand reads (see Guards).
//
// Every finding is held to naming no module of Nexus or Structure the project can't import (see libraryComplaints).
//
// A rule that claims TypeReachShapes is held to it on every fixture of more than one file (see
// shapesClaimBreach). A setup hook builds its own folder, which can't be built again with a comment added, so
// those fixtures are run once.
func runTypedFiles(
	test *testing.T,
	bindAt func(directory string) (rule.Bound, *capturedRun),
	files map[string]string,
	subjectFileName string,
	setup func(directory string),
	form fixtureForm,
	ruleSettings rule.RuleSettings,
) Result {
	test.Helper()

	run := func(files map[string]string) fixtureRun {
		test.Helper()
		return runTypedFilesOnce(test, bindAt, files, subjectFileName, setup, form, ruleSettings)
	}
	written := run(files)
	for _, complaint := range libraryComplaints(test, written, files, setup,
		func(files map[string]string, setup func(directory string)) fixtureRun {
			test.Helper()
			return runTypedFilesOnce(test, bindAt, files, subjectFileName, setup, form, ruleSettings)
		}) {
		test.Error(complaint)
	}
	if setup == nil && written.traits.TypeReach == rule.TypeReachShapes {
		judged := files
		if !form.verbatim {
			// Trimmed as the build trims them, so a comment goes above exactly the text the rule judged.
			judged = make(map[string]string, len(files))
			for name, text := range files {
				judged[name] = FixtureText(text)
			}
		}
		if breach := shapesClaimBreach(judged, subjectFileName, written, run); breach != "" {
			test.Errorf("%s claims TypeReachShapes, and %s", written.traits.Name, breach)
		}
	}
	return written.result
}

// fixtureRun is one run of a rule over a fixture: what it said, the rule's traits, and the program it ran in,
// each of whose files sits under directory.
type fixtureRun struct {
	result    Result
	traits    rule.Traits
	graph     *program.Graph
	directory string
}

// runTypedFilesOnce builds the fixture's program and runs the rule over its subject file.
func runTypedFilesOnce(
	test *testing.T,
	bindAt func(directory string) (rule.Bound, *capturedRun),
	files map[string]string,
	subjectFileName string,
	setup func(directory string),
	form fixtureForm,
	ruleSettings rule.RuleSettings,
) fixtureRun {
	test.Helper()

	if len(files) == 0 {
		test.Fatal("no fixture files were given, so this test would prove nothing")
	}
	if _, isSubject := files[subjectFileName]; !isSubject {
		test.Fatalf("the subject file %q is not among the fixture files %v", subjectFileName, keysOf(files))
	}

	// A fixture with a setup hook is built the old way, uncached.
	//
	// The hook is handed the directory and may do anything to it, including linking a real package in
	// from outside. Two callers passing identical file maps can therefore still want different
	// programs, so the file bytes are no longer a complete cache key and sharing the build would be
	// wrong rather than merely conservative.
	var graph *program.Graph
	var directory string
	if setup != nil {
		directory = test.TempDir()
		if form.projectFolder != "" {
			directory = filepath.Join(directory, filepath.FromSlash(form.projectFolder))
			if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
				test.Fatalf("creating the project folder %s: %v", form.projectFolder, createDirectoryError)
			}
		}
		for name, contents := range files {
			path := filepath.Join(directory, name)
			if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
				test.Fatalf("creating the fixture directory for %s: %v", name, createDirectoryError)
			}
			if writeError := os.WriteFile(path, []byte(FixtureText(contents)), 0o644); writeError != nil {
				test.Fatalf("writing the fixture %s: %v", name, writeError)
			}
		}

		// After the files exist and before the program is built, so a hook can add something to the
		// directory that the program or a rule will then find.
		setup(directory)

		// A hook that wrote its own tsconfig keeps it. A rule whose verdict depends on a compiler
		// option the default does not set, `emitDecoratorMetadata` for one, has no other way to reach
		// a program built under that option.
		configurationPath := filepath.Join(directory, "tsconfig.json")
		if _, statError := os.Stat(configurationPath); os.IsNotExist(statError) {
			if writeError := os.WriteFile(configurationPath, []byte(form.tsConfiguration()), 0o644); writeError != nil {
				test.Fatalf("writing the tsconfig: %v", writeError)
			}
		}

		built, buildError := program.Build(program.Options{
			ConfigurationFileName: configurationPath,
			CurrentDirectory:      directory,
			LibraryParses:         libraryParses,
			// One checker rather than several: a fixture is one file, and the parallel path adds
			// scheduling nondeterminism to a test whose whole value is being deterministic.
			SingleThreaded: true,
		})
		if buildError != nil {
			test.Fatalf("building the type graph: %v", buildError)
		}
		graph = built
	} else {
		built, cachedDirectory, buildCachedProgramError := buildCachedProgram(files, subjectFileName, form)
		if buildCachedProgramError != nil {
			test.Fatalf("%v", buildCachedProgramError)
		}
		graph, directory = built, cachedDirectory
	}

	projectFiles := graph.ProjectFiles()
	if len(projectFiles) == 0 {
		// An empty file set makes every assertion downstream pass vacuously, which is the failure
		// this harness exists to prevent rather than reproduce.
		test.Fatal("the program contains no project files, so this test would prove nothing")
	}

	subjectPath := filepath.ToSlash(filepath.Join(directory, subjectFileName))
	var sourceFile = findSourceFile(projectFiles, subjectPath)
	if sourceFile == nil {
		test.Fatalf("the subject file %s is not in the built program", subjectFileName)
	}
	if form.script && ast.IsExternalModule(sourceFile) {
		test.Fatalf("TypeScript reads %s as a module, so it cannot run as a script", subjectFileName)
	}

	fileChecker, release := graph.CheckerForFile(context.Background(), sourceFile)
	defer release()

	if fileChecker == nil {
		// The entire point of this harness. A nil checker here means a type-aware rule would take
		// its nil path and the fixture would prove nothing, silently.
		test.Fatal("the program produced no type checker, so a type-aware rule could not be proven")
	}

	bound, captured := bindAt(directory)
	if bound.NeedsTypeChecker {
		// As a run does, or a row would hold what a rule says of a file nobody checked, which can be another answer.
		graph.CheckFirst(context.Background(), fileChecker, sourceFile)
	}

	var diagnostics []rule.Diagnostic
	notes := map[string]int{}
	fileCache := rule.NewFileCache()
	commentGuard := comment_guard.For(sourceFile, fileCache)
	// reported is each finding as its rule handed it over, before the guard judged it.
	var reported []rule.Diagnostic
	ruleContext := rule.Context{
		SourceFile:    sourceFile,
		ByteOrderMark: graph.ByteOrderMarkOf(sourceFile),
		Program:       rule.ViewProgram(graph.Program, sourceFile, bound.Traits),
		TypeChecker:   fileChecker,
		FileCache:     fileCache,
		Report: func(diagnostic rule.Diagnostic) {
			diagnostic.RuleName = bound.Name
			if diagnostic.SourceFile == nil {
				diagnostic.SourceFile = sourceFile
			}
			reported = append(reported, diagnostic)
			diagnostics = append(diagnostics, commentGuard.Judge(diagnostic))
		},
		RecordNote:   func(key string) { notes[key]++ },
		RuleSettings: ruleSettings,
		Asking:       &bound.Traits,
	}

	listeners := bound.Run(ruleContext)
	if listeners != nil {
		walk(sourceFile.AsNode(), listeners)
	}

	judged := Result{Diagnostics: diagnostics, SourceFile: sourceFile, Notes: notes, reported: reported}
	if isSwept(sourceFile.Text()) {
		return fixtureRun{result: judged}
	}
	again := func(source string) Result {
		swept := maps.Clone(files)
		swept[subjectFileName] = source
		return runTypedFilesOnce(test, bindAt, swept, subjectFileName, setup, form, ruleSettings).result
	}
	sweepComments(test, judged, again)
	sweepSilencedCode(test, judged, again)
	expectEachFixParses(test, sourceFile, diagnostics)
	expectTheGuardIsRight(test, sourceFile, reported, diagnostics)
	expectEachSuggestionHasAnEdit(test, diagnostics)
	expectMessagesInWholeCharacters(test, diagnostics)
	return fixtureRun{
		result: Result{
			Diagnostics:   diagnostics,
			SourceFile:    sourceFile,
			ByteOrderMark: graph.ByteOrderMarkOf(sourceFile),
			Notes:         notes,
			capture:       captured,
		},
		traits:    bound.Traits,
		graph:     graph,
		directory: filepath.ToSlash(directory),
	}
}

// findSourceFile locates the subject file in the built program by normalized path.
//
// Matched on the path rather than by index, because the compiler orders its file list by resolution
// rather than by the order files were written, and a fixture that silently ran against the wrong
// file would still report findings and still look correct.
func findSourceFile(files []*ast.SourceFile, wantPath string) *ast.SourceFile {
	for _, candidate := range files {
		if filepath.ToSlash(candidate.FileName().AsString()) == wantPath {
			return candidate
		}
	}
	return nil
}

func keysOf(files map[string]string) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
