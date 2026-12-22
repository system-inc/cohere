package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// processEndCapabilityModule is the module nexus's process lives in, as every file imports it.
const processEndCapabilityModule = "@nexus/source/system/Process"

// processEndCapabilityName is the object the module exports as nexus's Process, which the message names.
const processEndCapabilityName = "Process"

// processEndGlobal is the global whose exit the rule reports, and processEndExit the member that ends it.
const (
	processEndGlobal = "process"
	processEndExit   = "exit"
)

// processEndCapabilityMembers are the members a program's Process must have to be judged: the two ways to end the
// process that the message names, so a project on an older nexus is never told to call what its nexus doesn't have.
var processEndCapabilityMembers = []string{"end", "exitWithError"}

// processEndExitId is the rule's one message, and processEndExitText its wording, which lives in
// `policy/messages/typescript/correctness-require-process-end.json`.
const processEndExitId = "exit"

var processEndExitText = policy.MessageOf("nexus/correctness-require-process-end", processEndExitId)

// CorrectnessRequireProcessEnd reports code that ends the machine's process itself rather than ending through the
// process its run was handed. nexus gives every reach into the world a capability, an object code calls in place of the
// platform, so a test or a simulated world can hand in a pretend one: `Process.end(exitCode)` from
// `@nexus/source/system/Process` stops the children the process holds, flushes standard output and standard error,
// and then exits through the process in effect, and `Process.exitWithError(message)` refuses with a message and ends
// the same way. A direct `process.exit()` ends the machine's process at once: Node writes to a pipe asynchronously,
// so what was written and not yet delivered is cut off with exit status 0, the children are left running, and a test
// that runs this work ends the test runner with it.
//
//	invalid: process.exit(1);                               no fix
//	invalid: globalThis.process.exit(0);                    no fix
//	valid:   await Process.end(1);
//	valid:   Process.exitWithError('no order given');
//	valid:   process.exitCode = 1;
//
// # What it reports
//
// A call of `process.exit`, with any exit code or none, written on the bare global or through `globalThis`,
// `globalThis.process.exit(0)`. The receiver is known by the symbol the checker resolves its name to, which must be the
// global itself, the one the name resolves to with no scope around it, declared only in declaration files:
// `@types/node`'s. A local `const process`, a parameter named `process`, an import of Node's `process` module, or a
// method named `exit` on any other object resolves to something else and is never reported. A string that holds a
// child program's source, `'process.exit(3)'`, is a string, not a call, so it is never read, and neither is
// `process.exit` read without a call, nor an assignment to `process.exitCode`, which ends nothing.
//
// # No fix
//
// `Process.end` answers a promise that settles once the process has ended, so moving an exit onto it makes its caller
// wait on it, and what the caller does next, whether it returns, awaits, or refuses through `Process.exitWithError`
// instead, is a judgment per site. A raw exit that must stay, a signal handler that ends at once, carries a reasoned
// disable.
//
// # Which programs
//
// Only one whose nexus has the capability: its `paths` map `@nexus/source/system/Process` to a file in the program that
// exports `Process`, a value whose type has `end` and `exitWithError`, read through the checker by name, so a project
// on an older nexus, one whose Process exports plain functions alone, is never told to call what its nexus doesn't
// have. Those files, and everything they import, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests among them, since a test that ends the machine's process ends the runner it shares. nexus's own
// source is judged too, except where it ends the real process on purpose: an adapter, a file exporting what fills one
// of nexus's adapter interfaces, ProcessNativeAdapter among them, whose `exit` is the one raw exit every ending
// reaches; its `source/environment` folder, where the environments that hand every run the real process are built;
// and Process's own module, which defines the ending. An adapter is told by what the file exports, read through the
// checker (adapter_interface.IsNexusAdapterFile), never by its name.
var CorrectnessRequireProcessEnd = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-process-end",

	// An exit is known by the symbol its receiver resolves to.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// capability is a read of that other file, so its import closure is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: processEndCapabilityFingerprint,

	// nexus's environments and Process's own module are declined by their path, and its adapters by what they
	// export.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if isAdapterOrEnvironmentFile(ruleContext, ruleContext.FilePathFromRoot()) {
			return nil
		}
		capability := newCapabilityJudgment(
			ruleContext,
			ruleContext.Program,
			processEndCapabilityModule,
			processEndCapabilityName,
			processEndCapabilityMembers,
		)
		if mapped_module.IsFile(
			capability.modulePaths,
			capability.caseSensitive,
			ruleContext.SourceFile.FileName().AsString(),
		) {
			// Process's own module defines the ending, which reaches the raw exit through the process in effect.
			return nil
		}
		judgment := &processEndCapabilityJudgment{capability: capability}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
		}
	},
}

// processEndCapabilityFingerprint is the rule's program fingerprint: each file the module's name maps to, and
// everything those files import.
func processEndCapabilityFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{processEndCapabilityModule})
}
