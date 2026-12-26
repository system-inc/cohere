package typescript

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/jsx"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// NoDeprecated is typescript-eslint's `no-deprecated`: using something marked `@deprecated` is a
// finding at the use site, not at the declaration.
//
//	valid:   /** @deprecated */ function a() {}            the declaration itself
//	valid:   import { a } from './a';                       the import, not a use
//	invalid: a();                                           the use
//	invalid: export { /** @deprecated */ b }; ... b();       the tag on the ALIAS, not the original
//
// # The tag can sit on a symbol nobody would think to ask
//
// The last shape above is the whole reason this rule is hard, and it is why the shim carries two
// extra accessors. `export { /** @deprecated */ NormalClass }` puts the tag on the export specifier
// while the class declaration underneath is unmarked. Resolving the import to its target jumps
// straight past the specifier and answers "not deprecated", which is wrong; walking one hop at a
// time sees it. Measured on exactly that input before this file was written:
//
//	resolveAlias                -> KindClassDeclaration    deprecated=false
//	getImmediateAliasedSymbol   -> KindExportSpecifier     deprecated=true, reason="Reason"
//
// So `deprecationInAliasChain` below walks hop by hop rather than resolving, and the third row of
// that measurement is the one that matters most: `normalFunction`, exported through the same block
// with no tag, answers false at every hop. A walk that reported unconditionally would pass both of
// the first two rows and fail only that one.
//
// # Where this diverges from upstream, and why it has to
//
// Upstream reads deprecation through `symbol.getJsDocTags(checker)`, a language service API.
// typescript-go has no such method: it exposes deprecation at the declaration level instead, via
// `ast.GetJSDocDeprecatedTag`. The two are not the same question. `getJsDocTags` merges the tags of
// every declaration a symbol has; the declaration-level call answers about one declaration.
//
// For this rule the difference is visible in exactly one place, and upstream documents it as a
// deliberate choice rather than an accident: a function with overloads has one declaration per
// overload, and asking the merged symbol whether it is deprecated says yes when any overload is.
// Upstream works around its own API there by passing `false` for `checkDeprecationsOfAliasedSymbol`
// on function and method declarations and relying on the resolved signature instead. Reading
// declarations one at a time gives that behaviour directly rather than as a workaround, so
// `deprecationOnSymbol` unions across declarations while `deprecationOnSignatureDeclaration` asks
// about the single declaration a call actually resolved to.
//
// # A use inside a deprecated declaration is not reported, which upstream does
//
// A declaration that is itself `@deprecated` goes away with what it uses, so a deprecated function
// calling another deprecated one is one removal, not two: `/** @deprecated use newest */ function
// alsoOld() { return older(); }` is silent. typescript-eslint 8.74 reports `older` there, measured, so
// this is a deliberate divergence in cohere's favour, by @system_cohere_lint's ruling on #2sa23cv
// (#6ay6vrt).
// Every use inside the declaration counts, at any depth: a deprecated class's methods, a deprecated
// variable's initializer, a deprecated type alias's members. A use beside it, or inside a sibling that
// carries no tag, still reports (isInsideDeprecatedDeclaration).
//
// # The reason text
//
// `deprecatedWithReason` is a distinct message id and 26 of upstream's cases assert its text, so the
// reason is part of the contract rather than decoration. It comes off the tag's comment list, which
// is a NodeList rather than a string because `{@link stat}` parses into its own node. A link node's
// own text is only what follows its name, so concatenating the pieces' text renders `{@link stat}`
// as nothing; `deprecationLinkText` rebuilds it the way `displayPartsToString` does.
var NoDeprecated = rule.Rule[NoDeprecatedOptions]{
	Name: "@typescript-eslint/no-deprecated",

	// The rule cannot answer anything without resolving symbols across files.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// Compiler options and the default library, through type_checking's builtin and specifier helpers.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,

	Run: func(ruleContext rule.Context, options rule.Given[NoDeprecatedOptions]) rule.Listeners {
		// Every listener reads the checker unconditionally, so decline the file once here rather
		// than test for nil at the top of four listeners and once per node inside them.
		//
		// Unreachable through registration, since NeedsTypeChecker is declared right above. It is
		// here for the harness path, where a Context is built by hand and the checker is nil: the
		// registry's crash corpus takes exactly that path, and without this the rule panicked on
		// the first identifier of every shape it was handed. A test in this package pins both the
		// declaration and this decline, so removing either fails loudly rather than going quiet.
		if ruleContext.TypeChecker == nil {
			return nil
		}

		settings, _ := options.Read()

		// report emits with the right message id for whether a reason was given.
		//
		// Upstream branches on `reason ? withReason : plain`, so an empty reason, a bare
		// `/** @deprecated */`, takes the plain branch. The empty string and the absent tag are
		// different states and only the presence flag separates them, which is why every helper
		// below returns (string, bool) rather than a string whose emptiness means absent.
		report := func(node *ast.Node, name string, reason string) {
			if isInsideDeprecatedDeclaration(node) {
				return
			}
			if reason != "" {
				ruleContext.ReportNode(node, rule.Message{
					Id:          "deprecatedWithReason",
					Description: "`" + name + "` is deprecated. " + reason,
				})
				return
			}
			ruleContext.ReportNode(node, rule.Message{
				Id:          "deprecated",
				Description: "`" + name + "` is deprecated.",
			})
		}

		checkIdentifier := func(node *ast.Node) {
			if isDeprecationDeclarationSite(node) || isInsideImportForDeprecation(node) {
				return
			}
			reason, found := deprecationReasonFor(ruleContext, node)
			if !found {
				return
			}
			if deprecationIsAllowed(ruleContext, node, settings) {
				return
			}
			report(node, reportedDeprecationName(node), reason)
		}

		checkObjectLiteralKey := func(node *ast.Node) {
			checkDeprecatedObjectLiteralKey(ruleContext, node, settings, report)
		}

		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				parent := node.Parent
				if parent == nil {
					return
				}
				switch parent.Kind {
				case ast.KindExportDeclaration, ast.KindNamespaceExport:
					return
				case ast.KindJsxClosingElement:
					// `<A></A>` names the component twice and is one use. Upstream's JSXIdentifier
					// listener skips a closing element for the same reason; without this the rule
					// reports the same deprecation twice on the same element.
					return
				}
				// A computed member's property is handled by the element-access listener, which
				// reads the property name off the type rather than resolving the identifier.
				if parent.Kind == ast.KindElementAccessExpression &&
					parent.AsElementAccessExpression().ArgumentExpression == node {
					return
				}
				if parent.Kind == ast.KindExportSpecifier {
					// Only the exported side, and only when the alias itself carries no tag: a tag
					// on the alias is the export's own statement about itself, not a use.
					if parent.AsExportSpecifier().Name() != node {
						return
					}
					if _, tagged := deprecationOnSymbol(
						ruleContext,
						ruleContext.TypeChecker.GetSymbolAtLocation(node),
					); tagged {
						return
					}
				}
				checkIdentifier(node)
			},
			ast.KindPrivateIdentifier: checkIdentifier,
			ast.KindSuperKeyword:      checkIdentifier,
			ast.KindElementAccessExpression: func(node *ast.Node) {
				checkDeprecatedElementAccess(ruleContext, node, settings, report)
			},
			// The members of an object literal that estree calls a Property, which is what upstream's
			// Property listener sees: a longhand key, a shorthand, a method and both accessors. A
			// spread names no key, and a class's method or accessor is declined inside, by its parent.
			ast.KindPropertyAssignment:          checkObjectLiteralKey,
			ast.KindShorthandPropertyAssignment: checkObjectLiteralKey,
			ast.KindMethodDeclaration:           checkObjectLiteralKey,
			ast.KindGetAccessor:                 checkObjectLiteralKey,
			ast.KindSetAccessor:                 checkObjectLiteralKey,
		}
	},
}

// isInsideDeprecatedDeclaration reports whether a use sits inside a declaration whose own JSDoc carries
// `@deprecated`. The parser sets NodeFlagsPossiblyContainsDeprecatedTag on each node such a comment is
// attached to, so the walk tests a flag per ancestor and reads JSDoc only where it is set. A tag on a
// variable statement covers its declarations, which is where the statement's JSDoc attaches.
func isInsideDeprecatedDeclaration(use *ast.Node) bool {
	for ancestor := use.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ancestor.Flags&ast.NodeFlagsPossiblyContainsDeprecatedTag != 0 &&
			ast.GetJSDocDeprecatedTag(ancestor) != nil {
			return true
		}
	}
	return false
}

// reportedDeprecationName is upstream's `getReportedNodeName`.
func reportedDeprecationName(node *ast.Node) string {
	switch node.Kind {
	case ast.KindSuperKeyword:
		return "super"
	case ast.KindPrivateIdentifier:
		return "#" + strings.TrimPrefix(node.Text(), "#")
	}
	return node.Text()
}

// deprecationTagOn finds the `@deprecated` tag governing a declaration.
//
// The walk up is not optional and not defensive. JSDoc attaches to the statement, so
// `/** @deprecated */ export const bare = 1;` hangs its tag on the VariableStatement while the
// symbol's declaration is the VariableDeclaration underneath. Asking the declaration directly
// answers no. Measured on exactly that input: direct lookup false, walk-up true, while an
// undeprecated sibling stays false under both.
//
// The flag test first is the compiler's own fast path: the parser sets
// NodeFlagsPossiblyContainsDeprecatedTag when a comment's text contains `@deprecated`, so a tree
// with no such comment anywhere costs one flag test per declaration rather than a JSDoc walk.
func deprecationTagOn(declaration *ast.Node) *ast.Node {
	if declaration == nil {
		return nil
	}
	if ast.GetCombinedNodeFlags(declaration)&ast.NodeFlagsPossiblyContainsDeprecatedTag == 0 {
		return nil
	}
	for node := declaration; node != nil; node = node.Parent {
		if node.Flags&ast.NodeFlagsPossiblyContainsDeprecatedTag != 0 {
			return ast.GetJSDocDeprecatedTag(node)
		}
	}
	return nil
}

// deprecationReasonOnDeclaration answers about one declaration, returning the tag's text and whether
// a tag was there at all.
//
// The two returns are not redundant: `/** @deprecated */` with no text is a real finding with an
// empty reason, and it takes the `deprecated` message rather than `deprecatedWithReason`. Collapsing
// them into a single string would make an untexted tag indistinguishable from no tag.
func deprecationReasonOnDeclaration(ruleContext rule.Context, declaration *ast.Node) (string, bool) {
	tag := deprecationTagOn(declaration)
	if tag == nil {
		return "", false
	}
	comment := tag.AsJSDocDeprecatedTag().Comment
	if comment == nil {
		return "", true
	}
	// `displayPartsToString`. The comment is a list rather than a string because an inline
	// `{@link stat}` is its own node, and 26 of upstream's cases assert the reassembled text.
	var builder strings.Builder
	for _, piece := range comment.Nodes {
		if ast.IsJSDocLink(piece) || ast.IsJSDocLinkCode(piece) || ast.IsJSDocLinkPlain(piece) {
			builder.WriteString(deprecationLinkText(ruleContext, piece))
			continue
		}
		builder.WriteString(piece.Text())
	}
	return strings.TrimSpace(builder.String()), true
}

// deprecationLinkText is TypeScript's `buildLinkParts`, joined: what `displayPartsToString` makes of
// an inline `{@link}`, `{@linkcode}` or `{@linkplain}` in a tag's text.
//
// The link's node text is only what follows its name, so reading it the way a text piece is read
// turns `Use {@link stat} instead.` into `Use  instead.`, which is what this rule printed until
// upstream's invalid:146 ran (#czy3qsc). Whether the name resolves changes the rendering, and the
// separator rule is upstream's, odd corners included. Measured through TypeScript 6.0.3's
// `getJsDocTags` and `displayPartsToString`:
//
//	{@link stat}         {@link stat}          resolves, nothing follows
//	{@link nope}         {@link nope }         does not resolve, so a space is written before the empty text
//	{@link stat|label}   {@link statlabel}     resolves, so the bar is dropped with no space
//	{@link nope|label}   {@link nope label}
//	{@link stat()}       {@link stat()}        the call parentheses are part of the name
func deprecationLinkText(ruleContext rule.Context, link *ast.Node) string {
	var builder strings.Builder
	switch {
	case ast.IsJSDocLinkCode(link):
		builder.WriteString("{@linkcode ")
	case ast.IsJSDocLinkPlain(link):
		builder.WriteString("{@linkplain ")
	default:
		builder.WriteString("{@link ")
	}
	linkName := link.Name()
	if linkName == nil {
		builder.WriteString(link.Text())
		builder.WriteString("}")
		return builder.String()
	}
	suffix := deprecationLinkNameEnd(link.Text())
	name := ast.EntityNameToString(linkName, nil) + link.Text()[:suffix]
	rest := deprecationLinkSkipSeparator(link.Text()[suffix:])
	builder.WriteString(name)
	if !deprecationLinkNameResolves(ruleContext, linkName) {
		// Upstream's `suffix === 0 || text[suffix] === '|' && !name.endsWith(' ')`.
		if suffix == 0 ||
			(suffix < len(link.Text()) && link.Text()[suffix] == '|' && !strings.HasSuffix(name, " ")) {
			builder.WriteString(" ")
		}
	}
	builder.WriteString(rest)
	builder.WriteString("}")
	return builder.String()
}

// deprecationLinkNameResolves is upstream's test for a declaration behind a link's name: the symbol
// at the name, followed through any alias, with at least one declaration.
func deprecationLinkNameResolves(ruleContext rule.Context, linkName *ast.Node) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(linkName)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.CheckerResolveAlias(ruleContext.TypeChecker, symbol)
	}
	return symbol != nil && len(symbol.Declarations()) > 0
}

// deprecationLinkNameEnd is upstream's `findLinkNameEnd`: how much of the text after a link's name
// still belongs to the name, a URL's remainder up to a bar, call parentheses, or a type argument list.
func deprecationLinkNameEnd(text string) int {
	if strings.HasPrefix(text, "://") {
		if bar := strings.IndexByte(text, '|'); bar >= 0 {
			return bar
		}
		return len(text)
	}
	if strings.HasPrefix(text, "()") {
		return 2
	}
	if strings.HasPrefix(text, "<") {
		brackets := 0
		for index := 0; index < len(text); index++ {
			switch text[index] {
			case '<':
				brackets++
			case '>':
				brackets--
			}
			if brackets == 0 {
				return index + 1
			}
		}
	}
	return 0
}

// deprecationLinkSkipSeparator is upstream's `skipSeparatorFromLinkText`: a bar and the spaces after
// it come off the front of a link's label.
func deprecationLinkSkipSeparator(text string) string {
	if strings.HasPrefix(text, "|") {
		return strings.TrimLeft(text[1:], " ")
	}
	return text
}

// deprecationOnSymbol unions across a symbol's declarations, which is what upstream's
// `getJsDocDeprecation` does by merging tags.
//
// The first tagged declaration wins its reason. For a symbol with one declaration, the common case,
// that is simply that declaration's answer.
func deprecationOnSymbol(ruleContext rule.Context, symbol *ast.Symbol) (string, bool) {
	if symbol == nil {
		return "", false
	}
	for _, declaration := range symbol.Declarations() {
		if reason, found := deprecationReasonOnDeclaration(ruleContext, declaration); found {
			return reason, true
		}
	}
	return "", false
}

// deprecationInAliasChain walks the alias chain one hop at a time.
//
// Resolving the alias in one jump is the tempting version and it is wrong: the tag frequently sits
// on an intermediate export specifier that a resolve skips straight past. See the measurement in
// this rule's header.
//
// `checkTarget` mirrors upstream's `checkDeprecationsOfAliasedSymbol`. It is false for calls to
// functions and methods, where the ultimate target's merged tags would report a deprecated overload
// for a call that resolved to an undeprecated one; those calls consult the resolved signature's own
// declaration instead.
//
// A chain can lead back into itself: `export { Table }` inside the function Table names itself, as
// it does while the function's last brace isn't typed yet, and two files can each export a name from
// the other. So the walk ends at the first name it has been at before. The guard on the alias flag is
// required rather than defensive: both accessors panic on a non-alias, in every build, which is
// asserted in internal/program/shim_alias_test.go.
func deprecationInAliasChain(ruleContext rule.Context, symbol *ast.Symbol, checkTarget bool) (string, bool) {
	if symbol == nil {
		return "", false
	}
	if symbol.Flags()&ast.SymbolFlagsAlias == 0 {
		if checkTarget {
			return deprecationOnSymbol(ruleContext, symbol)
		}
		return "", false
	}

	target := checker.CheckerResolveAlias(ruleContext.TypeChecker, symbol)

	chainSymbol := symbol
	passed := map[*ast.Symbol]struct{}{}
	for chainSymbol != nil && chainSymbol.Flags()&ast.SymbolFlagsAlias != 0 {
		if _, isPassed := passed[chainSymbol]; isPassed {
			break
		}
		passed[chainSymbol] = struct{}{}
		if reason, found := deprecationOnSymbol(ruleContext, chainSymbol); found {
			return reason, true
		}
		if len(chainSymbol.Declarations()) == 0 {
			break
		}
		next := checker.CheckerGetImmediateAliasedSymbol(ruleContext.TypeChecker, chainSymbol)
		if next == nil {
			break
		}
		chainSymbol = next
		if checkTarget && chainSymbol == target {
			return deprecationOnSymbol(ruleContext, chainSymbol)
		}
	}
	return "", false
}

// isDeprecationDeclarationSite is upstream's `isDeclaration`: the name in a declaration is the thing
// being declared, not a use of it, so `/** @deprecated */ function a() {}` does not report on `a`.
//
// Upstream switches on the estree parent type. Our parser names the same positions differently and,
// in two places, does not distinguish them at all, so this asks the question positionally: is the
// node the name of its parent, rather than something the parent refers to.
func isDeprecationDeclarationSite(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil {
		return false
	}

	switch parent.Kind {
	case ast.KindClassDeclaration, ast.KindClassExpression,
		ast.KindVariableDeclaration, ast.KindEnumMember,
		ast.KindMethodDeclaration, ast.KindPropertyDeclaration,
		ast.KindGetAccessor, ast.KindSetAccessor,
		ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction,
		ast.KindEnumDeclaration, ast.KindInterfaceDeclaration,
		ast.KindMethodSignature, ast.KindPropertySignature,
		ast.KindModuleDeclaration, ast.KindTypeAliasDeclaration,
		ast.KindTypeParameter, ast.KindImportEqualsDeclaration,
		ast.KindParameter:
		return parent.Name() == node

	case ast.KindBindingElement:
		// `const { b } = a` reads `a.b`, so the shorthand binding is a use of the source property
		// even though it also declares `b`. Upstream reaches the same answer by a different route:
		// its parser models this as a Property whose key and value are the same node, and it
		// declares only the value side, leaving the key side to report.
		//
		// A renaming form splits the two roles across two nodes, `const { b: renamed } = a`, and
		// then the roles are the obvious ones: the property name is the use, the new name is the
		// declaration.
		element := parent.AsBindingElement()
		// A default value is neither the property read nor the binding declared: in
		// `const [c = a] = []` the `a` is an ordinary use that happens to sit inside a pattern.
		if element.Initializer == node {
			return false
		}
		if element.PropertyName != nil {
			return element.Name() == node
		}
		// An array pattern has no property to read, so its binding is only a declaration:
		// `const [a] = xs` names `a` and reads no member of anything.
		if parent.Parent != nil && parent.Parent.Kind == ast.KindArrayBindingPattern {
			return true
		}
		return false

	case ast.KindPropertyAssignment:
		// `const baz = { foo: bar }` -- `foo` names a key this literal declares, `bar` is a use.
		// In an object pattern the roles invert, but our parser routes patterns through
		// BindingElement rather than PropertyAssignment, so the inversion is handled above.
		return parent.AsPropertyAssignment().Name() == node

	case ast.KindShorthandPropertyAssignment:
		// `{ foo }` in a literal declares the key and uses the binding through one identifier.
		// Upstream reaches the value symbol separately; the identifier itself is the key's
		// declaration, so returning true here would silence the use. It does not: the use is
		// resolved through the shorthand value symbol in deprecationReasonFor.
		return false
	}
	return false
}

// isInsideImportForDeprecation is upstream's `isInsideImport`: importing a deprecated thing is not
// using it, so only the later reference reports.
//
// The walk stops at the same node kinds upstream stops at. Those stops are what keeps it from
// running to the file root on every identifier in the program: an ordinary expression is inside a
// statement inside a function or the Program, all of which answer false immediately.
func isInsideImportForDeprecation(node *ast.Node) bool {
	for current := node; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindImportDeclaration, ast.KindImportEqualsDeclaration:
			return true
		case ast.KindArrowFunction, ast.KindExportDeclaration, ast.KindExportAssignment,
			ast.KindBlock, ast.KindClassDeclaration, ast.KindInterfaceDeclaration,
			ast.KindFunctionDeclaration, ast.KindFunctionExpression,
			ast.KindSourceFile, ast.KindUnionType, ast.KindVariableDeclaration:
			return false
		}
	}
	return false
}

// callLikeParentFor is upstream's `getCallLikeNode`: climbs out of a member access so `a.b.c()`
// asks about the call when the identifier is `c`, and about nothing when it is `a`.
func callLikeParentFor(node *ast.Node) *ast.Node {
	callee := node
	for callee.Parent != nil &&
		callee.Parent.Kind == ast.KindPropertyAccessExpression &&
		callee.Parent.AsPropertyAccessExpression().Name() == callee {
		callee = callee.Parent
	}
	parent := callee.Parent
	if parent == nil {
		return nil
	}
	switch parent.Kind {
	case ast.KindCallExpression:
		if parent.AsCallExpression().Expression == callee {
			return parent
		}
	case ast.KindNewExpression:
		if parent.AsNewExpression().Expression == callee {
			return parent
		}
	case ast.KindTaggedTemplateExpression:
		if parent.AsTaggedTemplateExpression().Tag == callee {
			return parent
		}
	case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement:
		// Both opening forms, through the shared accessor: `<A />` parses as a self-closing element
		// and never produces a JsxOpeningElement, so reading only the first form would make the
		// rule silent on the shape most JSX is actually written in.
		if tagName, _ := jsx.ElementParts(parent); tagName == callee {
			return parent
		}
	}
	return nil
}

// deprecationOnSignatureDeclaration asks about the one declaration a call resolved to.
//
// This is where the declaration-level API is a better fit than upstream's merged-symbol one. A
// function with overloads has one declaration per overload; asking the symbol says yes when any
// overload is deprecated, which reports a call that resolved to an undeprecated overload. Upstream
// works around that by suppressing the aliased-symbol check for functions and methods and consulting
// the signature. Asking the resolved signature's own declaration is the same answer, directly.
func deprecationOnSignatureDeclaration(ruleContext rule.Context, callLike *ast.Node) (string, bool) {
	signature := ruleContext.TypeChecker.GetResolvedSignature(callLike)
	if signature == nil {
		return "", false
	}
	return deprecationReasonOnDeclaration(ruleContext, signature.Declaration())
}

// declaresAsFunctionOrMethod reports whether a symbol's first declaration is a function or method.
//
// Upstream's `symbolDeclarationKind` test, and it selects between the two strategies above. A
// property whose type is function-like carries its tag on the symbol rather than on any signature,
// which is why the test is on the declaration's kind rather than on whether the thing is callable.
func declaresAsFunctionOrMethod(symbol *ast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	switch symbol.Declarations()[0].Kind {
	case ast.KindMethodDeclaration, ast.KindFunctionDeclaration, ast.KindMethodSignature:
		return true
	}
	return false
}

// deprecationForCallLike is upstream's `getCallLikeDeprecation`.
func deprecationForCallLike(ruleContext rule.Context, node *ast.Node, callLike *ast.Node) (string, bool) {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)

	aliased := symbol
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		aliased = checker.CheckerResolveAlias(ruleContext.TypeChecker, symbol)
	}

	if !declaresAsFunctionOrMethod(aliased) {
		if reason, found := deprecationInAliasChain(ruleContext, symbol, true); found {
			return reason, true
		}
		if reason, found := deprecationOnSignatureDeclaration(ruleContext, callLike); found {
			return reason, true
		}
		return deprecationOnSymbol(ruleContext, aliased)
	}

	// A function or method. The chain is walked without consulting the ultimate target, because the
	// target's merged declarations would answer for every overload rather than the one called; the
	// resolved signature answers for the one called.
	if reason, found := deprecationInAliasChain(ruleContext, symbol, false); found {
		return reason, true
	}
	return deprecationOnSignatureDeclaration(ruleContext, callLike)
}

// deprecationForJsxAttribute is upstream's `getJSXAttributeDeprecation`: `<A b="" />` reports on `b`
// when the element's prop type marks it deprecated, so the tag is on a property of the element's
// attribute type rather than on anything the attribute itself resolves to.
//
// Two routes to that type, because one route does not reach both element kinds. A component's
// attribute type is the contextual type of its tag name, which is upstream's route and the only one
// it needs, since estree hands it a tag name that resolves. An intrinsic element's `<div>` has no
// contextual type at the name: its attribute type comes from the JSX namespace's IntrinsicElements
// rather than from a signature, so the name route answers nil and the whole arm goes silent on
// every `<div aria-grabbed>`. Measured with the tag declared in the fixture: the name route reported
// on a component prop and nothing on an intrinsic one.
//
// The second route asks the checker for the attribute's own contextual type and takes the symbol
// that type came from, which is the property the tag sits on. Trying that route alone is worse than
// either: measured, it went silent on both, because for a component the attribute's contextual type
// is the property's type rather than the property.
func deprecationForJsxAttribute(ruleContext rule.Context, opening *ast.Node, propertyName string) (string, bool) {
	tagName, _ := jsx.ElementParts(opening)
	if tagName != nil {
		if contextual := ruleContext.TypeChecker.GetContextualType(tagName, 0); contextual != nil {
			if reason, found := deprecationOnSymbol(ruleContext,
				ruleContext.TypeChecker.GetPropertyOfType(contextual, propertyName)); found {
				return reason, true
			}
		}
	}
	return deprecationOnIntrinsicAttribute(ruleContext, opening, propertyName)
}

// deprecationOnIntrinsicAttribute reaches an intrinsic element's attribute type through the
// element's own type rather than through its tag name.
func deprecationOnIntrinsicAttribute(ruleContext rule.Context, opening *ast.Node, propertyName string) (string, bool) {
	_, attributes := jsx.ElementParts(opening)
	if attributes == nil {
		return "", false
	}
	attributesType := ruleContext.TypeChecker.GetContextualType(attributes, 0)
	if attributesType == nil {
		return "", false
	}
	return deprecationOnSymbol(ruleContext, ruleContext.TypeChecker.GetPropertyOfType(attributesType, propertyName))
}

// deprecationReasonFor is upstream's `getDeprecationReason`: the four ways a use can be deprecated,
// tried in upstream's order.
func deprecationReasonFor(ruleContext rule.Context, node *ast.Node) (string, bool) {
	if callLike := callLikeParentFor(node); callLike != nil {
		return deprecationForCallLike(ruleContext, node, callLike)
	}

	parent := node.Parent
	if parent != nil && node.Kind != ast.KindSuperKeyword {
		switch parent.Kind {
		case ast.KindJsxAttribute:
			if parent.Name() == node && parent.Parent != nil {
				return deprecationForJsxAttribute(ruleContext, parent.Parent.Parent, node.Text())
			}

		case ast.KindBindingElement:
			// `const { b } = a` is a read of `a.b`. The binding's own symbol is the new local, whose
			// declaration carries no tag, so the tag has to be looked up as a property of the type
			// being destructured. The pattern's parent is the declaration that holds the initializer.
			if reason, found := deprecationOnDestructuredProperty(ruleContext, parent, node); found {
				return reason, true
			}

		case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
			// Upstream's identifier route through a Property: `({ key: value })` asks about `value`,
			// and `({ deprecatedBinding })` reports on the shorthand's value binding. A longhand key
			// never reaches here, since it is a declaration site; the key of a literal is
			// checkDeprecatedObjectLiteralKey's, against the literal's contextual type. The literal's
			// own type asked below carries the literal's own property symbols, tagged only where the
			// literal itself tags a member, and upstream asks it all the same.
			owner := parent.Parent
			if owner != nil {
				objectType := ruleContext.TypeChecker.GetTypeAtLocation(owner)
				if objectType != nil {
					if reason, found := deprecationOnSymbol(ruleContext,
						ruleContext.TypeChecker.GetPropertyOfType(objectType, node.Text())); found {
						return reason, true
					}
				}
			}
			propertySymbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)
			if reason, found := deprecationInAliasChain(ruleContext, propertySymbol, true); found {
				return reason, true
			}
			if reason, found := deprecationOnSymbol(ruleContext, propertySymbol); found {
				return reason, true
			}
			// `const bar = { test }` writes one identifier that both names the new key and reads the
			// outer binding, and the symbol at that location is the key. The tag is on the binding,
			// so reaching it needs the checker's own shorthand accessor; without this the case is
			// silent while the equivalent longhand `{ test: test }` reports.
			if parent.Kind == ast.KindShorthandPropertyAssignment {
				var valueDeclaration *ast.Node
				if propertySymbol != nil {
					valueDeclaration = propertySymbol.ValueDeclaration()
				}
				if valueDeclaration != nil {
					return deprecationOnSymbol(ruleContext,
						ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(valueDeclaration))
				}
			}
			return "", false
		}
	}

	return deprecationInAliasChain(ruleContext, ruleContext.TypeChecker.GetSymbolAtLocation(node), true)
}

// checkDeprecatedElementAccess is upstream's `checkMemberExpression`, the computed-access arm:
// `a['deprecatedKey']` names the property through a literal rather than an identifier, so the
// property has to be looked up on the object's type by that literal's value.
//
// A non-literal index, `a[k]`, is silent in both: nothing here can know what `k` is.
func checkDeprecatedElementAccess(
	ruleContext rule.Context,
	node *ast.Node,
	settings NoDeprecatedOptions,
	report func(*ast.Node, string, string),
) {
	access := node.AsElementAccessExpression()
	argument := access.ArgumentExpression
	if argument == nil {
		return
	}

	// Upstream asks whether the argument's type is a literal type, not whether its syntax is a
	// literal. The difference is the whole arm: `const key = 'b'; a[key]` has a non-literal argument
	// whose type is the literal `'b'`, and reading syntax alone is silent on it. Measured: seven of
	// upstream's invalid cases index through such a variable, and one indexes through a `as const`.
	//
	// The negative control is `const complex = Symbol() as any; a[complex]`, whose type is not a
	// literal and which must stay silent; asking the type keeps it silent while a rule that simply
	// resolved the argument would not.
	propertyName, named := literalPropertyName(ruleContext, argument)
	if !named {
		return
	}

	objectType := ruleContext.TypeChecker.GetTypeAtLocation(access.Expression)
	if objectType == nil {
		return
	}
	reason, found := deprecationOnSymbol(
		ruleContext,
		ruleContext.TypeChecker.GetPropertyOfType(objectType, propertyName),
	)
	if !found {
		return
	}
	if deprecationTypeIsAllowed(ruleContext, objectType, settings) {
		return
	}
	report(argument, propertyName, reason)
}

// checkDeprecatedObjectLiteralKey is upstream's `checkObjectLiteralProperty`: the key of an object
// literal names a property of the type the literal is written to, so `takePlain({ oldValue: 1 })`
// reports `oldValue` when the parameter's type marks it deprecated.
//
// The type asked is the literal's contextual type, not its own. The literal's own type is built from
// the literal, so its `oldValue` is the literal's own property symbol, declared by the key and tagged
// only if the literal tags it; asking that type is silent on every key written to a deprecated member,
// which is what this rule did until #6asy9e8, and reports a key the literal tags itself, which is a
// declaration rather than a use.
// The contextual type is the one the literal is checked against, and in a call it is the resolved
// signature's parameter, instantiated, so `takeGeneric<T>(options: Readonly<Wrapped<T> & {...}>)`
// reaches the tagged member through the mapped type and the intersection: the checker's property
// for either carries the declarations it came from.
//
// A literal with no contextual type, `const bare = { oldValue: 1 }`, has nothing to name a
// property of and stays silent, as it does upstream. The same absence keeps a destructuring
// assignment out, `({ oldValue: local } = source)`: estree parses its left side as an ObjectPattern,
// which upstream's Property listener never sees, and our parser writes it as a literal whose
// contextual type the checker leaves nil, since only the right operand of an assignment gets one.
func checkDeprecatedObjectLiteralKey(
	ruleContext rule.Context,
	node *ast.Node,
	settings NoDeprecatedOptions,
	report func(*ast.Node, string, string),
) {
	literal := node.Parent
	if literal == nil || literal.Kind != ast.KindObjectLiteralExpression {
		return
	}
	key := node.Name()
	if key == nil {
		return
	}
	reported := key
	var propertyName string
	switch key.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNumericLiteral:
		propertyName = key.Text()
	case ast.KindComputedPropertyName:
		// Upstream asks the key's type, as the element-access arm does, so `[name]` with a literal
		// type names a property and `[someString]` names none. The finding sits on the expression
		// inside the brackets, which is what estree hands upstream as the key.
		reported = key.Expression()
		name, named := literalPropertyName(ruleContext, reported)
		if !named {
			return
		}
		propertyName = name
	default:
		return
	}

	contextualType := ruleContext.TypeChecker.GetContextualType(literal, 0)
	if contextualType == nil {
		return
	}
	reason, owner, found := deprecationOnContextualProperty(ruleContext, contextualType, propertyName)
	if !found {
		return
	}
	if deprecationTypeIsAllowed(ruleContext, owner, settings) {
		return
	}
	report(reported, propertyName, reason)
}

// deprecationOnContextualProperty is upstream's `getPropertyDeprecation`: the tag on a key's property,
// asked of each member of the contextual type in turn, with the member that carried it, which is what
// the allowlist is matched against.
//
// One member at a time, because the checker's property of a whole union exists only where every member
// has it. Motion's `transition?: Transition` reaches a literal as `Transition | undefined`, and
// `undefined` has no `staggerChildren`, so asking the union is silent on the deprecated key that each
// object member declares.
//
// A primitive member is skipped, where upstream asks it. Asking `string` for a property asks its
// apparent type, `String`, and `String.prototype.anchor` is deprecated, so upstream reports `anchor` in
// `{ anchor }` written to a parameter typed `string | Readonly<Record<string, string>>`. An object
// literal is never a string, so the literal names a property of the members it can be, and those are
// what is asked.
func deprecationOnContextualProperty(
	ruleContext rule.Context,
	contextualType *checker.Type,
	propertyName string,
) (string, *checker.Type, bool) {
	for member := range type_checking.UnionTypePartsSequence(contextualType) {
		if type_checking.IsTypeFlagSet(member, checker.TypeFlagsPrimitive) {
			continue
		}
		if reason, found := deprecationOnSymbol(
			ruleContext,
			ruleContext.TypeChecker.GetPropertyOfType(member, propertyName),
		); found {
			return reason, member, true
		}
	}
	return "", nil, false
}

// deprecationTypeIsAllowed asks whether a type is on the allowlist.
//
// The early return on an empty allowlist is what keeps the default configuration from paying for
// this at all: with no `allow` key, which is every configuration that does not name one, the rule
// never walks a specifier.
func deprecationTypeIsAllowed(ruleContext rule.Context, subject *checker.Type, settings NoDeprecatedOptions) bool {
	if subject == nil || (len(settings.Allow) == 0 && len(settings.AllowInline) == 0) {
		return false
	}
	return type_checking.TypeMatchesSomeSpecifier(subject, settings.Allow, settings.AllowInline, ruleContext.Program)
}

// deprecationIsAllowed asks whether the thing at a node is on the allowlist.
//
// Upstream asks twice, `typeMatchesSomeSpecifier` and then `valueMatchesSomeSpecifier`, because a
// deprecated value and a deprecated type are different questions and the allowlist answers both.
// The value form resolves the node's own symbol to its declaration and matches on where that lives,
// which is what makes `{ from: 'package', name: 'exists', package: 'fs' }` allow the imported
// binding rather than only the type it happens to have.
func deprecationIsAllowed(ruleContext rule.Context, node *ast.Node, settings NoDeprecatedOptions) bool {
	if len(settings.Allow) == 0 && len(settings.AllowInline) == 0 {
		return false
	}
	subject := ruleContext.TypeChecker.GetTypeAtLocation(node)
	if deprecationTypeIsAllowed(ruleContext, subject, settings) {
		return true
	}
	return deprecationValueIsAllowed(ruleContext, node, settings)
}

// deprecationValueIsAllowed is upstream's `valueMatchesSomeSpecifier`.
//
// Separate from the type question because a deprecated binding and a deprecated type are different
// things to allow. `{ from: 'package', name: 'exists', package: 'fs' }` is a statement about where
// the imported `exists` came from, which the type of `exists` alone cannot answer.
func deprecationValueIsAllowed(ruleContext rule.Context, node *ast.Node, settings NoDeprecatedOptions) bool {
	return type_checking.ValueMatchesSomeSpecifier(
		node, settings.Allow, settings.AllowInline, ruleContext.Program,
		ruleContext.TypeChecker.GetTypeAtLocation(node))
}

// literalPropertyName is upstream's `propertyType.isLiteral()` test: the name a computed access
// selects, when the checker can pin it to one.
//
// The question is about the type rather than the syntax. `a['b']`, `const key = 'b'; a[key]` and
// `a[key as const]` all have the literal type `'b'` while only the first has literal syntax, and
// upstream reports on all three. `a[someString]` and `a[Symbol() as any]` do not narrow to a
// literal and stay silent, which is what keeps this from reporting on every computed access.
//
// A numeric literal is stringified, because that is how a property is named: `a[1]` selects `"1"`.
func literalPropertyName(ruleContext rule.Context, argument *ast.Node) (string, bool) {
	argumentType := ruleContext.TypeChecker.GetTypeAtLocation(argument)
	if argumentType == nil {
		return "", false
	}
	if argumentType.IsStringLiteral() {
		if value, ok := argumentType.AsLiteralType().Value().(string); ok {
			return value, true
		}
		return "", false
	}
	if argumentType.IsNumberLiteral() {
		// The numeric value's own String() is the property name the checker would use, and it is
		// what upstream's `String(propertyType.value)` produces.
		return fmt.Sprint(argumentType.AsLiteralType().Value()), true
	}
	return "", false
}

// deprecationOnDestructuredProperty answers about `const { b } = a`: the tag is on `a`'s property
// `b`, not on the new local the pattern declares.
//
// The type to look the property up on is the type of whatever the pattern destructures, which is
// the initializer of the declaration the pattern belongs to, or the pattern's own type when it is
// nested inside another pattern.
func deprecationOnDestructuredProperty(ruleContext rule.Context, element *ast.Node, node *ast.Node) (string, bool) {
	pattern := element.Parent
	if pattern == nil {
		return "", false
	}
	sourceType := ruleContext.TypeChecker.GetTypeAtLocation(pattern)
	if sourceType == nil {
		return "", false
	}
	return deprecationOnSymbol(ruleContext, ruleContext.TypeChecker.GetPropertyOfType(sourceType, node.Text()))
}
