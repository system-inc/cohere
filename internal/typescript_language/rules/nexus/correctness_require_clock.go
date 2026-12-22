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

// The members of nexus's Clock that answer the time now as an instant, `instant` or, on an older nexus, `now`, and
// those that answer the time elapsed as a Duration, `monotonicDuration` or, on an older one, `elapsed`.
const (
	clockCapabilityInstant           = "instant"
	clockCapabilityNow               = "now"
	clockCapabilityMonotonicDuration = "monotonicDuration"
	clockCapabilityElapsed           = "elapsed"
)

// The members of nexus's instant and Duration that give the value the platform's own read gives.
const (
	clockInstantToMilliseconds  = "toMillisecondsSinceUnixEpoch"
	clockInstantToDate          = "toDate"
	clockDurationToMilliseconds = "toMilliseconds"
	clockDurationTotal          = "total"
)

// clockMessageInstant is the way the message for `new Date()` is said where the clock answers an instant alone.
const clockMessageInstant = "instant"

// clockRead is one way code reads the machine's clock, as the rule reports it: its message, whose wording lives in
// `policy/messages/typescript/correctness-require-clock.json`, and each way a nexus's Clock answers it, the first the
// program's Clock has being the one written.
type clockRead struct {
	message capabilityMessage
	answers []clockAnswer
}

// newClockMessage is one of the rule's messages by id, naming members.
func newClockMessage(id string, members []string, otherWays ...string) capabilityMessage {
	return newCapabilityMessage("nexus/correctness-require-clock", id, members, otherWays...)
}

// clockReplacementTexts are the messages of a rewrite the rule suggests, since the reading it writes isn't shown to
// have the type of the read it replaces.
var clockReplacementTexts = replacementTexts{
	changesType:   policy.MessageOf("nexus/correctness-require-clock", "typeChange"),
	hasUnreadType: policy.MessageOf("nexus/correctness-require-clock", "unreadType"),
}

// The reads the clock answers. A Clock that answers the time more than one way is asked by the name that stays, then by
// the ones it is leaving. A `new Date()` is answered with a Date wherever there is one, and only then with the instant.
var (
	clockDateNow = clockRead{
		message: newClockMessage("dateNow", nil),
		answers: []clockAnswer{
			{member: clockCapabilityInstant, answerMember: clockInstantToMilliseconds},
			{member: clockCapabilityNow, answerMember: clockInstantToMilliseconds},
			{member: "nowInMilliseconds"},
		},
	}
	clockNewDate = clockRead{
		message: newClockMessage("newDate", nil, clockMessageInstant),
		answers: []clockAnswer{
			{member: clockCapabilityInstant, answerMember: clockInstantToDate},
			{member: clockCapabilityNow, answerMember: clockInstantToDate},
			{member: "nowAsDate"},
			{member: clockCapabilityInstant, answerMember: clockInstantToMilliseconds, isInstant: true},
		},
	}
	clockPerformanceNow = clockRead{
		message: newClockMessage("performanceNow", nil),
		answers: []clockAnswer{
			{member: clockCapabilityMonotonicDuration, answerMember: clockDurationToMilliseconds},
			{member: clockCapabilityElapsed, answerMember: clockDurationToMilliseconds},
			{member: clockCapabilityElapsed, answerMember: clockDurationTotal, arguments: "'Millisecond'"},
			{member: "elapsedInMilliseconds"},
		},
	}
)

// clockTimer is one of the platform's timers, as the rule reports it: its message, which names the one member of
// nexus's Clock that stands in for it, and the name that message gives the wait.
type clockTimer struct {
	message capabilityMessage
	wait    string
}

// The timers the rule reports, neither of which has a fix.
var (
	clockTimeout = clockTimer{
		message: newClockMessage("timeout", []string{"schedule"}),
		wait:    "delayInMilliseconds",
	}
	clockInterval = clockTimer{
		message: newClockMessage("interval", []string{"scheduleRepeating"}),
		wait:    "intervalInMilliseconds",
	}
)

// CorrectnessRequireClock reports code that reads the machine's clock itself rather than the clock its run was handed.
// nexus gives every reach into the world a capability, an object code calls in place of the platform, so a test or a
// simulated world can hand in a pretend one: `Clock` from `@nexus/source/time/Clock` answers the clock runWithClock
// handed the work, a test's manual clock among them. A direct `Date.now()` reads the real clock whatever the run was
// handed, so a test that moves its clock never moves that code, and a green test can hide the platform call.
//
//	invalid: const startedAt = Date.now();         fix: Clock.instant().toMillisecondsSinceUnixEpoch()
//	invalid: const today = new Date();             suggestion: Clock.instant()
//	invalid: const begun = performance.now();      fix: Clock.monotonicDuration().toMilliseconds()
//	invalid: setTimeout(retry, 1000);              no fix
//	invalid: setInterval(poll, 1000);              no fix
//	valid:   const startedAt = Clock.instant();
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
// Each read becomes the same reading on the clock in effect, which is the machine's own outside every run, so the code
// does what it did until a run hands in another clock. The fix writes the first of these the program's Clock has, the
// member read off Clock's type and what is called on its answer read off the type it answers:
//
//   - `Date.now()`: `Clock.instant().toMillisecondsSinceUnixEpoch()`, `Clock.now().toMillisecondsSinceUnixEpoch()`, or
//     `Clock.nowInMilliseconds()`.
//   - `new Date()`: `Clock.instant().toDate()`, `Clock.now().toDate()`, or `Clock.nowAsDate()`.
//   - `performance.now()`: `Clock.monotonicDuration().toMilliseconds()`, `Clock.elapsed().toMilliseconds()`,
//     `Clock.elapsed().total('Millisecond')`, or `Clock.elapsedInMilliseconds()`, the clock's time that never moves
//     backward as performance.now's doesn't.
//
// Where nothing on the program's Clock gives a Date, `new Date()` becomes `Clock.instant()`.
//
// A rewrite is a fix, applied with nobody reading it, only where the checker finds the reading's type and the read's
// assignable to each other, both ways, the reading's read off the program's own Clock (reportReplacement). Anywhere
// else the same edit is a suggestion for a person to choose, and its message names the type before and after: a Date
// that becomes an instant, and a reading typed `any`, which proves nothing.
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
// A timer has no fix. The clock runs work once with `Clock.schedule` and every interval with `Clock.scheduleRepeating`,
// and the message writes each as the program's Clock takes it: a wait as a number of milliseconds or as a Duration's
// fields, `{ milliseconds: 1000 }`, and the option for a wait that shouldn't hold the process open as `holdProcess` or
// `holdsProcess`. Each answers a timer to `cancel` where `setTimeout` answers one for `clearTimeout`, so the code that
// stops the wait changes with it, and whether the wait holds the process open, which `setTimeout` does, is the caller's
// judgment.
//
// # Which programs
//
// Only one whose nexus has the capability: its `paths` map `@nexus/source/time/Clock` to a file in the program that
// exports `Clock` as a value, read through the checker by name, whatever its members are. A project whose Clock exports
// plain functions alone has no capability to be told of. Where `Clock` has no way to answer a read, the finding stays,
// names no member and has no fix, so no project is told to call what its nexus doesn't have. Those files, and
// everything they import, are the rule's program fingerprint.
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
