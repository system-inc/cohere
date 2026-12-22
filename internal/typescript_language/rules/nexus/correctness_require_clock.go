package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// clockCapabilityModule is the module nexus's clock lives in, as every file imports it.
const clockCapabilityModule = "@nexus/source/time/Clock"

// clockCapabilityName is the object the module exports as nexus's Clock, and the name every fix calls through.
const clockCapabilityName = "Clock"

// The members of nexus's Clock the rule's fixes and messages name: the time now in milliseconds, the time elapsed, the
// time now as a Date, and the two ways to run work later.
const (
	clockCapabilityNowInMilliseconds     = "nowInMilliseconds"
	clockCapabilityElapsedInMilliseconds = "elapsedInMilliseconds"
	clockCapabilityNowAsDate             = "nowAsDate"
	clockCapabilitySchedule              = "schedule"
	clockCapabilityScheduleRepeating     = "scheduleRepeating"
)

// clockCapabilityMembers are the members a program's Clock must have to be judged: every one a fix calls or a message
// names, so a project on an older nexus is never told to call what its nexus doesn't have.
var clockCapabilityMembers = []string{
	clockCapabilityNowInMilliseconds,
	clockCapabilityElapsedInMilliseconds,
	clockCapabilityNowAsDate,
	clockCapabilitySchedule,
	clockCapabilityScheduleRepeating,
}

// clockRead is one way code reads the machine's clock, as the rule reports it: its message, and the call that
// replaces it, empty where there is none.
type clockRead struct {
	id          string
	replacement string
}

// The reads the rule reports, each by its message.
var (
	clockDateNow = clockRead{
		id:          "dateNow",
		replacement: clockCapabilityName + "." + clockCapabilityNowInMilliseconds + "()",
	}
	clockNewDate = clockRead{
		id:          "newDate",
		replacement: clockCapabilityName + "." + clockCapabilityNowAsDate + "()",
	}
	clockPerformanceNow = clockRead{
		id:          "performanceNow",
		replacement: clockCapabilityName + "." + clockCapabilityElapsedInMilliseconds + "()",
	}
	clockTimeout  = clockRead{id: "timeout"}
	clockInterval = clockRead{id: "interval"}
)

// clockTexts are the rule's messages by id, whose wording lives in
// `policy/messages/typescript/correctness-require-clock.json`.
var clockTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	reads := []clockRead{
		clockDateNow,
		clockNewDate,
		clockPerformanceNow,
		clockTimeout,
		clockInterval,
	}
	for _, read := range reads {
		texts[read.id] = policy.MessageOf("nexus/correctness-require-clock", read.id)
	}
	return texts
}()

// CorrectnessRequireClock reports code that reads the machine's clock itself rather than the clock its run was handed.
// nexus gives every reach into the world a capability, an object code calls in place of the platform, so a test or a
// simulated world can hand in a pretend one: `Clock` from `@nexus/source/time/Clock` answers the clock runWithClock
// handed the work, a test's manual clock among them. A direct `Date.now()` reads the real clock whatever the run was
// handed, so a test that moves its clock never moves that code, and a green test can hide the platform call.
//
//	invalid: const startedAt = Date.now();                  fix: Clock.nowInMilliseconds()
//	invalid: const today = new Date();                      fix: Clock.nowAsDate()
//	invalid: const begun = performance.now();               fix: Clock.elapsedInMilliseconds()
//	invalid: setTimeout(retry, 1000);                       no fix
//	invalid: setInterval(poll, 1000);                       no fix
//	valid:   const startedAt = Clock.nowInMilliseconds();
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
// `Date.now()` becomes `Clock.nowInMilliseconds()`, `performance.now()` becomes `Clock.elapsedInMilliseconds()`, the
// clock's time that never moves backward as performance.now's doesn't, and `new Date()` becomes `Clock.nowAsDate()`.
// Each is the same reading on the clock in effect, which is the machine's own outside every run, so the code does
// what it did until a run hands in another clock.
//
// The fix writes the import of `Clock` when the file has none (namedImportEdit), joined with the replacement into one
// fix so a call never lands without its import. A file that imports `Clock` type-only, `import type { Clock }` or
// `import { type Clock }`, can't call it, so the fix makes that import a value import instead
// (typeOnlyImportMadeValue). A run lands the first read of a file that needs the import, and every read once `Clock`
// is imported: the rule needs the type checker, so it proposes on a run's first pass only, and a file settles on the
// next run.
//
// It offers no fix where `Clock` already means something else at the call, a local `Clock` or a type of that name;
// where `Clock` is imported type-only in a way the fix can't make a value, through a re-export written `export type`
// or by a statement above a side-effect import; where a comment sits inside the read; in a script, which an import
// would make a module; in a `.cjs` or `.cts` file, CommonJS by its extension, where the import can't go; and in the
// clock's own module, where `Clock` is defined, so a read rewritten to call it could call itself. Each is counted
// under a note that says why.
//
// A timer has no fix. The clock runs work once with `Clock.schedule(work, delayInMilliseconds)`, given
// `{ holdsProcess: false }` for a wait that shouldn't hold the process open, and every interval with
// `Clock.scheduleRepeating(work, intervalInMilliseconds)`. Each answers a timer to `cancel` where `setTimeout`
// answers one for `clearTimeout`, so the code that stops the wait changes with it, and whether the wait holds the
// process open, which `setTimeout` does, is the caller's judgment.
//
// # Which programs
//
// Only one whose nexus has the capability: its `paths` map `@nexus/source/time/Clock` to a file in the program that
// exports `Clock`, a value whose type has `nowInMilliseconds`, `elapsedInMilliseconds`, `nowAsDate`, `schedule` and
// `scheduleRepeating`, read through the checker by name, so a project on an older nexus, one whose Clock exports plain
// functions alone among them, is never told to call what its nexus doesn't have. Those files, and everything they
// import, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests and `tests` folders among them, since a test that reads the real clock is the test a pretend one
// can't reach. nexus's own source is judged too, except where it reaches the real world on purpose: an adapter, a file
// exporting what fills one of nexus's adapter interfaces, ClockNativeAdapter among them, and its `source/environment`
// folder, where the environments that hand every run the real clock are built. An adapter is told by what the file
// exports, read through the checker (adapter_interface.IsNexusAdapterFile), never by its name: a nexus file named
// `FooAdapter.ts` that fills no adapter interface is judged, and `ClockNative.ts` exporting a class that implements
// ClockAdapterInterface is not.
var CorrectnessRequireClock = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-clock",

	// A read is known by the symbol its name resolves to, and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// capability is a read of that other file, so its import closure is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: clockCapabilityFingerprint,

	// nexus's environments are declined by their path, and its adapters by what they export.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if isAdapterOrEnvironmentFile(ruleContext, ruleContext.FilePathFromRoot()) {
			return nil
		}
		judgment := &clockCapabilityJudgment{
			capability: newCapabilityJudgment(
				ruleContext,
				ruleContext.Program,
				clockCapabilityModule,
				clockCapabilityName,
				clockCapabilityMembers,
			),
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
			ast.KindNewExpression:  judgment.checkNew,
		}
	},
}

// clockCapabilityFingerprint is the rule's program fingerprint: each file the module's name maps to, and everything
// those files import.
func clockCapabilityFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{clockCapabilityModule})
}
