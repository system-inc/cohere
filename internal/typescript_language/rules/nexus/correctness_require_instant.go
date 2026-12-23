package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// instantCapabilityModule is the module nexus's Instant lives in, as every file imports it, but where the Instant class
// has a module of its own (instantClassModule).
const instantCapabilityModule = "@nexus/source/time/Instant"

// instantCapabilityName is what the module exports as nexus's Instant, the class or an object of functions, and the
// name every fix calls through.
const instantCapabilityName = "Instant"

// The members of nexus's Instant the fixes write, each offered only where the program's Instant has it: a fixed instant
// from RFC 3339 text naming its zone, one from milliseconds since the Unix epoch, and an instant's milliseconds, a
// member of the instant itself or of Instant.
const (
	instantFromRfc3339DateTime            = "fromRfc3339DateTime"
	instantFromMillisecondsSinceUnixEpoch = "fromMillisecondsSinceUnixEpoch"
	instantToMillisecondsSinceUnixEpoch   = "toMillisecondsSinceUnixEpoch"
)

// instantParse is the member that reads a value off the wire, which the message names only where the program's Instant
// has it.
const instantParse = "parse"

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
// `policy/messages/typescript/correctness-require-instant.json`.
var instantTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, made := range []instantMaking{instantMade, instantWallClock} {
		texts[made.id] = policy.MessageOf("nexus/correctness-require-instant", made.id)
	}
	return texts
}()

// instantReplacementTexts are the messages of a rewrite the rule suggests, since the value it writes isn't shown to
// have the type of the value it replaces.
var instantReplacementTexts = newReplacementTexts("nexus/correctness-require-instant")

// instantOtherWays are the ways to make an instant the message names after the two the fixes write, by whether the
// program's Instant has `parse`.
var instantOtherWays = map[bool]policy.MessageOption{
	true:  instantTexts[instantMade.id].Option("otherWays", "parsed"),
	false: instantTexts[instantMade.id].Option("otherWays", "zoned"),
}

// CorrectnessRequireInstant reports a Date made from a value anywhere but nexus's Instant. A Date made from text reads
// that text as the platform's parser guesses, a zone-less time as the host's wall clock, and a Date made from parts
// reads them in the host's zone, or in `Date.UTC` with a year below 100 as one in the 1900s and every part out of range
// rolled into the next. nexus's `Instant` is the one place a Date is made, each member named for what it takes:
// `Instant.fromRfc3339DateTime` a fixed instant written in code, text naming its zone,
// `Instant.fromMillisecondsSinceUnixEpoch` milliseconds, `Instant.parse`, where Instant has it, a value off the wire,
// strictly, and `Instant.fromZonedDateTime` a date and time in a zone it names.
//
//	invalid: const renewedAt = new Date('2026-01-16T09:00:00Z');
//	         suggestion: Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z')
//	invalid: const epoch = new Date(0);
//	         suggestion: Instant.fromMillisecondsSinceUnixEpoch(0)
//	invalid: const launch = new Date(Date.UTC(2026, 0, 16, 9));
//	         suggestion: Instant.fromRfc3339DateTime('2026-01-16T09:00:00.000Z')
//	invalid: const renewal = Date.parse('2026-01-16T09:00:00Z');
//	         fix: Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z').toMillisecondsSinceUnixEpoch()
//	invalid: const expiry = new Date(expiresAtInMilliseconds);     no fix
//	invalid: const local = new Date('2026-01-16T09:00:00');        no fix
//	invalid: const start = Date.UTC(year, month, day);             no fix
//	valid:   const renewedAt = Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z');
//	valid:   const today = new Date();
//	valid:   const isDate = value instanceof Date;
//	valid:   const invalid = new Date(Number.NaN);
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
// # What it leaves alone
//
// `new Date(value)` given exactly one argument that is provably no instant: the default library's `NaN` or `Infinity`,
// or its `Number.NaN`, `Number.POSITIVE_INFINITY` or `Number.NEGATIVE_INFINITY`, through any parentheses and any unary
// minus, `-Infinity` among them, as a test of how code holds an invalid Date writes it. An invalid Date names no
// instant, so Instant has nothing to make in its place. Each is known by the symbol the checker resolves it to,
// declared in the default library, so a local or a parameter named `NaN` or `Infinity`, and a `Number` the program
// declares, are reported. Text is never left alone, whatever it says: what Date reads of a string is the engine's
// parser, so no text is provably no instant, and `new Date('not a date')` is reported.
//
// # The rewrites
//
// Each is offered only where it is exact, the same instant the Date made, and only where the program's Instant has
// every member it writes, a property of Instant's type asked of the checker by name. Where one is missing the finding
// stands with no fix, counted under a note naming the member.
//
//   - `new Date('<text>')` becomes `Instant.fromRfc3339DateTime('<text>')` when the text is an RFC 3339 date-time
//     naming its zone, `Z` or an offset, with the `T` and the `Z` uppercase and a day its month has. Text with no zone
//     means the host's wall clock to Date, which Instant.fromRfc3339DateTime refuses, so it has no fix.
//   - `new Date(<number>)` becomes `Instant.fromMillisecondsSinceUnixEpoch(<number>)`, a numeric literal written as it
//     was, unless it is too large to be finite.
//   - `new Date(Date.UTC(<numbers>))` becomes `Instant.fromRfc3339DateTime('<the instant>')`, written as the Date's
//     `toISOString` writes it, when Date.UTC is given two to seven integer literals, each in its range, a month from 0
//     to 11, a day its month has, an hour to 23, a minute and a second to 59 and a millisecond to 999, and a year from
//     100 to 9999. Date.UTC reads a year from 0 to 99 as one in the 1900s and rolls a part out of range into the next,
//     and a year past 9999 has no RFC 3339 text, so each of those has no fix.
//   - `Date.parse('<text>')` becomes `Instant.fromRfc3339DateTime('<text>').toMillisecondsSinceUnixEpoch()` under the
//     same condition as `new Date`, where the instant Instant.fromRfc3339DateTime answers has that member, and
//     `Instant.toMillisecondsSinceUnixEpoch(Instant.fromRfc3339DateTime('<text>'))` where Instant itself does.
//
// # Which rewrites are fixes, and which are suggestions
//
// A rewrite is a fix, applied with nobody reading it, only where the value it writes has the type of the value it
// replaces: the checker finds the return type of the Instant member it calls, read from the program's own Instant,
// and the replaced expression's type assignable to each other, both ways. Otherwise it is a suggestion, the same edit
// for a person to choose, and its message names the type before and after. `any`, `unknown` and a type that can't be
// read prove nothing, so each of those is a suggestion too.
//
// Where Instant's makers return an Instant, the three `new Date` rewrites are suggestions, since a Date becomes an
// Instant and what reads it must change with it. Where Instant.toMillisecondsSinceUnixEpoch returns a number, the
// `Date.parse` rewrite is a fix, a number for a number.
//
// It is so in a test as in source. A test that holds a Date holds it because a Date is what it tests, and one whose
// expected and actual values both turned into Instants would go on passing while it proved nothing.
//
// A rewrite writes the import of `Instant` when the file has none, with every refusal nexus/correctness-require-clock's
// fix makes, through the same capability fix: a local `Instant`, a comment inside the replaced code, a script, a
// CommonJS file by its extension. Each refusal is counted under a note that says why. Anything else, a value computed
// at run time or parts of a wall-clock time, is the caller's choice among Instant's members, which the message names.
//
// # Which programs
//
// Only one whose nexus has Instant: its `paths` map `@nexus/source/time/value/Instant` or `@nexus/source/time/Instant`
// to a file in the program that exports a value named `Instant`, read through the checker by name. The first of the two
// that does is the one the fix imports and the message names, and an `Instant` a file imports from either is called as
// it is. The gate asks nothing of Instant's members, so a program is judged on every nexus whose Instant module exports
// it, whatever its members are named. Where the module is there and exports no such value, each file is counted as
// skipped, with why. Both modules' files, and everything they import, are the rule's program fingerprint.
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

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports Instant
	// is a read of that other file, so its import closure is the program fingerprint. nexus's time folder is told by
	// the same `paths`. A value left alone as no instant is one the default library declares.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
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
			capability: newInstantCapability(ruleContext, program),
			program:    program,
		}
		if !judgment.capability.programHasCapability() {
			if judgment.capability.programHasModule() {
				ruleContext.Skip("nexus's Instant module exports no value named Instant")
			}
			return nil
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
			ast.KindNewExpression:  judgment.checkNew,
		}
	},
}

// instantCapabilityFingerprint is the rule's program fingerprint: each file the names of the modules Instant may live
// in map to, and everything those files import.
func instantCapabilityFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, instantModules)
}
