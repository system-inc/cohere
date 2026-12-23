package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages by id: a number read off an instant, an `InstantType` taken by an operator as the raw number it
// holds, and an Instant of nexus's class taken as a number, which is NaN. Each has an id of its own, so a census weighs
// it apart.
const (
	unitlessInstantNumberId     = "unitlessNumber"
	unitlessInstantArithmeticId = "instantArithmetic"
	unitlessInstantNaNId        = "instantNotANumber"
)

// unitlessInstantNumberTexts are the rule's messages by id, whose wording lives in
// `policy/messages/typescript/correctness-no-unitless-instant-number.json`.
var unitlessInstantNumberTexts = map[string]policy.MessageHandle{
	unitlessInstantNumberId: policy.MessageOf("nexus/correctness-no-unitless-instant-number",
		unitlessInstantNumberId),
	unitlessInstantArithmeticId: policy.MessageOf("nexus/correctness-no-unitless-instant-number",
		unitlessInstantArithmeticId),
	unitlessInstantNaNId: policy.MessageOf("nexus/correctness-no-unitless-instant-number", unitlessInstantNaNId),
}

// unitlessInstantUnits are Instant's members that answer a number in the unit they name, in the order a message names
// them.
var unitlessInstantUnits = []string{instantToMillisecondsSinceUnixEpoch, "toSecondsSinceUnixEpoch"}

// unitlessInstantNumberMethods are the members that read an instant's number.
var unitlessInstantNumberMethods = map[string]bool{"getTime": true, "valueOf": true}

// unitlessInstantBinaryOperators are the binary operators that take an `InstantType` as a raw number, arithmetic and
// bitwise, each written alone or compounded with an assignment.
var unitlessInstantBinaryOperators = map[ast.Kind]bool{
	ast.KindPlusToken:                                    true,
	ast.KindMinusToken:                                   true,
	ast.KindAsteriskToken:                                true,
	ast.KindSlashToken:                                   true,
	ast.KindPercentToken:                                 true,
	ast.KindAsteriskAsteriskToken:                        true,
	ast.KindAmpersandToken:                               true,
	ast.KindBarToken:                                     true,
	ast.KindCaretToken:                                   true,
	ast.KindLessThanLessThanToken:                        true,
	ast.KindGreaterThanGreaterThanToken:                  true,
	ast.KindGreaterThanGreaterThanGreaterThanToken:       true,
	ast.KindPlusEqualsToken:                              true,
	ast.KindMinusEqualsToken:                             true,
	ast.KindAsteriskEqualsToken:                          true,
	ast.KindSlashEqualsToken:                             true,
	ast.KindPercentEqualsToken:                           true,
	ast.KindAsteriskAsteriskEqualsToken:                  true,
	ast.KindAmpersandEqualsToken:                         true,
	ast.KindBarEqualsToken:                               true,
	ast.KindCaretEqualsToken:                             true,
	ast.KindLessThanLessThanEqualsToken:                  true,
	ast.KindGreaterThanGreaterThanEqualsToken:            true,
	ast.KindGreaterThanGreaterThanGreaterThanEqualsToken: true,
}

// unitlessInstantUnaryOperators are the unary operators that take an `InstantType` as a raw number, each with the text
// its message names, written before or after the operand.
var unitlessInstantUnaryOperators = map[ast.Kind]string{
	ast.KindPlusToken:       "+",
	ast.KindMinusToken:      "-",
	ast.KindTildeToken:      "~",
	ast.KindPlusPlusToken:   "++",
	ast.KindMinusMinusToken: "--",
}

// unitlessInstantUncheckedOperators are the unary operators TypeScript lets an Instant of nexus's class under, where it
// refuses `++` and `--` (TS2356).
var unitlessInstantUncheckedOperators = map[ast.Kind]bool{
	ast.KindPlusToken:  true,
	ast.KindMinusToken: true,
	ast.KindTildeToken: true,
}

// CorrectnessNoUnitlessInstantNumber reports a number taken off an instant by hand. An instant is a moment, and a Date
// turns into its milliseconds since the Unix epoch, a unit nothing at the line names, while nexus's Instant holds its
// moment privately and turns into NaN, which no error says. A number leaves an instant through a member named for its
// unit, `toMillisecondsSinceUnixEpoch` or `toSecondsSinceUnixEpoch`.
//
//	invalid: const stamp = Number(renewedAt);
//	invalid: const elapsed = Clock.nowInMilliseconds() - +startedAt;
//	invalid: const renewedAtInMilliseconds = uploadedDate.getTime();
//	invalid: const stamp = uploadedDate.valueOf();
//	invalid: const stamp = uploadedDate?.getTime();
//	invalid: const read = uploadedDate.getTime;
//	invalid: const stamp = uploadedDate['getTime']();
//	valid:   const renewedAtInMilliseconds = renewedAt.toMillisecondsSinceUnixEpoch();
//	valid:   const total = price.valueOf();
//	valid:   const stamp = stopwatch.getTime();
//	valid:   if(value instanceof Date) { return value.getTime(); }   (`value: unknown`, asked)
//
// # What it reports
//
// A read of a Date's `getTime` or `valueOf`, called or not, through a property access or an element access whose key is
// a literal, so `uploadedDate['getTime']()` and a method taken to call later are reported as `uploadedDate.getTime()`
// is. A write to one of them is no read and is left alone. Unary `+date` and `Number(date)` are reported, where
// `Number` is the global by its symbol, written bare or through `globalThis`, all under one message.
//
// An instant is a value whose type is nexus's Instant class, known by the class its module exports, the `InstantType`
// of a nexus whose Instant is no class, or the global `Date`, known by the symbol the checker resolves, which the
// default library declares: a local class named Date or Instant, or one that has a method named `getTime`, is never an
// instant. `null` and `undefined` are taken off a type first, so `uploadedDate?.getTime()` is reported. A union is an
// instant when every member is, so a `Date | number` may be no instant and is left alone, a type parameter when its
// constraint is, an intersection when one of its parts is, and a class or an interface when it is Date or extends it.
// `valueOf()` on a number, a string or anything else that isn't an instant is left alone.
//
// # A value only asked
//
// `value.getTime()` is left alone where `value` could be anything and is a Date only because `value instanceof Date`
// was asked and answered yes on every way to the read, as nexus/correctness-no-date leaves it alone (askedDate). Code
// that compares or prints any value holds no instant of ours, so it has none to read through Instant. A value declared
// a Date is reported however it is asked, and so are `Number(value)` and `+value`, which hand the value on.
//
// # An Instant as a number
//
// Under a message of its own, `Number(instant)` and unary `+instant`, `-instant` and `~instant` of nexus's class, the
// four forms that make a number of one and that TypeScript lets through. The class has no `valueOf`, so each reads NaN.
// Every other arithmetic or bitwise operator, `instant * 2`, `instant - 1`, `count += instant` and `instant++` among
// them, is refused by TypeScript whatever the other operand is (TS2356, TS2362, TS2363, TS2365), so it is left to
// TypeScript. So is an Instant joined to text or to a value typed `any` by `+`, which makes text and no number, and is
// `@typescript-eslint/restrict-plus-operands`'s. `instant.valueOf()` answers the instant itself, and no number.
//
// # An InstantType as a raw number
//
// On a nexus whose Instant is no class, an instant is a marked bigint, which TypeScript lets under any operator. Under
// a message of its own, any arithmetic or bitwise operator given one is reported, whatever the other operand is: `+`,
// `-`, `*`, `/`, `%`, `**`, `&`, `|`, `^`, `<<`, `>>` and `>>>`, each alone or compounded with an assignment, and unary
// `+`, `-`, `~`, `++` and `--`. Its nanoseconds are a number only Instant reads, so `instant / 1_000_000n` is a unit
// the line leaves unsaid. A Date never reaches this arm, since TypeScript refuses arithmetic on a Date, and unary `+`
// on a Date is reported as a read. `-` between two instants is nexus/correctness-no-instant-operator's, so it is
// reported there alone.
//
// # No fix
//
// Which member is the caller's, by the unit the number means, and a Date has neither until `Instant.fromDate` takes it
// in.
//
// # Which programs
//
// Only one whose nexus has instants: its `paths` map `@nexus/source/time/Instant` to a file in the program that exports
// the class `Instant`, or a value named `Instant` and a type named `InstantType`, each read through the checker by
// name. The gate asks nothing of Instant's members, and the message names a member only where the program's Instant has
// it. Those files, and everything they import, are the rule's program fingerprint. `Instant` is read as the module
// exports it, so one declared in another file and exported through Instant's module is judged too. Where the program
// has an Instant module that exports neither, each file is counted as skipped, with why.
//
// # Which files
//
// Every file, tests and `tests` folders among them, but nexus's Instant modules themselves, where an instant's number
// is read as the member's own work. Each is told by the name the program's `paths` give its file, the module's whole
// name, never by a folder's name, so Instant's siblings and a project's own `Instant.ts` are judged.
var CorrectnessNoUnitlessInstantNumber = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-unitless-instant-number",

	// An instant is known by its type, and `Number` and `Date` by the symbols their names resolve to.
	NeedsTypeChecker: true,

	// The modules' files are where the program's `paths` map their names, a compiler option, and what they export is a
	// read of those other files, so their import closure is the program fingerprint. Date is the default library's.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: instantCapabilityFingerprint,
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
		judgment := newTimeValueJudgment(ruleContext, program, timeKindInstant)
		if !judgment.judgesProgram() {
			return nil
		}
		asked := newAskedDate(ruleContext, newGlobalDate(ruleContext))
		return rule.Listeners{
			ast.KindPropertyAccessExpression: func(node *ast.Node) {
				name := node.Name()
				if name.Kind != ast.KindIdentifier || !unitlessInstantNumberMethods[name.Text()] {
					return
				}
				unitlessInstantNumberCheckRead(judgment, asked, node, name.Text())
			},
			ast.KindElementAccessExpression: func(node *ast.Node) {
				key := ast.SkipParentheses(node.AsElementAccessExpression().ArgumentExpression)
				if key == nil || !ast.IsStringLiteralLike(key) || !unitlessInstantNumberMethods[key.Text()] {
					return
				}
				unitlessInstantNumberCheckRead(judgment, asked, node, key.Text())
			},
			ast.KindCallExpression: func(node *ast.Node) {
				unitlessInstantNumberCheckNumberCall(judgment, node)
			},
			ast.KindPrefixUnaryExpression: func(node *ast.Node) {
				expression := node.AsPrefixUnaryExpression()
				unitlessInstantNumberCheckUnary(judgment, node, expression.Operator, expression.Operand)
			},
			ast.KindPostfixUnaryExpression: func(node *ast.Node) {
				expression := node.AsPostfixUnaryExpression()
				unitlessInstantNumberCheckUnary(judgment, node, expression.Operator, expression.Operand)
			},
			ast.KindBinaryExpression: func(node *ast.Node) {
				unitlessInstantNumberCheckBinary(judgment, node)
			},
		}
	},
}

// unitlessInstantNumberCheckRead reports a read of member, `getTime` or `valueOf`, off an instant through access, on
// the call that calls it where one does, so the finding spans what reads the number, and on the access where the
// member is taken uncalled. A write to the member is left alone, and so are an Instant of nexus's class, whose
// `valueOf` is every object's and answers the instant itself, and a value that is a Date only because it was asked.
func unitlessInstantNumberCheckRead(
	judgment *timeValueJudgment,
	asked *askedDate,
	access *ast.Node,
	member string,
) {
	if type_checking.IsWriteTarget(access) {
		return
	}
	if kinds := judgment.kindsOf(access.Expression()); kinds == 0 || kinds&timeKindInstant != 0 ||
		asked.isReadOfAsked(passedOn(access.Expression())) {
		return
	}
	parent := access.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
		parent = parent.Parent
	}
	if parent != nil && parent.Kind == ast.KindCallExpression &&
		ast.SkipParentheses(parent.AsCallExpression().Expression) == access {
		unitlessInstantNumberReport(judgment, parent, unitlessInstantNumberId, "read", "`"+member+"()`")
		return
	}
	unitlessInstantNumberReport(judgment, access, unitlessInstantNumberId, "read", "`"+member+"`")
}

// unitlessInstantNumberCheckNumberCall reports `Number(instant)`. The callee's spelling is read first, so the checker
// is asked about no other call.
func unitlessInstantNumberCheckNumberCall(judgment *timeValueJudgment, node *ast.Node) {
	call := node.AsCallExpression()
	callee := ast.SkipParentheses(call.Expression)
	if call.Arguments == nil || len(call.Arguments.Nodes) == 0 || globalNameNode(callee, "Number") == nil ||
		!judgment.capability.isGlobal(callee, "Number") {
		return
	}
	switch kinds := judgment.kindsOf(call.Arguments.Nodes[0]); {
	case kinds&timeKindInstant != 0:
		unitlessInstantNumberReport(judgment, node, unitlessInstantNaNId, "read", "`Number(...)`")
	case kinds != 0:
		unitlessInstantNumberReport(judgment, node, unitlessInstantNumberId, "read", "`Number(...)`")
	}
}

// unitlessInstantNumberCheckUnary reports a unary operator on an instant: any of the raw-number operators on an
// `InstantType`, one TypeScript lets through on an Instant of nexus's class, and `+` on a Date, which reads its
// milliseconds. The operator is read first, so the checker is asked about no other expression.
func unitlessInstantNumberCheckUnary(judgment *timeValueJudgment, node *ast.Node, operator ast.Kind,
	operand *ast.Node) {
	text, raw := unitlessInstantUnaryOperators[operator]
	if !raw {
		return
	}
	switch kinds := judgment.kindsOf(operand); {
	case kinds == timeKindInstantNumber:
		unitlessInstantNumberReport(judgment, node, unitlessInstantArithmeticId, "operator", text)
	case kinds&timeKindInstant != 0 && unitlessInstantUncheckedOperators[operator]:
		unitlessInstantNumberReport(judgment, node, unitlessInstantNaNId, "read", "Unary `"+text+"`")
	case kinds != 0 && kinds&timeKindInstant == 0 && operator == ast.KindPlusToken:
		unitlessInstantNumberReport(judgment, node, unitlessInstantNumberId, "read", "Unary `+`")
	}
}

// unitlessInstantNumberCheckBinary reports an arithmetic or bitwise operator given an `InstantType` operand, but `-`
// between two instants, which nexus/correctness-no-instant-operator reports. In a program whose Instant is a class
// there is none to report, so no operand is asked about.
func unitlessInstantNumberCheckBinary(judgment *timeValueJudgment, node *ast.Node) {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind
	if !unitlessInstantBinaryOperators[operator] || !judgment.holdsInstantNumbers() {
		return
	}
	left := judgment.kindsOf(expression.Left)
	right := judgment.kindsOf(expression.Right)
	if left != timeKindInstantNumber && right != timeKindInstantNumber ||
		operator == ast.KindMinusToken && left&right != 0 {
		return
	}
	unitlessInstantNumberReport(judgment, node, unitlessInstantArithmeticId, "operator",
		judgment.capability.ruleContext.NodeText(expression.OperatorToken))
}

// unitlessInstantNumberReport reports one number taken off an instant on node under the message id, with the one
// value it names, a read or an operator, under key, and the members that name their unit the program's Instant has.
func unitlessInstantNumberReport(judgment *timeValueJudgment, node *ast.Node, id string, key string, value string) {
	ways := []string{}
	for _, unit := range unitlessInstantUnits {
		if way, has := judgment.instantMember(unit, "instant"); has {
			ways = append(ways, way)
		}
	}
	members := eitherOf(ways)
	if len(ways) == 0 {
		members = "a member of `" + instantCapabilityName + "`"
	}
	judgment.capability.ruleContext.ReportNode(node, rule.Message{
		Id: id,
		Description: unitlessInstantNumberTexts[id].Render(map[string]string{
			key:       value,
			"members": members,
			"module":  instantCapabilityModule,
		}),
	})
}
