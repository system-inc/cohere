package nexus

import (
	"math"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// instantCapabilityJudgment is one file's state: nexus's Instant, read of the program on the first `Date`-shaped name,
// since most files have none.
type instantCapabilityJudgment struct {
	capability *capabilityJudgment
	// program is the rule's own, handed in by name: whether a value is the default library's is a read of it.
	program rule.Program
}

// instantReplacement is the edit that writes a call through Instant over a Date made outside it, joined with the import
// `Instant` needs: the call as a message names it, and the types it may return, read off the Instant it reaches.
type instantReplacement struct {
	edit        rule.Fix
	call        string
	returnTypes []*checker.Type
}

// checkNew reports `new Date(value)` given one argument or more, but one that is provably no instant; `new Date()`
// with none reads the clock and is nexus/correctness-require-clock's.
func (judgment *instantCapabilityJudgment) checkNew(node *ast.Node) {
	expression := node.AsNewExpression()
	if expression.Arguments == nil || len(expression.Arguments.Nodes) == 0 {
		return
	}
	if !judgment.capability.isGlobal(ast.SkipParentheses(expression.Expression), "Date") {
		return
	}
	if judgment.isGivenNoInstant(expression.Arguments.Nodes) {
		// An invalid Date names no instant, so Instant has nothing to make in its place.
		return
	}
	if len(expression.Arguments.Nodes) != 1 {
		// Two or more are the parts of a wall-clock time in the host's zone, which no literal makes exact.
		judgment.report(node, instantMade, nil, "")
		return
	}
	argument := ast.SkipParentheses(expression.Arguments.Nodes[0])
	switch argument.Kind {
	case ast.KindStringLiteral:
		if !isZonedDateTimeText(argument.Text()) {
			judgment.report(node, instantMade, nil, "no fix: text that isn't RFC 3339 naming its zone")
			return
		}
		if missing := judgment.missingMember(node, instantFromRfc3339DateTime); missing != "" {
			judgment.report(node, instantMade, nil, missing)
			return
		}
		judgment.report(node, instantMade, judgment.replacedWith(node, instantFromRfc3339DateTime,
			judgment.capability.ruleContext.NodeText(argument)), "")
	case ast.KindNumericLiteral:
		value, numeric := numericLiteralValue(argument.Text())
		if !numeric || math.IsInf(value, 0) || math.IsNaN(value) {
			judgment.report(node, instantMade, nil, "no fix: a number that names no instant")
			return
		}
		if missing := judgment.missingMember(node, instantFromMillisecondsSinceUnixEpoch); missing != "" {
			judgment.report(node, instantMade, nil, missing)
			return
		}
		judgment.report(node, instantMade, judgment.replacedWith(node, instantFromMillisecondsSinceUnixEpoch,
			judgment.capability.ruleContext.NodeText(argument)), "")
	case ast.KindCallExpression:
		if !judgment.isDateMember(argument, "UTC") {
			judgment.report(node, instantMade, nil, "")
			return
		}
		judgment.reportUtc(node, argument)
	default:
		judgment.report(node, instantMade, nil, "")
	}
}

// noInstantGlobals are the default library's globals that hold no instant, each by its name.
var noInstantGlobals = map[string]bool{"NaN": true, "Infinity": true}

// noInstantNumberMembers are the default library's members of Number that hold no instant, each by its name.
var noInstantNumberMembers = map[string]bool{"NaN": true, "POSITIVE_INFINITY": true, "NEGATIVE_INFINITY": true}

// isGivenNoInstant says whether a `new Date` is given exactly one argument and that argument provably holds no
// instant, so the Date it makes is invalid on purpose.
func (judgment *instantCapabilityJudgment) isGivenNoInstant(arguments []*ast.Node) bool {
	return len(arguments) == 1 && judgment.isNoInstant(arguments[0])
}

// isNoInstant says whether a value is provably no instant: the default library's `NaN` or `Infinity`, or its
// `Number.NaN`, `Number.POSITIVE_INFINITY` or `Number.NEGATIVE_INFINITY`, through any parentheses and any unary minus,
// since either negated is still no instant. Text is never one, whatever it says: what Date reads of a string is the
// engine's parser, so no text is provably no instant.
func (judgment *instantCapabilityJudgment) isNoInstant(node *ast.Node) bool {
	value := ast.SkipParentheses(node)
	switch value.Kind {
	case ast.KindPrefixUnaryExpression:
		unary := value.AsPrefixUnaryExpression()
		return unary.Operator == ast.KindMinusToken && judgment.isNoInstant(unary.Operand)
	case ast.KindIdentifier:
		return noInstantGlobals[value.Text()] && judgment.isDefaultLibraryValue(value)
	case ast.KindPropertyAccessExpression:
		name := value.Name()
		return name.Kind == ast.KindIdentifier && noInstantNumberMembers[name.Text()] &&
			judgment.capability.isGlobal(ast.SkipParentheses(value.Expression()), "Number") &&
			judgment.isDefaultLibraryValue(name)
	}
	return false
}

// isDefaultLibraryValue says whether a name resolves to a symbol the default library declares and no source file does,
// so a local or a parameter of the same name is never one.
func (judgment *instantCapabilityJudgment) isDefaultLibraryValue(name *ast.Node) bool {
	symbol := judgment.capability.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	return rule.IsDeclaredOnlyInDeclarationFiles(symbol) && rule.IsSymbolFromDefaultLibrary(judgment.program, symbol)
}

// reportUtc reports `new Date(Date.UTC(parts...))`, one finding for the pair, fixed to `Instant.fromRfc3339DateTime`
// the instant's text where every part is a literal Date.UTC reads exactly and Instant has that member, and otherwise
// naming `Instant.fromZonedDateTime`.
func (judgment *instantCapabilityJudgment) reportUtc(node *ast.Node, utcCall *ast.Node) {
	call := utcCall.AsCallExpression()
	parts := []float64{}
	for _, part := range call.Arguments.Nodes {
		if part.Kind != ast.KindNumericLiteral {
			judgment.report(node, instantWallClock, nil, "")
			return
		}
		value, numeric := numericLiteralValue(part.Text())
		if !numeric {
			judgment.report(node, instantWallClock, nil, "")
			return
		}
		parts = append(parts, value)
	}
	text, refusal := utcInstantText(parts)
	if refusal != "" {
		judgment.report(node, instantWallClock, nil, refusal)
		return
	}
	if missing := judgment.missingMember(node, instantFromRfc3339DateTime); missing != "" {
		judgment.report(node, instantMade, nil, missing)
		return
	}
	judgment.report(node, instantMade, judgment.replacedWith(node, instantFromRfc3339DateTime, "'"+text+"'"), "")
}

// checkCall reports `Date.parse(text)` and `Date.UTC(parts...)`. A `Date.UTC` that is all a `new Date` is given is
// reported once, with that `new Date`.
func (judgment *instantCapabilityJudgment) checkCall(node *ast.Node) {
	switch {
	case judgment.isDateMember(node, "parse"):
		judgment.reportParse(node)
	case judgment.isDateMember(node, "UTC"):
		if judgment.isAllANewDateIsGiven(node) {
			return
		}
		judgment.report(node, instantWallClock, nil, "")
	}
}

// reportParse reports `Date.parse(text)`, fixed where the text is a literal naming its zone and the program's Instant
// has both members: to `Instant.fromRfc3339DateTime(text).toMillisecondsSinceUnixEpoch()` where the instant it answers
// has the second, and to `Instant.toMillisecondsSinceUnixEpoch(Instant.fromRfc3339DateTime(text))` where Instant does.
// The callee is rewritten and the text left where it stands, so it stays as it was written.
func (judgment *instantCapabilityJudgment) reportParse(node *ast.Node) {
	call := node.AsCallExpression()
	if call.Arguments == nil || len(call.Arguments.Nodes) != 1 ||
		ast.SkipParentheses(call.Arguments.Nodes[0]).Kind != ast.KindStringLiteral {
		judgment.report(node, instantMade, nil, "")
		return
	}
	if !isZonedDateTimeText(ast.SkipParentheses(call.Arguments.Nodes[0]).Text()) {
		judgment.report(node, instantMade, nil, "no fix: text that isn't RFC 3339 naming its zone")
		return
	}
	ruleContext := judgment.capability.ruleContext
	instantType := judgment.capability.capabilityTypeAt(node)
	made := instantCapabilityName + "." + instantFromRfc3339DateTime
	callee := made
	edits := []rule.Fix{ruleContext.InsertAfter(node, "."+instantToMillisecondsSinceUnixEpoch+"()")}
	replacement := &instantReplacement{
		call: made + "(...)." + instantToMillisecondsSinceUnixEpoch,
		returnTypes: chainedReturnTypes(ruleContext.TypeChecker, instantType, instantFromRfc3339DateTime,
			instantToMillisecondsSinceUnixEpoch),
	}
	if len(replacement.returnTypes) == 0 {
		missing := judgment.missingMember(node, instantToMillisecondsSinceUnixEpoch, instantFromRfc3339DateTime)
		if missing != "" {
			judgment.report(node, instantMade, nil, missing)
			return
		}
		callee = instantCapabilityName + "." + instantToMillisecondsSinceUnixEpoch
		edits = []rule.Fix{
			ruleContext.InsertBefore(call.Arguments.Nodes[0], made+"("),
			ruleContext.InsertAfter(call.Arguments.Nodes[0], ")"),
		}
		replacement.call = callee
		replacement.returnTypes = memberReturnTypes(ruleContext.TypeChecker, instantType,
			instantToMillisecondsSinceUnixEpoch)
	}
	calleeFix, fixable := judgment.capability.fix(ast.SkipParentheses(call.Expression), callee)
	if !fixable {
		// fix noted why.
		judgment.report(node, instantMade, nil, "")
		return
	}
	fix, merged := ruleContext.MergeFixes(append([]rule.Fix{calleeFix}, edits...))
	if !merged {
		judgment.report(node, instantMade, nil, "no fix: the call's edits overlap")
		return
	}
	replacement.edit = fix
	judgment.report(node, instantMade, replacement, "")
}

// isDateMember says whether a call is of member on the global Date, written `Date.member(...)` or through
// `globalThis`.
func (judgment *instantCapabilityJudgment) isDateMember(node *ast.Node, member string) bool {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier ||
		callee.Name().Text() != member {
		return false
	}
	return judgment.capability.isGlobal(ast.SkipParentheses(callee.Expression()), "Date")
}

// isAllANewDateIsGiven says whether a call is the one argument of a `new Date` of the global Date, through any
// parentheses.
func (judgment *instantCapabilityJudgment) isAllANewDateIsGiven(node *ast.Node) bool {
	parent := node.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
		parent = parent.Parent
	}
	if parent == nil || parent.Kind != ast.KindNewExpression {
		return false
	}
	expression := parent.AsNewExpression()
	if expression.Arguments == nil || len(expression.Arguments.Nodes) != 1 ||
		ast.SkipParentheses(expression.Arguments.Nodes[0]) != node {
		return false
	}
	return judgment.capability.isGlobal(ast.SkipParentheses(expression.Expression), "Date")
}

// replacedWith is node rewritten as a call of Instant's member given argument, a literal's own text, so its quotes,
// escapes and digits stay as they were, and nil where the capability offers no fix, which it notes.
func (judgment *instantCapabilityJudgment) replacedWith(
	node *ast.Node,
	member string,
	argument string,
) *instantReplacement {
	edit, fixable := judgment.capability.fix(node, instantCapabilityName+"."+member+"("+argument+")")
	if !fixable {
		return nil
	}
	return &instantReplacement{
		edit: edit,
		call: instantCapabilityName + "." + member,
		returnTypes: memberReturnTypes(judgment.capability.ruleContext.TypeChecker,
			judgment.capability.capabilityTypeAt(node), member),
	}
}

// missingMember is the note for the first of members Instant has no property for, as a fix at node would call it
// (capabilityTypeAt), read of its type through the checker by name, and empty when it has every one.
func (judgment *instantCapabilityJudgment) missingMember(node *ast.Node, members ...string) string {
	instantType := judgment.capability.capabilityTypeAt(node)
	for _, member := range members {
		if judgment.capability.ruleContext.TypeChecker.GetPropertyOfType(instantType, member) == nil {
			return "no fix: Instant has no " + member
		}
	}
	return ""
}

// report reports one Date made outside Instant on node with its message, and its replacement where it has one, a fix
// or a suggestion by the type its call returns (reportReplacement), or the note that says why it has none where refusal
// names one.
func (judgment *instantCapabilityJudgment) report(
	node *ast.Node,
	made instantMaking,
	replacement *instantReplacement,
	refusal string,
) {
	ruleContext := judgment.capability.ruleContext
	options := []policy.MessageOption{}
	if made == instantMade {
		// The program was read before anything is reported, so its Instant's type is known.
		hasParse := ruleContext.TypeChecker.GetPropertyOfType(judgment.capability.capabilityType, instantParse) != nil
		options = append(options, instantOtherWays[hasParse])
	}
	message := rule.Message{
		Id: made.id,
		Description: instantTexts[made.id].Render(map[string]string{"module": judgment.capability.module},
			options...),
	}
	if replacement == nil {
		if refusal != "" {
			ruleContext.Note(refusal)
		}
		ruleContext.ReportNode(node, message)
		return
	}
	reportReplacement(ruleContext, judgment.program, node, message, replacement.edit, replacement.call,
		replacement.returnTypes, instantReplacementTexts)
}
