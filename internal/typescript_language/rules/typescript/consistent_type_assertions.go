package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ConsistentTypeAssertionsStyle is which assertion spelling the rule enforces.
type ConsistentTypeAssertionsStyle string

const (
	// ConsistentTypeAssertionsAs requires `x as T`, which is the default.
	ConsistentTypeAssertionsAs ConsistentTypeAssertionsStyle = "as"
	// ConsistentTypeAssertionsAngleBracket requires `<T>x`.
	ConsistentTypeAssertionsAngleBracket ConsistentTypeAssertionsStyle = "angle-bracket"
	// ConsistentTypeAssertionsNever forbids both.
	ConsistentTypeAssertionsNever ConsistentTypeAssertionsStyle = "never"
)

// ConsistentTypeAssertionsLiteralSetting is how a literal used as an initializer is treated.
type ConsistentTypeAssertionsLiteralSetting string

const (
	// ConsistentTypeAssertionsAllow permits an assertion on a literal, the default.
	ConsistentTypeAssertionsAllow ConsistentTypeAssertionsLiteralSetting = "allow"
	// ConsistentTypeAssertionsAllowAsParameter permits one only where the literal is an argument.
	ConsistentTypeAssertionsAllowAsParameter ConsistentTypeAssertionsLiteralSetting = "allow-as-parameter"
	// ConsistentTypeAssertionsNeverLiteral forbids one outright.
	ConsistentTypeAssertionsNeverLiteral ConsistentTypeAssertionsLiteralSetting = "never"
)

// ConsistentTypeAssertionsOptions is the rule's option surface.
type ConsistentTypeAssertionsOptions struct {
	AssertionStyle             ConsistentTypeAssertionsStyle
	ObjectLiteralTypeAssertion ConsistentTypeAssertionsLiteralSetting
	ArrayLiteralTypeAssertion  ConsistentTypeAssertionsLiteralSetting
}

// DefaultConsistentTypeAssertionsSettings is upstream's `defaultOptions`.
//
// Note that none of the three defaults is a zero value, which makes the decoder load bearing rather
// than defensive: a decoder handing back a zero struct would give an empty assertion style that
// matches no branch, and the rule would report nothing on every input.
func DefaultConsistentTypeAssertionsSettings() ConsistentTypeAssertionsOptions {
	return ConsistentTypeAssertionsOptions{
		AssertionStyle:             ConsistentTypeAssertionsAs,
		ObjectLiteralTypeAssertion: ConsistentTypeAssertionsAllow,
		ArrayLiteralTypeAssertion:  ConsistentTypeAssertionsAllow,
	}
}

// consistentTypeAssertionsRawOptions is the wire shape, with pointers so an absent key stays
// distinguishable from an explicit one.
type consistentTypeAssertionsRawOptions struct {
	AssertionStyle             *string `json:"assertionStyle"`
	ObjectLiteralTypeAssertion *string `json:"objectLiteralTypeAssertions"`
	ArrayLiteralTypeAssertion  *string `json:"arrayLiteralTypeAssertions"`
}

// DecodeConsistentTypeAssertionsOptions reads the rule's configuration.
//
// cohere's config layer strips ESLint's `[severity, options]` tuple before dispatch, so what arrives
// is the bare object rather than upstream's one-element array.
//
// Upstream's schema is a discriminated union: `{assertionStyle: "never"}` admits no other key, while
// the other two styles carry the two literal settings. The union is not reproduced as a type here,
// because the rule's own body already ignores both literal settings when the style is never, and a
// second representation of that fact is a second place for it to drift.
func DecodeConsistentTypeAssertionsOptions(raw []byte) (ConsistentTypeAssertionsOptions, error) {
	options := DefaultConsistentTypeAssertionsSettings()
	if len(raw) == 0 {
		return options, nil
	}

	decoded, decodeOptionsError := rule.DecodeOptionsInto[consistentTypeAssertionsRawOptions]()(raw)
	if decodeOptionsError != nil {
		return options, decodeOptionsError
	}

	if decoded.AssertionStyle != nil {
		switch ConsistentTypeAssertionsStyle(*decoded.AssertionStyle) {
		case ConsistentTypeAssertionsAs,
			ConsistentTypeAssertionsAngleBracket,
			ConsistentTypeAssertionsNever:
			options.AssertionStyle = ConsistentTypeAssertionsStyle(*decoded.AssertionStyle)
		}
	}
	options.ObjectLiteralTypeAssertion = consistentTypeAssertionsLiteralSettingOf(
		decoded.ObjectLiteralTypeAssertion, options.ObjectLiteralTypeAssertion)
	options.ArrayLiteralTypeAssertion = consistentTypeAssertionsLiteralSettingOf(
		decoded.ArrayLiteralTypeAssertion, options.ArrayLiteralTypeAssertion)
	return options, nil
}

// consistentTypeAssertionsLiteralSettingOf reads one literal setting, keeping the default when the
// key is absent or carries a value outside upstream's enum.
//
// A value outside the enum is a configuration error ESLint refuses before the rule runs, so there is
// nothing to reproduce; falling back to the default rather than to a zero value keeps a mistyped
// configuration from silently turning the check off.
func consistentTypeAssertionsLiteralSettingOf(
	wire *string,
	fallback ConsistentTypeAssertionsLiteralSetting,
) ConsistentTypeAssertionsLiteralSetting {
	if wire == nil {
		return fallback
	}
	switch ConsistentTypeAssertionsLiteralSetting(*wire) {
	case ConsistentTypeAssertionsAllow,
		ConsistentTypeAssertionsAllowAsParameter,
		ConsistentTypeAssertionsNeverLiteral:
		return ConsistentTypeAssertionsLiteralSetting(*wire)
	}
	return fallback
}

// ConsistentTypeAssertions enforces one spelling of a type assertion, and optionally bans asserting
// a literal into place.
//
//	valid (default):   const x = y as T;
//	valid:             const x = <const>[1, 2];          `as const` is exempt from every style
//	invalid (default): const x = <T>y;                   angle-bracket where `as` is required
//	invalid (never):   const x = y as T;                 no assertion is allowed at all
//	invalid:           const x = {} as T;                under objectLiteralTypeAssertions: never
//
// Two separate judgments live in one rule. The first is spelling: pick `as` or the angle bracket and
// use it everywhere, because mixing them makes assertions harder to grep and the angle bracket
// collides with JSX. The second is stronger and is off by default: asserting a literal into a type
// is a claim the compiler cannot check, where an annotation on the binding gets checked, so
// `const x: T = {}` is safer than `const x = {} as T`.
//
// # `as const` is exempt everywhere, and the two exemptions are different
//
// The style check exempts it only under `never`, so `<const>x` still reports under `as`. The literal
// checks exempt it through a type test that matches only the bare name, so a qualified `Foo.const` is
// not treated as the const assertion it resembles. Both are upstream's and both are reproduced.
//
// # The fixer reasons about precedence, which is where a naive text swap breaks
//
// Only one direction is fixable: angle bracket to `as`. The repair is not a text swap, because `as`
// binds more loosely than the angle-bracket form, so both the asserted expression and the whole
// assertion may need wrapping:
//
//	<string>(foo + bar)   ->   (foo + bar) as string      the operand keeps its parentheses
//	<string>foo + bar     ->   (foo as string) + bar      the assertion gains them
//
// Upstream computes this with two precedence comparisons, one against the expression and one against
// the parent, and skips the second when the assertion is already parenthesized. All three parts are
// reproduced, and twenty-one of upstream's cases record the exact text the result must be.
//
// # The literal checks offer suggestions rather than a fix, and that distinction is upstream's
//
// Turning `{} as T` into `const x: T = {}` moves the type to another node, and turning it into
// `{} satisfies T` changes what is checked. Neither is a spelling change, so neither is applied
// unattended. The annotation suggestion is offered only when the assertion initializes a declarator
// that has no annotation already, because otherwise there would be two.
//
// # Cost
//
// Two rare anchors and no checker: every decision here is syntactic. The rule declares no type
// checker for that reason, which is worth stating because upstream reaches for parser services in
// its fixer, purely to map a node across trees rather than to ask a type question.
var ConsistentTypeAssertions = rule.Rule[ConsistentTypeAssertionsOptions]{
	Name: "@typescript-eslint/consistent-type-assertions",

	Run: func(ruleContext rule.Context, options rule.Given[ConsistentTypeAssertionsOptions]) rule.Listeners {
		settings, isSettings := options.Read()
		if !isSettings {
			settings = DefaultConsistentTypeAssertionsSettings()
		}
		state := &consistentTypeAssertionsState{ruleContext: ruleContext, settings: settings}

		return rule.Listeners{
			ast.KindAsExpression: func(node *ast.Node) {
				assertion := node.AsAsExpression()
				if settings.AssertionStyle != ConsistentTypeAssertionsAs {
					state.reportIncorrectStyle(node, assertion.Expression, assertion.Type)
					return
				}
				state.checkLiteralAssertion(node, assertion.Expression, assertion.Type)
			},
			ast.KindTypeAssertionExpression: func(node *ast.Node) {
				assertion := node.AsTypeAssertion()
				if settings.AssertionStyle != ConsistentTypeAssertionsAngleBracket {
					state.reportIncorrectStyle(node, assertion.Expression, assertion.Type)
					return
				}
				state.checkLiteralAssertion(node, assertion.Expression, assertion.Type)
			},
		}
	},
}

// wrapWhenLooser is upstream's `getWrappedCode`.
//
// It parenthesizes when the inner form does not bind more tightly, which is the direction that
// matters: equal precedence still needs the parentheses, because associativity decides the rest and
// the fixer has no way to know it is safe.
func wrapWhenLooser(text string, inner ast.OperatorPrecedence, outer ast.OperatorPrecedence) string {
	if inner > outer {
		return text
	}
	return "(" + text + ")"
}

// assertedExpressionPrecedence is upstream's `getOperatorPrecedenceForNode` on the asserted operand.
//
// `ast.GetExpressionPrecedence` answers it for every shape but one. `Generic<string>` is a
// TSInstantiationExpression in upstream's tree and a KindExpressionWithTypeArguments in ours, and the
// two tables disagree about it: ours calls it a member-access-like 20, upstream treats it as low
// enough that `as` must wrap it. Measured against the installed build, which fixes
// `new (<Foo>Generic<string>)()` to `new ((Generic<string>) as Foo)()` with the operand
// parenthesized. Two of upstream's own cases record that output, which is what caught it.
func assertedExpressionPrecedence(expression *ast.Node) ast.OperatorPrecedence {
	if expression.Kind == ast.KindExpressionWithTypeArguments {
		return ast.OperatorPrecedenceLowest
	}
	return ast.GetExpressionPrecedence(expression)
}

// parentPrecedenceOf is upstream's parent-side `getOperatorPrecedence` call.
//
// A binary parent contributes its operator, and a `new` parent contributes whether it was written
// with arguments, which changes how tightly it binds. Both are upstream's. The operator is
// load-bearing: defaulting it produces a wrong parenthesization on a shape the corpus records. The
// `new` flag cannot change an answer for this rule; the comment at its line says why.
func parentPrecedenceOf(node *ast.Node) ast.OperatorPrecedence {
	parent := node.Parent
	if parent == nil {
		return ast.OperatorPrecedenceLowest
	}

	// An arrow function's expression body needs the assertion wrapped, and the two compilers'
	// tables disagree about why. Upstream's kind-based helper puts ArrowFunction in the primary
	// group alongside the literals, so `as` never binds more tightly and the wrap always happens;
	// ours answers the Yield precedence of 3, so `as` at 11 wins and no wrap is emitted. Answering
	// Primary here reproduces upstream's table rather than our compiler's.
	//
	// Measured rather than reasoned: upstream fixes `() => <Foo>bar` to `() => (bar as Foo)` and
	// `() => <Foo>{ bar: 5 }` to `() => ({ bar: 5 } as Foo)`, while a block body and a return
	// statement are both left unwrapped. So the wrap belongs to the expression-body position rather
	// than to arrow functions generally, and only that position is special-cased here.
	if parent.Kind == ast.KindArrowFunction &&
		parent.AsArrowFunction().Body == node {
		return ast.OperatorPrecedencePrimary
	}

	operator := ast.KindUnknown
	if parent.Kind == ast.KindBinaryExpression {
		if token := parent.AsBinaryExpression().OperatorToken; token != nil {
			operator = token.Kind
		}
	}

	// Upstream passes the flag, and it is carried for that reason alone: no input reaches it. An
	// angle-bracket assertion is a unary expression, which the grammar does not allow as the callee
	// of `new` (`new <Foo>Generic()` is a parse error, measured on the installed 8.73.0 build), so it
	// reaches that position only inside parentheses, and the parenthesized early return in
	// buildAsExpressionText answers first. As an argument its `new` has arguments, so the flag stays
	// none. A mutant setting it to none in both cases survives every fixture for that reason.
	flags := ast.OperatorPrecedenceFlagsNone
	if parent.Kind == ast.KindNewExpression {
		arguments := parent.AsNewExpression().Arguments
		if arguments == nil || len(arguments.Nodes) == 0 {
			flags = ast.OperatorPrecedenceFlagsNewWithoutArguments
		}
	}
	return ast.GetOperatorPrecedence(parent.Kind, operator, flags)
}

// renderConsistentTypeAssertionsCast fills upstream's one interpolation slot.
func renderConsistentTypeAssertionsCast(template string, cast string) string {
	rendered := ""
	for index := 0; index < len(template); index++ {
		if index+8 <= len(template) && template[index:index+8] == "{{cast}}" {
			rendered += cast
			index += 7
			continue
		}
		rendered += string(template[index])
	}
	return rendered
}

// declaratorWithoutAnnotation answers upstream's
// `node.parent.type === VariableDeclarator && !node.parent.id.typeAnnotation`.
func declaratorWithoutAnnotation(node *ast.Node) *ast.Node {
	parent := node.Parent
	if parent == nil || parent.Kind != ast.KindVariableDeclaration {
		return nil
	}
	declaration := parent.AsVariableDeclaration()
	if declaration.Initializer != node || declaration.Type != nil {
		return nil
	}
	if declaration.Name() == nil {
		return nil
	}
	return parent
}

// isAssertionInParameterPosition is upstream's `isAsParameter`.
//
// The name is upstream's and is broader than it sounds: a throw argument and a default value are in
// the list too, because all of these are positions where an annotation has nowhere to go.
func isAssertionInParameterPosition(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindNewExpression,
		ast.KindCallExpression,
		ast.KindThrowStatement,
		ast.KindJsxExpression:
		return true
	case ast.KindParameter:
		// Upstream's AssignmentPattern, which our parser spells as a parameter carrying a default.
		//
		// The initializer test cannot change an answer, and a mutant answering true here survives
		// every fixture for that reason. A parameter's only expression child is its initializer: its
		// name is a binding, its annotation a type, and a decorator's expression has the decorator as
		// its parent rather than the parameter. It is kept because it states which child is meant.
		return parent.AsParameterDeclaration().Initializer == node
	case ast.KindBindingElement:
		return parent.AsBindingElement().Initializer == node
	case ast.KindBinaryExpression:
		// Upstream's AssignmentPattern in a destructuring assignment, `[a = {} as Foo] = []` or
		// `({ b: a = {} as Foo } = {})`, which our parser spells as an `=` inside the target literal.
		// The tree answers whether that `=` sits in an assignment target, so a plain `a = {} as Foo`
		// and an argument's `f([a = {} as Foo])` still report, as they do upstream.
		binary := parent.AsBinaryExpression()
		return binary.Right == node && binary.OperatorToken.Kind == ast.KindEqualsToken &&
			ast.IsAssignmentTarget(parent)
	case ast.KindShorthandPropertyAssignment:
		// Upstream's AssignmentPattern for `({ a = {} as Foo } = {})`. TSESTree spells every
		// shorthand initializer that way, so upstream exempts it even outside a pattern, where it is a
		// type error that still parses, and no target test is asked here for that reason.
		return parent.AsShorthandPropertyAssignment().ObjectAssignmentInitializer == node
	case ast.KindTemplateSpan:
		// Upstream requires the template be a tagged one, because an untagged template coerces its
		// interpolation and an annotation would still be checkable there.
		if parent.Parent == nil || parent.Parent.Parent == nil {
			return false
		}
		return parent.Parent.Parent.Kind == ast.KindTaggedTemplateExpression
	}
	return false
}

// isCheckableAssertionType is upstream's `checkType`.
//
// `any` and `unknown` are exempt because asserting a literal into either says nothing an annotation
// would say better. `as const` is exempt, and only the bare name is, so a type that merely ends in the
// word is checked.
func isCheckableAssertionType(typeNode *ast.Node) bool {
	switch typeNode.Kind {
	case ast.KindAnyKeyword, ast.KindUnknownKeyword:
		return false
	case ast.KindTypeReference:
		// Upstream writes `!isConst(node) || node.typeName.type === TSQualifiedName`, and the second
		// half is dead there and was dead here: it is asked only when `isConst` is true, which
		// requires the type name be a bare identifier, so the name is never qualified at that point.
		// That is logic rather than grammar, so the half is dropped rather than carried. A qualified
		// `Foo.const` parses, measured on the installed 8.73.0 build, and is checked through the
		// first half because it is not the bare name; the fixtures pin it reporting.
		return !isConstTypeNode(typeNode)
	}
	return true
}

// isConstTypeNode is upstream's `isConst`.
func isConstTypeNode(typeNode *ast.Node) bool {
	if typeNode == nil || typeNode.Kind != ast.KindTypeReference {
		return false
	}
	typeName := typeNode.AsTypeReferenceNode().TypeName
	return typeName != nil && typeName.Kind == ast.KindIdentifier &&
		typeName.AsIdentifier().Text == "const"
}
