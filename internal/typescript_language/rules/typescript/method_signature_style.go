package typescript

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	shimchecker "github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// messageMethodSignatureStyleErrorMethod is upstream's `errorMethod`.
func messageMethodSignatureStyleErrorMethod() rule.Message {
	return rule.Message{
		Id: "errorMethod",
		Description: "This is written as a shorthand method signature, which TypeScript checks " +
			"bivariantly: a parameter can be narrowed by an implementer and the compiler will not " +
			"object, so a call that type-checks can still be wrong at runtime. A function property " +
			"is checked the strict way and catches that.",
	}
}

// messageMethodSignatureStyleErrorProperty is upstream's `errorProperty`.
func messageMethodSignatureStyleErrorProperty() rule.Message {
	return rule.Message{
		Id: "errorProperty",
		Description: "This project writes interface members as shorthand methods, and this one is " +
			"a property holding a function type. The two differ in how the compiler checks " +
			"parameters, so mixing them in one codebase means a reader cannot tell which rule " +
			"applies without looking at the punctuation.",
	}
}

// messageMethodSignatureStyleConvertToMethod is upstream's `convertToMethodSignature`.
func messageMethodSignatureStyleConvertToMethod() rule.Message {
	return rule.Message{
		Id: "convertToMethodSignature",
		Description: "Convert to a method signature. There is no syntax for a readonly method, so " +
			"this drops the `readonly` modifier and the member becomes reassignable.",
	}
}

// MethodSignatureStyleSetting is upstream's one option, `'method' | 'property'`.
type MethodSignatureStyleSetting string

const (
	// MethodSignatureStyleProperty is `"property"`, upstream's default: a shorthand method reports.
	MethodSignatureStyleProperty MethodSignatureStyleSetting = "property"

	// MethodSignatureStyleMethod is `"method"`: a property holding a function type reports.
	MethodSignatureStyleMethod MethodSignatureStyleSetting = "method"
)

// methodSignatureParameterVerdict is what a parameter's type literal says about one of its method
// signatures: whether its repair is offered, withheld, or its finding dropped. See the rule's doc comment.
type methodSignatureParameterVerdict int

const (
	// methodSignatureParameterFixable is today's verdict, for a member outside a parameter's type literal
	// as well as for one whose every caller is in this file and passes nothing that fits only the method.
	methodSignatureParameterFixable methodSignatureParameterVerdict = iota

	// methodSignatureParameterReportedWithoutFix is a member no witness holds to its method form, whose
	// callers may live in another file.
	methodSignatureParameterReportedWithoutFix

	// methodSignatureParameterSilent is a member a library type or this file's argument holds to its
	// method form: it fits the method and fails the property.
	methodSignatureParameterSilent
)

// MethodSignatureStyle requires one spelling for a signature, a shorthand method or a property.
//
//	valid (property): interface I { m: (a: string) => void; }
//	valid (method):   interface I { m(a: string): void; }
//	valid (property): interface I { m(): this; }        a this return has no property spelling
//	invalid (property): interface I { m(a: string): void; }   becomes m: (a: string) => void;
//	invalid (method):   interface I { m: (a: string) => void; } becomes m(a: string): void;
//
// Ported from `@typescript-eslint/method-signature-style`, reading the clone at
// `packages/eslint-plugin/src/rules/method-signature-style.ts` and measuring every verdict and every
// repair against the installed 8.67.0 build driven through the ESLint 10.8.1 Linter API.
//
// # The repair rebuilds a signature, and it is type-safe because it copies rather than re-renders
//
// This is the shape that lost type information twice in this project: a fixer that constructs a
// replacement drops whatever it does not think to re-render. Upstream avoids it by splicing raw
// source for the two parts that can hold anything: the parameter list is copied from its opening
// parenthesis to its closing one, and the type parameter list is copied whole. Only the key, the
// arrow and the return type are assembled.
//
// So everything inside those spans survives without being enumerated. Measured on the installed
// build, and every row also checked through the TypeScript compiler to confirm the member's type is
// unchanged:
//
//	m<T extends object>(a: T): T;   m: <T extends object>(a: T) => T;   generics and constraints
//	m(a?: string): void;            m: (a?: string) => void;            an optional parameter
//	m(...a: string[]): void;        m: (...a: string[]) => void;        a rest parameter
//	m?(a: string): void;            m?: (a: string) => void;            an optional MEMBER
//	m(/* c */ a: string): void;     m: (/* c */ a: string) => void;     a comment in the list
//	[k](a: string): void;           [k]: (a: string) => void;           a computed key
//
// # An absent return type becomes an explicit `any`, and that is not a widening
//
// `getMethodReturnType` returns the literal string `any` when there is no annotation, because a
// method signature with no return type already is `any` and the property form has nowhere to put an
// implicit one. Measured through the compiler: `m(a: string);` and `m: (a: string) => any;` are both
// `(a: string) => any`. Reproduced rather than declined.
//
// # Three places upstream declines, all reproduced
//
// A `this` return type has no property spelling, since `this` in a function type means something
// else, so the finding fires and the repair is withheld. A member inside a module declaration is
// reported without a repair, which upstream does not explain and which is reproduced rather than
// improved. And a `readonly` function property converts to a method that is no longer readonly,
// which is a behavior change, so upstream offers it as a suggestion rather than a fix.
//
// The `readonly` case is the one worth naming: it is the same judgment this project applies when it
// declines a fixer that would drop a type, arrived at independently by upstream, and it is why this
// rule carries both `fixable` and `hasSuggestions`.
//
// # An interface merging with a library's is left alone, where upstream reports it
//
// `interface ArrayConstructor { isArray(arg: unknown): arg is readonly unknown[]; }` at a script's
// top level, or inside `declare global`, adds an overload to lib's own `ArrayConstructor`. The
// property spelling cannot sit beside lib's method of the same name: the repair turns a program that
// compiles into TS2717 or TS2300, by the order the compiler merges in, and the other direction puts
// a method beside lib's function property, TS2300. Lib cannot be rewritten to match, so the finding
// could never be fixed honestly. An installed package's global interface, like @types/node's
// `NodeJS.Process` merged into inside `declare global { namespace NodeJS { ... } }`, is no more ours
// to rewrite than lib's. Upstream reads syntax only and reports both. This rule neither reports nor
// repairs a member of an interface whose merged symbol has a declaration in a default library or in a
// file the compiler found searching node_modules (rule.MergesWithLibrary), which is a question for
// the checker rather than for a list of names, and a module's own interface of a lib name, which
// merges with nothing, still reports. Zero false positives is the reason cohere differs from upstream
// here.
//
// The same holds at depth. `replace(searchValue: { [Symbol.replace](string: string, ...): string },
// ...)` merged into String is an overload of lib's `replace`, and the method signature in its
// parameter's type literal decides which arguments that overload accepts: a method's parameters are
// checked bivariantly and a function property's strictly, so a call that compiles against one spelling
// fails against the other. The form is meaning there, not style, so a member of a type literal
// anywhere inside a member that merges by name with a library's (rule.InsideMemberMergingWithLibrary)
// is left alone in both directions. One inside a member the program adds under a name the library does
// not declare, or inside a module's own interface, still reports.
//
// # A parameter's type literal is asked what the program passes it
//
// Outside a library merge the same spelling question comes back wherever a type literal is a
// parameter's declared type: `function run(target: { m(x: string): void })`. TypeScript compares a
// method member bivariantly and a function property strictly, so the property form refuses a value
// whose member only fits bivariantly, and the repair can turn a program that compiles into one that
// does not. lib's own RegExp is one: passed to `{ [Symbol.replace](string: string, replacer: (substring:
// string, ...args: any[]) => unknown): string }`, it fits the method form, and its `[Symbol.replace]`,
// whose replacer must return a string, fails the property form (TS2345). A repair that writes code that
// does not compile costs more than the finding is worth, so for a method signature in a type literal
// that is a parameter's declared type, and only there, the checker is asked what may be passed:
//
//   - Library witnesses. A global interface or class a default library declares, whose declared type is
//     assignable to the literal as written and whose member of that name fails the property form. lib
//     cannot be changed, so the method form is carrying meaning, not style.
//   - This file's arguments. Each argument at a call in this file that resolves to the declaring
//     signature, at that parameter's position, tested the same way. `run({ m(x: 'a') {} })` fits the
//     method form and is TS2322 under the property form.
//
// The property form is each of the member's signatures copied with no declaration, so the checker
// reads its kind as unknown and compares it strictly. A witness's member has some copy that none of
// its signatures is assignable to, which is how TypeScript relates an overloaded value to a function
// type, so the value fails the property form. Any witness silences the finding. With none, the repair
// is offered only when every caller is provably in this file: the declaring function is not exported
// nor global, and every reference to it in the file is the callee of a call. Otherwise, an exported
// function or one read as a value, a method of an interface or class, a call or construct signature,
// the finding reports without a repair: the style is still worth naming, and what another file passes
// cannot be proved to fit the property form without reading that file.
//
// The library's carriers of a member name are found once per checker and remembered for the program
// (rule.DefaultLibraryGlobalsCarrying). The verdict reads lib, which the type fingerprint's global
// component already hashes with every script and `declare global` that could merge into a lib
// interface, and this file and its imports, so a cached verdict moves whenever what decided it does.
//
// # Overloads merge into an intersection
//
// Two method signatures sharing a key cannot become two properties, so the repair writes one
// property whose type is an intersection of function types and deletes the others. The finding still
// fires once per signature, so a pair of overloads reports twice and the first repair does all the
// work.
var MethodSignatureStyle = rule.Rule[MethodSignatureStyleOptions]{
	Name: "@typescript-eslint/method-signature-style",
	// The checker and the library reads answer two questions: whether the member's interface merges
	// with a library's (rule.MergesWithLibrary), or the member it sits in, for a member of a type
	// literal (rule.InsideMemberMergingWithLibrary), and, for a member of a parameter's type literal,
	// whether a library type or this file's argument fits only the method form
	// (methodSignatureParameterVerdictOf).
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[MethodSignatureStyleOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		// The zero value is not the default and this is the normal path, not a defensive branch. A
		// rule configured as a bare `"error"` is handed nil options, because `DecodeOptionsInto`
		// errors on empty input and the config layer turns that into nil. A bare type assertion
		// would then yield the empty string, matching neither arm, and the rule would register on
		// every file and report nothing while every decoder-routed fixture stayed green.
		parsed, decoded := options.Read()
		if !decoded {
			parsed = DefaultMethodSignatureStyleOptions()
		}

		if parsed.Style == MethodSignatureStyleProperty {
			// The file's calls are gathered on the first parameter's type literal that asks, which most
			// files never have.
			var calls []*ast.Node
			gathered := false
			fileCalls := func() []*ast.Node {
				if !gathered {
					calls = methodSignatureCallsIn(ruleContext.SourceFile)
					gathered = true
				}
				return calls
			}
			return rule.Listeners{
				ast.KindMethodSignature: func(node *ast.Node) {
					reportMethodSignatureShouldBeProperty(ruleContext, node, fileCalls)
				},
			}
		}

		return rule.Listeners{
			ast.KindPropertySignature: func(node *ast.Node) {
				reportMethodSignaturePropertyShouldBeMethod(ruleContext, node)
			},
		}
	},
}

// reportMethodSignatureShouldBeProperty is upstream's `TSMethodSignature` visitor under `property`.
func reportMethodSignatureShouldBeProperty(ruleContext rule.Context, node *ast.Node, fileCalls func() []*ast.Node) {
	signature := node.AsMethodSignatureDeclaration()

	// A getter or setter signature is `kind !== 'method'` upstream and is not this rule's business.
	// typescript-go gives those their own node kinds, so reaching this listener already excludes
	// them and no test is written.

	key, keyed := methodSignatureKeyText(ruleContext, node, signature.Name())
	if !keyed || methodSignatureMergesWithLibrary(ruleContext, node) {
		return
	}

	// A member of a parameter's type literal: silent when something passed there fits only the method
	// form, and reported without a repair when a caller elsewhere might pass such a thing.
	switch methodSignatureParameterVerdictOf(ruleContext, node, fileCalls) {
	case methodSignatureParameterSilent:
		return
	case methodSignatureParameterReportedWithoutFix:
		ruleContext.ReportNode(node, messageMethodSignatureStyleErrorMethod())
		return
	case methodSignatureParameterFixable:
	}

	// Upstream's `skipFix`: a `this` return type has no meaning in a function type, so the finding
	// fires and the repair is withheld.
	skipFix := methodSignatureReturnMentionsThis(signature.Type)

	// A member inside a module declaration is reported without a repair. Upstream gives no reason
	// and this reproduces the decision rather than improving on it.
	if methodSignatureIsInsideModule(node) {
		ruleContext.ReportNode(node, messageMethodSignatureStyleErrorMethod())
		return
	}

	siblings := methodSignatureSiblingsOf(node)
	var duplicates []*ast.Node
	for _, sibling := range siblings {
		if sibling == node || sibling.Kind != ast.KindMethodSignature {
			continue
		}
		siblingKey, siblingKeyed := methodSignatureKeyText(ruleContext, sibling,
			sibling.AsMethodSignatureDeclaration().Name())
		if siblingKeyed && siblingKey == key {
			duplicates = append(duplicates, sibling)
		}
	}

	if skipFix {
		ruleContext.ReportNode(node, messageMethodSignatureStyleErrorMethod())
		return
	}

	if len(duplicates) > 0 {
		// Every signature in the group reports, and only the first one carries the repair.
		//
		// Upstream attaches the same whole-group rewrite to every signature, so its two findings
		// carry two overlapping fixes. That works there because ESLint applies one fix per pass and
		// re-lints, and the second finding is gone by the next pass. Our fix pass flattens a run's
		// fixes into independent proposals and refuses an overlap outright, so attaching both would
		// mean neither lands.
		//
		// Measured: upstream's `cohereAndFix` on `m(a: string): void; m(a: number): void;` writes
		// `m: ((a: string) => void) & ((a: number) => void);`, which is exactly what the first
		// signature's repair alone produces here. The judgment is unchanged, both signatures still
		// report, and only the redundant second copy of the repair is dropped.
		first := node
		for _, duplicate := range duplicates {
			if duplicate.Pos() < first.Pos() {
				first = duplicate
			}
		}
		if first != node {
			ruleContext.ReportNode(node, messageMethodSignatureStyleErrorMethod())
			return
		}

		fixes, buildable := methodSignatureOverloadFixes(ruleContext, node, duplicates, key)
		if !buildable {
			ruleContext.ReportNode(node, messageMethodSignatureStyleErrorMethod())
			return
		}
		ruleContext.ReportNodeWithFixes(node, messageMethodSignatureStyleErrorMethod(), fixes...)
		return
	}

	parameters, parametersReadable := methodSignatureParametersText(ruleContext, node,
		signature.Parameters, signature.TypeParameters)
	if !parametersReadable {
		ruleContext.ReportNode(node, messageMethodSignatureStyleErrorMethod())
		return
	}
	returnType := methodSignatureReturnTypeText(ruleContext, signature.Type)
	delimiter := methodSignatureDelimiterOf(ruleContext, node)

	ruleContext.ReportNodeWithFixes(node, messageMethodSignatureStyleErrorMethod(),
		rule.ReplaceRange(rule.TokenRange(ruleContext.SourceFile, node),
			key+": "+parameters+" => "+returnType+delimiter))
}

// methodSignatureOverloadFixes builds upstream's intersection repair for a duplicated key.
//
// Every signature sharing the key becomes one function type, joined with `&`, written at the first
// of them in source order, and the rest are deleted along with the whitespace that followed them.
func methodSignatureOverloadFixes(
	ruleContext rule.Context,
	node *ast.Node,
	duplicates []*ast.Node,
	key string,
) ([]rule.Fix, bool) {
	ordered := make([]*ast.Node, 0, len(duplicates)+1)
	ordered = append(ordered, node)
	ordered = append(ordered, duplicates...)
	// Upstream sorts by start position, so the intersection reads in source order regardless of
	// which signature the listener happens to be visiting.
	for outer := 1; outer < len(ordered); outer++ {
		candidate := ordered[outer]
		inner := outer - 1
		for inner >= 0 && ordered[inner].Pos() > candidate.Pos() {
			ordered[inner+1] = ordered[inner]
			inner--
		}
		ordered[inner+1] = candidate
	}

	var builder strings.Builder
	for index, member := range ordered {
		signature := member.AsMethodSignatureDeclaration()
		parameters, readable := methodSignatureParametersText(ruleContext, member,
			signature.Parameters, signature.TypeParameters)
		if !readable {
			return nil, false
		}
		if index > 0 {
			builder.WriteString(" & ")
		}
		// Upstream writes `(${params} => ${returnType})`, and `params` already carries its own
		// parentheses, so the rendered constituent is `((a: string) => void)` from one pair written
		// here. Writing two produced `((( ... ` and left the parentheses unbalanced.
		builder.WriteString("(")
		builder.WriteString(parameters)
		builder.WriteString(" => ")
		builder.WriteString(methodSignatureReturnTypeText(ruleContext, signature.Type))
		builder.WriteString(")")
	}

	// One replacement over the whole group rather than a rewrite plus a removal per duplicate.
	//
	// Upstream emits exactly that pair, and ESLint then merges a finding's fixes into a single
	// range running from the first edit's start to the last edit's end, splicing the untouched text
	// between them back in. Measured on a three-overload case: upstream's rule yields a rewrite and
	// two removals, and the fix ESLint actually applies is one replacement of `[19,61)` whose text
	// ends in the newline and indentation that preceded the closing brace.
	//
	// Our linter does not merge, it flattens fixes into independent proposals, so reproducing
	// upstream's shape literally deletes the whitespace between the signatures and leaves the
	// closing brace indented as if a member were still there. Writing the merged span directly is
	// the same edit ESLint performs and it cannot half-apply.
	last := ordered[len(ordered)-1]
	groupStart := rule.TokenRange(ruleContext.SourceFile, ordered[0]).Pos()
	groupEnd := last.End()
	if groupStart > groupEnd || groupEnd > len(ruleContext.SourceFile.Text()) {
		return nil, false
	}

	return []rule.Fix{
		rule.ReplaceRange(ruleContext.SourceFile.AsNode().Loc.WithPos(groupStart).WithEnd(groupEnd),
			key+": "+builder.String()+methodSignatureDelimiterOf(ruleContext, last)),
	}, true
}

// reportMethodSignaturePropertyShouldBeMethod is upstream's `TSPropertySignature` visitor.
func reportMethodSignaturePropertyShouldBeMethod(ruleContext rule.Context, node *ast.Node) {
	property := node.AsPropertySignatureDeclaration()

	typeNode := property.Type
	if typeNode == nil || typeNode.Kind != ast.KindFunctionType {
		return
	}
	functionType := typeNode.AsFunctionTypeNode()

	key, keyed := methodSignatureKeyText(ruleContext, node, property.Name())
	if !keyed || methodSignatureMergesWithLibrary(ruleContext, node) {
		return
	}
	parameters, readable := methodSignatureParametersText(ruleContext, typeNode,
		functionType.Parameters, functionType.TypeParameters)
	if !readable {
		ruleContext.ReportNode(node, messageMethodSignatureStyleErrorProperty())
		return
	}
	returnType := methodSignatureReturnTypeText(ruleContext, functionType.Type)
	delimiter := methodSignatureDelimiterOf(ruleContext, node)

	replacement := key + parameters + ": " + returnType + delimiter
	fix := rule.ReplaceRange(rule.TokenRange(ruleContext.SourceFile, node), replacement)

	// There is no syntax for a readonly method signature, so the conversion drops the modifier and
	// the member becomes reassignable. That is a behavior change rather than a spelling change, so
	// upstream offers it as a suggestion a human chooses rather than as a fix the fix pass applies
	// unattended. Reproducing the distinction is part of the port.
	if methodSignatureHasModifier(node, ast.KindReadonlyKeyword) {
		ruleContext.ReportNodeWithSuggestions(node, messageMethodSignatureStyleErrorProperty(),
			rule.Suggestion{
				Message: messageMethodSignatureStyleConvertToMethod(),
				Fixes:   []rule.Fix{fix},
			})
		return
	}

	ruleContext.ReportNodeWithFixes(node, messageMethodSignatureStyleErrorProperty(), fix)
}

// methodSignatureKeyText is upstream's `getMethodKey`.
//
// The key's own source text, with the brackets already on it for a computed key, and a `?` appended
// for an optional member. Upstream re-adds the brackets because TSESTree's `key` is the inner
// expression; our `Name()` for a computed member is the bracketed node, so its text already carries
// them and re-adding would double them.
func methodSignatureKeyText(ruleContext rule.Context, member *ast.Node, name *ast.Node) (string, bool) {
	text, readable := methodSignatureNodeText(ruleContext, name)
	if !readable {
		return "", false
	}
	if methodSignatureQuestionTokenOf(member) != nil {
		text += "?"
	}
	return text, true
}

// methodSignatureQuestionTokenOf answers a member's optionality token, or nil.
func methodSignatureQuestionTokenOf(member *ast.Node) *ast.Node {
	switch member.Kind {
	case ast.KindMethodSignature:
		return member.AsMethodSignatureDeclaration().PostfixToken
	case ast.KindPropertySignature:
		return member.AsPropertySignatureDeclaration().PostfixToken
	}
	return nil
}

// methodSignatureParametersText is upstream's `getMethodParams`.
//
// The parameter list is copied as raw source from its opening parenthesis to its closing one, and
// the type parameter list is copied whole and prepended. Nothing in either is re-rendered, which is
// what makes an optional parameter, a rest parameter, a generic constraint, a default and a comment
// all survive the rewrite. A fixer that enumerated those would lose whichever it forgot, which is
// the failure this project shipped twice.
//
// An empty parameter list is written as `()` rather than sliced, matching upstream, because there is
// no first parameter to scan back from.
func methodSignatureParametersText(
	ruleContext rule.Context,
	owner *ast.Node,
	parameters *ast.NodeList,
	typeParameters *ast.NodeList,
) (string, bool) {
	rendered := "()"

	if parameters != nil && len(parameters.Nodes) > 0 {
		sourceText := ruleContext.SourceFile.Text()
		first := rule.TokenRange(ruleContext.SourceFile, parameters.Nodes[0]).Pos()
		last := parameters.Nodes[len(parameters.Nodes)-1].End()

		open := methodSignatureScanBackFor(sourceText, first,
			rule.TokenRange(ruleContext.SourceFile, owner).Pos(), '(')
		closing := methodSignatureScanForwardFor(sourceText, last, owner.End(), ')')
		if open < 0 || closing < 0 {
			return "", false
		}
		rendered = sourceText[open : closing+1]
	}

	if typeParameters != nil && len(typeParameters.Nodes) > 0 {
		sourceText := ruleContext.SourceFile.Text()
		first := rule.TokenRange(ruleContext.SourceFile, typeParameters.Nodes[0]).Pos()
		last := typeParameters.Nodes[len(typeParameters.Nodes)-1].End()

		open := methodSignatureScanBackFor(sourceText, first,
			rule.TokenRange(ruleContext.SourceFile, owner).Pos(), '<')
		closing := methodSignatureScanForwardFor(sourceText, last, owner.End(), '>')
		if open < 0 || closing < 0 {
			return "", false
		}
		rendered = sourceText[open:closing+1] + rendered
	}

	return rendered, true
}

// methodSignatureScanBackFor finds the last occurrence of a byte before an offset, or -1.
//
// Upstream asks the token stream for the opening parenthesis before the first parameter, which this
// tree has no equivalent for. Scanning the raw text is the same answer for well-formed source and it
// degrades to a decline rather than a panic on anything else, which is what the caller's boolean is
// for. The floor keeps the scan inside the member so a malformed signature cannot walk off into the
// file.
func methodSignatureScanBackFor(sourceText string, from int, floor int, want byte) int {
	clampedFrom := min(from, len(sourceText))
	for offset := clampedFrom - 1; offset >= floor && offset >= 0; offset-- {
		if sourceText[offset] == want {
			return offset
		}
	}
	return -1
}

// methodSignatureScanForwardFor finds the first occurrence of a byte at or after an offset, or -1.
func methodSignatureScanForwardFor(sourceText string, from int, ceiling int, want byte) int {
	clampedCeiling := min(ceiling, len(sourceText))
	for offset := from; offset < clampedCeiling; offset++ {
		if sourceText[offset] == want {
			return offset
		}
	}
	return -1
}

// methodSignatureReturnTypeText is upstream's `getMethodReturnType`.
//
// An absent annotation renders as the literal `any`, because a method signature with no return type
// already is `any` and the property form has nowhere to put an implicit one. Measured through the
// compiler: `m(a: string);` and `m: (a: string) => any;` are the same type.
func methodSignatureReturnTypeText(ruleContext rule.Context, returnType *ast.Node) string {
	if returnType == nil {
		return "any"
	}
	text, readable := methodSignatureNodeText(ruleContext, returnType)
	if !readable {
		return "any"
	}
	return text
}

// methodSignatureDelimiterOf is upstream's `getDelimiter`.
//
// A member's trailing `;` or `,` is preserved, because a type literal written with commas would
// otherwise lose one and stop parsing. The last token is read off the source rather than from a
// token stream: the member's own end is past its delimiter when it has one.
func methodSignatureDelimiterOf(ruleContext rule.Context, member *ast.Node) string {
	sourceText := ruleContext.SourceFile.Text()
	end := member.End()
	if end <= 0 || end > len(sourceText) {
		return ""
	}
	switch sourceText[end-1] {
	case ';':
		return ";"
	case ',':
		return ","
	}
	return ""
}

// methodSignatureReturnMentionsThis is upstream's `returnTypeReferencesThisType`.
//
// A `this` type in a return position means the implementing type, which a function type cannot
// express, so the repair is withheld. The search is over the whole annotation rather than its root,
// because `this[]` and `Promise<this>` both count.
func methodSignatureReturnMentionsThis(returnType *ast.Node) bool {
	if returnType == nil {
		return false
	}

	found := false
	var walk func(node *ast.Node)
	walk = func(node *ast.Node) {
		if node == nil || found {
			return
		}
		if node.Kind == ast.KindThisType {
			found = true
			return
		}
		node.ForEachChild(func(child *ast.Node) bool {
			walk(child)
			return found
		})
	}
	walk(returnType)
	return found
}

// methodSignatureIsInsideModule is upstream's `isNodeParentModuleDeclaration`.
//
// The walk stops at the source file, so a member at the top level answers false. Upstream gives no
// reason for the exemption and it is reproduced rather than improved.
func methodSignatureIsInsideModule(node *ast.Node) bool {
	for ancestor := node.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ancestor.Kind == ast.KindModuleDeclaration {
			return true
		}
		if ancestor.Kind == ast.KindSourceFile {
			return false
		}
	}
	return false
}

// methodSignatureMergesWithLibrary answers whether a member's spelling is a library's business rather
// than this rule's: a member of an interface that merges with one a lib file or an installed package
// declares, whose members neither spelling may be rewritten into, or a member of a type literal
// anywhere inside a member that merges by name with a library's, whose spelling sets which arguments
// that overload accepts. See the rule's doc comment.
func methodSignatureMergesWithLibrary(ruleContext rule.Context, member *ast.Node) bool {
	if member.Parent == nil {
		return false
	}
	switch member.Parent.Kind {
	case ast.KindInterfaceDeclaration:
		return rule.MergesWithLibrary(ruleContext, member.Parent)
	case ast.KindTypeLiteral:
		// A type literal merges with nothing, so the question is the enclosing member's. It is asked
		// from the literal rather than from this member, so the walk starts above it and the member
		// whose name is asked about is the one the literal sits in.
		return rule.InsideMemberMergingWithLibrary(ruleContext, member.Parent)
	}
	return false
}

// methodSignatureParameterVerdictOf judges a method signature that is a member of a type literal, where
// that literal is a parameter's declared type. Every other method signature is fixable without a checker
// ask, which is what keeps the asks rare.
func methodSignatureParameterVerdictOf(
	ruleContext rule.Context,
	member *ast.Node,
	fileCalls func() []*ast.Node,
) methodSignatureParameterVerdict {
	typeLiteral := member.Parent
	if typeLiteral == nil || typeLiteral.Kind != ast.KindTypeLiteral || typeLiteral.Parent == nil ||
		typeLiteral.Parent.Kind != ast.KindParameter ||
		typeLiteral.Parent.AsParameterDeclaration().Type != typeLiteral {
		return methodSignatureParameterFixable
	}
	parameter := typeLiteral.Parent
	if ruleContext.TypeChecker == nil || parameter.Parent == nil || !ast.IsFunctionLike(parameter.Parent) {
		return methodSignatureParameterFixable
	}
	typeChecker := ruleContext.TypeChecker

	// A computed key binds as `__computed` and the checker late-binds it to the well-known symbol's
	// name, so the member is found by its declaration rather than by the name it was bound under.
	literalType := shimchecker.CheckerGetTypeFromTypeNode(typeChecker, typeLiteral)
	var memberSymbol *ast.Symbol
	for _, property := range shimchecker.CheckerGetPropertiesOfType(typeChecker, literalType) {
		if slices.Contains(property.Declarations(), member) {
			memberSymbol = property
			break
		}
	}
	if memberSymbol == nil {
		// The checker could not say which member this is, so nothing can be proved about the repair.
		return methodSignatureParameterReportedWithoutFix
	}

	// The property form: each of the member's signatures, the overloads in the literal included, copied
	// with no declaration, which compareSignaturesRelated reads as kind unknown and compares strictly.
	var strictTargets []*shimchecker.Signature
	for _, declaration := range memberSymbol.Declarations() {
		if declaration.Kind != ast.KindMethodSignature {
			continue
		}
		target := typeChecker.GetSignatureFromDeclaration(declaration)
		if target == nil {
			continue
		}
		strictTargets = append(strictTargets, shimchecker.CheckerNewSignature(typeChecker,
			target.Flags()&shimchecker.SignatureFlagsPropagatingFlags,
			nil,
			target.TypeParameters(),
			target.ThisParameter(),
			target.Parameters(),
			shimchecker.CheckerGetReturnTypeOfSignature(typeChecker, target),
			typeChecker.GetTypePredicateOfSignature(target),
			target.MinArgumentCount()))
	}
	if len(strictTargets) == 0 {
		return methodSignatureParameterReportedWithoutFix
	}

	for _, carrier := range rule.DefaultLibraryGlobalsCarrying(ruleContext, memberSymbol.Name()) {
		witnessType := shimchecker.CheckerGetDeclaredTypeOfSymbol(typeChecker, carrier)
		if methodSignatureFitsOnlyTheMethod(typeChecker, witnessType, literalType, memberSymbol.Name(),
			strictTargets) {
			return methodSignatureParameterSilent
		}
	}

	declarant := parameter.Parent
	position := slices.Index(declarant.Parameters(), parameter)
	if position < 0 {
		return methodSignatureParameterReportedWithoutFix
	}
	calleeName := methodSignatureDeclarantName(declarant)
	for _, call := range fileCalls() {
		if calleeName != "" {
			if name := methodSignatureCalleeName(call); name != "" && name != calleeName {
				continue
			}
		}
		arguments := call.Arguments()
		if position >= len(arguments) {
			continue
		}
		// A spread at or before the position moves which argument lands there, so the call is not read.
		if slices.ContainsFunc(arguments[:position+1], func(argument *ast.Node) bool {
			return argument.Kind == ast.KindSpreadElement
		}) {
			continue
		}
		resolved := typeChecker.GetResolvedSignature(call)
		if resolved == nil || resolved.Declaration() != declarant {
			continue
		}
		argumentType := typeChecker.GetTypeAtLocation(arguments[position])
		if methodSignatureFitsOnlyTheMethod(typeChecker, argumentType, literalType, memberSymbol.Name(),
			strictTargets) {
			return methodSignatureParameterSilent
		}
	}

	if methodSignatureCallersAreInThisFile(ruleContext, declarant) {
		return methodSignatureParameterFixable
	}
	return methodSignatureParameterReportedWithoutFix
}

// methodSignatureFitsOnlyTheMethod answers whether a candidate is a witness: assignable to the literal as
// written, with its member of that name failing the property form, so that some target has no source
// signature assignable to it. A member with no call signature, an `any` among them, decides nothing.
func methodSignatureFitsOnlyTheMethod(
	typeChecker *shimchecker.Checker,
	candidate *shimchecker.Type,
	literalType *shimchecker.Type,
	memberName string,
	strictTargets []*shimchecker.Signature,
) bool {
	if candidate == nil {
		return false
	}
	candidateMember := shimchecker.CheckerGetPropertyOfType(typeChecker, candidate, memberName)
	if candidateMember == nil || !shimchecker.CheckerIsTypeAssignableTo(typeChecker, candidate, literalType) {
		return false
	}
	sources := shimchecker.CheckerGetSignaturesOfType(typeChecker,
		typeChecker.GetNonNullableType(shimchecker.CheckerGetTypeOfSymbol(typeChecker, candidateMember)),
		shimchecker.SignatureKindCall)
	if len(sources) == 0 {
		return false
	}
	for _, target := range strictTargets {
		if !slices.ContainsFunc(sources, func(source *shimchecker.Signature) bool {
			return shimchecker.CheckerIsSignatureAssignableTo(typeChecker, source, target, false)
		}) {
			return true
		}
	}
	return false
}

// methodSignatureCallsIn gathers every call and `new` expression in a file, in source order.
func methodSignatureCallsIn(sourceFile *ast.SourceFile) []*ast.Node {
	var calls []*ast.Node
	var walk func(node *ast.Node) bool
	walk = func(node *ast.Node) bool {
		if ast.IsCallOrNewExpression(node) {
			calls = append(calls, node)
		}
		node.ForEachChild(walk)
		return false
	}
	sourceFile.AsNode().ForEachChild(walk)
	return calls
}

// methodSignatureDeclarantName is the name a call to a parameter's declaring signature is likely written
// with: a function's or method's own name, or the variable a function expression initializes. An empty
// name, a call or construct signature's or a function type's, reads every call.
func methodSignatureDeclarantName(declarant *ast.Node) string {
	switch declarant.Kind {
	case ast.KindFunctionDeclaration, ast.KindMethodDeclaration, ast.KindMethodSignature:
		if name := declarant.Name(); name != nil && name.Kind == ast.KindIdentifier {
			return name.Text()
		}
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		if variable := declarant.Parent; variable != nil && variable.Kind == ast.KindVariableDeclaration {
			if name := variable.Name(); name != nil && name.Kind == ast.KindIdentifier {
				return name.Text()
			}
		}
	}
	return ""
}

// methodSignatureCalleeName is the last name in a call's callee, `f` in `f()` and `m` in `target.m()`, or
// empty for any other callee, which the caller reads rather than skips.
func methodSignatureCalleeName(call *ast.Node) string {
	callee := call.Expression()
	switch callee.Kind {
	case ast.KindIdentifier:
		return callee.Text()
	case ast.KindPropertyAccessExpression:
		if name := callee.Name(); name != nil && name.Kind == ast.KindIdentifier {
			return name.Text()
		}
	}
	return ""
}

// methodSignatureCallersAreInThisFile answers whether every call to a declaring signature is provably in
// this file: a function declaration, or a function expression a variable holds, that is neither exported
// nor global, whose every reference in the file other than its own declarations is the callee of a call.
// A method, a call or construct signature and a function type answer false, since a value of their type
// can be called from any file it reaches.
func methodSignatureCallersAreInThisFile(ruleContext rule.Context, declarant *ast.Node) bool {
	var name *ast.Node
	var statement *ast.Node
	switch declarant.Kind {
	case ast.KindFunctionDeclaration:
		name = declarant.Name()
		statement = declarant
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		variable := declarant.Parent
		if variable == nil || variable.Kind != ast.KindVariableDeclaration ||
			variable.AsVariableDeclaration().Initializer != declarant ||
			variable.Parent == nil || variable.Parent.Parent == nil ||
			variable.Parent.Parent.Kind != ast.KindVariableStatement {
			return false
		}
		name = variable.Name()
		statement = variable.Parent.Parent
	default:
		return false
	}
	if name == nil || name.Kind != ast.KindIdentifier || ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport) {
		return false
	}
	// At a script's top level a declaration is global, and any file may call it.
	if statement.Parent != nil && statement.Parent.Kind == ast.KindSourceFile &&
		!ast.IsExternalOrCommonJSModule(ruleContext.SourceFile) {
		return false
	}

	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if symbol == nil {
		return false
	}
	for _, reference := range ruleContext.TypeChecker.GetReferencesToSymbolInFile(ruleContext.SourceFile, symbol) {
		parent := reference.Parent
		if parent == nil {
			return false
		}
		// The function's own name, at each of its overloads or at its variable.
		if (parent.Kind == ast.KindFunctionDeclaration || parent.Kind == ast.KindVariableDeclaration) &&
			parent.Name() == reference {
			continue
		}
		if parent.Kind == ast.KindCallExpression && parent.Expression() == reference {
			continue
		}
		return false
	}
	return true
}

// methodSignatureSiblingsOf returns the members of the interface or type literal holding a member.
//
// `Members()` panics on a kind with no member list, so the kinds are named rather than tried. The
// walk recovers per file rather than per rule, so one panic would cost every rule that file.
func methodSignatureSiblingsOf(node *ast.Node) []*ast.Node {
	parent := node.Parent
	if parent == nil {
		return nil
	}
	switch parent.Kind {
	case ast.KindInterfaceDeclaration, ast.KindTypeLiteral:
		return parent.Members()
	}
	return nil
}

// methodSignatureHasModifier answers whether a member carries one modifier keyword.
func methodSignatureHasModifier(node *ast.Node, keyword ast.Kind) bool {
	modifiers := node.Modifiers()
	if modifiers == nil {
		return false
	}
	for _, modifier := range modifiers.Nodes {
		if modifier.Kind == keyword {
			return true
		}
	}
	return false
}

// methodSignatureNodeText slices a node's own source text, trivia excluded.
func methodSignatureNodeText(ruleContext rule.Context, node *ast.Node) (string, bool) {
	if node == nil {
		return "", false
	}
	trimmed := rule.TokenRange(ruleContext.SourceFile, node)
	sourceText := ruleContext.SourceFile.Text()
	if trimmed.Pos() < 0 || trimmed.End() > len(sourceText) || trimmed.Pos() > trimmed.End() {
		return "", false
	}
	return sourceText[trimmed.Pos():trimmed.End()], true
}

// MethodSignatureStyleOptions is the rule's configuration.
//
// Upstream's schema is a bare string rather than an object, matching
// `class-literal-property-style` in this package, and `defaultOptions` is `['property']`.
type MethodSignatureStyleOptions struct {
	Style MethodSignatureStyleSetting
}

// DefaultMethodSignatureStyleOptions is upstream's configured-nothing behavior.
//
// Exported because a fixture asserting the default has to be able to name it, and because a caller
// starting from the Go zero value would get an empty style, which matches neither arm and silences
// the rule on every input while looking configured.
func DefaultMethodSignatureStyleOptions() MethodSignatureStyleOptions {
	return MethodSignatureStyleOptions{Style: MethodSignatureStyleProperty}
}

// DecodeMethodSignatureStyleOptions reads upstream's bare-string option.
//
// Hand-written rather than `rule.DecodeOptionsInto` for the same two reasons as its sibling: the
// wire value is a JSON string rather than an object, and the default is `property` rather than a Go
// zero value, so a generic decode would hand the rule an empty style that silences it while every
// fixture stayed green.
func DecodeMethodSignatureStyleOptions(raw []byte) (MethodSignatureStyleOptions, error) {
	decoded, decodeOptionsError := rule.DecodeOptionsInto[string]()(raw)
	if decodeOptionsError != nil {
		return DefaultMethodSignatureStyleOptions(), decodeOptionsError
	}

	switch MethodSignatureStyleSetting(decoded) {
	case MethodSignatureStyleProperty:
		return MethodSignatureStyleOptions{Style: MethodSignatureStyleProperty}, nil
	case MethodSignatureStyleMethod:
		return MethodSignatureStyleOptions{Style: MethodSignatureStyleMethod}, nil
	}
	return DefaultMethodSignatureStyleOptions(), nil
}
