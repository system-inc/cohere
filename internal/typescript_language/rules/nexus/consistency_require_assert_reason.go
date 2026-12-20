package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/policy"
)

const consistencyRequireAssertReasonId = "assertWithoutReason"

// consistencyRequireAssertReasonText is the rule's message, whose wording lives in
// `policy/messages/typescript/consistency-require-assert-reason.json`.
var consistencyRequireAssertReasonText = policy.MessageOf(
	"nexus/consistency-require-assert-reason",
	consistencyRequireAssertReasonId,
)

// consistencyRequireAssertReasonModule is the module Nexus's one Assert is exported from, as every file imports it.
const consistencyRequireAssertReasonModule = "@nexus/source/errors/Assert"

// consistencyRequireAssertReasonParameter is the name Assert's types give the argument that states why a claim
// holds.
const consistencyRequireAssertReasonParameter = "reason"

// ConsistencyRequireAssertReason reports a call to Nexus's Assert, in a file that is not a test, that leaves out its
// reason (#n7f9q2x, Kirk's ruling of Dec 5). In production code every assertion carries the stated cause its claim
// holds, and its failure says it, so whoever reads the failure learns what the code believed and why. In a test the
// reason is optional, since the case's name says what is held. TypeScript cannot tell a test file from another, so
// `reason` is optional in Assert's types and this rule holds the rest.
//
//	invalid: Assert.exists(first);
//	invalid: Assert.exists(first, '');
//	invalid: Assert.exists(first, undefined);
//	invalid: Check.exists(first); // import { Assert as Check } from '@nexus/source/errors/Assert'
//	valid:   Assert.exists(first, 'Splitting a string always yields at least one part.');
//	valid:   Assert.exists(first, reason);
//	valid:   Assert.fail('the queue closed twice'); Assert.impossible(variant);
//	valid:   Assert.exists(first); // in Run.Test.ts, Run.Test.tsx, or a file under a tests folder
//
// # Name
//
// `consistency-` because an assertion with or without its reason checks the same claim and does what it reads as
// doing; the house spells it one way, with the reason. `require-assert-reason` because what is required is the
// reason argument of an Assert call.
//
// # Which Assert
//
// Assert is recognized by where it resolves, never by its name: the receiver of the call must be the `Assert` that
// `@nexus/source/errors/Assert` exports, followed through an alias (`import { Assert as Check }`), a namespace
// import and a const alias (rule.ExportNameIn). A local `const Assert = {...}` is someone else's.
//
// The syntax goes first, so a file pays for the checker only where Assert can be. The rule reads the file's imports
// from Assert's own module and its const aliases of them (imports.ExportBindingsOf); a file with none
// registers no listener, and a call whose receiver starts with none of those names is passed over by its text. Only
// the rest are asked of the checker, once per binding. Assert re-exported through another module is not followed,
// since the house keeps no barrels and asking every import where it resolves cost about 430 ms on ahra, against
// about 6 ms for the rule whole.
//
// # Which argument is the reason
//
// Read from the call's resolved signature: the parameter named `reason`. Every member but two takes one, last, and
// three take an optional `expected` before it (`throws`, `rejects`, `failed`), so a call that leaves `expected` out
// has its reason third, not second. `fail(message)` and `impossible(value)` declare no reason, since they carry their
// own words, so they are out of the rule by their types. A member added to Assert later is covered by its own
// signature.
//
// A reason is absent when the call stops before it, when it is `undefined` or `void` anything, or when it is a string
// with no words, empty or only whitespace. Any other expression is a reason, a variable among them, since its words
// exist where the variable was given them. A call spreading an argument at or before the reason's place is left
// alone, since which argument lands there is not known.
//
// # Test material
//
// Test material (test_material.IsTestMaterial): a `.Test` name before a script extension, a scenes file, or any file
// under a folder named `tests` below the project root, fixtures and helpers alike, the same readings the test-folder
// rules use. A folder whose name only holds the word, `contests`, is not one.
//
// # No fix
//
// Only the author knows why the claim holds.
var ConsistencyRequireAssertReason = rule.Rule[ProjectRootOptions]{
	Name:             "nexus/consistency-require-assert-reason",
	NoListener:       rule.NoListenerDeclinesIrrelevantFiles,
	NeedsTypeChecker: true,
	// Whether the file is test material reads its path from the project root and the `tests` folders Next serves as
	// routes, both the program's compiler options (test_material.IsTestMaterial).
	ProgramReads: rule.ReadsCompilerOptions,
	// Reads other files only through shape readers: rule.ExportNameIn, and the parameter names of a resolved
	// signature, which a declaration's shape holds.
	TypeReach: rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil || ruleContext.TypeChecker == nil {
			return nil
		}
		if _, configured := options.Read(); !configured {
			// No root was handed in, so a `tests` folder of the project cannot be told from one above it.
			return nil
		}
		if test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
			ruleContext.TestsRoutes(),
		) {
			return nil
		}
		names := imports.ExportBindingsOf(ruleContext.SourceFile, consistencyRequireAssertReasonModule, "Assert")
		if names.Empty() {
			// The file imports nothing from Assert's module, so no call in it can reach Assert.
			return nil
		}
		// Whether each receiver bound by a name is Nexus's Assert, asked once per binding, since a file calls
		// through the same few names many times and each first answer follows imports into other files.
		bindingIsAssert := map[*ast.Symbol]bool{}
		isAssert := func(receiver *ast.Node) bool {
			if !names.MayReach(receiver) {
				return false
			}
			if receiver.Kind != ast.KindIdentifier {
				return rule.ExportNameIn(ruleContext.TypeChecker, receiver, consistencyRequireAssertReasonModule) ==
					"Assert"
			}
			symbol := ruleContext.TypeChecker.GetSymbolAtLocation(receiver)
			if symbol == nil {
				return false
			}
			answer, asked := bindingIsAssert[symbol]
			if !asked {
				answer = rule.ExportNameIn(ruleContext.TypeChecker, receiver, consistencyRequireAssertReasonModule) ==
					"Assert"
				bindingIsAssert[symbol] = answer
			}
			return answer
		}
		return rule.Listeners{
			// A const inside a function can alias Assert too, and the walk reaches it before the calls after it.
			ast.KindVariableDeclaration: names.AddAlias,
			ast.KindCallExpression: func(node *ast.Node) {
				consistencyRequireAssertReasonCheck(ruleContext, node, isAssert)
			},
		}
	},
}

// consistencyRequireAssertReasonCheck reports the call when it is to a member of Nexus's Assert and its reason is
// absent: on the callee when the call stops before the reason, and on the argument when it is given and empty.
func consistencyRequireAssertReasonCheck(ruleContext rule.Context, node *ast.Node, isAssert func(*ast.Node) bool) {
	call := node.AsCallExpression()
	callee := ast.SkipParentheses(call.Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || !isAssert(callee.Expression()) {
		return
	}
	signature := ruleContext.TypeChecker.GetResolvedSignature(node)
	if signature == nil {
		return
	}
	reasonIndex := -1
	for index, parameter := range signature.Parameters() {
		if parameter.Name() == consistencyRequireAssertReasonParameter {
			reasonIndex = index
			break
		}
	}
	if reasonIndex < 0 {
		// The member declares no reason: fail and impossible, which carry their own words.
		return
	}
	var arguments []*ast.Node
	if call.Arguments != nil {
		arguments = call.Arguments.Nodes
	}
	for index, argument := range arguments {
		if index > reasonIndex {
			break
		}
		if argument.Kind == ast.KindSpreadElement {
			return
		}
	}
	message := rule.Message{
		Id: consistencyRequireAssertReasonId,
		Description: consistencyRequireAssertReasonText.Render(map[string]string{
			"member": callee.Name().Text(),
		}),
	}
	if reasonIndex >= len(arguments) {
		ruleContext.ReportNode(callee, message)
		return
	}
	if consistencyRequireAssertReasonIsEmpty(arguments[reasonIndex]) {
		ruleContext.ReportNode(arguments[reasonIndex], message)
	}
}

// consistencyRequireAssertReasonIsEmpty reports whether a reason argument says nothing: `undefined`, `void` anything,
// or a string holding only whitespace.
func consistencyRequireAssertReasonIsEmpty(argument *ast.Node) bool {
	unwrapped := ast.SkipParentheses(argument)
	switch unwrapped.Kind {
	case ast.KindIdentifier:
		return unwrapped.Text() == "undefined"
	case ast.KindVoidExpression:
		return true
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return text.TrimWhitespace(unwrapped.Text()) == ""
	}
	return false
}
