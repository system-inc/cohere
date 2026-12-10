package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// standardStreamsDoorLogModule is the module nexus's log lives in, as every file imports it.
const standardStreamsDoorLogModule = "@nexus/source/log/Log"

// standardStreamsDoorLogName is the object the module exports the log's door as, and the name every fix calls through.
const standardStreamsDoorLogName = "Log"

// The levels of the log, each the member a fix calls for one of the console's methods. A program is judged only when
// the door has all four, so a project whose Log lacks one is never told to call it.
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

// standardStreamsDoorLevels are the console's methods the rule reports, each by the level of the log that writes it.
var standardStreamsDoorLevels = map[string]string{
	"debug": standardStreamsDoorLogDebug,
	"error": standardStreamsDoorLogError,
	"info":  standardStreamsDoorLogInformation,
	"log":   standardStreamsDoorLogInformation,
	"warn":  standardStreamsDoorLogWarning,
}

// standardStreamsDoorLogText is the rule's message, a write the log takes at its level, whose wording lives in
// `policy/messages/correctness-require-standard-streams.json`.
var standardStreamsDoorLogText = policy.MessageOf("nexus/correctness-require-standard-streams", "log")

// CorrectnessRequireStandardStreams reports code that writes to the machine's own console rather than the log its run
// was handed. nexus gives every reach into the world a door, so a test or a simulated world can hand in a pretend one:
// `Log` from `@nexus/source/log/Log` writes a line at its level to the log the work was handed. A direct
// `console.warn` writes to the machine's whatever the run was handed, so the line escapes the test that meant to read
// it, and it reaches a reader with no level to keep it apart, where a level kept apart is how a Worker's tail reads an
// error as an error and a warning as a warning.
//
//	invalid: console.log(`Wrote ${count} files`);           fix: Log.information(`Wrote ${count} files`)
//	invalid: console.info('ready');                         fix: Log.information('ready')
//	invalid: console.debug(state);                          fix: Log.debug(state)
//	invalid: console.warn('slow:', count);                  fix: Log.warning('slow:', count)
//	invalid: console.error(caught);                         fix: Log.error(caught)
//	valid:   console.table(rows);
//	valid:   Log.information(summary);
//
// # What it reports
//
// A call of `console.log`, `console.info`, `console.debug`, `console.warn` or `console.error`, each written on the
// bare global or through `globalThis`, `globalThis.console.log(...)`. The receiver is known by the symbol the checker
// resolves its name to, which must be the global itself, the one the name resolves to with no scope around it,
// declared only in declaration files: the standard library's, the DOM's or `@types/node`'s. A local `const console`,
// a parameter or an import named `console`, or a method named `log` on any other object resolves to something else
// and is never reported. A method passed along uncalled, `.catch(console.error)`, is no call and is never read.
//
// Every other method of the console, `table`, `dir`, `time`, `group`, `trace`, `assert`, `count` and the rest, is
// left alone: the log has no counterpart for it yet, so there is nowhere to send it.
//
// # The fix
//
// Every method goes to `Log` at its level: `console.log` and `console.info` become `Log.information`, `console.debug`
// `Log.debug`, `console.warn` `Log.warning` and `console.error` `Log.error`. The callee alone is rewritten, so each
// argument keeps its text exactly: the log takes any values as the console does, and nexus's LogNodeAdapter routes
// each level to the stream the console writes it to, so the code prints what it printed until a run hands in another
// log.
//
// No write is sent to nexus's `StandardOutput` or `StandardError`. They are for a program that means to speak on its
// streams, its output a reader parses or its refusal on standard error, and a console call is a line of the log, so
// the rule neither asks whether a program has them nor writes their import.
//
// The fix writes the log's import when the file has none (namedImportEdit), joined with the replacement into one fix
// so a call never lands without its import, as nexus/correctness-require-clock writes its own. It offers no fix where
// `Log` already means something else at the call, where a comment sits inside the callee, in a script, and in the
// log's own module. Each is counted under a note that says why.
//
// # Which programs
//
// Only one whose nexus has the log: its `paths` map `@nexus/source/log/Log` to a file in the program that exports
// `Log`, a value whose type has `error`, `warning`, `information` and `debug`, read through the checker by name, so a
// project on an older nexus is never told to call what its nexus doesn't have. Those files, each by its path and its
// text, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests among them, since a test that writes to the machine's console is the line the suite's own output
// can't hold. nexus's own source is judged too, except where it reaches the real world on purpose: an adapter, a file
// whose stem ends in `Adapter` after the capability it adapts, LogNodeAdapter among them, and its `source/environment`
// folder, where the environments that hand every run the real streams are built. A `Native*` file is judged, since
// nexus names none of its adapters that way, and so is a file named `Adapter` alone.
var CorrectnessRequireStandardStreams = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-standard-streams",

	// A write is known by the symbol its receiver resolves to, and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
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

// standardStreamsDoorFingerprint is the rule's program fingerprint: the path and text of each file the module's name
// maps to.
func standardStreamsDoorFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mappedModuleFilesContentFingerprint(program, []string{standardStreamsDoorLogModule})
}
