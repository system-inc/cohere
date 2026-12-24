package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// instantOperatorRule is the rule's name, which its messages are filed under.
const instantOperatorRule = "nexus/correctness-no-instant-operator"

// The rule's messages by id: two time values ordered, subtracted or added, or compared for equality by an operator.
// Equality has an id of its own, so a census weighs it apart from the others.
const (
	instantOrderId      = "orderByOperator"
	instantDifferenceId = "differenceByOperator"
	instantIdentityId   = "identityComparison"
)

// instantOperatorTexts are the rule's messages by id, whose wording lives in
// `policy/messages/typescript/correctness-no-instant-operator.json`.
var instantOperatorTexts = map[string]policy.MessageHandle{
	instantOrderId:      policy.MessageOf(instantOperatorRule, instantOrderId),
	instantDifferenceId: policy.MessageOf(instantOperatorRule, instantDifferenceId),
	instantIdentityId:   policy.MessageOf(instantOperatorRule, instantIdentityId),
}

// The options of the messages' phrases: how an operator orders two values, by whether each turns into a number or, as a
// class with no `valueOf` does, into text; what `-` and `+` answer; what equality asks; and whether the values are
// Dates to take in first.
var (
	instantOrderByNumber    = instantOperatorTexts[instantOrderId].Option("order", "number")
	instantOrderByText      = instantOperatorTexts[instantOrderId].Option("order", "text")
	instantDifferenceNumber = instantOperatorTexts[instantDifferenceId].Option("answer", "number")
	instantDifferenceNaN    = instantOperatorTexts[instantDifferenceId].Option("answer", "notANumber")
	instantSumText          = instantOperatorTexts[instantDifferenceId].Option("answer", "text")
	instantIdentityHeld     = instantOperatorTexts[instantIdentityId].Option("identity", "held")
	instantIdentityObject   = instantOperatorTexts[instantIdentityId].Option("identity", "object")
	instantAsksSame         = instantOperatorTexts[instantIdentityId].Option("asks", "same")
	instantAsksLength       = instantOperatorTexts[instantIdentityId].Option("asks", "length")

	// instantOperatorUse is each message's `use` phrase, by whether the two values are Dates.
	instantOperatorUse = map[string]map[bool]policy.MessageOption{
		instantOrderId:      instantOperatorUseOf(instantOrderId),
		instantDifferenceId: instantOperatorUseOf(instantDifferenceId),
		instantIdentityId:   instantOperatorUseOf(instantIdentityId),
	}
)

// instantOperatorUseOf is a message's `use` phrase, by whether the two values are Dates.
func instantOperatorUseOf(id string) map[bool]policy.MessageOption {
	return map[bool]policy.MessageOption{
		true:  instantOperatorTexts[id].Option("use", "dates"),
		false: instantOperatorTexts[id].Option("use", "values"),
	}
}

// The members the messages name, each only where every class of the two values has it.
const (
	timeMemberEquals   = "equals"
	timeMemberCompare  = "compare"
	timeMemberIsBefore = "isBefore"
	timeMemberIsAfter  = "isAfter"
	timeMemberAdd      = "add"
	timeMemberSubtract = "subtract"
)

// instantOperatorIds are the operators the rule reports between two time values, each by the message it reports with.
var instantOperatorIds = map[ast.Kind]string{
	ast.KindLessThanToken:                instantOrderId,
	ast.KindGreaterThanToken:             instantOrderId,
	ast.KindLessThanEqualsToken:          instantOrderId,
	ast.KindGreaterThanEqualsToken:       instantOrderId,
	ast.KindMinusToken:                   instantDifferenceId,
	ast.KindPlusToken:                    instantDifferenceId,
	ast.KindEqualsEqualsEqualsToken:      instantIdentityId,
	ast.KindExclamationEqualsEqualsToken: instantIdentityId,
	ast.KindEqualsEqualsToken:            instantIdentityId,
	ast.KindExclamationEqualsToken:       instantIdentityId,
}

// CorrectnessNoInstantOperator reports two time values compared, subtracted or added by an operator. nexus's six time
// classes, Instant, Duration, CalendarDate, CalendarMonth, CalendarDateTime and TimeOfDay, hold their value
// privately and turn into no number, so `<` orders two of them by the text `[object Object]`, `-` answers NaN, and
// `===` asks whether they are one object, so two of the same value read as different. Two Dates order by the numbers
// they turn into, a unit the line leaves unsaid, and compare by object too. Each class says what each asks: `equals`
// for the same value, `compare` for a sort, and `isBefore` and `isAfter` for which comes first.
//
//	invalid: if (expiresAt < now) { ... }
//	invalid: events.sort((left, right) => left.occurredAt - right.occurredAt);
//	invalid: const isRenewal = renewedAt === expiresAt;
//	invalid: const isSameDay = order.placedOn === order.shippedOn;
//	valid:   if (expiresAt.isBefore(now)) { ... }
//	valid:   events.sort((left, right) => left.occurredAt.compare(right.occurredAt));
//	valid:   const isRenewal = renewedAt.equals(expiresAt);
//	valid:   const isMissing = renewedAt === null;
//	valid:   const isLate = elapsedInMilliseconds > limitInMilliseconds;
//
// # What it reports
//
// A binary `<`, `>`, `<=`, `>=`, `-`, `+`, `===`, `!==`, `==` or `!=` whose two operands are time values that may be of
// one kind: one of the six classes, known by the class nexus's module exports, the `InstantType` of a nexus whose
// Instant is no class, or the global `Date`, known by the symbol the checker resolves, which the default library
// declares. `null` and `undefined` are taken off each type first, so an `Instant | null` compared with an Instant is
// reported, and one compared with `null` itself is not. A union is a time value when every member is, a type parameter
// when its constraint is, an intersection when one of its parts is, and a class or an interface when it is Date or
// extends it. A sort comparator that subtracts two instants is reported by its `-`.
//
// `-` and `+` between two of a class are refused by TypeScript too, whose error says an operand must be a number. The
// rule reports them so the line also names the member that does what was meant. `+` between two Dates is left to
// TypeScript, and between two of the marked bigints to nexus/correctness-no-unitless-instant-number.
//
// # What it leaves alone
//
// Two time values of different kinds, an Instant and a CalendarDate or a Date and an Instant: TypeScript refuses every
// one of these operators between them (TS2365, TS2367, TS2362), and no member compares the two, so there is nothing to
// name.
//
// A time value against a number: the number came from an instant by hand somewhere, a `getTime()` that
// nexus/correctness-no-unitless-instant-number reports, and an `InstantType` under any other arithmetic is that rule's
// too, which leaves `-` between two instants to this one.
//
// # The message
//
// It names the members every class of the two values has, read of the class through the checker, so a Duration, which
// has no `isBefore`, is sent to `compare`, and `equals` gives way to `compare(...) === 0` on a class without it. Two
// Durations compared for equality are sent to `compare(...) === 0` first, the same length, since `equals` holds every
// field the same and 90 minutes is not 1 hour 30 minutes to it, and the message says what each asks. Two Dates are sent
// to Instant's members, with the `Instant.fromDate` that takes each in where Instant has one. On a nexus whose Instant
// is an object of functions, the members are its own, `Instant.isBefore(left, right)`.
//
// # No fix
//
// Which member an order means, before or after, inclusive or not, is the caller's to say, and an equality moved to
// `equals` asks a different question than the one the line asked.
//
// # Which programs
//
// Each class is judged in a program whose `paths` map its nexus module to a file in the program that exports it:
// `@nexus/source/time/Duration`, `CalendarDate`, `CalendarMonth`, `CalendarDateTime` and `TimeOfDay` beside it, and
// Instant at `@nexus/source/time/Instant`. A nexus that names TimeOfDay `CalendarTimeOfDay` is judged by that name. A
// Date is judged in a program whose nexus has the Instant class, or an Instant module exporting a value named `Instant`
// and a type named `InstantType`. The gate asks nothing of any class's members. Those files, and everything they
// import, are the rule's program fingerprint. A class is read as its module exports it, so one declared in another file
// and exported through the module is judged too.
//
// An Instant module that exports neither is a nexus the rule can't read, never one with no instants: a note says
// Instant isn't judged, and each file is counted as skipped where the program has none of the other classes either.
//
// # Which files
//
// Every file, tests and `tests` folders among them, but the modules that declare the classes, where two values are
// compared as the members' own work: nexus's Instant module whole, and each other class's module for that class alone.
// A module is told by the name the program's `paths` give its file, the module's whole name, never by a folder's name,
// so Instant's siblings and a project's own `Instant.ts` are judged.
var CorrectnessNoInstantOperator = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-instant-operator",

	// A time value is known by its type, and `Date` by the symbol its name resolves to.
	NeedsTypeChecker: true,

	// The modules' files are where the program's `paths` map their names, a compiler option, and what they export is a
	// read of those other files, so their import closure is the program fingerprint. Date is the default library's.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: timeClassFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// nexus's Instant modules are declined by the names their files are imported by.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		program := ruleContext.Program
		if isModuleFile(program, []string{instantCapabilityModule}, ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}
		judgment := newTimeValueJudgment(ruleContext, program, timeKindsOfClasses)
		if !judgment.judgesProgram() {
			return nil
		}
		return rule.Listeners{
			ast.KindBinaryExpression: func(node *ast.Node) {
				instantOperatorCheck(judgment, node)
			},
		}
	},
}

// instantOperatorCheck reports a binary expression of one of the rule's operators whose two operands are time values
// that may be of one kind. The operator is read first, so the checker is asked about no other expression.
func instantOperatorCheck(judgment *timeValueJudgment, node *ast.Node) {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind
	id, reported := instantOperatorIds[operator]
	if !reported {
		return
	}
	kinds := judgment.kindsOf(expression.Left)
	if kinds == 0 {
		return
	}
	kinds &= judgment.kindsOf(expression.Right)
	areClasses := kinds&timeKindsOfClasses != 0
	if kinds == 0 || operator == ast.KindPlusToken && !areClasses {
		return
	}
	ruleContext := judgment.capability.ruleContext
	members, module := instantOperatorMembers(judgment, kinds, operator)
	areDatesToTakeIn := kinds == timeKindDate && judgment.instantHas(noDateFromDate)
	values := map[string]string{
		"operator": ruleContext.NodeText(expression.OperatorToken),
		"values":   instantOperatorValues(judgment, kinds),
		"members":  members,
		"module":   module,
	}
	options := []policy.MessageOption{
		instantOperatorSays(operator, areClasses),
		instantOperatorUse[id][areDatesToTakeIn],
	}
	if id == instantIdentityId {
		asks := instantAsksSame
		sameLength, hasCompare := judgment.memberOfEvery(kinds, timeMemberCompare, "left", "right")
		sameFields, hasEquals := judgment.memberOfEvery(kinds, timeMemberEquals, "left", "right")
		if kinds == timeKindDuration && hasCompare && hasEquals {
			asks = instantAsksLength
			values["members"], values["equals"] = "`"+sameLength+" === 0`", sameFields
		}
		options = append(options, asks)
	}
	ruleContext.ReportNode(node, rule.Message{
		Id:          id,
		Description: instantOperatorTexts[id].Render(values, options...),
	})
}

// instantOperatorSays is what an operator does with two time values, as its message says it: areClasses is whether they
// are of nexus's classes, which turn into text or NaN where a Date or a marked bigint turns into its number.
func instantOperatorSays(operator ast.Kind, areClasses bool) policy.MessageOption {
	switch instantOperatorIds[operator] {
	case instantOrderId:
		if areClasses {
			return instantOrderByText
		}
		return instantOrderByNumber
	case instantIdentityId:
		if areClasses {
			return instantIdentityObject
		}
		return instantIdentityHeld
	}
	switch {
	case operator == ast.KindPlusToken:
		return instantSumText
	case areClasses:
		return instantDifferenceNaN
	}
	return instantDifferenceNumber
}

// instantOperatorValues is what the message calls two values of kinds: "Dates", "instants", "`Duration` values".
func instantOperatorValues(judgment *timeValueJudgment, kinds timeKinds) string {
	switch {
	case kinds == timeKindDate:
		return "Dates"
	case kinds&timeKindsOfClasses == 0:
		return "instants"
	case kinds&timeKindDate != 0:
		return "time values"
	}
	names, _ := judgment.namesOf(kinds)
	return eitherOf(names) + " values"
}

// instantOperatorMembers is the members the message names for an operator between two values of kinds, each one every
// class among them has, and the module of the first class. Dates and marked bigints are sent to Instant's.
func instantOperatorMembers(judgment *timeValueJudgment, kinds timeKinds, operator ast.Kind) (string, string) {
	wanted := []string{timeMemberIsBefore, timeMemberIsAfter, timeMemberCompare}
	switch {
	case instantOperatorIds[operator] == instantIdentityId:
		wanted = []string{timeMemberEquals}
	case kinds == timeKindDuration && operator == ast.KindPlusToken:
		wanted = []string{timeMemberAdd}
	case kinds == timeKindDuration && operator == ast.KindMinusToken:
		wanted = []string{timeMemberSubtract}
	}
	ways := []string{}
	for _, member := range wanted {
		if way, has := judgment.memberOfEvery(kinds, member, "left", "right"); has {
			ways = append(ways, way)
		}
	}
	names, module := judgment.namesOf(kinds)
	if len(ways) > 0 {
		return eitherOf(ways), module
	}
	if way, has := judgment.memberOfEvery(kinds, timeMemberCompare, "left", "right"); has {
		// Asked for equality of a class with no `equals`, or for a sum of one with no `add`.
		if instantOperatorIds[operator] == instantIdentityId {
			way += " === 0"
		}
		return eitherOf([]string{way}), module
	}
	return "a member of " + eitherOf(names), module
}
