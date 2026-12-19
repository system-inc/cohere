package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// unitlessInstantNumberId is the rule's one message.
const unitlessInstantNumberId = "unitlessNumber"

// unitlessInstantNumberText is the rule's message, whose wording lives in
// `policy/messages/correctness-no-unitless-instant-number.json`.
var unitlessInstantNumberText = policy.MessageOf("nexus/correctness-no-unitless-instant-number",
	unitlessInstantNumberId)

// unitlessInstantNumberDoors are the members of nexus's Instant the message names, the doors a number leaves an
// instant through, so a program is judged only where its Instant has both.
var unitlessInstantNumberDoors = []string{"toMillisecondsSinceUnixEpoch", "toSecondsSinceUnixEpoch"}

// unitlessInstantNumberMethods are the methods that read an instant's number, each named for the read it reports.
var unitlessInstantNumberMethods = map[string]string{
	"getTime": "`getTime()`",
	"valueOf": "`valueOf()`",
}

// CorrectnessNoUnitlessInstantNumber reports a number read off an instant by hand, in a unit nothing at the line
// names. An instant is a moment, and the number it turns into is a count in one unit since the Unix epoch: a Date's
// is milliseconds, and nexus's `InstantType` holds nanoseconds, so `Number(instant)` and `instant.valueOf()` answer a
// count in a unit the reader has to know. A number leaves an instant through a door named for its unit,
// `Instant.toMillisecondsSinceUnixEpoch` or `Instant.toSecondsSinceUnixEpoch`, from `@nexus/source/time/Instant`.
//
//	invalid: const renewedAtInMilliseconds = renewedAt.getTime();
//	invalid: const stamp = order.placedAt.valueOf();
//	invalid: const elapsed = Clock.nowInMilliseconds() - +startedAt;
//	invalid: const stamp = Number(renewedAt);
//	invalid: const stamp = renewedAt?.getTime();
//	valid:   const renewedAtInMilliseconds = Instant.toMillisecondsSinceUnixEpoch(renewedAt);
//	valid:   const total = price.valueOf();
//	valid:   const stamp = stopwatch.getTime();
//
// # What it reports
//
// `getTime()` and `valueOf()` called on an instant, unary `+instant` and `Number(instant)`, where `Number` is the
// global by its symbol, written bare or through `globalThis`. An instant is a value whose type is nexus's
// `InstantType`, where the program's Instant module exports one, or the global `Date`, known by the symbol the checker
// resolves, which the default library declares: a local class named Date, or one that has a method named `getTime`,
// is never an instant. `null` and `undefined` are taken off a type first, so `renewedAt?.getTime()` is reported. A
// union is an instant when every member is, a type parameter when its constraint is, an intersection when one of its
// parts is, and a class or an interface when it is Date or extends it. `valueOf()` on a number, a string or anything
// else that isn't an instant is left alone.
//
// A number made from an instant some other way, `instant - 0` or `instant / 1000`, is a type error TypeScript reports
// itself, since arithmetic takes no Date. A comparison of two instants is nexus/correctness-no-instant-operator's.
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
// each by its path and its text, are the rule's program fingerprint.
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
			ast.KindCallExpression: func(node *ast.Node) {
				unitlessInstantNumberCheckCall(judgment, node)
			},
			ast.KindPrefixUnaryExpression: func(node *ast.Node) {
				expression := node.AsPrefixUnaryExpression()
				if expression.Operator != ast.KindPlusToken || !judgment.isInstant(expression.Operand) {
					return
				}
				unitlessInstantNumberReport(judgment, node, "Unary `+`")
			},
		}
	},
}

// unitlessInstantNumberCheckCall reports `instant.getTime()`, `instant.valueOf()` and `Number(instant)`. The callee's
// spelling is read first, so the checker is asked about no other call.
func unitlessInstantNumberCheckCall(judgment *instantValueJudgment, node *ast.Node) {
	call := node.AsCallExpression()
	callee := ast.SkipParentheses(call.Expression)
	if callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Kind == ast.KindIdentifier {
		read, named := unitlessInstantNumberMethods[callee.Name().Text()]
		if named && judgment.isInstant(callee.Expression()) {
			unitlessInstantNumberReport(judgment, node, read)
			return
		}
	}
	if call.Arguments == nil || len(call.Arguments.Nodes) == 0 || globalNameNode(callee, "Number") == nil {
		return
	}
	if judgment.capability.isGlobal(callee, "Number") && judgment.isInstant(call.Arguments.Nodes[0]) {
		unitlessInstantNumberReport(judgment, node, "`Number(...)`")
	}
}

// unitlessInstantNumberReport reports one number read off an instant on node, read naming how.
func unitlessInstantNumberReport(judgment *instantValueJudgment, node *ast.Node, read string) {
	judgment.capability.ruleContext.ReportNode(node, rule.Message{
		Id: unitlessInstantNumberId,
		Description: unitlessInstantNumberText.Render(map[string]string{
			"read":   read,
			"module": instantCapabilityModule,
		}),
	})
}
