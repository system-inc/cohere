package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// instantOperatorRule is the rule's name, which its messages are filed under.
const instantOperatorRule = "nexus/correctness-no-instant-operator"

// The rule's messages by id: two instants ordered, subtracted, or compared for equality by an operator. Equality has
// an id of its own, so a census weighs it apart from the others.
const (
	instantOrderId      = "orderByOperator"
	instantDifferenceId = "differenceByOperator"
	instantIdentityId   = "identityComparison"
)

// instantOperatorTexts are the rule's messages by id, whose wording lives in
// `policy/messages/correctness-no-instant-operator.json`.
var instantOperatorTexts = map[string]policy.MessageHandle{
	instantOrderId:      policy.MessageOf(instantOperatorRule, instantOrderId),
	instantDifferenceId: policy.MessageOf(instantOperatorRule, instantDifferenceId),
	instantIdentityId:   policy.MessageOf(instantOperatorRule, instantIdentityId),
}

// instantSameMoment is the door the identity message names for asking whether two instants are one moment, by
// whether the program's Instant has `equals`.
var instantSameMoment = map[bool]policy.MessageOption{
	true:  instantOperatorTexts[instantIdentityId].Option("sameInstant", "equals"),
	false: instantOperatorTexts[instantIdentityId].Option("sameInstant", "compare"),
}

// instantOperatorDoors are the members of nexus's Instant the messages name, so a program is judged only where its
// Instant has all three. `equals` is named where it is there too, and is no condition.
var instantOperatorDoors = []string{"compare", "isBefore", "isAfter"}

// instantEqualsMember is Instant's door for asking whether two instants are one moment.
const instantEqualsMember = "equals"

// instantOperatorIds are the operators the rule reports between two instants, each by the message it reports with.
var instantOperatorIds = map[ast.Kind]string{
	ast.KindLessThanToken:                instantOrderId,
	ast.KindGreaterThanToken:             instantOrderId,
	ast.KindLessThanEqualsToken:          instantOrderId,
	ast.KindGreaterThanEqualsToken:       instantOrderId,
	ast.KindMinusToken:                   instantDifferenceId,
	ast.KindEqualsEqualsEqualsToken:      instantIdentityId,
	ast.KindExclamationEqualsEqualsToken: instantIdentityId,
	ast.KindEqualsEqualsToken:            instantIdentityId,
	ast.KindExclamationEqualsToken:       instantIdentityId,
}

// CorrectnessNoInstantOperator reports two instants ordered, subtracted or compared for equality by an operator. `<`
// and `>` order two Dates by the numbers they turn into, a unit the line leaves unsaid, `-` answers a count in that
// unsaid unit, and `===` asks of two Dates whether they are one object, so two Dates of the same moment read as
// different. Instant says what each asks: `Instant.compare` for a sort, `Instant.isBefore` and `Instant.isAfter` for
// which comes first, and `Instant.equals` for the same moment, from `@nexus/source/time/Instant`.
//
//	invalid: if (expiresAt < now) { ... }
//	invalid: events.sort((left, right) => left.occurredAt - right.occurredAt);
//	invalid: const isRenewal = renewedAt === expiresAt;
//	invalid: const isLater = order.shippedAt >= order.placedAt;
//	valid:   if (Instant.isBefore(expiresAt, now)) { ... }
//	valid:   events.sort((left, right) => Instant.compare(left.occurredAt, right.occurredAt));
//	valid:   const isMissing = renewedAt === null;
//	valid:   const isLate = elapsedInMilliseconds > limitInMilliseconds;
//
// # What it reports
//
// A binary `<`, `>`, `<=`, `>=`, `-`, `===`, `!==`, `==` or `!=` whose two operands are both instants: values whose
// type is nexus's `InstantType`, where the program's Instant module exports one, or the global `Date`, known by the
// symbol the checker resolves, which the default library declares. `null` and `undefined` are taken off each type
// first, so a `Date | null` compared with a Date is reported, and an instant compared with `null` itself is not. A
// union is an instant when every member is, a type parameter when its constraint is, an intersection when one of its
// parts is, and a class or an interface when it is Date or extends it. A sort comparator that subtracts two instants
// is reported by its `-`.
//
// An instant against a number is left alone: the number came from an instant by hand somewhere, a `getTime()` that
// nexus/correctness-no-unitless-instant-number reports, and an `InstantType` under any other arithmetic is that rule's
// too, which leaves `-` between two instants to this one. Equality is reported under its own message, so a census
// weighs it apart, and its message names `Instant.equals` where the program's Instant has it, and
// `Instant.compare(left, right) === 0` where it doesn't.
//
// # No fix
//
// The doors take nexus's `InstantType`, and two Dates compared today would be handed to a door that doesn't take
// them. Which door an order means, before or after, inclusive or not, is the caller's to say.
//
// # Which programs
//
// Only one whose nexus has the doors: its `paths` map `@nexus/source/time/Instant` to a file in the program that
// exports `Instant`, a value whose type has `compare`, `isBefore` and `isAfter`, read through the checker by name, so a
// project on an older nexus is never told to call what its nexus doesn't have. Those files, each by its path and its
// text, are the rule's program fingerprint. `Instant` and `InstantType` are read as the module exports them, so one
// declared in another file and exported through Instant's module is judged, but an edit to that other file alone moves
// no fingerprint, a limit nexus/correctness-require-instant's own read of Instant shares.
//
// # Which files
//
// Every file, tests and `tests` folders among them, but nexus's Instant module itself, where two instants are compared
// as the doors' own work. The module is told by the name the program's `paths` give its file, the module's whole name,
// never by a folder's name, so Instant's siblings and a project's own `Instant.ts` are judged.
var CorrectnessNoInstantOperator = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-instant-operator",

	// An instant is known by its type, and `Date` by the symbol its name resolves to.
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
		judgment := newInstantValueJudgment(ruleContext, program, instantOperatorDoors)
		return rule.Listeners{
			ast.KindBinaryExpression: func(node *ast.Node) {
				instantOperatorCheck(judgment, node)
			},
		}
	},
}

// instantOperatorCheck reports a binary expression of one of the rule's operators whose two operands are instants. The
// operator is read first, so the checker is asked about no other expression.
func instantOperatorCheck(judgment *instantValueJudgment, node *ast.Node) {
	expression := node.AsBinaryExpression()
	id, reported := instantOperatorIds[expression.OperatorToken.Kind]
	if !reported || !judgment.isInstant(expression.Left) || !judgment.isInstant(expression.Right) {
		return
	}
	ruleContext := judgment.capability.ruleContext
	values := map[string]string{
		"operator": ruleContext.NodeText(expression.OperatorToken),
		"module":   instantCapabilityModule,
	}
	var options []policy.MessageOption
	switch id {
	case instantDifferenceId:
		delete(values, "operator")
	case instantIdentityId:
		options = append(options, instantSameMoment[judgment.instantHasMember(instantEqualsMember)])
	}
	ruleContext.ReportNode(node, rule.Message{
		Id:          id,
		Description: instantOperatorTexts[id].Render(values, options...),
	})
}
