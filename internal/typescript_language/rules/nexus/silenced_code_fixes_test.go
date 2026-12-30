package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestAFixThatWritesAnImportKeepsSilencedCode: a fix that rewrites code on its line, behind a disable comment for that
// line, is made though it writes an import above in the same edit, and so is one that takes a silenced import out.
func TestAFixThatWritesAnImportKeepsSilencedCode(test *testing.T) {
	test.Parallel()
	const silenced = " // cohere-disable-line nexus/swept-word -- kept\n"
	test.Run("a console call", func(test *testing.T) {
		test.Parallel()
		files := standardStreamsFiles(standardStreamsSubject, "console.log('started');"+silenced)
		rule_testing.ExpectSilencedCode(test, rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files,
			standardStreamsSubject), "console", "made: gone")
	})
	test.Run("a console call, by the name that is a piece of the import's path too", func(test *testing.T) {
		test.Parallel()
		files := standardStreamsFiles(standardStreamsSubject, "console.log('ready');"+silenced)
		rule_testing.ExpectSilencedCode(test, rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files,
			standardStreamsSubject), "log", "made: gone")
	})
	test.Run("a working directory", func(test *testing.T) {
		test.Parallel()
		files := workingDirectoryFiles(workingDirectorySubject, "process.chdir('/');"+silenced+"export {};\n")
		result := rule_testing.RunTypedFiles(test, CorrectnessRequireWorkingDirectory, files, workingDirectorySubject)
		rule_testing.ExpectSilencedCode(test, result, "process", "made: gone")
	})
	test.Run("a call on the line above, by a name the fix writes too", func(test *testing.T) {
		test.Parallel()
		files := workingDirectoryFiles(workingDirectorySubject, "// Dependencies - Nexus\n"+
			"import type { Process } from '@nexus/source/system/Process';\n\n"+
			"export function move(standIn: typeof Process, directory: string): void {\n"+
			"    standIn.changeWorkingDirectory(directory);"+silenced+"    process.chdir(directory);\n}\n")
		result := rule_testing.RunTypedFiles(test, CorrectnessRequireWorkingDirectory, files, workingDirectorySubject)
		rule_testing.ExpectSilencedCode(test, result, "changeWorkingDirectory", "made: covered")
	})
	test.Run("a function inside an arrow made a function", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectSilencedCode(test, rule_testing.Run(test, ConsistencyNoMultilineArrowFunction, "Probe.ts",
			"const compute = () => {\n    return function () {"+silenced+"        return 1;\n    };\n};\n"),
			"function", "made: covered")
	})
	test.Run("a clock read under a name that is written again", func(test *testing.T) {
		test.Parallel()
		files := clockFiles(clockSubject, "import type { ClockAdapterInterface } from '@nexus/source/time/Clock';\n"+
			"export const Standing: ClockAdapterInterface = {\n    nowInMilliseconds: () => Date.now(),"+silenced+
			"};\n", nil)
		rule_testing.ExpectSilencedCode(test, rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files,
			clockSubject), "nowInMilliseconds", "made: covered")
	})
	test.Run("an import joined to another", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectSilencedCode(test, rule_testing.RunTypedWithOptions(test, ImportRequireNodeNamespace,
			"Probe.ts",
			"import * as NodeBuffer from 'buffer';\nimport { Buffer } from 'node:buffer';"+silenced+
				"export const taken = [NodeBuffer.Buffer, Buffer];\n",
			ImportRequireNodeNamespaceOptions{EveryNodeImport: true}), "node", "made")
	})
}

// TestAReturnTakenFromItsCallIsHeldForTheOneThatMoves: `return void start();` made into two statements leaves a comment
// above over the call, and one behind beside the return. The fix is held only where the finding is about the other.
func TestAReturnTakenFromItsCallIsHeldForTheOneThatMoves(test *testing.T) {
	test.Parallel()
	const opening = "export function run(isReady: boolean) {\n    if(isReady) {\n"
	const closing = "\n    }\n}\n"
	const above = opening + "        // cohere-disable-next-line nexus/swept-word -- kept\n" +
		"        return void start();" + closing
	const behind = opening + "        return void start(); // cohere-disable-line nexus/swept-word -- kept" + closing
	for _, row := range []struct{ name, source, word, want string }{
		{"the call, its comment above", above, "start", "made: covered"},
		{"the return, its comment above", above, "return", "held: moved"},
		{"the void, its comment above", above, "void", "made"},
		{"the call, its comment behind", behind, "start", "held: moved"},
		{"the return, its comment behind", behind, "return", "made: covered"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectSilencedCode(test, rule_testing.Run(test, ConsistencyNoReturnVoid, "Probe.ts",
				row.source), row.word, row.want)
		})
	}
}
