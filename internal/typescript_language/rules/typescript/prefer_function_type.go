package typescript

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// PreferFunctionType flags an interface or type literal whose only member is a call signature.
//
//	valid:   interface Foo { (): void; bar: number; }
//	valid:   interface Foo extends Bar { (): void; }
//	valid:   type Foo = { (): void; new (): Bar; };
//	invalid: interface Foo { (): string; }              type Foo = () => string;
//	invalid: type Foo = { (): string; };                type Foo = () => string;
//	invalid: interface Foo<T> { (bar: T): string; }     type Foo<T> = (bar: T) => string;
//
// A one-member interface holding only a call signature is a function type wearing four extra lines
// of syntax. `type Foo = () => string` says the same thing, reads at a glance, and does not invite
// a reader to look for the other members.
//
// # Two messages, and the second one exists to avoid giving bad advice
//
// The ordinary finding is `functionTypeOverCallableType`. But an interface whose signature mentions
// `this` cannot be rewritten as a function type without changing what `this` means, so the rule
// swaps in `unexpectedThisOnFunctionOnlyInterface`, points at the `this` rather than the member,
// and offers no repair. Upstream reports only the first `this` when there are several, deliberately,
// so the reader gets one message instead of a pile.
//
// A `this` inside a nested type literal does not count, because that code is already invalid
// TypeScript and upstream declines to claim the `this` refers to the interface when the compiler
// says it refers to nothing.
//
// # Three shape differences from the tree upstream walks, all measured
//
// `export interface Foo` is an ExportNamedDeclaration wrapping an interface upstream, and here it is
// an interface carrying a modifier. Same for `export default`. Upstream's fixable test reads
// `node.parent.type === ExportDefaultDeclaration` and its comment relocation reads
// `node.parent.type === ExportNamedDeclaration`; both are modifier tests here, and a port copying
// the parent test would never fire either branch.
//
// An interface's `extends` entry is a `KindTypeReference` here and an expression upstream. Probed
// rather than assumed, after the first version of this rule's probe crashed on the assumption: the
// `Function` test has to read a type reference's name, not an expression.
//
// A member's `Pos()` includes its leading comment and the newline before it, while upstream's
// `member.range[0]` is the token start with comments fetched separately. The fixer below takes the
// member text from `rule.TokenRange` for exactly this reason; using `Pos()` would fold the comment
// into the text and then insert it a second time.
//
// # The repair, and the one case it declines
//
// The rewrite turns `(args): Return` into `(args) => Return`, wraps the result in parentheses when
// the surrounding type is a union, intersection, or array, and for an interface rebuilds the whole
// declaration as a type alias carrying the original type parameters. Comments attached to the
// member move with it, and for an exported interface they move above the export rather than
// between `export` and `type`, which is the only place they are still legal.
//
// Upstream declines to fix `export default interface`, because the replacement would have to become
// `export default type`, which is not a thing. That decline is reproduced.
//
// One further decline is this port's own, and it is stated rather than silent. A member separated by
// a comma rather than a semicolon is legal, and upstream's fixer only strips a semicolon, so
// `type Foo = { (): string, };` is rewritten to `type Foo = () => string,;`. Measured on the
// installed 8.67.0 build and then handed to the TypeScript parser, which rejects it with
// "';' expected". The finding is reproduced and the repair is withheld, because a fix is applied
// unattended and this one turns working code into a syntax error.
//
// # An interface merging with a library's is left alone, where upstream reports it
//
// `interface StringConstructor { (value?: unknown): string; }` at a script's top level, or
// `interface MapConstructor { new <K, V>(): Map<K, V>; }` inside `declare global`, adds a signature
// to lib's own interface. A type alias cannot share a name with an interface, so the repair turns a
// program that compiles into TS2300 against every lib file declaring the name, and lib cannot be
// rewritten to match. An installed package's global interface, like one @types/node declares in its
// `NodeJS` namespace, is no more ours to rewrite than lib's. Upstream reads syntax only and reports
// it. This rule neither reports nor repairs an interface whose merged symbol has a declaration in a
// default library or in a file the compiler found searching node_modules (rule.MergesWithLibrary),
// which is a question for the checker rather than for a list of names, and a module's own interface
// of a lib name, which merges with nothing, still reports. Zero false positives is the reason cohere
// differs from upstream here.
var PreferFunctionType = rule.Rule[rule.NoOptions]{
	Name: "@typescript-eslint/prefer-function-type",
	// The checker and the library reads answer one question, whether an interface merges with a
	// library's (rule.MergesWithLibrary).
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindInterfaceDeclaration: func(node *ast.Node) {
				declaration := node.AsInterfaceDeclaration()
				if declaration.Members == nil || len(declaration.Members.Nodes) != 1 {
					return
				}
				if interfaceHasOneSupertype(declaration) {
					return
				}
				// After the syntax has made it a candidate, so the checker is asked about a handful
				// of interfaces rather than every one.
				if rule.MergesWithLibrary(ruleContext, node) {
					return
				}
				checkPreferFunctionTypeMember(ruleContext, declaration.Members.Nodes[0], node,
					collectInterfaceThisTypes(declaration.Members.Nodes[0]))
			},
			ast.KindTypeLiteral: func(node *ast.Node) {
				literal := node.AsTypeLiteralNode()
				if literal.Members == nil || len(literal.Members.Nodes) != 1 {
					return
				}
				// A type literal never reports the `this` message: upstream's tracking array is
				// populated only while inside an interface, and it passes null here.
				checkPreferFunctionTypeMember(ruleContext, literal.Members.Nodes[0], node, nil)
			},
		}
	},
}

// interfaceHasOneSupertype is upstream's `hasOneSupertype`, whose name says the opposite of what it
// answers: it returns true when the interface has a supertype that disqualifies it, so the caller
// declines. Reproduced under upstream's name so the two read the same.
//
// No supertypes means the interface is a candidate. More than one means it is not. Exactly one is a
// candidate only when that one is the global `Function`, which contributes nothing a function type
// does not already have.
func interfaceHasOneSupertype(declaration *ast.InterfaceDeclaration) bool {
	if declaration.HeritageClauses == nil {
		return false
	}
	types := []*ast.Node{}
	for _, clause := range declaration.HeritageClauses.Nodes {
		heritage := clause.AsHeritageClause()
		if heritage.Types == nil {
			continue
		}
		types = append(types, heritage.Types.Nodes...)
	}
	if len(types) == 0 {
		return false
	}
	if len(types) != 1 {
		return true
	}
	// Upstream tests the name only, without resolving it, so a locally declared `Function` is
	// treated the same as the global one. Reproduced rather than improved: resolving would report
	// an input upstream is silent on.
	//
	// An interface's extends entry parses as a type reference here rather than as an expression,
	// which is the difference this branch exists to bridge.
	entry := types[0]
	if entry.Kind == ast.KindTypeReference {
		typeName := entry.AsTypeReferenceNode().TypeName
		return typeName == nil || typeName.Kind != ast.KindIdentifier || typeName.Text() != "Function"
	}
	if entry.Kind == ast.KindExpressionWithTypeArguments {
		expression := entry.AsExpressionWithTypeArguments().Expression
		return expression == nil || expression.Kind != ast.KindIdentifier ||
			expression.Text() != "Function"
	}
	return true
}

// collectInterfaceThisTypes gathers every `this` in the member, skipping any inside a nested type
// literal.
//
// Upstream keeps a running array and a nesting counter across visitor callbacks; the same answer
// comes out of one walk of the single member, since the array is reset per interface anyway and
// only this member is ever consulted.
func collectInterfaceThisTypes(member *ast.Node) []*ast.Node {
	found := []*ast.Node{}
	var visit func(*ast.Node, int)
	visit = func(node *ast.Node, literalNesting int) {
		if node.Kind == ast.KindThisType && literalNesting == 0 {
			found = append(found, node)
		}
		childNesting := literalNesting
		if node.Kind == ast.KindTypeLiteral {
			childNesting++
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child, childNesting)
			return false
		})
	}
	visit(member, 0)
	return found
}

// checkPreferFunctionTypeMember is upstream's `checkMember`, the single body both anchors share.
func checkPreferFunctionTypeMember(
	ruleContext rule.Context,
	member *ast.Node,
	node *ast.Node,
	thisTypes []*ast.Node,
) {
	returnType := preferFunctionTypeReturnType(member)
	if returnType == nil {
		// A call or construct signature with no annotated return type is not reported. Upstream
		// tests `member.returnType != null` for the same reason: the rewrite needs a colon to turn
		// into an arrow, and without one there is nothing to move.
		return
	}

	isInterface := node.Kind == ast.KindInterfaceDeclaration

	if isInterface && len(thisTypes) > 0 {
		// Pointing at the whole member here would make the message confusing, and reporting every
		// `this` would make it repetitive. Upstream picks the first and says why at the line.
		ruleContext.ReportNode(thisTypes[0], rule.Message{
			Id: "unexpectedThisOnFunctionOnlyInterface",
			Description: "`this` refers to the function type '" +
				node.AsInterfaceDeclaration().Name().Text() +
				"', did you intend to use a generic `this` parameter like " +
				"`<Self>(this: Self, ...) => Self` instead?",
		})
		return
	}

	literalOrInterface := "Type literal"
	if isInterface {
		literalOrInterface = "Interface"
	}
	message := rule.Message{
		Id: "functionTypeOverCallableType",
		Description: literalOrInterface +
			" only has a call signature, you should use a function type instead.",
	}

	fix, hasFix := preferFunctionTypeFix(ruleContext, member, node, returnType, isInterface)
	if !hasFix {
		ruleContext.ReportNode(member, message)
		return
	}
	ruleContext.ReportNodeWithFixes(member, message, fix)
}

// preferFunctionTypeReturnType answers the member's annotated return type, or nil when the member is
// not a signature the rule cares about.
func preferFunctionTypeReturnType(member *ast.Node) *ast.Node {
	switch member.Kind {
	case ast.KindCallSignature:
		return member.AsCallSignatureDeclaration().Type
	case ast.KindConstructSignature:
		return member.AsConstructSignatureDeclaration().Type
	}
	return nil
}

// preferFunctionTypeFix builds the replacement text, or reports that there is none to build.
//
// The second return is false for `export default interface`, which upstream declines because the
// only replacement would be `export default type`, and that is not valid TypeScript. It is false too with a comment
// that silences something inside it or on its first or last line, since the rewrite moves the lines such a comment goes
// by.
func preferFunctionTypeFix(
	ruleContext rule.Context,
	member *ast.Node,
	node *ast.Node,
	returnType *ast.Node,
	isInterface bool,
) (rule.Fix, bool) {
	if isInterface && preferFunctionTypeHasModifier(node, ast.KindDefaultKeyword) ||
		holdsASilencingComment(ruleContext, node) || hasASilencedEdge(ruleContext, node) {
		return rule.Fix{}, false
	}

	source := ruleContext.SourceFile.Text()

	// The member's own text, without the leading trivia. Upstream slices from `member.range[0]`,
	// which is the token start; our `Pos()` would include the comment above it and the newline,
	// and the comment is handled separately below.
	memberRange := rule.TokenRange(ruleContext.SourceFile, member)
	memberText := source[memberRange.Pos():memberRange.End()]

	// The colon that opens the return annotation becomes the arrow. It is the first token behind the parameters, since
	// a comment on either side of it can hold a colon of its own. The parser gives no return type to a signature whose
	// parameters aren't closed, and takes an arrow for the colon with an error.
	parametersCloser := scanner.SkipTrivia(source, member.ParameterList().End())
	colonOffset := scanner.SkipTrivia(source, parametersCloser+1) - memberRange.Pos()
	if memberText[colonOffset] != ':' {
		return rule.Fix{}, false
	}

	suggestion := memberText[:colonOffset] + " =>" + memberText[colonOffset+1:]

	// A trailing semicolon belongs to the member inside the braces and has to be re-attached after
	// the whole type alias rather than left in the middle of it.
	lastCharacter := ""
	if strings.HasSuffix(suggestion, ";") {
		lastCharacter = ";"
		suggestion = suggestion[:len(suggestion)-1]
	} else if strings.HasSuffix(suggestion, ",") {
		// A member may be separated by a comma instead, and upstream's fixer only knows about the
		// semicolon. Measured on the installed 8.67.0 build: `type Foo = { (): string, };` is
		// rewritten to `type Foo = () => string,;`, which the TypeScript parser rejects with
		// "';' expected". That is a fix, so the fix pass would apply it with nobody watching.
		//
		// This port reports the case, as upstream does, and declines the repair. Rewriting the
		// comma to a semicolon instead would be the obvious improvement and is deliberately not
		// taken: it would produce a repair upstream never writes, on a shape nothing here has
		// asked for, and a fix that differs from the reference is the thing this port is least
		// able to defend. Reporting without a repair is the subset that can be shown correct.
		return rule.Fix{}, false
	}

	// A function type binds loosely, so it needs parentheses wherever the surrounding type would
	// otherwise swallow the arrow.
	if preferFunctionTypeShouldWrap(node.Parent) {
		suggestion = "(" + suggestion + ")"
	}

	// The name and the type parameters of an interface are taken over as written, their comments too.
	kept := core.NewTextRange(memberRange.Pos(), memberRange.Pos())
	if isInterface {
		declaration := node.AsInterfaceDeclaration()
		kept = rule.TokenRange(ruleContext.SourceFile, declaration.Name())
		if declaration.TypeParameters != nil {
			// The list ends behind its last parameter, or the comma after that, and its bracket can be lines below.
			closer := scanner.SkipTrivia(source, declaration.TypeParameters.End())
			if source[closer] != '>' {
				return rule.Fix{}, false
			}
			kept = core.NewTextRange(kept.Pos(), closer+1)
		}
		suggestion = "type " + source[kept.Pos():kept.End()] + " = " + suggestion + lastCharacter
	}

	// The node being replaced is the whole declaration for an interface, and the literal for a type
	// literal.
	//
	// Upstream replaces `node.range`, which for an exported interface excludes the `export` because
	// estree puts the interface inside an ExportNamedDeclaration. Here the modifier is part of the
	// interface, so its own token range already starts at `export` and covers exactly what upstream
	// covers plus the keyword upstream leaves in place. The first version of this rule added a
	// modifier adjustment on top of that and deleted the `export` from two of upstream's own
	// outputs; the range needs no adjustment at all.
	nodeRange := rule.TokenRange(ruleContext.SourceFile, node)

	// A comment can't sit between `export` and `type`, so an exported interface's go on lines of their own above the
	// whole statement. Upstream makes a second edit there, because in estree the `export` is a parent of the interface.
	// Any other comment stays right in front of the new type, on the same line where it shared one with the member. A
	// `//` comment never does, since what follows it on its line would be part of it.
	isExported := isInterface && isExportedInterface(node)
	memberLine, _ := scanner.GetECMALineAndByteOffsetOfPosition(ruleContext.SourceFile, memberRange.Pos())
	commentText := ""
	for _, comment := range preferFunctionTypeCommentsFor(ruleContext, node, memberRange, kept) {
		separator := "\n"
		if comment.IsBlock && comment.StartLine == memberLine && !isExported {
			separator = " "
		}
		commentText += comment.Text + separator
	}
	if isExported {
		suggestion = "export " + suggestion
	}
	suggestion = commentText + suggestion

	return rule.ReplaceRange(core.NewTextRange(nodeRange.Pos(), nodeRange.End()), suggestion), true
}

// holdsASilencingComment is whether a comment inside node silences findings, as cohere reads them, or type errors, by
// the list the compiler kept.
func holdsASilencingComment(ruleContext rule.Context, node *ast.Node) bool {
	nodeRange := rule.TokenRange(ruleContext.SourceFile, node)
	isInside := func(directive ast.CommentDirective) bool { return directive.Loc.ContainedBy(nodeRange) }
	silences := func(comment comments.Comment) bool {
		_, isHonored := directives.Recognize(comment.Text)
		return isHonored && comment.Range.ContainedBy(nodeRange)
	}
	return slices.ContainsFunc(ruleContext.SourceFile.CommentDirectives, isInside) ||
		slices.ContainsFunc(comments.ForFile(ruleContext), silences)
}

// hasASilencedEdge is whether a comment outside node silences its first or its last line. The rewrite puts the member's
// code on that line, or a comment of the member's above it, so the comment would silence more than it did, or nothing.
func hasASilencedEdge(ruleContext rule.Context, node *ast.Node) bool {
	source := ruleContext.SourceFile.Text()
	nodeRange := rule.TokenRange(ruleContext.SourceFile, node)
	lineOf := func(position int) int {
		line, _ := scanner.GetECMALineAndByteOffsetOfPosition(ruleContext.SourceFile, position)
		return line
	}
	firstLine, lastLine := lineOf(nodeRange.Pos()), lineOf(nodeRange.End())
	silencesAnEdge := func(comment comments.Comment) bool {
		isInside := func(directive ast.CommentDirective) bool { return directive.Loc.ContainedBy(comment.Range) }
		disable, isDisable := directives.ParseDisable(comment.Text)
		isForALine := isDisable && disable.Scope != directives.ScopeFile
		if comment.Range.Pos() >= nodeRange.End() {
			return isForALine && comment.StartLine == lastLine
		}
		return comment.Range.End() <= nodeRange.Pos() &&
			(isForALine || slices.ContainsFunc(ruleContext.SourceFile.CommentDirectives, isInside)) &&
			lineOf(scanner.SkipTrivia(source, comment.Range.End())) == firstLine
	}
	return slices.ContainsFunc(comments.ForFile(ruleContext), silencesAnEdge)
}

// preferFunctionTypeCommentsFor collects the comments upstream moves with the member.
//
// Upstream asks for `getCommentsBefore(member)` and `getCommentsAfter(member)`. Here that is every comment inside the
// declaration but outside member and kept, the two parts whose text the new type takes over with their comments.
func preferFunctionTypeCommentsFor(
	ruleContext rule.Context,
	node *ast.Node,
	member core.TextRange,
	kept core.TextRange,
) []comments.Comment {
	// The declaration's own token range, not its Pos: `Pos()` reaches back over leading trivia, so
	// a comment written above the interface falls inside it. That is not a comment on the member and
	// upstream does not move it; collecting it duplicated a file-leading comment in one of
	// upstream's own outputs.
	nodeRange := rule.TokenRange(ruleContext.SourceFile, node)
	within := []comments.Comment{}
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.ContainedBy(nodeRange) && !comment.Range.ContainedBy(member) &&
			!comment.Range.ContainedBy(kept) {
			within = append(within, comment)
		}
	}
	return within
}

// preferFunctionTypeShouldWrap is upstream's `shouldWrapSuggestion`.
//
// A union, an intersection, and an array type each bind more tightly than an arrow, so
// `{} | { (): void }` has to become `{} | (() => void)` rather than `{} | () => void`, which parses
// as a union inside a return type.
func preferFunctionTypeShouldWrap(parent *ast.Node) bool {
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindUnionType, ast.KindIntersectionType, ast.KindArrayType:
		return true
	}
	return false
}

// preferFunctionTypeHasModifier answers whether the node carries one specific modifier keyword.
func preferFunctionTypeHasModifier(node *ast.Node, kind ast.Kind) bool {
	modifiers := node.Modifiers()
	if modifiers == nil {
		return false
	}
	for _, modifier := range modifiers.Nodes {
		if modifier.Kind == kind {
			return true
		}
	}
	return false
}

// isExportedInterface answers whether the declaration carries an `export` modifier.
//
// Upstream asks whether the parent is an ExportNamedDeclaration. Here `export` is a modifier on the
// interface itself, so the same question is a modifier test. A port copying the parent test would
// never fire this branch and would leave a comment sitting between `export` and `type`, which does
// not parse.
func isExportedInterface(node *ast.Node) bool {
	return preferFunctionTypeHasModifier(node, ast.KindExportKeyword)
}
