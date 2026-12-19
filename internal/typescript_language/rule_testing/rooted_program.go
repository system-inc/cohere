package rule_testing

import (
	"fmt"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// RunUnderRoot is Run with the fixture's file in a project whose root is projectRoot, so a rule reading the file's
// path from the root (rule.Context.FilePathFromRoot) is proven where the root itself sits under a folder the rule
// tests, `/work/tests/project` say, and must judge as it does under a plain one (#cqzwpnc). fileName is the file's
// absolute name, below projectRoot or deliberately outside it.
//
// The rule's program is a rootedProgram, which answers the root and nothing else, so it serves a rule whose only
// program read is the root. No case it runs is captured for the docs: a case's verdict here turns on a root the docs
// do not show, and would read there as the rule contradicting itself.
func RunUnderRoot[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	projectRoot string,
	fileName string,
	sourceText string,
	options rule.Given[Options],
) Result {
	test.Helper()
	bound := rule.Bind(subject, options)
	program := rootedProgram{root: tspath.NormalizePath(projectRoot), ruleName: bound.Name, reads: bound.ProgramReads}
	return runParsed(test, bound, fileName, sourceText, nil, nil, program)
}

// rootedProgram is the program RunUnderRoot hands a rule: a project whose tsconfig sits at root, read as
// rule.ProjectRoot reads it. It refuses, as a run's view of the program does, a rule that reads it without declaring
// ReadsCompilerOptions, so a fixture proves the declaration a run needs. Any other read is outside what it answers.
type rootedProgram struct {
	rule.Program

	root     string
	ruleName string
	reads    rule.ProgramRead
}

func (program rootedProgram) Options() *core.CompilerOptions {
	program.require("Options")
	return &core.CompilerOptions{
		ConfigFilePath: tspath.RootedFilePath(tspath.CombinePaths(program.root, "tsconfig.json")),
	}
}

func (program rootedProgram) GetCurrentDirectory() string {
	program.require("GetCurrentDirectory")
	return program.root
}

func (program rootedProgram) UseCaseSensitiveFileNames() bool {
	program.require("UseCaseSensitiveFileNames")
	return true
}

// TestsRoutes are none: the rooted program holds no file a route could be.
func (program rootedProgram) TestsRoutes() source_name.TestsRoutes {
	program.require("TestsRoutes")
	return nil
}

// require panics, as the run's view does, unless the rule declared ReadsCompilerOptions.
func (program rootedProgram) require(method string) {
	if program.reads&rule.ReadsCompilerOptions == 0 {
		// Invariant: a rule declares the program reads it makes, which a run's view enforces the same way.
		panic(fmt.Sprintf("rule %s called Program.%s, which is ReadsCompilerOptions, and declares ProgramReads %s",
			program.ruleName, method, program.reads))
	}
}

// PlainProjectRoot is the root ExpectTheSameWhereverTheProjectSits holds every planted root to: one under no folder a
// rule tests.
const PlainProjectRoot = "/work/project"

// ExpectTheSameWhereverTheProjectSits runs one fixture with its file at fileFromRoot below PlainProjectRoot and below
// each of plantedRoots, and fails unless each planted root reports the findings the plain root reports, and the plain
// root reports some exactly when reports says. A planted root sits under a folder the rule tests, `/work/app/project`
// say, where a rule that read the absolute file name would answer by where the checkout sits (#cqzwpnc).
func ExpectTheSameWhereverTheProjectSits[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	plantedRoots []string,
	fileFromRoot string,
	sourceText string,
	options rule.Given[Options],
	reports bool,
) {
	test.Helper()
	plain := RunUnderRoot(test, subject, PlainProjectRoot, PlainProjectRoot+fileFromRoot, sourceText, options)
	plainIds := plain.MessageIds()
	if (len(plainIds) > 0) != reports {
		test.Fatalf("%s under %s reported %v, want findings %t, so the fixture proves nothing", fileFromRoot,
			PlainProjectRoot, plainIds, reports)
	}
	for _, plantedRoot := range plantedRoots {
		planted := RunUnderRoot(test, subject, plantedRoot, plantedRoot+fileFromRoot, sourceText, options)
		if !slices.Equal(planted.MessageIds(), plainIds) {
			test.Errorf("%s under %s reported %v, and under %s %v: the verdict read where the checkout sits",
				fileFromRoot, plantedRoot, planted.MessageIds(), PlainProjectRoot, plainIds)
		}
	}
}

// RunTypedFilesUnderFolder is RunTypedFilesGiven with the project, its tsconfig and so its root, written into
// projectFolder below the fixture's temporary directory, so a type-aware rule, or one reading more of the program than
// the root, is proven with the root under a folder it tests: `work/app/project` (#cqzwpnc). files are named from the
// root, and a tsconfig.json among them is the project's. It is built the setup way, uncached, since the folder is no
// part of the cached program's key, and not captured for the docs, for RunUnderRoot's reason.
func RunTypedFilesUnderFolder[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	projectFolder string,
	files map[string]string,
	subjectFileName string,
	options rule.Given[Options],
) Result {
	test.Helper()
	return RunTypedFilesUnderFolderGivenFor(test, subject, projectFolder, files, subjectFileName, fixedOptions(options))
}

// RunTypedFilesUnderFolderGivenFor is RunTypedFilesUnderFolder for a rule whose options name the project's own
// directory, which no caller knows until the files are written: optionsFor is handed the project folder's absolute
// directory, as RunTypedFilesGivenFor's is handed the fixture's.
func RunTypedFilesUnderFolderGivenFor[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	projectFolder string,
	files map[string]string,
	subjectFileName string,
	optionsFor func(directory string) rule.Given[Options],
) Result {
	test.Helper()
	bindAt := func(directory string) (rule.Bound, *capturedRun) {
		return rule.Bind(subject, optionsFor(directory)), nil
	}
	// The setup hook has nothing to add: it only routes the build through the setup way, where the project folder
	// is written.
	writeNothing := func(string) { /* The files are written before the hook runs, and nothing else belongs. */ }
	return runTypedFiles(test, bindAt, files, subjectFileName, writeNothing, fixtureForm{projectFolder: projectFolder},
		nil)
}

// PlainProjectFolder is the folder ExpectTheSameWhereverTheTypedProjectSits holds every planted folder to.
const PlainProjectFolder = "work/project"

// ExpectTheSameWhereverTheTypedProjectSits is ExpectTheSameWhereverTheProjectSits for a rule that needs a real
// program: the project's files are written into PlainProjectFolder and into each of plantedFolders below the
// fixture's temporary directory (RunTypedFilesUnderFolder), and each planted folder must report what the plain one
// reports, which is some findings exactly when reports says.
func ExpectTheSameWhereverTheTypedProjectSits[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	plantedFolders []string,
	files map[string]string,
	subjectFileName string,
	options rule.Given[Options],
	reports bool,
) {
	test.Helper()
	plainIds := RunTypedFilesUnderFolder(
		test,
		subject,
		PlainProjectFolder,
		files,
		subjectFileName,
		options,
	).MessageIds()
	if (len(plainIds) > 0) != reports {
		test.Fatalf("%s under %s reported %v, want findings %t, so the fixture proves nothing", subjectFileName,
			PlainProjectFolder, plainIds, reports)
	}
	for _, plantedFolder := range plantedFolders {
		plantedIds := RunTypedFilesUnderFolder(test, subject, plantedFolder, files, subjectFileName, options).
			MessageIds()
		if !slices.Equal(plantedIds, plainIds) {
			test.Errorf("%s under %s reported %v, and under %s %v: the verdict read where the checkout sits",
				subjectFileName, plantedFolder, plantedIds, PlainProjectFolder, plainIds)
		}
	}
}
