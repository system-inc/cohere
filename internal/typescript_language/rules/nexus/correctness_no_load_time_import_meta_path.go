package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/property"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/policy"
)

// correctnessNoLoadTimeImportMetaPathText is the rule's message, whose wording lives in
// `policy/messages/typescript/correctness-no-load-time-import-meta-path.json`.
var correctnessNoLoadTimeImportMetaPathText = policy.MessageOf(
	"nexus/correctness-no-load-time-import-meta-path",
	"loadTimeImportMetaPath",
)

// correctnessNoLoadTimeImportMetaValueText is the message for `import.meta` read whole at load, in the same file.
var correctnessNoLoadTimeImportMetaValueText = policy.MessageOf(
	"nexus/correctness-no-load-time-import-meta-path",
	"loadTimeImportMetaValue",
)

func messageLoadTimeImportMetaPath(name string) rule.Message {
	return rule.Message{
		Id:          "loadTimeImportMetaPath",
		Description: correctnessNoLoadTimeImportMetaPathText.Render(map[string]string{"name": name}),
	}
}

func messageLoadTimeImportMetaValue() rule.Message {
	return rule.Message{
		Id:          "loadTimeImportMetaValue",
		Description: correctnessNoLoadTimeImportMetaValueText.Render(nil),
	}
}

// CorrectnessNoLoadTimeImportMetaPath reports `import.meta.dirname` and `import.meta.filename` read
// while the module loads: in a top-level statement, a module-scope initializer, a top-level call's
// arguments, a static class member, a decorator, or a function invoked on the spot.
//
// Node defines both, and a Next server bundle does not. Turbopack hands the module a synthesized
// `import.meta` with only `url` and `turbopackHot`, so both read undefined there. ahra's
// RunSuites.ts joined `import.meta.dirname` at module scope; Next's server bundle reached it through
// the commit command line interface, and `NodePath.join(undefined, ...)` threw ERR_INVALID_ARG_TYPE
// while loading the instrumentation hook, which took Kirk's dev server down at startup (ahra
// 36b7fe07). A read inside a function runs only when called, by which point the caller is in Node
// or never comes, so the repair is to resolve the path when it is needed.
//
// A bare `const directory = import.meta.dirname` is reported too. It does not throw at load; it
// becomes undefined and throws later, wherever it is joined, which is a worse place to find out.
//
// One shape is exempt, exactly: the main-module guard, `import.meta.filename` compared for equality
// with `process.argv[N]` or with a call taking it (`NodePath.resolve(process.argv[1])`). In a bundle
// the comparison is against undefined and is simply false, which is what the guard should say there.
//
// One file is exempt, whole: a file only next.config loads (isLoadedOnlyByNextConfiguration), next.config at the
// project root or a file it loads by a relative specifier, transitively, that no other file of the program loads.
// Next's config loader runs it in Node, never in a server bundle, so both names are defined there. A file of that
// closure that another file loads too is judged, since that file can put it in a bundle.
//
// A test file is exempt, whole: a `.test` name before a script extension, test_material.IsTestFile's notion. Node or
// the test runner runs a test file directly and no bundle ever includes it, so both names are defined there and a
// module-scope path is correct. The rest of test material (test_material.IsTestMaterial) is judged: a web browser
// test's scenes file is bundled for the page that shows it, and a helper in a `tests` folder can be loaded by a tool,
// as jiti loaded Nexus's TestReads.ts below.
//
// # import.meta read whole (#0ewm51j)
//
// `import.meta` read as a value rather than through a member, passed, stored, spread or returned while the module
// loads, is reported too: `Path.besideModule(import.meta, 'x')`, `const meta = import.meta`. A loader that rewrites
// member reads leaves the bare object as it is, and measured, the bare object is the wrong one. jiti, which loads an
// ESLint configuration, rewrites `import.meta.url`, `.dirname` and `.filename` to the file's own, but evaluates the
// module as native code from a `data:` URL, so the bare object's `url` is that `data:` URL and its `dirname` and
// `filename` are undefined: Nexus's TestReads.ts handed `import.meta` to Path.besideModule at load, and ahra's ESLint
// configuration threw. Turbopack's synthesized object has `url` and no `dirname` or `filename`. A member read made a
// path, `fileURLToPath(import.meta.url)` or `new URL('x', import.meta.url).pathname`, is left: jiti and Turbopack both
// give `import.meta.url` read as a member a `file:` URL. The same exemptions hold: a read inside a function's body, a
// test file, a file only next.config loads. A `typeof import.meta` in a type reads nothing.
//
// No fix. Moving a path into a function means choosing the function and updating every reader of the
// constant, which is a judgment one expression cannot make.
var CorrectnessNoLoadTimeImportMetaPath = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-load-time-import-meta-path",

	// Whether only next.config loads the file is where every file's imports resolve, this file's own among them, and
	// the project root is the tsconfig's directory, a compiler option.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: correctnessNoLoadTimeImportMetaPathFingerprint,
	TypeReach:          rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		// No listeners for a test file, which Node runs unbundled, so it costs its name test and nothing more.
		if ruleContext.SourceFile == nil || test_material.IsTestFile(ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}
		// Whether only next.config loads this file, read once and only for a file with a read to report, since most
		// files have none.
		loadedOnlyByConfiguration, configurationRead := false, false
		return rule.Listeners{
			ast.KindMetaProperty: func(node *ast.Node) {
				// The cheap structural gate first: `import.meta`, read for one of the two names or read whole.
				if node.AsMetaProperty().KeywordToken != ast.KindImportKeyword {
					return
				}
				access := correctnessNoLoadTimeImportMetaPathOuterParentheses(node).Parent
				if access == nil {
					return
				}
				reported, message := access, rule.Message{}
				if correctnessNoLoadTimeImportMetaPathInnerParentheses(
					correctnessNoLoadTimeImportMetaPathAccessObject(access),
				) == node {
					name, ok := property.AccessedName(access, property.Textual|property.Templated)
					if !ok || (name != "dirname" && name != "filename") {
						return
					}
					if name == "filename" && correctnessNoLoadTimeImportMetaPathIsMainModuleGuard(access) {
						return
					}
					message = messageLoadTimeImportMetaPath(name)
				} else {
					// Read whole, as a value: the object a loader leaves unrewritten, reported without its parentheses,
					// as the ESLint twin's tree reports it.
					reported, message = node, messageLoadTimeImportMetaValue()
				}
				if !correctnessNoLoadTimeImportMetaPathRunsAtLoad(reported) {
					return
				}
				if !configurationRead {
					loadedOnlyByConfiguration, configurationRead = isLoadedOnlyByNextConfiguration(
						ruleContext.Program,
						ruleContext.SourceFile,
					), true
				}
				if loadedOnlyByConfiguration {
					return
				}
				ruleContext.ReportNode(reported, message)
			},
		}
	},
}

// correctnessNoLoadTimeImportMetaPathFingerprint is the rule's program fingerprint: the path of each file only
// next.config loads.
func correctnessNoLoadTimeImportMetaPathFingerprint(
	program rule.Program,
	_ rule.Given[rule.NoOptions],
) [sha256.Size]byte {
	return nextConfigurationLoadedOnlyFingerprint(program, [sha256.Size]byte{})
}

// correctnessNoLoadTimeImportMetaPathAccessObject is the object of a property or element access, or nil for any other
// node.
func correctnessNoLoadTimeImportMetaPathAccessObject(node *ast.Node) *ast.Node {
	switch node.Kind {
	case ast.KindPropertyAccessExpression:
		return node.AsPropertyAccessExpression().Expression
	case ast.KindElementAccessExpression:
		return node.AsElementAccessExpression().Expression
	}
	return nil
}

// correctnessNoLoadTimeImportMetaPathOuterParentheses climbs past parentheses wrapping node, so
// `(import.meta).dirname` reaches its access.
func correctnessNoLoadTimeImportMetaPathOuterParentheses(node *ast.Node) *ast.Node {
	outermost := node
	for outermost.Parent != nil && outermost.Parent.Kind == ast.KindParenthesizedExpression {
		outermost = outermost.Parent
	}
	return outermost
}

// correctnessNoLoadTimeImportMetaPathInnerParentheses is ast.SkipParentheses with a nil guard, since
// correctnessNoLoadTimeImportMetaPathAccessObject answers nil for a parent that is not an access.
func correctnessNoLoadTimeImportMetaPathInnerParentheses(node *ast.Node) *ast.Node {
	if node == nil {
		return nil
	}
	return ast.SkipParentheses(node)
}

// correctnessNoLoadTimeImportMetaPathRunsAtLoad answers whether the expression is evaluated while
// its module loads, by climbing to the first construct that defers it.
//
// Only a function body or a parameter defers, and only when the function is not invoked on the spot.
// Everything else on the way up runs when the module or the class is defined: a static member, a
// static block, a computed member name, a decorator, a namespace body. The climb tracks which child
// it arrived from, because a method's body is deferred and the same method's computed name is not.
func correctnessNoLoadTimeImportMetaPathRunsAtLoad(expression *ast.Node) bool {
	child := expression
	for parent := expression.Parent; parent != nil; child, parent = parent, parent.Parent {
		switch parent.Kind {
		case ast.KindDecorator:
			// A decorator runs when its class is defined, whatever it decorates: a class, a member,
			// or a parameter. Resume the climb at that class, so a method's body does not count as
			// deferring a decorator on one of its parameters.
			for parent.Parent != nil && !ast.IsClassLike(parent.Parent) {
				parent = parent.Parent
			}

		case ast.KindPropertyDeclaration:
			// An instance field's initializer runs at construction. A static field, and any field's
			// computed name, runs when the class is defined.
			if !ast.HasStaticModifier(parent) && child == parent.Initializer() {
				return false
			}

		case ast.KindFunctionDeclaration, ast.KindMethodDeclaration, ast.KindConstructor,
			ast.KindGetAccessor, ast.KindSetAccessor:
			if correctnessNoLoadTimeImportMetaPathIsDeferredPart(parent, child) {
				return false
			}

		case ast.KindFunctionExpression, ast.KindArrowFunction:
			if correctnessNoLoadTimeImportMetaPathIsDeferredPart(parent, child) &&
				!correctnessNoLoadTimeImportMetaPathIsInvokedOnTheSpot(parent) {
				return false
			}
		}
	}
	return true
}

// correctnessNoLoadTimeImportMetaPathIsDeferredPart answers whether child is the part of function
// that runs when it is called: its body, or one of its parameters, whose default is evaluated per
// call.
func correctnessNoLoadTimeImportMetaPathIsDeferredPart(function *ast.Node, child *ast.Node) bool {
	if child == function.Body() {
		return true
	}
	return child.Kind == ast.KindParameter && child.Parent == function
}

// correctnessNoLoadTimeImportMetaPathIsInvokedOnTheSpot answers whether a function expression is
// the callee of a call, `(() => import.meta.dirname)()`, whose body then runs wherever the call does.
func correctnessNoLoadTimeImportMetaPathIsInvokedOnTheSpot(function *ast.Node) bool {
	outer := correctnessNoLoadTimeImportMetaPathOuterParentheses(function)
	call := outer.Parent
	return call != nil && call.Kind == ast.KindCallExpression && call.AsCallExpression().Expression == outer
}

// correctnessNoLoadTimeImportMetaPathIsMainModuleGuard answers whether `import.meta.filename` is one
// side of an equality whose other side is `process.argv[N]`, or a call taking it as an argument.
func correctnessNoLoadTimeImportMetaPathIsMainModuleGuard(access *ast.Node) bool {
	operand := correctnessNoLoadTimeImportMetaPathOuterParentheses(access)
	comparison := operand.Parent
	if comparison == nil || comparison.Kind != ast.KindBinaryExpression {
		return false
	}
	binary := comparison.AsBinaryExpression()
	switch binary.OperatorToken.Kind {
	case ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsEqualsToken,
		ast.KindEqualsEqualsToken, ast.KindExclamationEqualsToken:
	default:
		return false
	}
	other := binary.Left
	if other == operand {
		other = binary.Right
	}
	other = ast.SkipParentheses(other)
	if correctnessNoLoadTimeImportMetaPathIsProcessArgument(other) {
		return true
	}
	if other.Kind != ast.KindCallExpression {
		return false
	}
	for _, argument := range other.Arguments() {
		if correctnessNoLoadTimeImportMetaPathIsProcessArgument(ast.SkipParentheses(argument)) {
			return true
		}
	}
	return false
}

// correctnessNoLoadTimeImportMetaPathIsProcessArgument answers whether node is `process.argv[N]`.
func correctnessNoLoadTimeImportMetaPathIsProcessArgument(node *ast.Node) bool {
	if node.Kind != ast.KindElementAccessExpression {
		return false
	}
	arguments := ast.SkipParentheses(node.AsElementAccessExpression().Expression)
	if name, ok := property.AccessedName(arguments, property.Named); !ok || name != "argv" {
		return false
	}
	process := ast.SkipParentheses(correctnessNoLoadTimeImportMetaPathAccessObject(arguments))
	return process.Kind == ast.KindIdentifier && process.Text() == "process"
}
