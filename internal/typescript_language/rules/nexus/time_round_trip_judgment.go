package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// How nexus/correctness-no-time-round-trip knows a trip: a maker of a time class handed what the same class's reader of
// the same form gives, with nothing between.

// The rule's finding and the two ways out it suggests, whose wording lives in
// `policy/messages/typescript/correctness-no-time-round-trip.json`.
var (
	timeRoundTripText    = policy.MessageOf("nexus/correctness-no-time-round-trip", "timeRoundTrip")
	timeRoundTripUseHeld = policy.MessageOf("nexus/correctness-no-time-round-trip", "useHeld")
	timeRoundTripSayCut  = policy.MessageOf("nexus/correctness-no-time-round-trip", "sayCut")
)

// The options of the finding's phrases: the class, what the trip does to the value, where the form is held, and whether
// the message names `round`.
var (
	timeRoundTripValues = map[timeKinds]policy.MessageOption{
		timeKindInstant:      timeRoundTripText.Option("value", "instant"),
		timeKindCalendarDate: timeRoundTripText.Option("value", "calendarDate"),
	}
	timeRoundTripExact            = timeRoundTripText.Option("effect", "exact")
	timeRoundTripCutsMilliseconds = timeRoundTripText.Option("effect", "milliseconds")
	timeRoundTripCutsSeconds      = timeRoundTripText.Option("effect", "seconds")
	timeRoundTripDirect           = timeRoundTripText.Option("hold", "direct")
	timeRoundTripThroughConst     = timeRoundTripText.Option("hold", "const")
	timeRoundTripNoCut            = timeRoundTripText.Option("cut", "none")
	timeRoundTripRound            = timeRoundTripText.Option("cut", "round")
)

// timeMemberRound is Instant's member that says a cut.
const timeMemberRound = "round"

// timeForm is a form a time class turns its value into and makes one back from.
type timeForm struct {
	// kind is the class, and readers its members that give the form.
	kind    timeKinds
	readers []string
	// words is the message's name for the form, and effect what a trip through it does to the value.
	words  policy.MessageOption
	effect policy.MessageOption
	// smallestUnit is the unit `round` takes to cut what the form cuts, empty where the form holds every digit.
	smallestUnit string
}

// timeFormsByMaker is each form by the static member that makes a value from it.
var timeFormsByMaker = map[string]timeForm{
	"fromNanosecondsSinceUnixEpoch": {
		kind:    timeKindInstant,
		readers: []string{"toNanosecondsSinceUnixEpoch"},
		words:   timeRoundTripText.Option("form", "nanoseconds"),
		effect:  timeRoundTripExact,
	},
	instantFromMillisecondsSinceUnixEpoch: {
		kind:         timeKindInstant,
		readers:      []string{instantToMillisecondsSinceUnixEpoch},
		words:        timeRoundTripText.Option("form", "milliseconds"),
		effect:       timeRoundTripCutsMilliseconds,
		smallestUnit: "Millisecond",
	},
	"fromSecondsSinceUnixEpoch": {
		kind:         timeKindInstant,
		readers:      []string{"toSecondsSinceUnixEpoch"},
		words:        timeRoundTripText.Option("form", "seconds"),
		effect:       timeRoundTripCutsSeconds,
		smallestUnit: "Second",
	},
	instantFromRfc3339DateTime: {
		kind:    timeKindInstant,
		readers: []string{"toRfc3339DateTime", jsonSerializationMethod},
		words:   timeRoundTripText.Option("form", "rfc3339DateTime"),
		effect:  timeRoundTripExact,
	},
	"fromDaysSinceUnixEpoch": {
		kind:    timeKindCalendarDate,
		readers: []string{"toDaysSinceUnixEpoch"},
		words:   timeRoundTripText.Option("form", "days"),
		effect:  timeRoundTripExact,
	},
	"fromIso8601Date": {
		kind:    timeKindCalendarDate,
		readers: []string{"toIso8601Date", jsonSerializationMethod},
		words:   timeRoundTripText.Option("form", "iso8601Date"),
		effect:  timeRoundTripExact,
	},
}

// timeComparisons are a time class's members that compare its value with the one they are handed.
var timeComparisons = []string{timeMemberEquals, timeMemberCompare, timeMemberIsBefore, timeMemberIsAfter}

// The module nexus's deep comparison lives in, as every file imports it, and the function it exports.
const (
	deepStrictEqualModule = "@nexus/source/types/DeepStrictEqual"
	deepStrictEqualName   = "deepStrictEqual"
)

// valueKeepers are the wrappers that hand on the value they are given.
const valueKeepers = ast.OEKParentheses | ast.OEKAssertions

// timeRoundTripKinds are the classes judged, whose modules the rule's program fingerprint holds.
const timeRoundTripKinds = timeKindInstant | timeKindCalendarDate

// timeRoundTripJudgment is one file's state: the program's Instant and CalendarDate.
type timeRoundTripJudgment struct {
	ruleContext rule.Context
	program     rule.Program
	time        *timeValueJudgment
}

// newTimeRoundTripJudgment is a file's judgment. program is the rule's own, handed in by name so each rule declares
// what this reads of it.
func newTimeRoundTripJudgment(ruleContext rule.Context, program rule.Program) *timeRoundTripJudgment {
	judgment := newTimeValueJudgment(ruleContext, program, timeRoundTripKinds)
	judgment.askedAtHome = timeRoundTripKinds
	return &timeRoundTripJudgment{ruleContext: ruleContext, program: program, time: judgment}
}

// judgesProgram says whether the program's nexus has either class, and records each module that is there and exports no
// class the rule can read: the file skipped where neither class is left to judge, and otherwise a note.
func (judgment *timeRoundTripJudgment) judgesProgram() bool {
	isInstantUnread := !judgment.time.hasInstant() && judgment.time.capability.programHasModule()
	isCalendarDateUnread := judgment.time.classOf(timeKindCalendarDate) == nil && newCapabilityJudgment(
		judgment.ruleContext, judgment.program, calendarDateModule, calendarDateClassName).programHasModule()
	if len(judgment.time.classes) == 0 {
		switch {
		case isInstantUnread:
			judgment.ruleContext.Skip("nexus's Instant module exports no class Instant")
		case isCalendarDateUnread:
			judgment.ruleContext.Skip("nexus's CalendarDate module exports no class CalendarDate")
		}
		return false
	}
	if isInstantUnread {
		judgment.ruleContext.Note("Instant not judged: its module exports no class Instant")
	}
	if isCalendarDateUnread {
		judgment.ruleContext.Note("CalendarDate not judged: its module exports no class CalendarDate")
	}
	return true
}

// check reports a call that is a trip no assertion judges.
func (judgment *timeRoundTripJudgment) check(node *ast.Node) {
	form, isMaker := judgment.formMade(node)
	if !isMaker || len(node.Arguments()) == 0 {
		return
	}
	argument := ast.SkipOuterExpressions(node.Arguments()[0], valueKeepers)
	reader := judgment.readerOf(argument, form)
	var held *ast.Node
	if reader == nil {
		held = judgment.constRead(argument)
		if held == nil {
			return
		}
		reader = judgment.readerOf(ast.SkipOuterExpressions(held.Initializer(), valueKeepers), form)
		// How often the const is read walks the whole file, so it is asked last.
		if reader == nil || !judgment.isReadOnce(held) {
			return
		}
	}
	if judgment.isJudgedByAssertion(node, form.kind) {
		return
	}
	judgment.report(node, reader, form, held)
}

// formMade is the form a call makes a time value from, and false where the call is no maker. The member is asked by its
// text first, so the checker is asked only about a call spelled like one, and then its receiver must be the class
// itself.
func (judgment *timeRoundTripJudgment) formMade(call *ast.Node) (timeForm, bool) {
	callee := ast.SkipOuterExpressions(call.Expression(), valueKeepers)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return timeForm{}, false
	}
	form, isNamed := timeFormsByMaker[callee.Name().Text()]
	if !isNamed {
		return timeForm{}, false
	}
	class := judgment.time.classOf(form.kind)
	if class == nil {
		return timeForm{}, false
	}
	typeChecker := judgment.ruleContext.TypeChecker
	constructorType := typeChecker.GetTypeOfSymbol(checker.SymbolOfType(class.instanceType))
	return form, typeChecker.GetTypeAtLocation(callee.Expression()) == constructorType
}

// readerOf is the member an expression calls to turn a value of the form's class into the form, `at.toJSON`, and nil
// where it calls none.
func (judgment *timeRoundTripJudgment) readerOf(expression *ast.Node, form timeForm) *ast.Node {
	if expression.Kind != ast.KindCallExpression {
		return nil
	}
	return judgment.memberCalled(expression, form.readers, form.kind)
}

// memberCalled is the callee of a call to one of members on a value of the time class kind, and nil where it calls
// anything else. A value that may be of another class as well is none, since the member may be the other's.
func (judgment *timeRoundTripJudgment) memberCalled(call *ast.Node, members []string, kind timeKinds) *ast.Node {
	callee := ast.SkipOuterExpressions(call.Expression(), valueKeepers)
	if callee.Kind != ast.KindPropertyAccessExpression || !slices.Contains(members, callee.Name().Text()) ||
		judgment.time.kindsOf(callee.Expression()) != kind {
		return nil
	}
	return callee
}

// constRead is the declaration of the const an expression names, one of this file with a value and not exported, and
// nil where it names none.
func (judgment *timeRoundTripJudgment) constRead(expression *ast.Node) *ast.Node {
	if expression.Kind != ast.KindIdentifier {
		return nil
	}
	symbol := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(expression)
	if symbol == nil {
		return nil
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || declaration.Initializer() == nil ||
		!ast.IsVarConst(declaration) || ast.GetSourceFileOfNode(declaration) != judgment.ruleContext.SourceFile ||
		ast.GetCombinedModifierFlags(declaration)&ast.ModifierFlagsExport != 0 {
		return nil
	}
	return declaration
}

// isReadOnce says whether the file reads a const once, a shorthand property and a local export each being a read.
func (judgment *timeRoundTripJudgment) isReadOnce(declaration *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	name := declaration.Name()
	symbol := typeChecker.GetSymbolAtLocation(name)
	reads := 0
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node != name && node.Text() == name.Text() &&
			reference.ReadSymbol(typeChecker, node) == symbol {
			reads++
		}
		return reads > 1 || node.ForEachChild(visit)
	}
	judgment.ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return reads == 1
}

// isJudgedByAssertion says whether a trip is what an assertion judges: an argument of nexus's Assert, or of a
// comparison that is itself an argument of one.
func (judgment *timeRoundTripJudgment) isJudgedByAssertion(trip *ast.Node, kind timeKinds) bool {
	call := callHanded(trip)
	if call == nil {
		return false
	}
	return judgment.isAssertCall(call) ||
		judgment.isComparison(call, kind) && judgment.isAssertCall(callHanded(call))
}

// callHanded is the call an expression is an argument of, through any wrapper that keeps its value, and nil where it is
// none's. An expression a call calls gives that call too, which is no member's, so no caller takes it for one.
func callHanded(expression *ast.Node) *ast.Node {
	outer := expression
	for ast.IsOuterExpression(outer.Parent, valueKeepers) {
		outer = outer.Parent
	}
	if outer.Parent.Kind != ast.KindCallExpression {
		return nil
	}
	return outer.Parent
}

// isAssertCall says whether a call is to a member of nexus's Assert, one the checker resolves.
func (judgment *timeRoundTripJudgment) isAssertCall(call *ast.Node) bool {
	if call == nil {
		return false
	}
	callee := ast.SkipOuterExpressions(call.Expression(), valueKeepers)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	typeChecker := judgment.ruleContext.TypeChecker
	return rule.ExportNameIn(typeChecker, callee.Expression(), consistencyRequireAssertReasonModule) == "Assert" &&
		typeChecker.GetSymbolAtLocation(callee.Name()) != nil
}

// isComparison says whether a call compares two values of the time class kind: a member of the class that does, or
// nexus's deepStrictEqual.
func (judgment *timeRoundTripJudgment) isComparison(call *ast.Node, kind timeKinds) bool {
	return judgment.memberCalled(call, timeComparisons, kind) != nil || rule.ExportNameIn(
		judgment.ruleContext.TypeChecker, call.Expression(), deepStrictEqualModule) == deepStrictEqualName
}

// report reports a trip with both ways out in its message. held is the const the form is held in, nil where the maker
// is handed the reader's call itself, the one shape the ways out are suggested on.
func (judgment *timeRoundTripJudgment) report(trip *ast.Node, reader *ast.Node, form timeForm, held *ast.Node) {
	class := judgment.time.classOf(form.kind)
	values := map[string]string{"class": class.name}
	hold, cut := timeRoundTripDirect, timeRoundTripNoCut
	if held != nil {
		hold = timeRoundTripThroughConst
		values["name"] = held.Name().Text()
	}
	saysCut := form.smallestUnit != "" &&
		judgment.ruleContext.TypeChecker.GetPropertyOfType(class.instanceType, timeMemberRound) != nil
	if saysCut {
		cut = timeRoundTripRound
		values["unit"] = form.smallestUnit
	}
	message := rule.Message{
		Id: timeRoundTripText.Id,
		Description: timeRoundTripText.Render(values, timeRoundTripValues[form.kind], form.words, form.effect, hold,
			cut),
	}
	value := reader.Expression()
	if held != nil || ast.IsOptionalChain(reader) || judgment.holdsCommentBeside(trip, value) {
		judgment.ruleContext.ReportNode(trip, message)
		return
	}
	suggestions := []rule.Suggestion{judgment.suggestion(trip, timeRoundTripUseHeld,
		map[string]string{"class": class.name}, judgment.ruleContext.NodeText(value))}
	if saysCut {
		suggestions = append(suggestions, judgment.suggestion(trip, timeRoundTripSayCut,
			map[string]string{"unit": form.smallestUnit}, judgment.ruleContext.NodeText(value)+"."+timeMemberRound+
				"({ smallestUnit: '"+form.smallestUnit+"', roundingMode: 'Floor' })"))
	}
	judgment.ruleContext.ReportNodeWithSuggestions(trip, message, suggestions...)
}

// suggestion is one way out, written over the whole trip.
func (judgment *timeRoundTripJudgment) suggestion(
	trip *ast.Node,
	text policy.MessageHandle,
	values map[string]string,
	written string,
) rule.Suggestion {
	return rule.Suggestion{
		Message: rule.Message{Id: text.Id, Description: text.Render(values)},
		Fixes:   []rule.Fix{judgment.ruleContext.ReplaceNode(trip, written)},
	}
}

// holdsCommentBeside says whether a trip holds a comment outside the value it is made of, one that writing the value
// over the trip would delete.
func (judgment *timeRoundTripJudgment) holdsCommentBeside(trip *ast.Node, value *ast.Node) bool {
	tripRange := rule.TokenRange(judgment.ruleContext.SourceFile, trip)
	valueRange := rule.TokenRange(judgment.ruleContext.SourceFile, value)
	return slices.ContainsFunc(comments.ForFile(judgment.ruleContext), func(comment comments.Comment) bool {
		return tripRange.Pos() <= comment.Range.Pos() && comment.Range.End() <= tripRange.End() &&
			(comment.Range.Pos() < valueRange.Pos() || valueRange.End() < comment.Range.End())
	})
}
