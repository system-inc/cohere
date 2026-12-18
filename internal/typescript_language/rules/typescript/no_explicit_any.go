package typescript

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

var messageNoExplicitAny = rule.Message{
	Id: "unexpectedAny",
	Description: "This annotation is `any`, which switches the type system off for every value " +
		"that flows through it: no property is checked, no argument is checked, and no assignment " +
		"is refused. The compiler stops answering questions about this value and reports nothing " +
		"when it is used wrongly. Write the type it actually holds, or `unknown` when the shape is " +
		"genuinely not known yet, which keeps the value opaque until it is narrowed rather than " +
		"treating it as anything at all.",
}

// NoExplicitAnyOptions configures which `any` annotations report and whether a repair is offered.
//
// The authoritative surface is the `NoExplicitAny` struct oxc derives `JsonSchema` from, which
// carries exactly these two fields under `serde(rename_all = "camelCase", deny_unknown_fields)`.
// Read from the struct rather than from an inventory column, because that column has been wrong.
type NoExplicitAnyOptions struct {
	// FixToUnknown offers to rewrite the `any` token as `unknown`.
	//
	// Off by default, and deliberately opt-in upstream, because the rewrite is not meaning
	// preserving in the way a repair normally is: `any` accepts every use of the value while
	// `unknown` accepts none until it is narrowed, so turning one into the other converts silence
	// into a wave of new compiler errors at every use site. That is the point of the rewrite and
	// also why nobody should get it without asking.
	//
	// Measured on the release binary rather than reasoned about, because the fix/suggestion split
	// matters here and the brief's own framing pointed the other way. With `fixToUnknown` set,
	// `oxlint --fix` rewrote `let a: any = 1` to `let a: unknown = 1` unattended, with no human
	// choosing it; with the option unset the same `--fix` run left the file byte-identical. So
	// upstream ships a *conditional fix*, not a suggestion, and this port reproduces that: a fix
	// when the flag is on, and no repair at all when it is off.
	FixToUnknown bool `json:"fixToUnknown"`

	// IgnoreRestArguments exempts every `any` written anywhere inside a rest parameter.
	//
	// The exemption is by containment rather than by shape, which is wider than it first reads and
	// was measured rather than inferred. Upstream walks *every* ancestor of the `any` token looking
	// for a rest parameter, so `...args: Map<any, any>` and `...args: any[][]` are exempt as
	// wholly as `...args: any[]` is. See `isInsideRestParameter` for the four inputs that pin it.
	IgnoreRestArguments bool `json:"ignoreRestArgs"`
}

// NoExplicitAny flags an explicit `any` type annotation.
//
//	valid:   const age: number = 17;
//	valid:   function greet(): Array<string> {}
//	valid:   function foo(...args: any[]) {}     // only under ignoreRestArgs
//	invalid: const age: any = 'seventeen';
//	invalid: function greet(): any[] {}
//	invalid: function greet(param: Array<any>): Array<any> {}
//	invalid: type Any = any;
//	invalid: const x = y as any;
//
// Ported from `typescript/no-explicit-any`, which oxc in turn ports from
// `@typescript-eslint/no-explicit-any`.
//
// # The rule is one node kind, and everything interesting is around it
//
// There is no traversal and no classification to reproduce: `any` is a keyword with its own node
// kind, so every position it can appear in reports, and the corpus's forty failing inputs are
// forty different syntactic homes for one token rather than forty judgments. A variable annotation,
// a return type, a type argument, an array element type, a union member, an intersection member, a
// type parameter default, a heritage type argument, a constraint, an index signature value, an
// `as` assertion, a bare type alias: all of them are the same node reached by a different route,
// and none of them needs its own arm.
//
// That makes the two option flags and the file gate the whole of the port, which is why they carry
// the reasoning below and the detection carries none.
//
// # The file gate is load-bearing here, and it is not an optimization
//
// Upstream's `should_run` reads `ctx.source_type().is_typescript()`, which reads as a cheap skip of
// files that cannot contain the syntax. In this tree it is a correctness guard, because our parser
// produces `any` nodes in files oxc's never would.
//
// typescript-go parses JavaScript with the TypeScript grammar and resolves JSDoc type comments into
// real type nodes. Probed on our own harness: `/** @type {any} */ let x = 1;` in a `.js` file
// yields a live `KindAnyKeyword` node, and so does `/** @param {any} p */` in a `.jsx` file. Both
// are silent upstream, confirmed on the release binary with a `.ts` control firing in the same run
// so the zero was a measurement rather than a misconfigured probe. Without this gate the rule would
// report every JSDoc `any` in every JavaScript file in the tree, which upstream structurally cannot
// see.
//
// The extension set is oxc's own, from `VALID_EXTENSIONS` and `Language` in `oxc_span/source_type.rs`:
// `is_typescript` is true for `TypeScript` and `TypeScriptDefinition`, which covers `.ts`, `.mts`,
// `.cts`, `.tsx` and `.d.ts`. All five were run against the release binary and all five report;
// `.js`, `.jsx`, `.mjs` and `.cjs` were run in the same batch and all four are silent. Declaration
// files are explicitly *not* exempt, which is worth stating because a rule about type annotations
// exempting the files that are nothing but type annotations would be the plausible guess.
//
// # Where this port reports and upstream cannot
//
// Two of upstream's own failing inputs produce no rule finding there, and both are recorded here as
// reporting rather than as clean:
//
//	interface Greeter { constructor(param: Array<any>) {} }
//	type obj = { constructor(param: Array<any>) {} }
//
// A method signature in an interface or a type literal may not carry a body, so both are syntax
// errors. oxc's parser refuses them and emits `Unexpected token` in place of any rule finding,
// which is why the snapshot holds forty-one rule findings across thirty-nine failing inputs rather
// than the forty-three a naive count suggests. typescript-go's parser recovers instead, producing a
// `MethodSignature` with a body it then reports separately, and the `any` inside the parameter list
// is a perfectly ordinary node by the time this rule sees it.
//
// This is a difference in parser tolerance rather than in what the rule decides, so it is left
// alone: making the rule silent on recovered syntax would mean teaching it to detect parse errors,
// which is not its job and would misfire on every other tolerated shape. Both cases are pinned as
// fixtures asserting a finding, with the upstream behavior noted at the line, so the next reader
// does not discover the mismatch by grepping the snapshot and quietly "fix" it.
//
// # An export of a module implemented elsewhere is left alone, where upstream reports it
//
// `declare module 'shop/json' { export function encodeLoose(value: any): string; }` declares a function
// a runtime, a host or a package provides. Its signature is that module's contract with its callers,
// which the program cannot rewrite, so its `any` is the module's. This rule reports no `any` in a
// declaration exported from an ambient module whose name resolves to none of the program's own files,
// nor in a member of one (rule.InsideExportOfModuleImplementedElsewhere). The same function exported
// from a module the program implements, an ambient module augmenting the program's own file, still
// reports, as does an ordinary module's export. Upstream reports every one (measured on 8.73.0). Zero
// false positives is the reason cohere differs from upstream here.
//
// # A member restating a library's is left alone, where upstream reports it
//
// `interface PropertyDescriptor { value?: any; }` at a script's top level declares a property lib also
// declares, whose type must match lib's exactly, so `value?: unknown` is TS2717. `interface
// ArrayConstructor { isArray(arg: any): arg is any[]; }` restates lib's own overload word for word, so
// its `any` is lib's. Neither is ours to rewrite, and this rule reports neither: no `any` in a property
// or index signature under a name a default library or an installed package also declares, nor in a
// method, call or construct signature or global function whose signature is identical to one of the
// library's own overloads (rule.InsideMemberRestatingLibrary). An overload the program adds under lib's
// name, `has(value: any)` beside lib's `has(value: T)`, says something lib does not and still reports,
// as do a member under a name no library declares and a module's own interface of a lib name. Upstream
// reads syntax only and reports every one. Zero false positives is the reason cohere differs from
// upstream here.
//
// # A callback's rest arguments typed `any[]` are left alone, where upstream reports them
//
// `replace(searchValue: string | RegExp, replacer: (substring: string, ...args: any[]) => string)` is
// how lib types a callback whose trailing arguments the caller names however it likes. No other
// element type is honest there. Under strictFunctionTypes `unknown[]` refuses every annotated
// callback, since a caller's `(match: string, group: string) => ...` cannot accept `unknown` for
// `group`, and `never[]` types every unannotated argument as `never`. A constructor type is compared
// the same way, so `ctor: new (...args: unknown[]) => Thing` refuses a class whose constructor takes
// `name: string`. So this rule reports no `any` that is the element type of a rest parameter (`any[]`,
// `readonly any[]`, `Array<any>`, `ReadonlyArray<any>`) of a function type, a constructor type, or a
// call signature in a type literal, that is itself a parameter's type, directly or through parentheses
// and unions (isCallbackRestElement). The same rest parameter on an outer function, or on a function or
// constructor type that is a return type or a variable's type, still reports, as does any other `any`
// in the callback. A callback inside a callback's parameter flips the variance back, so
// `register: (callback: (...args: unknown[]) => void) => void` accepts a caller's annotated `register`
// and reports; only an odd count of enclosing parameter positions is exempt. Upstream reports every one.
//
// # A mixin constraint's rest arguments typed `any[]` are left alone, where upstream reports them
//
// `function Timestamped<Base extends new (...args: any[]) => object>(base: Base) { return class extends
// base {}; }` is how a mixin is written, and TypeScript allows no other element type there. A class
// extending a value of a type parameter's type needs that parameter's constraint to be a mixin
// constructor: exactly one construct signature, with no type parameters and a single rest parameter
// whose type is `any` or an array of `any` (the checker's isMixinConstructorType). `unknown[]` or
// `never[]` there is TS2545, "A mixin class must have a constructor with a single rest parameter of type
// 'any[]'", so the finding could not be acted on. This rule reports no `any` that is the element type of
// that rest parameter (`any[]`, `readonly any[]`, `Array<any>`, `ReadonlyArray<any>`, each accepted by
// tsc as a mixin base) in a constructor type or a type literal's lone construct signature that is a type
// parameter's constraint, or that is the whole type of an alias, `type Constructor<T = object> = new
// (...args: any[]) => T`, which a type parameter's constraint in the same file names
// (mixinConstraintHolderOf). Still reported: a construct type with a second parameter or a non-rest
// one, which TypeScript refuses as a mixin base whatever the rest says; a function type as a constraint,
// which TS2545 does not bind; and an alias of the mixin shape no constraint in its file names, including
// one exported and used as a constraint only by another file, since a verdict keyed on this file cannot
// see the files importing it. Upstream reports every one.
var NoExplicitAny = rule.Rule[NoExplicitAnyOptions]{
	Name: "@typescript-eslint/no-explicit-any",
	// The checker and the library reads answer three questions, whether the member an `any` sits in
	// restates a library's (rule.InsideMemberRestatingLibrary), whether the declaration it sits in is
	// exported from a module the program does not implement, and which alias a constraint in this file
	// names, resolved once the walk reaches the file's last token.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	// The checker reads which files declare a member and the signatures of a library's declarations,
	// which sit in the type fingerprint's global component, and which file a module name resolves to,
	// which is the closure's edges, never what an imported body holds, so an edit inside an imported
	// function leaves every verdict here alone.
	TypeReach: rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[NoExplicitAnyOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		// Declining the file rather than the node, matching upstream's `should_run`. It is also the
		// cheapest possible decline in a tree where one walk serves every rule.
		if !isTypeScriptSourceFile(ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}

		parsed, _ := options.Read()

		report := func(node *ast.Node) {
			if parsed.FixToUnknown {
				ruleContext.ReportNodeWithFixes(node, messageNoExplicitAny,
					rule.ReplaceRange(rule.TokenRange(ruleContext.SourceFile, node), "unknown"))
				return
			}
			ruleContext.ReportNode(node, messageNoExplicitAny)
		}

		// An alias of a mixin constructor's shape is judged by the constraints this file names, and one
		// may come after the alias, so its `any` waits for the file's last token, by which the walk has
		// heard every type parameter. The names are resolved only then, and only when an alias waits.
		var constraintNames []*ast.Node
		var waitingAliases []mixinAliasElement

		return rule.Listeners{
			ast.KindTypeParameter: func(node *ast.Node) {
				constraint := node.AsTypeParameterDeclaration().Constraint
				if constraint == nil {
					return
				}
				constraint = ast.SkipTypeParentheses(constraint)
				if constraint.Kind == ast.KindTypeReference {
					constraintNames = append(constraintNames, constraint.AsTypeReferenceNode().TypeName)
				}
			},
			ast.KindAnyKeyword: func(node *ast.Node) {
				if parsed.IgnoreRestArguments && isInsideRestParameter(node) {
					return
				}

				// A callback's rest arguments have no honest type but `any`; see the rule's doc comment.
				if isCallbackRestElement(node) {
					return
				}

				// A member restating a library's keeps the library's shape; see the rule's doc comment.
				if rule.InsideMemberRestatingLibrary(ruleContext, node) {
					return
				}

				// An export of a module implemented elsewhere keeps that module's shape; see the rule's
				// doc comment.
				if rule.InsideExportOfModuleImplementedElsewhere(ruleContext, node) {
					return
				}

				// TypeScript itself requires a mixin constraint's `any[]` (TS2545); see the rule's doc
				// comment. Without a checker no constraint's name can be resolved, so an alias reports.
				if holder := mixinConstraintHolderOf(node); holder != nil {
					if holder.Kind == ast.KindTypeParameter {
						return
					}
					if ruleContext.TypeChecker != nil {
						waitingAliases = append(waitingAliases, mixinAliasElement{element: node, alias: holder})
						return
					}
				}

				report(node)
			},
			ast.KindEndOfFile: func(node *ast.Node) {
				if len(waitingAliases) == 0 {
					return
				}
				var constraintSymbols []*ast.Symbol
				for _, name := range constraintNames {
					if symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name); symbol != nil {
						constraintSymbols = append(constraintSymbols, symbol)
					}
				}
				for _, waiting := range waitingAliases {
					if !slices.ContainsFunc(constraintSymbols, func(symbol *ast.Symbol) bool {
						return rule.HasDeclaration(symbol, waiting.alias)
					}) {
						report(waiting.element)
					}
				}
			},
		}
	},
}

// mixinAliasElement is an `any` in a mixin constructor's rest parameter whose construct type is the whole of
// alias, waiting to learn whether a constraint in the file names that alias.
type mixinAliasElement struct {
	element *ast.Node
	alias   *ast.Node
}

// isTypeScriptSourceFile is oxc's `source_type().is_typescript()`, by file name, with an Adamic `.a`
// file read as the `.ts` it is (source_name.TreatedAs, #kwt1htp).
//
// The `.d.ts` case needs no arm of its own: it ends in `.ts` and upstream treats a
// `TypeScriptDefinition` as TypeScript for this predicate, so the suffix test already answers it.
// Kept as a named function rather than inlined so the extension list has one home and the reasoning
// above has something to point at.
func isTypeScriptSourceFile(fileName string) bool {
	return strings.HasSuffix(source_name.TreatedAs(tspath.GetBaseFileName(fileName)), ".ts") ||
		strings.HasSuffix(fileName, ".tsx") ||
		strings.HasSuffix(fileName, ".mts") ||
		strings.HasSuffix(fileName, ".cts")
}

// isInsideRestParameter answers whether any ancestor of this node is a rest parameter.
//
// Upstream is `ctx.nodes().ancestors(node.id()).any(|parent| matches!(parent.kind(),
// AstKind::FormalParameterRest(_)))`, an unbounded walk to the root rather than a look at the
// immediate parent, and reproducing the *unbounded* part is the whole content of this function.
//
// oxc has a distinct node kind for a rest parameter; typescript-go has one `KindParameter` whose
// `DotDotDotToken` is non-nil for the rest case, so the test is on the field rather than the kind.
//
// # Why containment and not shape, measured
//
// The natural reading of "ignore rest args" is that it exempts `...args: any[]`, and a port that
// implemented that shape would pass every one of upstream's forty-five option-carrying pass cases,
// because all forty-five are `any[]`, `readonly any[]`, `Array<any>` or `ReadonlyArray<any>`. The
// corpus cannot distinguish the two readings. The release binary can, and does:
//
//	function r04(...args: Map<any, any>) {}   silent     not an array shape at all
//	function r06(...args: any[][]) {}          silent     nested two deep
//	function r01(...args: any) {}              silent     no array anywhere
//	function r05(cb: (...a: any[]) => any) {}  reports once, on the RETURN type only
//
// The last one is what pins the walk as unbounded-but-scoped: the `any` in `...a: any[]` is two
// levels below the rest parameter and is exempt, while the `=> any` beside it shares a function
// type but no rest-parameter ancestor and reports. A parent-only check would report both; a
// whole-subtree check would report neither.
//
// # The stale `// todo`
//
// Upstream's corpus carries `function foo(...args: any) {}` commented out under a `// todo`, which
// reads as a known gap where the bare form is not yet exempt. It is stale: measured on the release
// binary that input is silent, with a control `any` on the next line of the same file firing, so
// the ancestor walk already covers it. This port matches the measured behavior rather than the
// comment, and the case is pinned as a fixture so a later reader who finds the `// todo` does not
// "restore" a gap that never shipped.
func isInsideRestParameter(node *ast.Node) bool {
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Kind == ast.KindParameter && parent.AsParameterDeclaration().DotDotDotToken != nil {
			return true
		}
	}
	return false
}

// isCallbackRestElement answers whether this `any` is the element type of a callback's rest parameter,
// read from syntax alone in four steps.
//
// The `any` is the element of the rest parameter's whole type: `any[]`, `readonly any[]`, `Array<any>`
// or `ReadonlyArray<any>`, and nothing deeper, so `...args: any`, `...args: any[][]` and `...args:
// Map<any, any>` still report. The rest parameter belongs to a function type, a constructor type or a
// call signature of a type literal, the shapes a callback's or a passed class's type takes. That type
// is a parameter's own annotation, directly or through parentheses and union members, so
// `cb: ((...args: any[]) => void) | undefined` is a callback while `type F = (...args: any[]) => void`,
// a return type and a variable's type are not. A callback whose own signature is a callback's shape in
// a parameter position counts again, and only an odd count of such positions is exempt.
func isCallbackRestElement(node *ast.Node) bool {
	restParameter := restParameterOfElement(node)
	if restParameter == nil {
		return false
	}

	// Each parameter position the callback sits in flips the variance its rest arguments are compared
	// under, so only an odd count forces `any`: at one level `unknown[]` refuses a caller's annotated
	// callback, while at two, `register: (callback: (...args: unknown[]) => void) => void`, the caller's
	// `(callback: (name: string) => void) => ...` is accepted and the `any` is a choice.
	parameterPositions := 0
	for callbackType := callbackTypeOf(restParameter.Parent); callbackType != nil; {
		for callbackType.Parent != nil && (callbackType.Parent.Kind == ast.KindParenthesizedType ||
			callbackType.Parent.Kind == ast.KindUnionType) {
			callbackType = callbackType.Parent
		}
		parameter := callbackType.Parent
		if parameter == nil || parameter.Kind != ast.KindParameter ||
			parameter.AsParameterDeclaration().Type != callbackType {
			break
		}
		parameterPositions++
		callbackType = callbackTypeOf(parameter.Parent)
	}
	return parameterPositions%2 == 1
}

// restParameterOfElement returns the rest parameter whose whole type is an array of this `any`: `any[]`,
// `readonly any[]`, `Array<any>` or `ReadonlyArray<any>`, and nothing deeper. Any other `any` returns nil.
func restParameterOfElement(node *ast.Node) *ast.Node {
	restType := node.Parent
	if restType == nil {
		return nil
	}
	switch restType.Kind {
	case ast.KindArrayType:
		if restType.AsArrayTypeNode().ElementType != node {
			return nil
		}
		// `readonly any[]` wraps the array in a type operator, which is the rest parameter's type.
		if restType.Parent != nil && restType.Parent.Kind == ast.KindTypeOperator &&
			restType.Parent.AsTypeOperatorNode().Operator == ast.KindReadonlyKeyword {
			restType = restType.Parent
		}
	case ast.KindTypeReference:
		typeName := restType.AsTypeReferenceNode().TypeName
		if typeName == nil || typeName.Kind != ast.KindIdentifier ||
			(typeName.Text() != "Array" && typeName.Text() != "ReadonlyArray") {
			return nil
		}
		typeArguments := restType.AsTypeReferenceNode().TypeArguments
		if typeArguments == nil || len(typeArguments.Nodes) != 1 || typeArguments.Nodes[0] != node {
			return nil
		}
	default:
		return nil
	}

	restParameter := restType.Parent
	if restParameter == nil || restParameter.Kind != ast.KindParameter ||
		restParameter.AsParameterDeclaration().DotDotDotToken == nil ||
		restParameter.AsParameterDeclaration().Type != restType {
		return nil
	}
	return restParameter
}

// callbackTypeOf returns the type node a signature is when that signature is a callback's shape: a
// function type or a constructor type itself, or the type literal a call signature belongs to. Any
// other signature, a function declaration's or a method's, returns nil.
func callbackTypeOf(signature *ast.Node) *ast.Node {
	if signature == nil {
		return nil
	}
	switch signature.Kind {
	// A constructor type's construct signature is compared as strictly as a function type's, so
	// `ctor: new (...args: unknown[]) => Thing` refuses a class whose constructor takes `name: string`.
	case ast.KindFunctionType, ast.KindConstructorType:
		return signature
	case ast.KindCallSignature:
		if signature.Parent != nil && signature.Parent.Kind == ast.KindTypeLiteral {
			return signature.Parent
		}
	}
	return nil
}

// mixinConstraintHolderOf answers where this `any` sits when it is the element type of the rest parameter
// TypeScript requires of a mixin's base constructor, read the way the checker's isMixinConstructorType
// reads a constraint: a type with exactly one construct signature, which declares no type parameters and
// one parameter, a rest parameter whose type is an array of `any`.
//
// The holder is the type parameter whose own constraint that construct type is, directly or through
// parentheses, or the type alias whose whole type it is, which counts only once a constraint in the file
// is known to name it. Any other `any` returns nil. A construct type only a parameter takes is
// isCallbackRestElement's to judge, by its depth.
//
// The file is the whole reach of the alias arm, and that is what keeps a cached verdict sound. A finding
// here is keyed on this file and its imports, never on the files importing it, so an alias exported here
// and used as a constraint only in another file still reports: answering from that file would replay a
// stale silence once its use went away.
func mixinConstraintHolderOf(node *ast.Node) *ast.Node {
	restParameter := restParameterOfElement(node)
	if restParameter == nil {
		return nil
	}
	constructType := mixinConstructTypeOf(restParameter.Parent)
	if constructType == nil {
		return nil
	}
	for constructType.Parent != nil && constructType.Parent.Kind == ast.KindParenthesizedType {
		constructType = constructType.Parent
	}

	holder := constructType.Parent
	if holder == nil {
		return nil
	}
	switch holder.Kind {
	case ast.KindTypeParameter:
		if holder.AsTypeParameterDeclaration().Constraint == constructType {
			return holder
		}
	case ast.KindTypeAliasDeclaration:
		if holder.AsTypeAliasDeclaration().Type == constructType {
			return holder
		}
	}
	return nil
}

// mixinConstructTypeOf returns the type node a signature makes a mixin constructor of: a constructor
// type, `abstract` or not, or the type literal holding a construct signature as its only one, when the
// signature declares no type parameters and exactly one parameter. Any other signature returns nil,
// since a second parameter or a second construct signature fails TypeScript's test however the rest is
// typed, so TS2545 asks nothing of its `any`.
func mixinConstructTypeOf(signature *ast.Node) *ast.Node {
	if signature == nil {
		return nil
	}
	var constructType *ast.Node
	switch signature.Kind {
	case ast.KindConstructorType:
		constructType = signature
	case ast.KindConstructSignature:
		if signature.Parent == nil || signature.Parent.Kind != ast.KindTypeLiteral {
			return nil
		}
		constructSignatures := 0
		for _, member := range signature.Parent.Members() {
			if member.Kind == ast.KindConstructSignature {
				constructSignatures++
			}
		}
		if constructSignatures != 1 {
			return nil
		}
		constructType = signature.Parent
	default:
		return nil
	}
	if len(signature.Parameters()) != 1 || len(signature.TypeParameters()) != 0 {
		return nil
	}
	return constructType
}
