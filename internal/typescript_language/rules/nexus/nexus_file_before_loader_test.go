package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// beforeLoaderCase is a file that reads the machine's working directory and one of its variables, by where it stands
// and what it imports.
type beforeLoaderCase struct {
	name    string
	folder  string
	imports string
	isQuiet bool
}

// beforeLoaderCases are the one quiet shape, a file of nexus's own that names another as Node does and nothing through
// an alias, and each neighbour that lacks one part of it.
func beforeLoaderCases() []beforeLoaderCase {
	const inNexus = "libraries/nexus/source/test/run/"
	const named = "import { sealed } from './TestFileSeals.ts';\nvoid sealed;\n"
	return []beforeLoaderCase{
		{name: "a file of nexus's that names another with its ending", folder: inNexus, imports: named, isQuiet: true},
		{name: "one that re-exports another with its ending", folder: inNexus,
			imports: "export { sealed } from './TestFileSeals.ts';\n", isQuiet: true},
		{name: "one that takes a type through an alias beside it", folder: inNexus,
			imports: named + "import type { SealType } from '@nexus/source/test/run/TestFileSeals';\n" +
				"export type { SealType };\n", isQuiet: true},
		{name: "one that imports a value through an alias beside it", folder: inNexus,
			imports: named + "import { sealed as again } from '@nexus/source/test/run/TestFileSeals';\nvoid again;\n"},
		{name: "one that names another without its ending", folder: inNexus,
			imports: "import { sealed } from './TestFileSeals';\nvoid sealed;\n"},
		{name: "one that imports nothing", folder: inNexus, imports: "export {};\n"},
		{name: "one that names another for its type alone", folder: inNexus,
			imports: "import type { SealType } from './TestFileSeals.ts';\nexport type { SealType };\n"},
		{name: "one that names another only once it runs", folder: inNexus,
			imports: "export const later = import('./TestFileSeals.ts');\n"},
		{name: "a project's own file that names another with its ending", folder: "source/orders/", imports: named},
		{name: "a file beside nexus's folder whose name opens alike", folder: "libraries/nexus/source-more/",
			imports: named},
	}
}

// Code of nexus's own that Node loads before the loader that resolves aliases can't import nexus's Process or
// EnvironmentVariables, so neither rule asks it to (#84516d5). It is told by how the file imports, and each neighbour
// that lacks one part of that is still reported.
func TestAFileOfNexusLoadedBeforeTheLoaderReadsTheMachine(test *testing.T) {
	test.Parallel()
	for _, loaderCase := range beforeLoaderCases() {
		subject := loaderCase.folder + "TestShard.ts"
		withSeals := func(files map[string]string) map[string]string {
			files[loaderCase.folder+"TestFileSeals.ts"] = "export const sealed = 0;\nexport type SealType = number;\n"
			return files
		}
		check := func(test *testing.T, result rule_testing.Result, id string) {
			test.Helper()
			if !loaderCase.isQuiet {
				rule_testing.ExpectFindings(test, result, id)
				return
			}
			rule_testing.ExpectClean(test, result)
			if len(result.Notes) != 0 {
				test.Errorf("want no note in a file that is declined, got notes %v", result.Notes)
			}
		}
		test.Run("the working directory in "+loaderCase.name, func(test *testing.T) {
			test.Parallel()
			files := withSeals(workingDirectoryFiles(subject,
				loaderCase.imports+"export const root = process.cwd();\n"))
			check(test, rule_testing.RunTypedFiles(test, CorrectnessRequireWorkingDirectory, files, subject),
				"workingDirectory")
		})
		test.Run("a variable in "+loaderCase.name, func(test *testing.T) {
			test.Parallel()
			files := withSeals(environmentVariableFiles(subject,
				loaderCase.imports+"export const home = process.env.HOME;\n"))
			check(test, rule_testing.RunTypedFiles(test, CorrectnessRequireEnvironmentVariable, files, subject),
				"environmentVariable")
		})
	}
}
