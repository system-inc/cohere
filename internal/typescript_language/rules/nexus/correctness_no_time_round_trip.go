package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// CorrectnessNoTimeRoundTrip holds Kirk's rule on a time value turned into another form and straight back (#hx9zmfd):
// it either does nothing, or quietly cuts the digits past the millisecond, and a reader can't tell which was meant, so
// the code says which.
//
//	invalid: Instant.fromMillisecondsSinceUnixEpoch(instant.toMillisecondsSinceUnixEpoch())
//	invalid: Instant.fromRfc3339DateTime(instant.toJSON())
//	invalid: CalendarDate.fromDaysSinceUnixEpoch(date.toDaysSinceUnixEpoch())
//	invalid: const now = instant.toSecondsSinceUnixEpoch(); Instant.fromSecondsSinceUnixEpoch(now)
//	valid:   instant
//	valid:   instant.round({ smallestUnit: 'Millisecond', roundingMode: 'Floor' })
//	valid:   Instant.fromMillisecondsSinceUnixEpoch(instant.toMillisecondsSinceUnixEpoch() + 1)
//	valid:   Assert.equal(Instant.fromRfc3339DateTime(instant.toRfc3339DateTime()), instant)
//
// # What it reports
//
// A maker of nexus's Instant or CalendarDate handed what the matching reader of the same class gives, with nothing
// between them: an Instant through nanoseconds, milliseconds, seconds or RFC 3339 text, and a CalendarDate through days
// since the epoch or its ISO 8601 text, `toJSON` being each one's text reader too (timeFormsByMaker). Parentheses, `!`,
// `as` and `satisfies` around the reader change no value, so they are looked through. Each class is the one the
// program's nexus exports, known by its symbol, so a class of that name declared anywhere else is none.
//
// A `const` between the two counts where its one read in the file is the maker's argument, since then nothing else
// wants the form it holds. One read twice, a shorthand `{ now }` among the reads, or exported, where another file may
// read it, is a form somebody uses, and a `let` may hold something else by then.
//
// # What it leaves alone
//
// A trip an assertion judges is a test of the trip: one that is an argument of nexus's Assert, or of a comparison that
// is itself an argument of one. The comparisons are the class's own `equals`, `compare`, `isBefore` and `isAfter`, and
// nexus's `deepStrictEqual`. Each is known by what the callee resolves to, in any file, and a callee that resolves to
// nothing exempts nothing. A trip in a test outside any assertion is reported like any other.
//
// Duration is out, as are the calendar trips that take a zone or a time, and two forms that don't match, seconds handed
// to the maker of milliseconds say, which change the value rather than return it.
//
// # The message
//
// It gives both ways out: use the value held, or, where the form cuts, say the cut with `round` and Floor, which gives
// exactly the instant the trip gives, before 1970 too. Milliseconds and seconds cut. Nanoseconds, both texts and days
// hold every digit, so there is no cut to say. `round` is named only where the program's Instant has it.
//
// # No fix
//
// The two ways out mean different things, and only the author knows which was meant, so each is a suggestion. The value
// is evaluated once in the trip and once in either suggestion, so one read off a call or anything else is as exact as
// one held in a name. None is offered through a const, which would be left with no reader, through an optional chain,
// whose value may be undefined where the maker's never is, or where one would delete a comment.
//
// # What it can't see
//
// A trip through more than one const, a `let`, a property or a function of the project's own; one through a schema,
// `Schema.instant().parse(instant.toRfc3339DateTime())`; and one through the functions an older nexus reached an
// instant by, `Instant.fromX(Instant.toX(value))`. In code that isn't a test it takes a trip handed to Assert for a
// judged one too, though `Assert.exists` only passes it on.
//
// # Which programs
//
// One whose nexus exports either class. A module that is there and exports no such class is one the rule can't read:
// with neither class to judge each file is counted as skipped, with why, and with one left a note says the other isn't
// judged. A program with neither module is one the rule isn't about, and so is one whose Instant is functions with an
// `InstantType`, a shape it knows and has no class in.
//
// # Which files
//
// Every file, nexus's own time modules among them.
var CorrectnessNoTimeRoundTrip = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-time-round-trip",

	// The value a reader is called on is known by its type.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// The modules' files are where the program's `paths` map their names, a compiler option, and what they export is a
	// read of those other files, so their import closure is the program fingerprint. The shared judgment asks which
	// Date is the default library's. Assert and deepStrictEqual are read through the judged file's own imports, which
	// its findings are keyed on already, so their modules stay out of the fingerprint.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: timeRoundTripFingerprint,

	// A program whose nexus has neither class is declined whole.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := newTimeRoundTripJudgment(ruleContext, ruleContext.Program)
		if !judgment.judgesProgram() {
			return nil
		}
		return rule.Listeners{ast.KindCallExpression: judgment.check}
	},
}

// timeRoundTripFingerprint is the rule's program fingerprint: each file the judged classes' modules map to, and
// everything those files import.
func timeRoundTripFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	modules := []string{}
	for _, class := range timeClasses {
		if timeRoundTripKinds&class.kind != 0 {
			modules = append(modules, class.module)
		}
	}
	return mapped_module.FilesContentFingerprint(program, modules)
}
