package rule_testing

import (
	"fmt"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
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

// require panics, as the run's view does, unless the rule declared ReadsCompilerOptions.
func (program rootedProgram) require(method string) {
	if program.reads&rule.ReadsCompilerOptions == 0 {
		// Invariant: a rule declares the program reads it makes, which a run's view enforces the same way.
		panic(fmt.Sprintf("rule %s called Program.%s, which is ReadsCompilerOptions, and declares ProgramReads %s",
			program.ruleName, method, program.reads))
	}
}
