package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// standardStreamsDoorOutputModule is the module nexus's standard output lives in, and standardStreamsDoorLogModule the
// module its log lives in, as every file imports them.
const (
	standardStreamsDoorOutputModule = "@nexus/source/system/standard-streams/StandardOutput"
	standardStreamsDoorLogModule    = "@nexus/source/log/Log"
)

// standardStreamsDoorOutputName and standardStreamsDoorLogName are the doors each module exports, and the names a fix
// calls through.
const (
	standardStreamsDoorOutputName = "StandardOutput"
	standardStreamsDoorLogName    = "Log"
)

// standardStreamsDoorWriteLine and standardStreamsDoorWriteValues are the methods of the standard output a fix calls.
// The output half is judged only when the door has both, since every fix calls one of them.
const (
	standardStreamsDoorWriteLine   = "writeLine"
	standardStreamsDoorWriteValues = "writeValues"
)

// standardStreamsDoorOutputMembers are the members the standard output must have, every method a fix calls.
var standardStreamsDoorOutputMembers = []string{standardStreamsDoorWriteLine, standardStreamsDoorWriteValues}

// The levels of the log, each the member a fix calls for one of the console's levelled methods. The log half is judged
// only when the door has all four, so a project whose Log lacks one is never told to call it.
const (
	standardStreamsDoorLogError       = "error"
	standardStreamsDoorLogWarning     = "warning"
	standardStreamsDoorLogInformation = "information"
	standardStreamsDoorLogDebug       = "debug"
)

// standardStreamsDoorLogMembers are the members the log must have, every level a fix calls.
var standardStreamsDoorLogMembers = []string{
	standardStreamsDoorLogError,
	standardStreamsDoorLogWarning,
	standardStreamsDoorLogInformation,
	standardStreamsDoorLogDebug,
}

// standardStreamsDoorGlobal is the global whose writes the rule reports.
const standardStreamsDoorGlobal = "console"

// standardStreamsDoorOutputMethod is the console's method the rule sends to the standard output.
const standardStreamsDoorOutputMethod = "log"

// standardStreamsDoorLevels are the console's methods the rule sends to the log, each by the level that writes it.
var standardStreamsDoorLevels = map[string]string{
	"debug": standardStreamsDoorLogDebug,
	"error": standardStreamsDoorLogError,
	"info":  standardStreamsDoorLogInformation,
	"warn":  standardStreamsDoorLogWarning,
}

// standardStreamsDoorOutputText is the message for a write the standard output takes, and standardStreamsDoorLogText
// the one for a write the log takes at its level, whose wording lives in
// `policy/messages/correctness-require-standard-streams.json`.
var (
	standardStreamsDoorOutputText = policy.MessageOf("nexus/correctness-require-standard-streams", "standardOutput")
	standardStreamsDoorLogText    = policy.MessageOf("nexus/correctness-require-standard-streams", "log")
)

// CorrectnessRequireStandardStreams reports code that writes to the machine's own console rather than the standard
// output or the log its run was handed. nexus gives every reach into the world a door, so a test or a simulated world
// can hand in a pretend one: `StandardOutput` from `@nexus/source/system/standard-streams/StandardOutput` writes to
// the stream runWithStandardOutput handed the work, a test that holds what its work printed among them, and `Log` from
// `@nexus/source/log/Log` writes a line at its level. A direct `console.log` writes to the machine's whatever the run
// was handed, so the line escapes the test that meant to read it and lands in the terminal of whoever ran the suite,
// and a direct `console.warn` is a line with no level a reader can keep apart, where a level kept apart is how a
// Worker's tail reads an error as an error and a warning as a warning.
//
//	invalid: console.log();                                 fix: StandardOutput.writeLine()
//	invalid: console.log(`Wrote ${count} files`);           fix: StandardOutput.writeLine(`Wrote ${count} files`)
//	invalid: console.log('Total:', total);                  fix: StandardOutput.writeValues('Total:', total)
//	invalid: console.error(caught);                         fix: Log.error(caught)
//	invalid: console.warn('slow:', count);                  fix: Log.warning('slow:', count)
//	invalid: console.info('ready');                         fix: Log.information('ready')
//	invalid: console.debug(state);                          fix: Log.debug(state)
//	valid:   console.table(rows);
//	valid:   StandardOutput.writeLine(summary);
//
// # What it reports
//
// A call of `console.log`, and of `console.error`, `console.warn`, `console.info` or `console.debug`, each written on
// the bare global or through `globalThis`, `globalThis.console.log(...)`. The receiver is known by the symbol the
// checker resolves its name to, which must be the global itself, the one the name resolves to with no scope around it,
// declared only in declaration files: the standard library's, the DOM's or `@types/node`'s. A local `const console`,
// a parameter or an import named `console`, or a method named `log` on any other object resolves to something else
// and is never reported. A method passed along uncalled, `.catch(console.error)`, is no call and is never read.
//
// Every other method of the console, `table`, `dir`, `time`, `group`, `trace`, `assert`, `count` and the rest, is
// left alone: neither door has a counterpart for it yet, so there is nowhere to send it.
//
// # The fix
//
// The callee alone is rewritten, so each argument keeps its text exactly.
//
// `console.log` goes to `StandardOutput`. A call given nothing, or given one argument whose type the checker reads as
// only a string, a string literal or a union of them, becomes `writeLine`, since the console prints a lone string byte
// for byte, formatting its `%s` only when values follow it. Anything else, a number, `any`, `unknown`, a union with a
// non-string, a spread or two arguments, becomes `writeValues`, which formats its values as the console does. Each
// writes to the stream in effect, which is the machine's own outside every run, so the code prints what it printed
// until a run hands in another stream.
//
// The four levelled methods go to `Log` at their level: `console.error` becomes `Log.error`, `console.warn`
// `Log.warning`, `console.info` `Log.information` and `console.debug` `Log.debug`, each taking any values as the
// console does. Nothing goes to nexus's `StandardError` any longer, so the rule neither asks whether a program has it
// nor writes its import.
//
// The fix writes the door's import when the file has none (namedImportEdit), joined with the replacement into one fix
// so a call never lands without its import, as nexus/correctness-require-clock writes its own. It offers no fix where
// the door's name already means something else at the call, where a comment sits inside the callee, in a script, and
// in the door's own module. Each is counted under a note that says why.
//
// # Which programs
//
// Each half is judged on its own door, so a project that has one door and not yet the other is told only to call
// what its nexus has. `console.log` is judged where the program's `paths` map
// `@nexus/source/system/standard-streams/StandardOutput` to a file in the program that exports `StandardOutput`, a
// value whose type has `writeLine` and `writeValues`. The four levels are judged where its `paths` map
// `@nexus/source/log/Log` to a file that exports `Log`, a value whose type has `error`, `warning`, `information` and
// `debug`. Each is read through the checker by name, and the files both modules map to, each by its path and its
// text, are the rule's program fingerprint.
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
				standardStreamsDoorOutputMembers,
			),
			log: newDoorJudgment(
				ruleContext,
				ruleContext.Program,
				standardStreamsDoorLogModule,
				standardStreamsDoorLogName,
				standardStreamsDoorLogMembers,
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
		[]string{standardStreamsDoorOutputModule, standardStreamsDoorLogModule},
	)
}
