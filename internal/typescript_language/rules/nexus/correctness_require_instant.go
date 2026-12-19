package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// instantCapabilityModule is the module nexus's Instant lives in, as every file imports it.
const instantCapabilityModule = "@nexus/source/time/Instant"

// instantCapabilityName is the object the module exports as nexus's Instant, and the name every fix calls through.
const instantCapabilityName = "Instant"

// instantCapabilityOf is the member of nexus's Instant every fix calls, a fixed instant from text or milliseconds.
const instantCapabilityOf = "of"

// instantCapabilityMembers are the members a program's Instant must have to be judged: the one every fix calls, and the
// two the messages name besides, so a project on an older nexus is never told to call what its nexus doesn't have.
var instantCapabilityMembers = []string{instantCapabilityOf, "parse", "onWallClock"}

// instantHomeModules begins the name of every module of nexus's time folder, Instant's own among them: the one place a
// Date is made from a value, found by the name the program's `paths` give the file. NameOf compares names by their
// beginning, so the closing slash is what keeps a sibling folder whose name begins with time, `@nexus/source/timer/`,
// judged.
const instantHomeModules = "@nexus/source/time/"

// instantMaking is one way code makes a Date outside Instant, as the rule reports it, by its message.
type instantMaking struct {
	id string
}

// The makings the rule reports, each by its message: a Date made from a value, and one made from the parts of a
// wall-clock time in UTC.
var (
	instantMade      = instantMaking{id: "instant"}
	instantWallClock = instantMaking{id: "wallClock"}
)

// instantTexts are the rule's messages by id, whose wording lives in
// `policy/messages/correctness-require-instant.json`.
var instantTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, made := range []instantMaking{instantMade, instantWallClock} {
		texts[made.id] = policy.MessageOf("nexus/correctness-require-instant", made.id)
	}
	return texts
}()

// CorrectnessRequireInstant reports a Date made from a value anywhere but nexus's Instant. A Date made from text reads
// that text as the platform's parser guesses, a zone-less time as the host's wall clock, and a Date made from parts
// reads them in the host's zone, or in `Date.UTC` with a year below 100 as one in the 1900s and every part out of range
// rolled into the next. `Instant` from `@nexus/source/time/Instant` is the one place a Date is made, each way named for
// what it reads: `Instant.of` a fixed instant, text naming its zone or milliseconds, `Instant.parse` a value off the
// wire, strictly, and `Instant.onWallClock` a wall-clock time in a zone it names.
//
//	invalid: const renewedAt = new Date('2026-01-16T09:00:00Z');   fix: Instant.of('2026-01-16T09:00:00Z')
//	invalid: const epoch = new Date(0);                            fix: Instant.of(0)
//	invalid: const launch = new Date(Date.UTC(2026, 0, 16, 9));    fix: Instant.of('2026-01-16T09:00:00.000Z')
//	invalid: const renewal = Date.parse('2026-01-16T09:00:00Z');   fix: Instant.of('...').getTime()
//	invalid: const expiry = new Date(expiresAtInMilliseconds);     no fix
//	invalid: const local = new Date('2026-01-16T09:00:00');        no fix
//	invalid: const start = Date.UTC(year, month, day);             no fix
//	valid:   const renewedAt = Instant.of('2026-01-16T09:00:00Z');
//	valid:   const today = new Date();
//	valid:   const isDate = value instanceof Date;
//
// # What it reports
//
// `new Date(value)` given one argument or more, `Date.parse(...)` and `Date.UTC(...)`, each written bare or through
// `globalThis`. `Date` is known by the symbol the checker resolves it to, which must be the global itself, declared
// only in declaration files, so a local class named Date is never reported. `new Date()` with no argument reads the
// clock and is nexus/correctness-require-clock's, as `Date.now()` is. `Date` as a type, `instanceof Date` and a Date's
// own methods make no Date and are never reported. A `Date.UTC` that is all a `new Date` is given is one finding, on
// the `new Date`.
//
// A Date made on purpose as no instant, `new Date(Number.NaN)` or `new Date('not a date')` in a test of how code
// holds an invalid Date, takes a reasoned disable: Instant makes no invalid Date, and an allowance by the argument's
// shape would pass a NaN that wasn't deliberate too.
//
// # The fix
//
// Each is offered only where it is exact, the same instant the Date made:
//
//   - `new Date('<text>')` becomes `Instant.of('<text>')` when the text is an RFC 3339 date-time naming its zone, `Z`
//     or an offset, with the `T` and the `Z` uppercase and a day its month has. Text with no zone means the host's wall
//     clock to Date, which Instant.of refuses, so it has no fix.
//   - `new Date(<number>)` becomes `Instant.of(<number>)`, a numeric literal written as it was, unless it is too large
//     to be finite.
//   - `new Date(Date.UTC(<numbers>))` becomes `Instant.of('<the instant>')`, written as the Date's `toISOString`
//     writes it, when Date.UTC is given two to seven integer literals, each in its range, a month from 0 to 11, a day
//     its month has, an hour to 23, a minute and a second to 59 and a millisecond to 999, and a year from 100 to 9999.
//     Date.UTC reads a year from 0 to 99 as one in the 1900s and rolls a part out of range into the next, and a year
//     past 9999 has no RFC 3339 text, so each of those has no fix.
//   - `Date.parse('<text>')` becomes `Instant.of('<text>').getTime()` under the same condition as `new Date`,
//     where what the program's `Instant.of` answers has `getTime`.
//
// The fix writes the import of `Instant` when the file has none, with every refusal nexus/correctness-require-clock's
// fix makes, through the same capability fix: a local `Instant`, a comment inside the replaced code, a script, a
// CommonJS file by its extension. Each refusal is counted under a note that says why. Anything else, a value computed
// at run time or parts of a wall-clock time, is the caller's choice among Instant's three ways, which the message
// names.
//
// # Which programs
//
// Only one whose nexus has Instant: its `paths` map `@nexus/source/time/Instant` to a file in the program that exports
// `Instant`, a value whose type has `of`, `parse` and `onWallClock`, read through the checker by name, so a project on
// an older nexus is never told to call what its nexus doesn't have. Those files, each by its path and its text, are the
// rule's program fingerprint.
//
// # Which files
//
// Every file, tests and `tests` folders among them, but nexus's own time folder, Instant, its siblings and their tests,
// where Dates are made and held as the time domain's own work. A file is one of them by the name the program's `paths`
// give it, a module beginning `@nexus/source/time/`, never by a folder's name, so a project's own `source/time` folder
// is judged.
var CorrectnessRequireInstant = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-instant",

	// A Date is known by the symbol its name resolves to, and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports
	// Instant is a read of that other file, so its text is the program fingerprint. nexus's time folder is told by
	// the same `paths`.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: instantCapabilityFingerprint,

	// nexus's time folder is declined by the name its files are imported by.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		program := ruleContext.Program
		_, inHome := mapped_module.NameOf(program.Options(), program.GetCurrentDirectory(),
			program.UseCaseSensitiveFileNames(), instantHomeModules, ruleContext.SourceFile.FileName().AsString())
		if inHome {
			return nil
		}
		judgment := &instantCapabilityJudgment{
			capability: newCapabilityJudgment(
				ruleContext,
				program,
				instantCapabilityModule,
				instantCapabilityName,
				instantCapabilityMembers,
			),
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
			ast.KindNewExpression:  judgment.checkNew,
		}
	},
}

// instantCapabilityFingerprint is the rule's program fingerprint: the path and text of each file the module's name maps
// to.
func instantCapabilityFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{instantCapabilityModule})
}
