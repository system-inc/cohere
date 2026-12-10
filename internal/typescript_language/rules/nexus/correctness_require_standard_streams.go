package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// standardStreamsDoorOutputModule and standardStreamsDoorErrorModule are the modules nexus's standard output and
// standard error live in, as every file imports them.
const (
	standardStreamsDoorOutputModule = "@nexus/source/system/standard-streams/StandardOutput"
	standardStreamsDoorErrorModule  = "@nexus/source/system/standard-streams/StandardError"
)

// standardStreamsDoorOutputName and standardStreamsDoorErrorName are the doors each module exports, and the names a
// fix calls through.
const (
	standardStreamsDoorOutputName = "StandardOutput"
	standardStreamsDoorErrorName  = "StandardError"
)

// standardStreamsDoorWriteLine and standardStreamsDoorWriteValues are the methods of each door a fix calls. A program
// is judged only when both doors have both, since every fix calls one of them.
const (
	standardStreamsDoorWriteLine   = "writeLine"
	standardStreamsDoorWriteValues = "writeValues"
)

// standardStreamsDoorMembers are the members each door must have, every method a fix calls.
var standardStreamsDoorMembers = []string{standardStreamsDoorWriteLine, standardStreamsDoorWriteValues}

// standardStreamsDoorGlobal is the global whose writes the rule reports.
const standardStreamsDoorGlobal = "console"

// standardStreamsDoorStream is one stream the console writes to, as the rule reports it: its message, the door that
// writes to it in its place, and that door's module.
type standardStreamsDoorStream struct {
	id     string
	name   string
	module string
}

// The streams the rule reports, each by its message.
var (
	standardStreamsDoorOutput = standardStreamsDoorStream{
		id:     "standardOutput",
		name:   standardStreamsDoorOutputName,
		module: standardStreamsDoorOutputModule,
	}
	standardStreamsDoorError = standardStreamsDoorStream{
		id:     "standardError",
		name:   standardStreamsDoorErrorName,
		module: standardStreamsDoorErrorModule,
	}
)

// standardStreamsDoorMethods are the console's methods the rule reports, by the stream each writes to, as Node's
// console writes them: `log`, `info` and `debug` to standard output, `error` and `warn` to standard error.
var standardStreamsDoorMethods = map[string]standardStreamsDoorStream{
	"debug": standardStreamsDoorOutput,
	"error": standardStreamsDoorError,
	"info":  standardStreamsDoorOutput,
	"log":   standardStreamsDoorOutput,
	"warn":  standardStreamsDoorError,
}

// standardStreamsDoorTexts are the rule's messages by id, whose wording lives in
// `policy/messages/correctness-require-standard-streams.json`.
var standardStreamsDoorTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, stream := range []standardStreamsDoorStream{standardStreamsDoorOutput, standardStreamsDoorError} {
		texts[stream.id] = policy.MessageOf("nexus/correctness-require-standard-streams", stream.id)
	}
	return texts
}()

// CorrectnessRequireStandardStreams reports code that writes to the machine's own console rather than the
// standard streams its run was handed. nexus gives every reach into the world a door, so a test or a simulated world
// can hand in a pretend one: `StandardOutput` and `StandardError` from `@nexus/source/system/standard-streams/` write
// to the streams runWithStandardOutput and runWithStandardError handed the work, a test that holds what its work
// printed among them. A direct `console.log` writes to the machine's whatever the run was handed, so the line escapes
// the test that meant to read it and lands in the terminal of whoever ran the suite.
//
//	invalid: console.log();                                 fix: StandardOutput.writeLine()
//	invalid: console.log(`Wrote ${count} files`);           fix: StandardOutput.writeLine(`Wrote ${count} files`)
//	invalid: console.log('Total:', total);                  fix: StandardOutput.writeValues('Total:', total)
//	invalid: console.error(caught);                         fix: StandardError.writeValues(caught)
//	valid:   console.table(rows);
//	valid:   StandardOutput.writeLine(summary);
//
// # What it reports
//
// A call of `console.log`, `console.info` or `console.debug`, which Node writes to standard output, and of
// `console.error` or `console.warn`, which it writes to standard error, each written on the bare global or through
// `globalThis`, `globalThis.console.log(...)`. The receiver is known by the symbol the checker resolves its name to,
// which must be the global itself, the one the name resolves to with no scope around it, declared only in declaration
// files: the standard library's, the DOM's or `@types/node`'s. A local `const console`, a parameter or an import named
// `console`, or a method named `log` on any other object resolves to something else and is never reported. A method
// passed along uncalled, `.catch(console.error)`, is no call and is never read.
//
// Every other method of the console, `table`, `dir`, `time`, `group`, `trace`, `assert`, `count` and the rest, is
// left alone: neither door has a counterpart for it yet, so there is nowhere to send it.
//
// # The fix
//
// The callee alone is rewritten, so each argument keeps its text exactly. A call given nothing, or given one argument
// whose type the checker reads as only a string, a string literal or a union of them, becomes `writeLine`, since the
// console prints a lone string byte for byte, formatting its `%s` only when values follow it. Anything else, a number,
// `any`, `unknown`, a union with a non-string, a spread or two arguments, becomes `writeValues`, which formats its
// values as the console does. `log`, `info` and `debug` go to `StandardOutput`, and `error` and `warn` to
// `StandardError`. Each writes to the stream in effect, which is the machine's own outside every run, so the code
// prints what it printed until a run hands in another stream.
//
// The fix writes the door's import when the file has none (namedImportEdit), joined with the replacement into one fix
// so a call never lands without its import, as nexus/correctness-require-clock writes its own. It offers no fix
// where the door's name already means something else at the call, where a comment sits inside the callee, in a
// script, and in the door's own module. Each is counted under a note that says why.
//
// # Which programs
//
// Only one whose nexus has both doors: its `paths` map `@nexus/source/system/standard-streams/StandardOutput` to a file
// in the program that exports `StandardOutput`, and `.../StandardError` to one that exports `StandardError`, each a
// value whose type has `writeLine` and `writeValues`, read through the checker by name, so a project on an older nexus
// is never told to call what its nexus doesn't have. Those files, each by its path and its text, are the rule's
// program fingerprint.
//
// # Which files
//
// Every file, tests among them, since a test that writes to the machine's console is the line the suite's own output
// can't hold. nexus's own source is judged too, except where it reaches the real world on purpose: an adapter, a file
// whose stem ends in `Adapter` after the capability it adapts, StandardOutputConsoleAdapter among them, and its
// `source/environment` folder, where the environments that hand every run the real streams are built. A `Native*`
// file is judged, since nexus names none of its adapters that way, and so is a file named `Adapter` alone.
var CorrectnessRequireStandardStreams = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-standard-streams",

	// A write is known by the symbol its receiver resolves to, which method it becomes by the type of its argument,
	// and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// Each module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// door is a read of that other file, so its text is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: standardStreamsDoorFingerprint,

	// nexus's adapters and environments are declined by their path.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if isDoorExemptFile(ruleContext.SourceFile) {
			return nil
		}
		judgment := &standardStreamsDoorJudgment{
			standardOutput: newDoorJudgment(
				ruleContext,
				ruleContext.Program,
				standardStreamsDoorOutputModule,
				standardStreamsDoorOutputName,
				standardStreamsDoorMembers,
			),
			standardError: newDoorJudgment(
				ruleContext,
				ruleContext.Program,
				standardStreamsDoorErrorModule,
				standardStreamsDoorErrorName,
				standardStreamsDoorMembers,
			),
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
		}
	},
}

// standardStreamsDoorFingerprint is the rule's program fingerprint: the path and text of each file either module's
// name maps to.
func standardStreamsDoorFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mappedModuleFilesContentFingerprint(
		program,
		[]string{standardStreamsDoorOutputModule, standardStreamsDoorErrorModule},
	)
}
