package nexus

import (
	"crypto/sha256"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// clockDoorModule is the module nexus's clock lives in, as every file imports it.
const clockDoorModule = "@nexus/source/time/Clock"

// clockDoorClock is the name the module exports the clock in effect under, and clockDoorDate the name of the time now
// on it as a Date. A program is judged only when its module exports both, since every fix calls one of them.
const (
	clockDoorClock = "currentClock"
	clockDoorDate  = "currentDate"
)

// clockDoorEnvironmentFolder is the folder of nexus's source where the environments are built, which hand the real
// clock to every run, so it reads the machine's clock on purpose.
const clockDoorEnvironmentFolder = "/libraries/nexus/source/environment/"

// clockDoorNativePrefix opens the name of a nexus file that reaches the real world on purpose, NativeClock.ts,
// NativeProcess.ts, the way nexus names the one file behind each door.
const clockDoorNativePrefix = "Native"

// clockDoorRead is one way code reads the machine's clock, as the rule reports it: its message, the call that
// replaces it, empty where there is none, and the name that call needs from the module.
type clockDoorRead struct {
	id          string
	replacement string
	importName  string
}

// The reads the rule reports, each by its message.
var (
	clockDoorDateNow = clockDoorRead{
		id:          "dateNow",
		replacement: clockDoorClock + "().nowInMilliseconds()",
		importName:  clockDoorClock,
	}
	clockDoorNewDate = clockDoorRead{
		id:          "newDate",
		replacement: clockDoorDate + "()",
		importName:  clockDoorDate,
	}
	clockDoorPerformanceNow = clockDoorRead{
		id:          "performanceNow",
		replacement: clockDoorClock + "().elapsedInMilliseconds()",
		importName:  clockDoorClock,
	}
	clockDoorTimeout  = clockDoorRead{id: "timeout"}
	clockDoorInterval = clockDoorRead{id: "interval"}
)

// clockDoorTexts are the rule's messages by id, whose wording lives in
// `policy/messages/correctness-require-clock-door.json`.
var clockDoorTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	reads := []clockDoorRead{
		clockDoorDateNow,
		clockDoorNewDate,
		clockDoorPerformanceNow,
		clockDoorTimeout,
		clockDoorInterval,
	}
	for _, read := range reads {
		texts[read.id] = policy.MessageOf("nexus/correctness-require-clock-door", read.id)
	}
	return texts
}()

// CorrectnessRequireClockDoor reports code that reads the machine's clock itself rather than the clock its run was
// handed. nexus gives every reach into the world a door, so a test or a simulated world can hand in a pretend one:
// `currentClock()` from `@nexus/source/time/Clock` answers the clock runWithClock handed the work, a test's manual
// clock among them. A direct `Date.now()` reads the real clock whatever the run was handed, so a test that moves its
// clock never moves that code, and a green test can hide the back door.
//
//	invalid: const startedAt = Date.now();                  fix: currentClock().nowInMilliseconds()
//	invalid: const today = new Date();                      fix: currentDate()
//	invalid: const begun = performance.now();               fix: currentClock().elapsedInMilliseconds()
//	invalid: setTimeout(retry, 1000);                       no fix
//	invalid: setInterval(poll, 1000);                       no fix
//	valid:   const startedAt = currentClock().nowInMilliseconds();
//	valid:   const expiry = new Date(expiresAtInMilliseconds);
//
// # What it reports
//
// `Date.now()`, `new Date()` with no argument, `performance.now()`, and a call of `setTimeout` or `setInterval`, each
// written bare or through `globalThis`, `globalThis.Date.now()`. Each is known by the symbol the checker resolves its
// name to, which must be the global itself, the one the name resolves to with no scope around it, declared only in
// declaration files: the standard library's, the DOM's or `@types/node`'s. A local `const Date`, a parameter named
// `performance`, an import of `performance` from a module, or a class's own `now` method resolves to something else
// and is never reported. `new Date(value)` with any argument converts a value and reads no clock, so it is never
// reported either.
//
// # The fix
//
// `Date.now()` becomes `currentClock().nowInMilliseconds()`, `performance.now()` becomes
// `currentClock().elapsedInMilliseconds()`, the clock's time that never moves backward as performance.now's doesn't,
// and `new Date()` becomes `currentDate()`. Each is the same reading on the clock in effect, which is the machine's
// own outside every run, so the code does what it did until a run hands in another clock.
//
// The fix writes the name's import when the file has none (namedImportEdit), joined with the replacement into one
// fix so a call never lands without its import. A run lands the first read of a file that needs the import, and
// every read whose name is imported already: the rule needs the type checker, so it proposes on a run's first pass
// only, and a file settles on the next run, or the one after when it reads the time both ways.
//
// It offers no fix where the name already means something else at the call, a local `currentClock`; where a comment
// sits inside the read; in a script, which an import would make a module; and in the clock's own module, where the
// door is defined, so a read rewritten to call it could call itself. Each is counted under a note that says why.
//
// A timer has no fix. The clock runs work once with `currentClock().schedule(work, delayInMilliseconds)`, on
// `currentClockForWait(holdsProcess)` for a wait that shouldn't hold the process open, and every interval with
// `scheduleRepeating(work, intervalInMilliseconds)`. Each answers a timer to `cancel` where `setTimeout` answers one
// for `clearTimeout`, so the code that stops the wait changes with it, and whether the wait holds the process open,
// which `setTimeout` does, is the caller's judgment.
//
// # Which programs
//
// Only one whose nexus has the door: its `paths` map `@nexus/source/time/Clock` to a file in the program that exports
// both `currentClock` and `currentDate`, read through the checker by name, so a project on an older nexus is never
// told to call what its nexus doesn't have. Those files, each by its path and its text, are the rule's program
// fingerprint.
//
// # Which files
//
// Every file, tests and `tests` folders among them, since a test that reads the real clock is the test a pretend one
// can't reach. nexus's own source is judged too, except where it reaches the real world on purpose: a file whose name
// opens with `Native`, and its `source/environment` folder, where the environments that hand every run the real
// clock are built.
var CorrectnessRequireClockDoor = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-clock-door",

	// A read is known by the symbol its name resolves to, and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// door is a read of that other file, so its text is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: clockDoorFingerprint,

	// nexus's native files and environments are declined by their path.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if isClockDoorExemptFile(ruleContext.SourceFile) {
			return nil
		}
		modulePaths := mappedModulePaths(
			ruleContext.Program.Options(),
			ruleContext.Program.GetCurrentDirectory(),
			clockDoorModule,
		)
		judgment := &clockDoorJudgment{
			ruleContext:   ruleContext,
			modulePaths:   modulePaths,
			moduleFiles:   mappedModuleFiles(ruleContext.Program, modulePaths),
			caseSensitive: ruleContext.Program.UseCaseSensitiveFileNames(),
			globals:       map[string]*ast.Symbol{},
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
			ast.KindNewExpression:  judgment.checkNew,
		}
	},
}

// clockDoorFingerprint is the rule's program fingerprint: the path and text of each file the module's name maps to.
func clockDoorFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mappedModuleFilesContentFingerprint(program, []string{clockDoorModule})
}

// isClockDoorExemptFile says whether a file is one of nexus's that reaches the real world on purpose: a native file,
// or one in its environment folder.
func isClockDoorExemptFile(sourceFile *ast.SourceFile) bool {
	if !isNexusSourceFile(sourceFile) {
		return false
	}
	fileName := imports.NormalizedFileName(sourceFile)
	if strings.Contains(fileName, clockDoorEnvironmentFolder) {
		return true
	}
	baseName := path.Base(fileName)
	if len(baseName) <= len(clockDoorNativePrefix) || baseName[:len(clockDoorNativePrefix)] != clockDoorNativePrefix {
		return false
	}
	next, _ := utf8.DecodeRuneInString(baseName[len(clockDoorNativePrefix):])
	return unicode.IsUpper(next)
}
