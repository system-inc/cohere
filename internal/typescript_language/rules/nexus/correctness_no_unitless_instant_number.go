package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages by id: a number read off an instant, and an `InstantType` taken by an operator as the raw number
// it holds. The operator has an id of its own, so a census weighs it apart.
const (
	unitlessInstantNumberId     = "unitlessNumber"
	unitlessInstantArithmeticId = "instantArithmetic"
)

// unitlessInstantNumberTexts are the rule's messages by id, whose wording lives in
// `policy/messages/correctness-no-unitless-instant-number.json`.
var unitlessInstantNumberTexts = map[string]policy.MessageHandle{
	unitlessInstantNumberId: policy.MessageOf("nexus/correctness-no-unitless-instant-number",
		unitlessInstantNumberId),
	unitlessInstantArithmeticId: policy.MessageOf("nexus/correctness-no-unitless-instant-number",
		unitlessInstantArithmeticId),
}

// unitlessInstantNumberDoors are the members of nexus's Instant the messages name, the doors a number leaves an
// instant through, so a program is judged only where its Instant has both.
var unitlessInstantNumberDoors = []string{"toMillisecondsSinceUnixEpoch", "toSecondsSinceUnixEpoch"}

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

// CorrectnessNoUnitlessInstantNumber reports a number taken off an instant by hand, in a unit nothing at the line
// names. An instant is a moment, and the number it turns into is a count in one unit since the Unix epoch: a Date's
// is milliseconds, and nexus's `InstantType` holds nanoseconds, so `Number(instant)`, `instant.valueOf()` and
// `instant / 1_000_000n` answer a count in a unit the reader has to know. A number leaves an instant through a door
// named for its unit, `Instant.toMillisecondsSinceUnixEpoch` or `Instant.toSecondsSinceUnixEpoch`, from
// `@nexus/source/time/Instant`.
//
//	invalid: const renewedAtInMilliseconds = renewedAt.getTime();
//	invalid: const stamp = order.placedAt.valueOf();
//	invalid: const elapsed = Clock.nowInMilliseconds() - +startedAt;
//	invalid: const stamp = Number(renewedAt);
//	invalid: const stamp = renewedAt?.getTime();
//	invalid: const read = renewedAt.getTime;
//	invalid: const stamp = renewedAt['getTime']();
//	invalid: const renewedAtInMilliseconds = renewedAt / 1_000_000n;
//	valid:   const renewedAtInMilliseconds = Instant.toMillisecondsSinceUnixEpoch(renewedAt);
//	valid:   const total = price.valueOf();
//	valid:   const stamp = stopwatch.getTime();
//
// # What it reports
//
// A read of an instant's `getTime` or `valueOf`, called or not, through a property access or an element access whose
// key is a literal, so `renewedAt['getTime']()` and a method taken to call later are reported as `renewedAt.getTime()`
// is. A write to one of them is no read and is left alone. Unary `+instant` and `Number(instant)` are reported, where
// `Number` is the global by its symbol, written bare or through `globalThis`, all under one message.
//
// An instant is a value whose type is nexus's `InstantType`, where the program's Instant module exports one, or the
// global `Date`, known by the symbol the checker resolves, which the default library declares: a local class named
// Date, or one that has a method named `getTime`, is never an instant. `null` and `undefined` are taken off a type
// first, so `renewedAt?.getTime()` is reported. A union is an instant when every member is, so a `Date | number` may
// be no instant and is left alone, a type parameter when its constraint is, an intersection when one of its parts is,
// and a class or an interface when it is Date or extends it. `valueOf()` on a number, a string or anything else that
// isn't an instant is left alone.
//
// # An InstantType as a raw number
//
// Under a message of its own, any arithmetic or bitwise operator given an `InstantType` operand, whatever the other
// operand is: `+`, `-`, `*`, `/`, `%`, `**`, `&`, `|`, `^`, `<<`, `>>` and `>>>`, each alone or compounded with an
// assignment, and unary `+`, `-`, `~`, `++` and `--`. Its nanoseconds are a number only Instant reads, so however the
// type is held, `instant / 1_000_000n` is a unit the line leaves unsaid. A Date never reaches this arm, since
// TypeScript refuses arithmetic on a Date, and unary `+` on a Date is reported as a read. `-` between two instants is
// nexus/correctness-no-instant-operator's, so it is reported there alone.
//
// # No fix
//
// The doors take nexus's `InstantType`, and a `getTime()` today is mostly called on a Date, so rewriting the call
// would hand a door a value of a type it doesn't take. Which door is the caller's, by the unit the number means.
//
// # Which programs
//
// Only one whose nexus has the doors: its `paths` map `@nexus/source/time/Instant` to a file in the program that
// exports `Instant`, a value whose type has `toMillisecondsSinceUnixEpoch` and `toSecondsSinceUnixEpoch`, read through
// the checker by name, so a project on an older nexus is never told to call what its nexus doesn't have. Those files,
// each by its path and its text, are the rule's program fingerprint. `Instant` and `InstantType` are read as the
// module exports them, so one declared in another file and exported through Instant's module is judged, but an edit
// to that other file alone moves no fingerprint, a limit nexus/correctness-require-instant's own read of Instant
// shares.
//
// # Which files
//
// Every file, tests and `tests` folders among them, but nexus's Instant module itself, where an instant's number is
// read as the door's own work. The module is told by the name the program's `paths` give its file, the module's whole
// name, never by a folder's name, so Instant's siblings and a project's own `Instant.ts` are judged.
var CorrectnessNoUnitlessInstantNumber = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-unitless-instant-number",

	// An instant is known by its type, and `Number` and `Date` by the symbols their names resolve to.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and what it exports is a read
	// of that other file, so its text is the program fingerprint. Date is the default library's.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles | rule.ReadsDefaultLibrary,
	ProgramFingerprint: instantCapabilityFingerprint,

	// nexus's Instant module is declined by the name its file is imported by.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		program := ruleContext.Program
		if isInstantHome(program, ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}
		judgment := newInstantValueJudgment(ruleContext, program, unitlessInstantNumberDoors)
		return rule.Listeners{
			ast.KindPropertyAccessExpression: func(node *ast.Node) {
				name := node.Name()
				if name.Kind != ast.KindIdentifier || !unitlessInstantNumberMethods[name.Text()] {
					return
				}
				unitlessInstantNumberCheckRead(judgment, node, name.Text())
			},
			ast.KindElementAccessExpression: func(node *ast.Node) {
				key := ast.SkipParentheses(node.AsElementAccessExpression().ArgumentExpression)
				if key == nil || !ast.IsStringLiteralLike(key) || !unitlessInstantNumberMethods[key.Text()] {
					return
				}
				unitlessInstantNumberCheckRead(judgment, node, key.Text())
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
// member is taken uncalled. A write to the member is left alone.
func unitlessInstantNumberCheckRead(judgment *instantValueJudgment, access *ast.Node, member string) {
	if ast.IsAssignmentTarget(access) || !judgment.isInstant(access.Expression()) {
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
func unitlessInstantNumberCheckNumberCall(judgment *instantValueJudgment, node *ast.Node) {
	call := node.AsCallExpression()
	callee := ast.SkipParentheses(call.Expression)
	if call.Arguments == nil || len(call.Arguments.Nodes) == 0 || globalNameNode(callee, "Number") == nil {
		return
	}
	if judgment.capability.isGlobal(callee, "Number") && judgment.isInstant(call.Arguments.Nodes[0]) {
		unitlessInstantNumberReport(judgment, node, unitlessInstantNumberId, "read", "`Number(...)`")
	}
}

// unitlessInstantNumberCheckUnary reports a unary operator on an instant: any of the raw-number operators on an
// `InstantType`, and `+` on a Date, which reads its milliseconds.
func unitlessInstantNumberCheckUnary(judgment *instantValueJudgment, node *ast.Node, operator ast.Kind,
	operand *ast.Node) {
	text, raw := unitlessInstantUnaryOperators[operator]
	if !raw {
		return
	}
	if judgment.isInstantTypeValue(operand) {
		unitlessInstantNumberReport(judgment, node, unitlessInstantArithmeticId, "operator", text)
		return
	}
	if operator == ast.KindPlusToken && judgment.isInstant(operand) {
		unitlessInstantNumberReport(judgment, node, unitlessInstantNumberId, "read", "Unary `+`")
	}
}

// unitlessInstantNumberCheckBinary reports an arithmetic or bitwise operator given an `InstantType` operand, but `-`
// between two instants, which nexus/correctness-no-instant-operator reports.
func unitlessInstantNumberCheckBinary(judgment *instantValueJudgment, node *ast.Node) {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind
	if !unitlessInstantBinaryOperators[operator] {
		return
	}
	if !judgment.isInstantTypeValue(expression.Left) && !judgment.isInstantTypeValue(expression.Right) {
		return
	}
	if operator == ast.KindMinusToken && judgment.isInstant(expression.Left) && judgment.isInstant(expression.Right) {
		return
	}
	unitlessInstantNumberReport(judgment, node, unitlessInstantArithmeticId, "operator",
		judgment.capability.ruleContext.NodeText(expression.OperatorToken))
}

// unitlessInstantNumberReport reports one number taken off an instant on node under the message id, with the one
// value it names, a read or an operator, under key.
func unitlessInstantNumberReport(judgment *instantValueJudgment, node *ast.Node, id string, key string, value string) {
	judgment.capability.ruleContext.ReportNode(node, rule.Message{
		Id: id,
		Description: unitlessInstantNumberTexts[id].Render(map[string]string{
			key:      value,
			"module": instantCapabilityModule,
		}),
	})
}
