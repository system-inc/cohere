package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/adapter_interface"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// noDateHomes are the modules the rule leaves alone: the one Instant lives in, its own test, where `Instant.fromDate`
// is shown refusing a Date that names no instant, which only `new Date(...)` can make, and the platform's Date's home.
var noDateHomes = []string{instantCapabilityModule, "@nexus/source/time/tests/Instant.Test", nativeDateModule}

// The members of nexus's Instant the rule's edges are, and its messages name: the member a library's Date comes in by,
// and the one a Date leaves by for a library that demands one, a member of the instant itself where Instant is a class.
// Each is an edge only where the program's Instant has it.
const (
	noDateFromDate = "fromDate"
	noDateToDate   = "toDate"
)

// noDateClockCapability is the capability whose adapters read the platform's wall clock, so that read there is the
// clock's own edge.
const noDateClockCapability = "Clock"

// The rule's messages by id, whose wording lives in `policy/messages/typescript/correctness-no-date.json`: Date written
// as a type, the global Date written as a value, a Date-typed value held anywhere but an edge, a Date made for a
// library kept rather than handed to it, and what the platform's Date's home has for a test imported by another file.
const (
	noDateType       = "dateType"
	noDateValue      = "dateValue"
	noDateHeld       = "dateHeld"
	noDateToDateKept = "toDateKept"
	noDateHomeImport = "nativeDateImport"
)

// noDateTexts are the rule's messages by id.
var noDateTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, id := range []string{noDateType, noDateValue, noDateHeld, noDateToDateKept, noDateHomeImport} {
		texts[id] = policy.MessageOf("nexus/correctness-no-date", id)
	}
	return texts
}()

// noDateWay is how a program makes the Date a library demands.
type noDateWay int

const (
	noDateNoWay     noDateWay = iota // Nothing makes one.
	noDateMemberWay                  // The program's Instant has `toDate`.
	noDateHomeWay                    // The platform's Date's home has nativeDateForLibrary.
)

// noDateWaysOut are what each message that says how a Date leaves says of it, by how the program makes one, so a
// message never names what isn't there.
var noDateWaysOut = func() map[string]map[noDateWay]policy.MessageOption {
	ways := map[string]map[noDateWay]policy.MessageOption{}
	for id, phrase := range map[string]string{
		noDateType:  "demanded",
		noDateValue: "goingOut",
		noDateHeld:  "handedOver",
	} {
		ways[id] = map[noDateWay]policy.MessageOption{
			noDateNoWay:     noDateTexts[id].Option(phrase, "none"),
			noDateMemberWay: noDateTexts[id].Option(phrase, "member"),
			noDateHomeWay:   noDateTexts[id].Option(phrase, "home"),
		}
	}
	return ways
}()

// CorrectnessNoDate reports `Date` anywhere but nexus's Instant. An instant is held as an `Instant`, exact to the
// nanosecond and readable only through its members, and a Date exists only where a library hands one over or demands
// one: `Instant.fromDate(date)` takes one in, and `instant.toDate()` makes one for the library's own parameter. A Date
// held anywhere else carries the host's zone in its getters, a setter that changes it under every holder, a millisecond
// floor and an invalid state, which is what Instant exists to leave behind. On a nexus whose Instant is an object of
// functions, an instant is held as its `InstantType`, and `Instant.toDate(instant)` makes the Date. Where Instant has
// no `toDate`, nexus's NativeDate makes one, `libraryDateFromInstant(instant)`, and where a nexus has neither nothing
// does, and the messages say so rather than name one.
//
//	invalid: export function stamp(at: Date): string { ... }               (`Date` as a type)
//	invalid: const makers = [Date];                                         (`Date` as a value)
//	invalid: const uploadedAt = object.uploaded;                            (a library's Date held)
//	invalid: const parts = formatter.formatToParts(createdAt);              (a Date held, handed on)
//	invalid: const date = renewedAt.toDate();                               (toDate's Date kept)
//	invalid: import { NativeDate } from '@nexus/source/time/NativeDate';    (outside a test)
//	valid:   const uploadedAt = Instant.fromDate(object.uploaded);
//	valid:   put(key, { cacheExpiry: libraryDateFromInstant(expiresAt) });
//	valid:   const parts = formatter.formatToParts(createdAt.toDate());
//	valid:   if(value instanceof Date) { return value.toISOString(); }      (`value: unknown`, asked)
//	valid:   type KeyType<Value> = Value extends Date | RegExp ? 'Whole' : keyof Value;
//
// # What it reports
//
// Two shapes, every one with no fix, since what replaces a Date is the caller's choice among Instant's members:
//
//   - The name `Date` written in our code, wherever it resolves to the global Date: the symbol the name resolves to
//     with no scope around it, declared only in declaration files, so a local class named Date is someone else's.
//     Written as a type, an annotation, a type argument, `Date[]` or `typeof Date`, it is reported as one (dateType),
//     and anywhere else, `new Date(...)` of any arity, `Date.now()`, `Date.parse`, `Date.UTC`, a class that extends
//     Date, Date handed on as a value, bare or through `globalThis`, as a value (dateValue). Where something is only
//     asked against it, it is left alone (below).
//   - Every expression that makes a value whose type, by the checker, is the global Date, or a union or intersection
//     with it, or a class or interface that extends it (dateHeld): a name, a member or element read, a call, a `new`
//     of anything but Date, an `await` and a tagged template. A choice between values, `?:`, `??` or `||`, is not
//     reported itself; the values it chooses between are. `new Date(...)` is reported once, by its name.
//
// The second shape reports a Date that we never wrote: a field a driver's row or a library's result is typed with, a
// library callback's argument, an element of a library's array. It also reports every use of a Date we did write,
// which is the cost of telling an edge from a use by types alone: a Date followed only from where it entered would
// slip through every generic function, `first(libraryDates)` or `libraryDates.map(...)`, so each use is judged where
// it stands. Those findings go as the Dates they read become Instants.
//
// # Asking is not holding
//
// Code that must handle any value asks whether one is a Date, and neither makes one nor keeps one, so what only asks is
// left alone (askedDate):
//
//   - `value instanceof Date`, kept in a const or not, where the value's declared type could be anything and names no
//     Date: `unknown`, `any`, `object`, or a type parameter whose constraint is no Date.
//   - A member read or called on that value where it is a Date because it was asked, `value.toISOString()`: a name the
//     checker says is a Date there, with the question answered yes on every way to it, through `&&`, `||`, `?:`, `if`,
//     an `if` before it that leaves, or a const the answer was kept in.
//   - `Value extends Date` in a conditional type, alone or in a union, and Date in a module's own alias that is used
//     for that alone: declared at its top, not exported, and every reference the `extends` of a conditional type.
//
// Everything else about such a value is judged as before. One declared a Date, or a union with one, is reported however
// it is asked, and a value asked is reported once it is kept, returned, handed on or changed. So is one whose way to
// being a Date can't be followed: a property's value, a name something in the file writes, a `var`, a `catch`'s error,
// one narrowed by a predicate of the project's own, and one cast to `unknown` to be asked. A Date handed to a parameter
// or an array typed `unknown` is reported where it is handed over, if it is named there, and not where it is asked. The
// branches of a conditional type and the type it asks about are judged as any type is, and so are Date inside another
// type, `Value extends Date[]`, and an exported alias, which another file may read.
//
// # The two edges
//
// A Date-typed value nobody asked is left alone in exactly two places:
//
//   - In: the direct argument of `Instant.fromDate`, inside parentheses or a non-null assertion at most. The call is
//     known by the symbol its callee resolves to, a member named fromDate declared in Instant's module, where
//     the program's Instant has a member named fromDate.
//   - Out: an `instant.toDate()` or `Instant.toDate(...)` call, known the same way, or a call of NativeDate's
//     libraryDateFromInstant, known by the module it is declared in, going to a library that asks for a Date
//     (no_date_destination.go). It is followed outward through what is written around it, a `?:`, `??`, `||` or `&&`
//     that picks it, a literal, a list, a function that gives it and a call of the language's own that hands it on,
//     `instants.map(...)`, to a call or a tag of a package's, or to a property a library declares, set there or
//     filled. A place that takes whatever it's given asks for no Date: `useState(day)`, the first state of a store,
//     and `useRef<any>(null)`, whose `any` is ours. Neither does `ourDates.push(day)`, nor the global Date's own
//     signatures, since `new Date(at.toDate())` is no edge. In a test, a call of a package's function that keeps
//     nothing will do, since a matcher says what a library was given. A `toDate` anywhere else, returned from our
//     function or bound to our variable, is reported as kept (toDateKept), and so is libraryDateFromInstant handed
//     by name to a function of the language's own, `instants.map(libraryDateFromInstant)`, where no library is given
//     the list.
//
// Each edge is a member of Instant's, asked of the checker by name off the type of the value Instant's module exports
// and off the type of an instant, at the call. Where the program's Instant has no fromDate, or no toDate, that edge
// doesn't exist: a Date there is reported as any other use is, never left alone, and a note names the missing member.
//
// # The platform's Date's home
//
// Where the program's `paths` map `@nexus/source/time/NativeDate` to a file, that file is the one that names Date for
// everyone else (#2vs583n). It is left alone, its libraryDateFromInstant is the way out above, and whatever else is
// imported of it is reported (nativeDateImport) in every file but a test (test_material.IsTestMaterial) and
// `@nexus/source/test/TestTripwires`, which stands in for the platform's clock while a test runs. Its Date is typed so
// narrowly that a test holding one holds no Date by type, so its import is the only place a use can be seen. A name
// re-exported is an import of it, and an import that takes the whole module is reported once.
//
// # Which programs
//
// Only one whose nexus has instants: its `paths` map `@nexus/source/time/Instant` to a file in the program that exports
// the class `Instant`, or a value named `Instant` and a type named `InstantType`, each read through the checker by
// name. The gate asks nothing of Instant's members, so a program is judged on every nexus that has either, however its
// members are named. Those files, with Clock's module, whose capability says which adapters are the clock's, and
// everything they import, are the rule's program fingerprint.
//
// So a program on a nexus without either reads 0, and that 0 says nothing about its Dates. Where such a nexus has an
// Instant module all the same, each file is counted as skipped, with why. cohere:system-inc/base and
// cohere:system-inc/structure turn the rule on at error. A project that still holds a Date turns it off in its own
// Cohere.ts for the files that do, with why. The library sets turn it off with why (library_sets.Offs) until the
// library's code reads 0, since a library keeps no settings file to say its own debt in.
//
// # Which files
//
// Every file, tests among them, but its homes: Instant's module, `@nexus/source/time/Instant`, that module's own
// test, `tests/Instant.Test` beside it, and `@nexus/source/time/NativeDate`, each told by the name the program's
// `paths` give its file, exactly, so a sibling `InstantHelpers.ts` or another test of the time folder is judged.
//
// # The clock's own edge
//
// The platform's wall clock is read in one place, the clock's adapter: a nexus file exporting what fills Clock's
// capability adapter interface, read through the checker (adapter_interface.IsNexusCapabilityAdapterFile). There the
// read itself is an edge, `Date.now()` and `new Date()` given no argument, each the global Date by its symbol and
// `now` the default library's, bare or through `globalThis`. Every other Date in the file, a field typed Date, a
// `new Date(value)`, `Date.parse`, is judged as anywhere else, since types can't tell the native adapter from a manual
// or simulated one, and those hold an Instant. A file only named like an adapter, or one filling another
// capability's interface, has no such edge.
var CorrectnessNoDate = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-date",

	// Date is known by the symbol its name resolves to, a value's Date by its type, and each edge by the symbols and
	// declarations of the call and the parameter it reaches.
	NeedsTypeChecker: true,

	// Instant's and Clock's modules are where the program's `paths` map their names, and what they export is a read of
	// those files, so their import closure is the program fingerprint. Whether a parameter's declaration is a library's
	// is the default library's identity and the program's module resolution.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsOtherFiles | rule.ReadsDefaultLibrary |
		rule.ReadsModuleResolution,
	ProgramFingerprint: noDateFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// The homes are declined by the names their files are imported by, and a program without Instant whole.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		program := ruleContext.Program
		if isModuleFile(program, noDateHomes, ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}
		judgment := newNoDateJudgment(ruleContext, program, test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(), ruleContext.FilePathFromRoot(), ruleContext.TestsRoutes()))
		if !judgment.instants.judgesProgram() {
			return nil
		}
		judgment.readsWallClock = adapter_interface.IsNexusCapabilityAdapterFile(ruleContext, noDateClockCapability)
		return rule.Listeners{
			ast.KindSourceFile:               func(*ast.Node) { judgment.checkHomeImports() },
			ast.KindIdentifier:               judgment.checkIdentifier,
			ast.KindPropertyAccessExpression: judgment.checkValue,
			ast.KindElementAccessExpression:  judgment.checkValue,
			ast.KindCallExpression:           judgment.checkValue,
			ast.KindNewExpression:            judgment.checkValue,
			ast.KindAwaitExpression:          judgment.checkValue,
			ast.KindTaggedTemplateExpression: judgment.checkValue,
		}
	},
}

// noDateFingerprint is the rule's program fingerprint: each file the names of Instant's module, of Clock's and of the
// platform's Date's home map to, and everything those files import.
func noDateFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{
		clockCapabilityModule, instantCapabilityModule, nativeDateModule,
	})
}
