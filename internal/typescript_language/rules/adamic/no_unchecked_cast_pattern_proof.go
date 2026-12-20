package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/regex_syntax"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// patternDoesNotProveText is the message for a cast in the true arm of a pattern test that doesn't prove it, from
// `policy/messages/typescript/no-unchecked-cast.json`, naming why.
var patternDoesNotProveText = policy.MessageOf("adamic/no-unchecked-cast", "patternDoesNotProve")

// PatternProvenCastNote is the note a cast a pattern test proves records: counted under --coverage, never a
// finding, so a census can count what the proof admits.
const PatternProvenCastNote = "pattern-proven cast"

// patternCast is a cast a pattern proof judges, with what the rule read of it.
type patternCast struct {
	typeChecker *checker.Checker
	// sourceFile is the file holding the cast, where the tested binding and the pattern's `const` must be declared.
	sourceFile *ast.SourceFile
	// source and target are the cast's types, as the rule read them.
	source *checker.Type
	target *checker.Type
}

/*
 * patternProof judges a cast in the true arm of an anchored literal pattern test of the value it casts, Adamic's
 * pattern-guarded checked cast (`Adamic.md#narrowing.pattern-proves-template`), node being the cast. It reports
 * whether any arm enclosing the cast tests the value it casts, and "" when one proves the cast, or why the nearest
 * doesn't:
 *
 *     const stampPattern = /^\d{4}-\d{2}-\d{2}$/;
 *     export function stampFrom(value: string): StampType | undefined {
 *         return stampPattern.test(value) ? (value as StampType) : undefined;
 *     }
 *
 * The cast's arm is the `?:`'s true side or an `if`'s then side, and its condition a test, or a `&&` chain holding
 * one, of the same binding the cast names. A test proves the cast when:
 *
 *   - the binding is a parameter or a variable, declared once in the cast's file, written nowhere in it
 *     (type_checking.SymbolWrittenUnder), so nothing between the test and the cast can change it, with no `arguments`
 *     or `eval` in the scope that declares it, either of which can rewrite it unseen;
 *   - the value is typed `string` at the test and at the cast, so `test` read the string the cast names;
 *   - `test` is the default library's RegExp method (patternRegExpTest), called directly with that one argument,
 *     trusted only beside adamic/no-instanceof-redefinition, which reports each write to it;
 *   - the pattern is a regular expression literal, written in the test or held in a module `const` its file uses for
 *     nothing but calling `test` and never exports, since `compile` recompiles a RegExp in place;
 *   - the target is one template literal type of `${number}` placeholders, and templatePatternRefusal decides that
 *     every string the pattern matches is one tsc reads as the template.
 *
 * Only the true side is proven, so `value is T` over the same test stays refused by adamic/no-type-predicate: its
 * false side would claim that a string the pattern rejects isn't the template, which the template's wider language
 * makes false. A property path (`row.stamp`) is never a binding, so its test proves nothing. program is read for its
 * default library.
 */
func patternProof(cast patternCast, program rule.Program, node *ast.Node) (bool, string) {
	value := ast.SkipParentheses(node.Expression())
	if value.Kind != ast.KindIdentifier {
		return false, ""
	}
	symbol := cast.typeChecker.GetSymbolAtLocation(value)
	if symbol == nil {
		return false, ""
	}
	tested, reason := false, ""
	child := node
	// The walk stops at the function holding the cast: a test outside it ran when the function was made, not
	// each time it's called.
	for parent := node.Parent; patternArmHolder(parent); parent = parent.Parent {
		var condition *ast.Node
		switch {
		case parent.Kind == ast.KindConditionalExpression && parent.AsConditionalExpression().WhenTrue == child:
			condition = parent.AsConditionalExpression().Condition
		case parent.Kind == ast.KindIfStatement && parent.AsIfStatement().ThenStatement == child:
			condition = parent.AsIfStatement().Expression
		}
		child = parent
		if condition == nil {
			continue
		}
		for _, conjunct := range conjunctsOf(condition) {
			call := patternTestOf(cast.typeChecker, conjunct, symbol)
			if call == nil {
				continue
			}
			refusal := patternTestRefusal(cast, program, call, symbol)
			if refusal == "" {
				return true, ""
			}
			if !tested {
				tested, reason = true, refusal
			}
		}
	}
	return tested, reason
}

// patternTestRefusal is "" when call, a test of symbol's binding, proves the cast, and otherwise why it doesn't.
func patternTestRefusal(cast patternCast, program rule.Program, call *ast.Node, symbol *ast.Symbol) string {
	if cast.target.Flags()&checker.TypeFlagsTemplateLiteral == 0 {
		return "the target isn't one template literal type"
	}
	for _, placeholder := range cast.target.AsTemplateLiteralType().Types() {
		if placeholder.Flags()&checker.TypeFlagsNumber == 0 {
			return "the template holds a placeholder other than `${number}`, which the decider doesn't model"
		}
	}
	argument := ast.SkipParentheses(call.AsCallExpression().Arguments.Nodes[0])
	if cast.source.Flags()&checker.TypeFlagsString == 0 ||
		cast.typeChecker.GetTypeAtLocation(argument).Flags()&checker.TypeFlagsString == 0 {
		return "the value isn't typed `string` at the test and at the cast"
	}
	if reason := patternBindingRefusal(cast, symbol); reason != "" {
		return reason
	}
	callee := call.AsCallExpression().Expression
	member := cast.typeChecker.GetSymbolAtLocation(callee.Name())
	signature := cast.typeChecker.GetResolvedSignature(call)
	switch {
	case call.Flags&ast.NodeFlagsOptionalChain != 0:
		return "the test is an optional call"
	case !patternRegExpTest(program, member) ||
		signature == nil || signature.Declaration() == nil ||
		!rule.IsSourceFileDefaultLibrary(program, ast.GetSourceFileOfNode(signature.Declaration())):
		return "`test` isn't the default library's RegExp method"
	}
	literal, reason := patternLiteralOf(cast, ast.SkipParentheses(callee.Expression()))
	if reason != "" {
		return reason
	}
	pattern, flags := regex_syntax.PatternAndFlags(literal.Text())
	return templatePatternRefusal(pattern, flags, cast.target.AsTemplateLiteralType().Texts())
}

// patternRegExpTest reports whether symbol is the default library's RegExp `test`, the method a pattern proof trusts
// to say whether a string matches: a method signature named `test` of lib's RegExp interface. Its answer is the
// proof, so adamic/no-instanceof-redefinition reports each write to it (predicateTrustedLibraryFunction), onto
// `RegExp.prototype` or onto a pattern.
func patternRegExpTest(program rule.Program, symbol *ast.Symbol) bool {
	if symbol == nil || symbol.Name() != "test" {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		holder := declaration.Parent
		if declaration.Kind != ast.KindMethodSignature || holder == nil ||
			holder.Kind != ast.KindInterfaceDeclaration || holder.Name() == nil || holder.Name().Text() != "RegExp" {
			continue
		}
		if file := ast.GetSourceFileOfNode(declaration); file != nil && rule.IsSourceFileDefaultLibrary(program, file) {
			return true
		}
	}
	return false
}

// patternBindingRefusal is "" when the tested binding holds at the cast what it held at the test: a parameter or a
// variable declared once in the file being judged, written nowhere in it, in a scope that names neither `arguments`
// nor `eval`. A binding is written only in its own file, since an import is read-only, so the whole file is asked,
// and a write anywhere in it refuses, between the test and the cast or not.
func patternBindingRefusal(cast patternCast, symbol *ast.Symbol) string {
	declarations := symbol.Declarations()
	if len(declarations) != 1 {
		return "the tested value isn't a parameter or a variable declared once"
	}
	declaration := declarations[0]
	switch declaration.Kind {
	case ast.KindParameter, ast.KindVariableDeclaration, ast.KindBindingElement:
	default:
		return "the tested value isn't a parameter or a variable declared once"
	}
	if ast.GetSourceFileOfNode(declaration) != cast.sourceFile {
		return "the tested value isn't declared in this file"
	}
	if type_checking.SymbolWrittenUnder(cast.typeChecker, cast.sourceFile.AsNode(), symbol) {
		return "the tested value is written in its file, so it can change between the test and the cast"
	}
	scope := declaration.Parent
	for scope != nil && scope.Kind != ast.KindSourceFile && !ast.IsFunctionLike(scope) {
		scope = scope.Parent
	}
	if scope == nil {
		return "the tested value has no scope the decider can read"
	}
	if name := predicateDynamicScopeName(scope); name != "" {
		return "the scope declaring the tested value names `" + name + "`, which can rewrite it unseen"
	}
	return ""
}

// patternLiteralOf is the regular expression literal a test's receiver is: the literal itself, or the one a module
// `const` holds when the file uses that `const` for nothing but calling `test` and never exports it.
func patternLiteralOf(cast patternCast, receiver *ast.Node) (*ast.Node, string) {
	if receiver.Kind == ast.KindRegularExpressionLiteral {
		return receiver, ""
	}
	notLiteral := "the pattern isn't a regular expression literal, written in the test or held in a module `const`"
	if receiver.Kind != ast.KindIdentifier {
		return nil, notLiteral
	}
	symbol := cast.typeChecker.GetSymbolAtLocation(receiver)
	if symbol == nil || len(symbol.Declarations()) != 1 {
		return nil, notLiteral
	}
	declaration := symbol.Declarations()[0]
	if declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) ||
		declaration.Name().Kind != ast.KindIdentifier ||
		declaration.Initializer() == nil ||
		ast.SkipParentheses(declaration.Initializer()).Kind != ast.KindRegularExpressionLiteral {
		return nil, notLiteral
	}
	statement := declaration.Parent.Parent
	if statement == nil || statement.Kind != ast.KindVariableStatement ||
		statement.Parent == nil || statement.Parent != cast.sourceFile.AsNode() {
		return nil, notLiteral
	}
	if ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport|ast.ModifierFlagsAmbient) {
		return nil, "the pattern's `const` is exported, so another module can recompile it with `compile`"
	}
	if !patternUsedOnlyToTest(cast, symbol, declaration.Name()) {
		return nil, "the pattern's `const` is used for more than calling `test`, " +
			"which can recompile it or replace `test`"
	}
	return ast.SkipParentheses(declaration.Initializer()), ""
}

// patternUsedOnlyToTest reports whether every name in the file that reads symbol is the receiver of a `test` call,
// `pattern.test(...)`. A shorthand property, `{ pattern }`, reads it as its value, and an export specifier naming it
// refuses outright, since a module importing it can recompile it.
func patternUsedOnlyToTest(cast patternCast, symbol *ast.Symbol, declarationName *ast.Node) bool {
	onlyTests := true
	var visit ast.Visitor
	visit = func(current *ast.Node) bool {
		if !onlyTests {
			return true
		}
		if current.Kind == ast.KindIdentifier && current != declarationName && current.Text() == symbol.Name() {
			parent := current.Parent
			named := cast.typeChecker.GetSymbolAtLocation(current)
			if parent != nil && parent.Kind == ast.KindShorthandPropertyAssignment {
				named = cast.typeChecker.GetShorthandAssignmentValueSymbol(parent)
			}
			if parent != nil && parent.Kind == ast.KindExportSpecifier ||
				named == symbol && !patternTestReceiver(current) {
				onlyTests = false
				return true
			}
		}
		return current.ForEachChild(visit)
	}
	cast.sourceFile.AsNode().ForEachChild(visit)
	return onlyTests
}

// patternArmHolder reports whether node may hold the arm of a cast's test: anything up to the function or file
// holding the cast.
func patternArmHolder(node *ast.Node) bool {
	return node != nil && node.Kind != ast.KindSourceFile && !ast.IsFunctionLike(node)
}

// conjunctsOf is condition split at each `&&`, past parentheses: on the true side every one of them held.
func conjunctsOf(condition *ast.Node) []*ast.Node {
	unwrapped := ast.SkipParentheses(condition)
	if unwrapped.Kind == ast.KindBinaryExpression &&
		unwrapped.AsBinaryExpression().OperatorToken.Kind == ast.KindAmpersandAmpersandToken {
		return slices.Concat(
			conjunctsOf(unwrapped.AsBinaryExpression().Left),
			conjunctsOf(unwrapped.AsBinaryExpression().Right),
		)
	}
	return []*ast.Node{unwrapped}
}

// patternTestOf is conjunct as a call of a `test` method on the binding symbol names, `pattern.test(value)`, or nil.
// Whether the method and its receiver are a pattern's is patternTestRefusal's question.
func patternTestOf(typeChecker *checker.Checker, conjunct *ast.Node, symbol *ast.Symbol) *ast.Node {
	if conjunct.Kind != ast.KindCallExpression {
		return nil
	}
	callee := conjunct.AsCallExpression().Expression
	arguments := conjunct.AsCallExpression().Arguments.Nodes
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Text() != "test" || len(arguments) != 1 {
		return nil
	}
	argument := ast.SkipParentheses(arguments[0])
	if argument.Kind != ast.KindIdentifier || typeChecker.GetSymbolAtLocation(argument) != symbol {
		return nil
	}
	return conjunct
}

// patternTestReceiver reports whether name, past parentheses, is the object of `.test` in a call of it.
func patternTestReceiver(name *ast.Node) bool {
	receiver := name
	for receiver.Parent != nil && receiver.Parent.Kind == ast.KindParenthesizedExpression {
		receiver = receiver.Parent
	}
	access := receiver.Parent
	return access != nil && access.Kind == ast.KindPropertyAccessExpression &&
		access.Expression() == receiver && access.Name().Text() == "test" &&
		access.Parent != nil && access.Parent.Kind == ast.KindCallExpression &&
		access.Parent.AsCallExpression().Expression == access
}
