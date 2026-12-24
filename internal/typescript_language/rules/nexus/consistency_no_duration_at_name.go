package nexus

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// durationAtNameText is the rule's one message, whose wording lives in
// `policy/messages/typescript/consistency-no-duration-at-name.json`.
var durationAtNameText = policy.MessageOf("nexus/consistency-no-duration-at-name", "durationAtName")

// The options of the message's phrases: whether the name holds a Duration alone or beside an instant, whether the
// program has an instant to name, and which of nexus's StopWatch and Deadline it exports.
var (
	durationAtNameAlone         = durationAtNameText.Option("holds", "alone")
	durationAtNameBeside        = durationAtNameText.Option("holds", "beside")
	durationAtNameInstant       = durationAtNameText.Option("moment", "program")
	durationAtNameNoInstant     = durationAtNameText.Option("moment", "none")
	durationAtNameStopWatch     = durationAtNameText.Option("reading", "stopWatch")
	durationAtNameDeadline      = durationAtNameText.Option("reading", "deadline")
	durationAtNameBothReadings  = durationAtNameText.Option("reading", "both")
	durationAtNamePlainReadings = durationAtNameText.Option("reading", "neither")
)

// deadlineModule is the module nexus's Deadline lives in, as every file imports it, and deadlineName the class.
const (
	deadlineModule = "@nexus/source/time/Deadline"
	deadlineName   = "Deadline"
)

// momentWord is the word that says, as a name's last, that the name is a moment.
const momentWord = "at"

// ConsistencyNoDurationAtName holds Kirk's rule on names of a moment (#0ady0hp): a name ending in At says when, so it
// holds an Instant and never a Duration, which says how long.
//
//	valid:   interface RowInterface { createdAt: Instant }
//	valid:   interface RowInterface { age: Duration }
//	valid:   interface RequestInterface { responseTime: Duration; expiresIn: Duration }
//	valid:   const at = Duration.fromSeconds(1)              (At alone ends no name)
//	valid:   interface PulseInterface { heartbeat: Duration } (beat is no At)
//	invalid: interface RowInterface { createdAt: Duration }
//	invalid: interface RowInterface { expiresAt?: Duration | null }
//	invalid: const startedAt = clock.monotonicDuration()
//	valid:   const RowFields = { createdAt: Schema.instant(), age: Schema.duration() }
//	invalid: const RowFields = { createdAt: Schema.duration() }
//
// It is a rule of its own beside nexus/consistency-require-time-unit, which asks what a bare number of time should be.
// That one is about a value with no unit, and its words are every time word. This one is about a value whose type
// already says which kind of time it is, and a name that says the other.
//
// # What it reports
//
// A declaration of the file's own whose last word is At, read by the house's word split (file_name_words.WordsOf), so
// `createdAt` and a const `STARTED_AT` end in it and `flat`, `format` and `at` alone don't, and whose type is nexus's
// Duration.
// The declarations are require-time-unit's (declaredTimeNameListeners): a property, a private field, a getter, a
// parameter, a `const` or `let`, a renaming or array binding, and a key of a literal. A name that repeats one declared
// elsewhere, a setter beside its getter, a member its base declares, a key its contextual type gives, a member typed
// `RowInterface['createdAt']` under that same name, is judged there, once, and one a library or an External type
// declares is never ours, nor is a member that opens with a capital, another vocabulary's word, or a
// key of a value a test makes up for a parameter that declares nothing of it (isMadeUpTestKey).
//
// A schema's field, `createdAt: Schema.duration()`, is judged as the member it declares is, by what it holds
// (schema_field_reader.go). One that takes another field under its name is judged at that one, and one that gives it a
// name of its own, `endedAt: RetryFields.timeout`, is reported under its own, which is the wrong one wherever its value
// comes from. require-time-unit reports a field only where all it holds is a number, so the two never report one field.
//
// Duration is the class the program's `@nexus/source/time/Duration` exports, known by its symbol, so a class of that
// name declared anywhere else is none, and an alias of it, a subclass, a type parameter it bounds and an intersection
// with it are. `undefined` and `null` are taken off first. A Duration beside an instant, `Duration | Instant`, is
// reported, since the name is wrong for one of the two. A Duration beside anything else, a number or a Date, is left
// alone, as `any` is.
//
// A reading of a monotonic clock, how long since some start nobody chose, is a Duration as well, and is reported under
// an At name like any other: no one can say when it was.
//
// # The message
//
// It gives the ways out: hold the instant, name the length, or, for a monotonic reading, time the work with StopWatch,
// wait with Deadline, or say reading in the name. Instant, StopWatch and Deadline are named only where the program's
// nexus exports them.
//
// # No fix
//
// An instant in place of a Duration is another value, and a rename is a choice of words that moves every use, across
// files the rule doesn't see.
//
// # Which programs
//
// One whose `paths` map `@nexus/source/time/Duration` to a file in the program that exports the class. A module there
// that exports no such class is a nexus the rule can't read, so each file is counted as skipped, with why, and the
// run's 0 is never read as a clean one. A program with no such module is one the rule isn't about.
//
// # Which files
//
// Every file, tests among them, and nexus's own time modules too, since a class names its values as any file does.
var ConsistencyNoDurationAtName = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-no-duration-at-name",

	// A Duration is known by its type.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// The modules' files are where the program's `paths` map their names, a compiler option, and what they export is a
	// read of those other files, so their import closure is the program fingerprint. Whose a name is asks which types
	// the default library declares.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: durationAtNameFingerprint,

	// A program whose nexus has no Duration is declined whole.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		program := ruleContext.Program
		// Instant is asked about beside Duration, since a union holding a kind nobody asked about reads as no time.
		judgment := newTimeValueJudgment(ruleContext, program, timeKindDuration|timeKindInstant)
		judgment.askedAtHome = timeKindDuration | timeKindInstant
		if judgment.classOf(timeKindDuration) == nil {
			if newCapabilityJudgment(ruleContext, program, durationModule, durationClassName).programHasModule() {
				ruleContext.Skip("nexus's Duration module exports no class Duration")
			}
			return nil
		}
		fields := newSchemaFieldReader(program, ruleContext.TypeChecker)
		kindsOfField := func(node *ast.Node) timeKinds { return judgment.kindsOfTypes(fields.typesHeld(node)) }
		return declaredTimeNameListeners(ruleContext, program, ruleContext.FilePathFromRoot(), declaredTimeName{
			saysTime:       endsInAt,
			holdsWrongType: func(node *ast.Node) bool { return holdsDuration(judgment.kindsOfName(node)) },
			holdsWrongField: func(node *ast.Node) bool {
				return holdsDuration(kindsOfField(node)) && !fields.repeatsSource(node)
			},
			report: func(node *ast.Node, name string) {
				// A field's own type is its schema's, so what it holds is asked first.
				kinds := kindsOfField(node)
				if kinds == 0 {
					kinds = judgment.kindsOfName(node)
				}
				ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), rule.Message{
					Id:          durationAtNameText.Id,
					Description: durationAtNameSays(judgment, kinds, name),
				})
			},
		})
	},
}

// durationAtNameFingerprint is the rule's program fingerprint: each file the modules of Duration, Instant, StopWatch
// and Deadline map to, and everything those files import.
func durationAtNameFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program,
		[]string{durationModule, clockStopWatchModule, deadlineModule, instantCapabilityModule})
}

// endsInAt is whether a name's last word is At with a word before it, so `at` alone, which says no moment of anything,
// is none.
func endsInAt(name string) bool {
	words := file_name_words.WordsOf(name)
	return len(words) > 1 && strings.EqualFold(words[len(words)-1], momentWord)
}

// holdsDuration is whether a value of kinds is a Duration, alone or beside an instant as the program holds one.
func holdsDuration(kinds timeKinds) bool {
	return kinds&timeKindDuration != 0 && kinds&^(timeKindDuration|timeKindInstant|timeKindInstantNumber) == 0
}

// durationAtNameSays is the message for a name that holds a value of kinds, each of nexus's classes named only where
// the program's nexus has it. StopWatch and Deadline are looked for here, on a finding, so a file with none never asks.
func durationAtNameSays(judgment *timeValueJudgment, kinds timeKinds, name string) string {
	values := map[string]string{"name": name}
	holds, moment := durationAtNameAlone, durationAtNameNoInstant
	if kinds != timeKindDuration {
		holds = durationAtNameBeside
	}
	if judgment.hasInstant() {
		moment = durationAtNameInstant
		values["instant"], values["instantModule"] = instantCapabilityName, instantCapabilityModule
		if judgment.holdsInstantNumbers() {
			values["instant"] = instantTypeName
		}
	}
	exports := func(module string, class string) bool {
		return newCapabilityJudgment(judgment.capability.ruleContext, judgment.program, module, class).
			programHasCapability()
	}
	hasStopWatch := exports(clockStopWatchModule, clockStopWatchName)
	hasDeadline := exports(deadlineModule, deadlineName)
	if hasStopWatch {
		values["stopWatchModule"] = clockStopWatchModule
	}
	if hasDeadline {
		values["deadlineModule"] = deadlineModule
	}
	reading := durationAtNamePlainReadings
	switch {
	case hasStopWatch && hasDeadline:
		reading = durationAtNameBothReadings
	case hasStopWatch:
		reading = durationAtNameStopWatch
	case hasDeadline:
		reading = durationAtNameDeadline
	}
	return durationAtNameText.Render(values, holds, moment, reading)
}
