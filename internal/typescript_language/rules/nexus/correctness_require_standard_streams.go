package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// standardStreamsLogModule is the module nexus's log lives in, as every file imports it.
const standardStreamsLogModule = "@nexus/source/log/Log"

// standardStreamsLogName is the object the module exports as nexus's Log, and the name every fix calls through.
const standardStreamsLogName = "Log"

// The levels of the log, each the member a fix calls for one of the console's methods.
const (
	standardStreamsLogError       = "error"
	standardStreamsLogWarning     = "warning"
	standardStreamsLogInformation = "information"
	standardStreamsLogDebug       = "debug"
)

// standardStreamsGlobal is the global whose writes the rule reports.
const standardStreamsGlobal = "console"

// standardStreamsLevels are the console's methods the rule reports, each by the level of the log that writes it.
var standardStreamsLevels = map[string]string{
	"debug": standardStreamsLogDebug,
	"error": standardStreamsLogError,
	"info":  standardStreamsLogInformation,
	"log":   standardStreamsLogInformation,
	"warn":  standardStreamsLogWarning,
}

// standardStreamsReplacementTexts are the messages of a rewrite the rule suggests, since the log's call isn't shown to
// have the type of the console's.
var standardStreamsReplacementTexts = newReplacementTexts("nexus/correctness-require-standard-streams")

// standardStreamsLogMessages are the rule's message, a write the log takes at its level, by that level, the member it
// names, whose wording lives in `policy/messages/typescript/correctness-require-standard-streams.json`.
var standardStreamsLogMessages = func() map[string]capabilityMessage {
	messages := map[string]capabilityMessage{}
	for _, level := range standardStreamsLevels {
		messages[level] = newCapabilityMessage("nexus/correctness-require-standard-streams", "log", []string{level})
	}
	return messages
}()

// CorrectnessRequireStandardStreams reports code that writes to the machine's own console rather than the log its run
// was handed. nexus gives every reach into the world a capability, an object code calls in place of the platform, so a
// test or a simulated world can hand in a pretend one: `Log` from `@nexus/source/log/Log` writes a line at its level to
// the log the work was handed. A direct `console.warn` writes to the machine's whatever the run was handed, so the line
// escapes the test that meant to read it, and it reaches a reader with no level to keep it apart, where a level kept
// apart is how a Worker's tail reads an error as an error and a warning as a warning.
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
// log. It is a fix only where the log's call answers nothing, as the console's does, by the checker, and otherwise the
// same edit is a suggestion that names both types (reportReplacement).
//
// No write is sent to nexus's `StandardOutput` or `StandardError`. They are for a program that means to speak on its
// streams, its output a reader parses or its refusal on standard error, and a console call is a line of the log, so
// the rule neither asks whether a program has them nor writes their import.
//
// A `.cjs` or `.cts` file, CommonJS by its extension, gets no fix, under a note, since the import can't go there.
//
// The fix writes the log's import when the file has none (namedImportEdit), joined with the replacement into one fix
// so a call never lands without its import, as nexus/correctness-require-clock writes its own. It offers no fix where
// `Log` already means something else at the call, where a comment sits inside the callee, in a script, and in the
// log's own module. Each is counted under a note that says why.
//
// Nor does it offer one on a call whose line a disable directive covers for another rule that judges the console,
// `no-console` or `base/consistency-no-console` (StandardStreamsConsoleRules): a next-line directive on the line above
// the call, or a line directive on its own, in any spelling. Such a directive states that the call is meant to reach
// the console, as a logger's own capture path does, where the log would wrap what it is handed in its own envelope
// again. It speaks to that other rule, not this one, so the finding stays, under its note, and a directive naming
// this rule is what silences it.
//
// # Which programs
//
// Only one whose nexus has the log: its `paths` map `@nexus/source/log/Log` to a file in the program that exports
// `Log` as a value, read through the checker by name, whatever its members are. Where `Log` lacks the level a write
// goes to, the finding stays, names no member and has no fix, so no project is told to call what its nexus doesn't
// have. Those files, and everything they import, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests among them, since a test that writes to the machine's console is the line the suite's own output
// can't hold. nexus's own source is judged too, except where it reaches the real world on purpose: an adapter, a file
// exporting what fills one of nexus's adapter interfaces, LogNodeAdapter among them, and its `source/environment`
// folder, where the environments that hand every run the real streams are built. An adapter is told by what the file
// exports, read through the checker (adapter_interface.IsNexusAdapterFile), never by its name.
var CorrectnessRequireStandardStreams = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-standard-streams",

	// A write is known by the symbol its receiver resolves to, and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// capability is a read of that other file, so its import closure is the program fingerprint. Whether a write's type
	// holds `any` stops at the types the default library declares.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: standardStreamsCapabilityFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// nexus's environments are declined by their path, and its adapters by what they export.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if isAdapterOrEnvironmentFile(ruleContext, ruleContext.FilePathFromRoot()) {
			return nil
		}
		judgment := &standardStreamsCapabilityJudgment{
			log: newCapabilityJudgment(
				ruleContext,
				ruleContext.Program,
				standardStreamsLogModule,
				standardStreamsLogName,
			),
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
		}
	},
}

// standardStreamsCapabilityFingerprint is the rule's program fingerprint: each file the module's name maps to, and
// everything those files import.
func standardStreamsCapabilityFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{standardStreamsLogModule})
}
