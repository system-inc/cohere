package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// workingDirectoryCapabilityModule is the module nexus's process lives in, as every file imports it.
const workingDirectoryCapabilityModule = "@nexus/source/system/Process"

// workingDirectoryGlobal is the global whose working directory the rule reports a reach into.
const workingDirectoryGlobal = "process"

// workingDirectoryCapabilityName is the object the module exports as nexus's Process, and the name every fix calls
// through.
const workingDirectoryCapabilityName = "Process"

// workingDirectoryCapabilityDirectory is the member of nexus's Process that answers the working directory of the
// process in effect, and workingDirectoryCapabilityChangeDirectory the member that moves it.
const (
	workingDirectoryCapabilityDirectory       = "workingDirectory"
	workingDirectoryCapabilityChangeDirectory = "changeWorkingDirectory"
)

// workingDirectoryReach is one way code reaches the machine's working directory, as the rule reports it: its
// message, whose wording lives in `policy/messages/typescript/correctness-require-working-directory.json`, the text
// that replaces what the fix rewrites, and the member that text calls.
type workingDirectoryReach struct {
	message     capabilityMessage
	replacement string
	called      string
}

// workingDirectoryReplacementTexts are the messages of a rewrite the rule suggests, since the call it writes isn't
// shown to have the type of the call it replaces.
var workingDirectoryReplacementTexts = newReplacementTexts("nexus/correctness-require-working-directory")

// The reaches the rule reports. A read is rewritten whole; a change has its callee rewritten, so its arguments stay
// as written.
var (
	workingDirectoryRead = workingDirectoryReach{
		message: newCapabilityMessage("nexus/correctness-require-working-directory", "workingDirectory",
			[]string{workingDirectoryCapabilityDirectory}),
		replacement: workingDirectoryCapabilityName + "." + workingDirectoryCapabilityDirectory + "()",
		called:      workingDirectoryCapabilityDirectory,
	}
	workingDirectoryChange = workingDirectoryReach{
		message: newCapabilityMessage("nexus/correctness-require-working-directory", "changeWorkingDirectory",
			[]string{workingDirectoryCapabilityChangeDirectory}),
		replacement: workingDirectoryCapabilityName + "." + workingDirectoryCapabilityChangeDirectory,
		called:      workingDirectoryCapabilityChangeDirectory,
	}
)

// CorrectnessRequireWorkingDirectory reports code that reaches the machine's own working directory rather than the
// process its run was handed. nexus gives every reach into the world a capability, an object code calls in place of the
// platform, so a test or a simulated world can hand in a pretend one: `Process.workingDirectory()` from
// `@nexus/source/system/Process` answers the working directory of the process in effect, one a test case stands in a
// scratch directory of its own among them. A direct `process.cwd()` reads the machine's whatever the run was handed, so
// a relative path resolves against wherever the machine was started, and a direct `process.chdir` moves every test that
// shares the machine's process.
//
//	invalid: const root = process.cwd();                    fix: Process.workingDirectory()
//	invalid: process.chdir(directory);                      fix: Process.changeWorkingDirectory(directory)
//	valid:   const root = Process.workingDirectory();
//	valid:   const options = { cwd: Process.workingDirectory() };
//
// # What it reports
//
// A call of `process.cwd()` or `process.chdir(...)`, each written on the bare global or through `globalThis`,
// `globalThis.process.cwd()`. The receiver is known by the symbol the checker resolves its name to, which must be the
// global itself, the one the name resolves to with no scope around it, declared only in declaration files:
// `@types/node`'s. A local `const process`, a parameter named `process`, an import of Node's `process` module, or a
// method named `cwd` on any other object resolves to something else and is never reported. A string that holds a
// child program's source, `'process.stdout.write(process.cwd())'`, is a string, not a call, so it is never read.
//
// # The fix
//
// `process.cwd()` becomes `Process.workingDirectory()`, and `process.chdir` becomes `Process.changeWorkingDirectory`,
// its callee alone rewritten so the directory it is given, and anything written among its arguments, stays as written.
// Each reaches the process in effect, which is the machine's own outside every run, so the code does what it did until
// a run hands in another process. Each is a fix only where the checker proves the call's type stays, and otherwise the
// same edit is a suggestion that names both types (reportReplacement).
//
// The fix writes the import of `Process` when the file has none (namedImportEdit), joined with the replacement into one
// fix so a call never lands without its import, as nexus/correctness-require-clock writes its own. It offers no fix
// where `Process` already means something else at the call, where a comment sits inside what the fix rewrites, in a
// script, in a `.cjs` or `.cts` file, CommonJS by its extension, where the import can't go, and in the process's own
// module. Each is counted under a note that says why.
//
// # Which programs
//
// Only one whose nexus has the capability: its `paths` map `@nexus/source/system/Process` to a file in the program that
// exports `Process` as a value, read through the checker by name, whatever its members are. A project whose Process
// exports plain functions alone has no capability to be told of. Where `Process` lacks the member a fix calls, the
// finding stays, names no member and has no fix, so no project is told to call what its nexus doesn't have. Those
// files, and everything they import, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests among them, since a test that reads the machine's working directory is the test a scratch
// directory of its own can't reach. nexus's own source is judged too, except where it reaches the real world on
// purpose: an adapter, a file exporting what fills one of nexus's adapter interfaces, ProcessNativeAdapter among them,
// and its `source/environment` folder, where the environments that hand every run the real process are built. An
// adapter is told by what the file exports, read through the checker (adapter_interface.IsNexusAdapterFile), never by
// its name.
//
// Nor is a file Next loads its configuration through judged: next.config at the project root and every file it loads
// by a relative specifier, transitively (isInNextConfigurationClosure). Next loads it in Node before the program's path
// aliases resolve (Next issue 74140) and before any environment is entered, so nexus's Process can't be reached there,
// and the machine's own process is the one it runs in. The closure is read from the program, so its members' paths
// join the program fingerprint.
//
// Nor is a file of nexus's own that Node loads before the loader that resolves aliases (isNexusFileBeforeLoader), as
// the runtime that installs that loader is: nexus's Process is reached through an alias, so it can't be imported there.
var CorrectnessRequireWorkingDirectory = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-working-directory",

	// A reach is known by the symbol its receiver resolves to, and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// capability is a read of that other file, so its import closure is the program fingerprint. Whether the file is
	// one next.config loads is where next.config's imports resolve, this file's own when it is next.config. Whether a
	// call's type holds `any` stops at the types the default library declares.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: workingDirectoryCapabilityFingerprint,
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
		judgment := &workingDirectoryCapabilityJudgment{
			capability: newCapabilityJudgment(
				ruleContext,
				ruleContext.Program,
				workingDirectoryCapabilityModule,
				workingDirectoryCapabilityName,
			),
			isLoadedBeforeNexus: func() bool {
				return isInNextConfigurationClosure(ruleContext.Program, ruleContext.SourceFile) ||
					isNexusFileBeforeLoader(ruleContext.Program, ruleContext.SourceFile)
			},
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
		}
	},
}

// workingDirectoryCapabilityFingerprint is the rule's program fingerprint: each file the module's name maps to, and
// everything those files import, and the path of each file next.config loads.
func workingDirectoryCapabilityFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return nextConfigurationClosureFingerprint(
		program,
		mapped_module.FilesContentFingerprint(program, []string{workingDirectoryCapabilityModule}),
	)
}
