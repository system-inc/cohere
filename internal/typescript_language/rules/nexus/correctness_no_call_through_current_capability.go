package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// currentFunctionPrefix opens the name of every function nexus exports to answer a capability's adapter in effect,
// `currentClock`, `currentRandom`, `currentProcess`, whose rest names the capability.
const currentFunctionPrefix = "current"

// nexusFolder is the folder nexus sits in wherever a program vendors it, which `@nexus/*` maps every module under.
const nexusFolder = "/libraries/nexus/"

// nexusModulePrefix opens every module of nexus as a file imports it.
const nexusModulePrefix = "@nexus/"

// clockForWaitFunction answers the clock one wait is timed on, chosen by whether the wait holds the process open,
// and clockForWaitCapability is the capability it answers for.
const (
	clockForWaitFunction   = "currentClockForWait"
	clockForWaitCapability = "Clock"
)

// clockSchedule is the Clock's member that runs work once, the one call through `currentClockForWait` the rule fixes,
// and clockScheduleArguments the arguments a fixable call of it is given: the work and its delay.
const (
	clockSchedule          = "schedule"
	clockScheduleArguments = 2
)

// fileSystemFunction answers the file system in effect, which nexus reaches through the capabilities of its
// file-system folder, `File`, `Directory` and the rest, rather than through a capability named for it.
const fileSystemFunction = "currentFileSystem"

// currentCapabilityTexts are the rule's messages by id, whose wording lives in
// `policy/messages/correctness-no-call-through-current-capability.json`.
var currentCapabilityTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, id := range []string{"callThrough", "noMember", "clockForWait", "fileSystem"} {
		texts[id] = policy.MessageOf("nexus/correctness-no-call-through-current-capability", id)
	}
	return texts
}()

// CorrectnessNoCallThroughCurrentCapability reports a call through one of nexus's `current<Capability>()` functions
// outside the module that declares it. nexus gives every reach into the world a capability, an object code calls in
// place of the platform: `Clock`, `Random`, `Process`. Each asks `current<Capability>()` at every call for the adapter
// the run was handed, and that function is the capability module's own plumbing. Code that calls through it,
// `currentClock().schedule(work, 10)`, reaches past the capability to the adapter beneath, so it skips what the
// capability adds there (Clock.schedule's `holdsProcess`, the vocabulary built on the adapter's few members) and is a
// second way in for a reader to learn.
//
//	invalid: currentClock().schedule(work, 10);                       fix: Clock.schedule(work, 10)
//	invalid: currentClockForWait(false).schedule(work, 10);
//	                                         fix: Clock.schedule(work, 10, { holdsProcess: false })
//	invalid: currentRandom().fillBytes(bytes);                        fix: Random.fillBytes(bytes)
//	invalid: currentFileSystem().file.readText(path);                 no fix
//	valid:   const clock = currentClock();
//	valid:   function wait(clock: ClockAdapterInterface = currentClock()) {}
//	valid:   runWithClock(currentClock(), work);
//
// # What it reports
//
// A call whose callee reads a member off the result of a `current<Capability>()` call, directly,
// `currentClock().schedule(...)`, or through more members, `currentFileSystem().file.readText(...)`, with any
// parentheses and optional chaining between. The function is known by the symbol the checker resolves the call's
// callee to, through any import alias or namespace import: a function whose name is `current` and a capitalized rest,
// exported from a module of nexus, a file under `libraries/nexus/` that the program's `paths` map `@nexus/<its path>`
// to. A function of the program's own named `currentClock` resolves elsewhere and is never reported.
//
// Holding the result is never reported, since the adapter held is the one the run was handed and handing it on is
// how a caller lets a test pass its own: a binding, `const clock = currentClock()`, a default,
// `clock = currentClock()`, an argument, `runWithClock(currentClock(), work)`, a spread into a stand-in, an identity
// check, `currentClock() === clock`, and a member read that no call follows, `const read = currentClock().schedule`,
// which holds a member as a value. A member reached through an element access, `currentClock()['schedule'](...)`, is
// not read.
//
// # Its own module
//
// The module that declares the function calls through it on purpose, since that is where the capability is built
// on it, so a call there is never reported. The module is the file the checker resolves the function's declaration
// to, never one known by its name. `currentFileSystem()` may be called through anywhere in the folder that declares
// it and beneath, nexus's file-system folder, since `File`, `Directory`, `FileStream`, `FilePipe`, `FileDescriptor`
// and `FileWatch` each sit in a module of their own there and each calls through it.
//
// # The fix
//
// `current<Capability>().<member>(...)` becomes `<Capability>.<member>(...)` when the module exports the capability
// object, a value named for the rest of the function's name, whose type has that member, read through the checker.
// The arguments stay as written. The capability asks the same function at each call, so the call reaches the same
// adapter.
//
// `currentClockForWait(holdsProcess).schedule(work, delay)` becomes
// `Clock.schedule(work, delay, { holdsProcess })`, since Clock.schedule chooses the clock for the wait by its
// `holdsProcess` option exactly as the function does, when the schedule is given exactly two arguments, the function
// one, neither a spread, and Clock's `schedule` takes a third. Any other call through `currentClockForWait` is
// reported with no fix, since its argument would have nowhere to go.
//
// The fix writes the import of the capability from the module that declares the function, as
// nexus/correctness-require-clock writes `Clock`'s (namedImportEdit through the shared capabilityJudgment), joined
// with the call into one fix. It offers none where the capability's name already means something else at the call,
// where a comment sits inside the callee, in a script, in a `.cjs` or `.cts` file, CommonJS by its extension, where
// the import can't go, and through more than one member. Each is counted under a note that says why.
//
// A call through `currentFileSystem()` has no fix: nexus has no capability named for the file system, and which of
// its capabilities the member names is for the caller to write.
//
// # Which programs
//
// Only a program whose nexus has the capability object: a call through `currentClock()` in a program whose Clock
// module exports no `Clock`, an older nexus whose clock was plain functions, is the only way that nexus offers, so it
// is never reported. `currentFileSystem()` needs none, since it came with `File` and its siblings. A program whose
// nexus has no `current<Capability>` function has nothing to report.
//
// # Which files
//
// Every file but the function's own module, tests and nexus's own source among them.
var CorrectnessNoCallThroughCurrentCapability = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-call-through-current-capability",

	// The function is known by the symbol its call resolves to, and the capability's members by its type.
	NeedsTypeChecker: true,

	// Whether a module is nexus's is where the program's `paths` map its name. Everything else the rule reads is in
	// the module the file imports the function from, in its import closure.
	ProgramReads: rule.ReadsCompilerOptions,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := newCurrentCapabilityJudgment(ruleContext, ruleContext.Program)
		return rule.Listeners{ast.KindCallExpression: judgment.checkCall}
	},
}
