package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// workingDirectoryDoorModule is the module nexus's process lives in, as every file imports it.
const workingDirectoryDoorModule = "@nexus/source/system/Process"

// workingDirectoryDoorGlobal is the global whose working directory the rule reports a reach into.
const workingDirectoryDoorGlobal = "process"

// workingDirectoryDoorDirectory is the name the module exports the working directory of the process in effect under,
// and workingDirectoryDoorChangeDirectory the name that moves it. A program is judged only when its module exports
// both, since every fix calls one of them.
const (
	workingDirectoryDoorDirectory       = "processWorkingDirectory"
	workingDirectoryDoorChangeDirectory = "changeProcessWorkingDirectory"
)

// workingDirectoryDoorReach is one way code reaches the machine's working directory, as the rule reports it: its
// message, the text that replaces what the fix rewrites, and the name that text needs from the module.
type workingDirectoryDoorReach struct {
	id          string
	replacement string
	importName  string
}

// The reaches the rule reports, each by its message. A read is rewritten whole; a change has its callee rewritten,
// so its arguments stay as written.
var (
	workingDirectoryDoorRead = workingDirectoryDoorReach{
		id:          "workingDirectory",
		replacement: workingDirectoryDoorDirectory + "()",
		importName:  workingDirectoryDoorDirectory,
	}
	workingDirectoryDoorChange = workingDirectoryDoorReach{
		id:          "changeWorkingDirectory",
		replacement: workingDirectoryDoorChangeDirectory,
		importName:  workingDirectoryDoorChangeDirectory,
	}
)

// workingDirectoryDoorTexts are the rule's messages by id, whose wording lives in
// `policy/messages/correctness-require-working-directory-door.json`.
var workingDirectoryDoorTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, reach := range []workingDirectoryDoorReach{workingDirectoryDoorRead, workingDirectoryDoorChange} {
		texts[reach.id] = policy.MessageOf("nexus/correctness-require-working-directory-door", reach.id)
	}
	return texts
}()

// CorrectnessRequireWorkingDirectoryDoor reports code that reaches the machine's own working directory rather than
// the process its run was handed. nexus gives every reach into the world a door, so a test or a simulated world can
// hand in a pretend one: `processWorkingDirectory()` from `@nexus/source/system/Process` answers the working directory
// of the process in effect, one a test case stands in a scratch directory of its own among them. A direct
// `process.cwd()` reads the machine's whatever the run was handed, so a relative path resolves against wherever the
// machine was started, and a direct `process.chdir` moves every test that shares the machine's process.
//
//	invalid: const root = process.cwd();                    fix: processWorkingDirectory()
//	invalid: process.chdir(directory);                      fix: changeProcessWorkingDirectory(directory)
//	valid:   const root = processWorkingDirectory();
//	valid:   const options = { cwd: processWorkingDirectory() };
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
// `process.cwd()` becomes `processWorkingDirectory()`, and `process.chdir` becomes `changeProcessWorkingDirectory`,
// its callee alone rewritten so the directory it is given, and anything written among its arguments, stays as written.
// Each reaches the process in effect, which is the machine's own outside every run, so the code does what it did until
// a run hands in another process.
//
// The fix writes the name's import when the file has none (namedImportEdit), joined with the replacement into one fix
// so a call never lands without its import, as nexus/correctness-require-clock-door writes its own. It offers no fix
// where the name already means something else at the call, where a comment sits inside what the fix rewrites, in a
// script, and in the process's own module. Each is counted under a note that says why.
//
// # Which programs
//
// Only one whose nexus has the door: its `paths` map `@nexus/source/system/Process` to a file in the program that
// exports both `processWorkingDirectory` and `changeProcessWorkingDirectory`, read through the checker by name, so a
// project on an older nexus is never told to call what its nexus doesn't have. Those files, each by its path and its
// text, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests among them, since a test that reads the machine's working directory is the test a scratch
// directory of its own can't reach. nexus's own source is judged too, except where it reaches the real world on
// purpose: a file whose name opens with `Native`, NativeProcess among them, and its `source/environment` folder, where
// the environments that hand every run the real process are built.
var CorrectnessRequireWorkingDirectoryDoor = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-working-directory-door",

	// A reach is known by the symbol its receiver resolves to, and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// door is a read of that other file, so its text is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: workingDirectoryDoorFingerprint,

	// nexus's native files and environments are declined by their path.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if isDoorExemptFile(ruleContext.SourceFile) {
			return nil
		}
		judgment := &workingDirectoryDoorJudgment{
			door: newDoorJudgment(
				ruleContext,
				ruleContext.Program,
				workingDirectoryDoorModule,
				[]string{workingDirectoryDoorDirectory, workingDirectoryDoorChangeDirectory},
			),
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
		}
	},
}

// workingDirectoryDoorFingerprint is the rule's program fingerprint: the path and text of each file the module's
// name maps to.
func workingDirectoryDoorFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mappedModuleFilesContentFingerprint(program, []string{workingDirectoryDoorModule})
}
