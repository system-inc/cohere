package structure

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// networkRequestOptionsModule is the module Structure declares its request options helper in, as every file imports it.
const networkRequestOptionsModule = "@structure/source/services/network/NetworkRequestOptions"

// optionsOverDefaultsName is the helper that module declares to lay a hook's options over its defaults,
// `optionsOverDefaults({ keepPreviousData: true }, options)`.
const optionsOverDefaultsName = "optionsOverDefaults"

// The rule's messages, one handle per id, whose wording lives in
// `policy/messages/typescript/network-require-hook-options-parameter.json`.
var (
	networkRequireHookOptionsParameterMissingOptionsParameterText = policy.MessageOf(
		"structure/network-require-hook-options-parameter",
		"missingOptionsParameter",
	)
	networkRequireHookOptionsParameterOptionsParameterNotPassedThroughText = policy.MessageOf(
		"structure/network-require-hook-options-parameter",
		"optionsParameterNotPassedThrough",
	)
	networkRequireHookOptionsParameterIncorrectOptionsParameterTypeText = policy.MessageOf(
		"structure/network-require-hook-options-parameter",
		"incorrectOptionsParameterType",
	)
)

// messageMissingOptionsParameter is the finding, rendered when it is reported so the text comes from the current
// catalog.
func messageMissingOptionsParameter() rule.Message {
	return rule.Message{
		Id:          networkRequireHookOptionsParameterMissingOptionsParameterText.Id,
		Description: networkRequireHookOptionsParameterMissingOptionsParameterText.Render(nil),
	}
}

// messageOptionsParameterNotPassedThrough is the finding, rendered when it is reported so the text comes from the
// current catalog.
func messageOptionsParameterNotPassedThrough() rule.Message {
	return rule.Message{
		Id:          networkRequireHookOptionsParameterOptionsParameterNotPassedThroughText.Id,
		Description: networkRequireHookOptionsParameterOptionsParameterNotPassedThroughText.Render(nil),
	}
}

// messageIncorrectOptionsParameterType is the finding, rendered when it is reported so the text comes from the current
// catalog.
func messageIncorrectOptionsParameterType() rule.Message {
	return rule.Message{
		Id:          networkRequireHookOptionsParameterIncorrectOptionsParameterTypeText.Id,
		Description: networkRequireHookOptionsParameterIncorrectOptionsParameterTypeText.Render(nil),
	}
}

// inferOptionsTypeNames are the two generated option types a hook's options parameter may carry.
var inferOptionsTypeNames = map[string]bool{
	"InferUseGraphQlQueryOptions":    true,
	"InferUseGraphQlMutationOptions": true,
}

// NetworkRequireHookOptionsParameter flags a NetworkService hook that does not accept, type, and
// forward an options parameter.
//
//	valid:   function useUserRequest(options?: InferUseGraphQlQueryOptions<typeof Document>) {
//	             return networkService.useGraphQlQuery(Document, undefined, options)
//	         }
//	invalid: function useUserRequest() { return networkService.useGraphQlQuery(Document) }
//	invalid: function useUserRequest(options?: SomeOtherType) { ... }
//	invalid: function useUserRequest(options?: InferUseGraphQlQueryOptions<typeof Document>) {
//	             return networkService.useGraphQlQuery(Document)
//	         }
//
// Three message ids for three genuinely different defects. Missing means the caller has no control
// at all. Not-passed-through is worse, because the signature promises control that is silently
// dropped. Wrong type is the mildest: the option reaches the call and the caller gets no help
// writing it.
//
// Judged once per NetworkService call rather than once per hook. A hook calling both a query and a
// mutation has two contracts to satisfy and they differ in where options sit, so collapsing them to
// one verdict would report the wrong position for one of them.
//
// Options reach the call when they are passed bare, spread into an object literal, or handed to
// Structure's optionsOverDefaults, whose return carries them through. The helper is known by the
// function a call resolves to, which must be declared under that name in the file the program's
// `paths` map `@structure/source/services/network/NetworkRequestOptions` to, so a look-alike of the
// same name and signature declared anywhere else still fires. Then its contract is read from its
// declared types rather than trusted: its return must be assignable to the parameter the options
// are handed to, which `<OptionsType>(defaults, options: OptionsType | undefined): OptionsType`
// says. Any other call the options are handed to may drop them, which is what this rule exists to
// catch, so it is not followed.
//
// The contract is judged at whichever parameter receives the options, not at a fixed position, so
// the arguments swapped, `optionsOverDefaults(options, defaults)`, would read as carrying them: the
// declared `defaults: NoInfer<OptionsType>` accepts the return too. That holds because such a call
// doesn't compile. A hook's options parameter is optional, typed `OptionsType | undefined`, and
// strict checking refuses undefined where `NoInfer<OptionsType>` is asked for, so tsc reports the
// call before this rule reads it.
//
// The options-argument position is derived rather than fixed, and this is the fiddliest part of the
// rule. A mutation takes options second. A query takes variables second and options third, except
// that a query with no variables may pass options second directly. The original decides by looking
// at what the second argument actually is, and that is reproduced here rather than simplified: a
// simplification would report "options must be third" at a call site where second is correct.
var NetworkRequireHookOptionsParameter = rule.Rule[rule.NoOptions]{
	Name: "structure/network-require-hook-options-parameter",

	// Structure's helper is known by the function a call resolves to, and by the file its declaration
	// sits in, which the program's `paths`, a compiler option, decide.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions,
	TypeReach:        rule.TypeReachShapes,

	NoListener: rule.NoListenerAnswersInRun,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		analysis := NetworkFileAnalysisFor(ruleContext)
		if len(analysis.HookDeclarations) == 0 {
			return nil
		}

		for _, hook := range analysis.HookDeclarations {
			for _, call := range findNetworkServiceCalls(hook.Body) {
				checkHookOptionsPattern(ruleContext, hook, call)
			}
		}
		return nil
	},
}

// checkHookOptionsPattern judges one hook against one of its NetworkService calls.
func checkHookOptionsPattern(ruleContext rule.Context, hook NetworkHookDeclaration, call NetworkServiceCall) {
	isQuery := call.MethodName == "useGraphQlQuery" || call.MethodName == "useSuspenseGraphQlQuery"
	isMutation := call.MethodName == "useGraphQlMutation"
	if !isQuery && !isMutation {
		// `graphQlRequest` is not a hook call and takes no options object, so it imposes nothing.
		return
	}

	optionsArgumentIndex := optionsArgumentIndexFor(isQuery, call.Arguments)

	// The options parameter is the last one, by convention rather than by name search. A hook
	// taking `(variables, options)` and one taking `(options)` both put it last, and a rule that
	// searched by name would accept it anywhere, which is a different convention from the one the
	// codebase actually follows.
	var lastParameter *ast.Node
	if len(hook.Parameters) > 0 {
		lastParameter = hook.Parameters[len(hook.Parameters)-1]
	}

	lastParameterName := parameterName(lastParameter)
	hasOptionsParameter := strings.Contains(strings.ToLower(lastParameterName), "option")

	if hasOptionsParameter && !hasInferOptionsType(lastParameter) {
		ruleContext.ReportNode(lastParameter, messageIncorrectOptionsParameterType())
	}

	if !hasOptionsParameter {
		// Reported against the function rather than the name, unlike the naming rule: what is wrong
		// is the signature, so the range should cover the thing that needs changing.
		ruleContext.ReportNode(hook.FunctionNode, messageMissingOptionsParameter())
		return
	}

	if !callForwardsOptions(ruleContext, call, optionsArgumentIndex, lastParameterName) {
		// Reported against the call rather than the parameter. The parameter is correct; the call
		// is what fails to use it.
		ruleContext.ReportNode(call.Node, messageOptionsParameterNotPassedThrough())
	}
}

// optionsArgumentIndexFor works out which argument position options should occupy.
//
// A mutation always takes them second. A query takes them second when the second argument is
// already an options-looking identifier, and third otherwise, which covers both the
// `(document, variables, options)` shape and the `(document, undefined, options)` one. A query
// given three or more arguments is third regardless, since the third slot exists and is where they
// go.
func optionsArgumentIndexFor(isQuery bool, arguments []*ast.Node) int {
	if !isQuery {
		return 1
	}

	index := 1
	if len(arguments) >= 2 {
		secondArgument := ast.SkipParentheses(arguments[1])
		isOptionsIdentifier := secondArgument != nil &&
			secondArgument.Kind == ast.KindIdentifier &&
			strings.Contains(strings.ToLower(secondArgument.Text()), "option")
		if !isOptionsIdentifier {
			index = 2
		}
	}
	if len(arguments) >= 3 {
		index = 2
	}
	return index
}

// hasInferOptionsType reports whether a parameter carries one of the two generated option types.
func hasInferOptionsType(parameter *ast.Node) bool {
	return inferOptionsTypeNames[typeReferenceName(parameterTypeNode(parameter))]
}

// callForwardsOptions reports whether the call passes the named parameter at the expected position.
//
// Two shapes count, each holding the parameter itself or Structure's optionsOverDefaults handed it:
// the parameter passed directly, and an object literal spreading it. The spread case matters
// because a hook that adds its own defaults writes `{ ...options, refetchOnMount: false }`, which
// forwards everything the caller supplied and would read as a violation to a rule that only
// accepted a bare identifier.
func callForwardsOptions(ruleContext rule.Context, call NetworkServiceCall, index int, name string) bool {
	if name == "" || index >= len(call.Arguments) {
		return false
	}

	argument := ast.SkipParentheses(call.Arguments[index])
	if argument == nil {
		return false
	}

	if carriesOptions(ruleContext, argument, name) {
		return true
	}

	if argument.Kind == ast.KindObjectLiteralExpression {
		for _, property := range argument.AsObjectLiteralExpression().Properties.Nodes {
			if property.Kind != ast.KindSpreadAssignment {
				continue
			}
			spread := ast.SkipParentheses(property.AsSpreadAssignment().Expression)
			if spread != nil && carriesOptions(ruleContext, spread, name) {
				return true
			}
		}
	}

	return false
}

// carriesOptions reports whether an expression is the named parameter, or a call to Structure's
// optionsOverDefaults handed it.
func carriesOptions(ruleContext rule.Context, expression *ast.Node, name string) bool {
	if expression.Kind == ast.KindIdentifier {
		return expression.Text() == name
	}
	return isOptionsOverDefaultsHanded(ruleContext, expression, name)
}

// isOptionsOverDefaultsHanded reports whether an expression calls Structure's optionsOverDefaults
// with the named parameter at a position whose declared type the helper's declared return type is
// assignable to.
//
// The function is the declaration the call resolves to, so an import alias or a namespace import
// reaches it as a bare name does. It must be a function declared as optionsOverDefaults in the file
// the program's `paths` map Structure's module to; a program that doesn't map the module has no such
// helper. The contract is read off the declaration's own signature rather than the one instantiated
// at the call: instantiated with an options type whose every property is optional, a helper
// returning `{}` would pass, while `{}` is not assignable to the declared `OptionsType | undefined`.
func isOptionsOverDefaultsHanded(ruleContext rule.Context, expression *ast.Node, name string) bool {
	if expression.Kind != ast.KindCallExpression || ruleContext.TypeChecker == nil || ruleContext.Program == nil {
		return false
	}

	optionsArgumentIndex := -1
	for argumentIndex, argument := range expression.AsCallExpression().Arguments.Nodes {
		argument = ast.SkipParentheses(argument)
		if argument != nil && argument.Kind == ast.KindIdentifier && argument.Text() == name {
			optionsArgumentIndex = argumentIndex
			break
		}
	}
	if optionsArgumentIndex < 0 {
		return false
	}

	resolvedSignature := ruleContext.TypeChecker.GetResolvedSignature(expression)
	if resolvedSignature == nil {
		return false
	}
	declaration := checker.DeclarationOfSignature(resolvedSignature)
	if declaration == nil || declaration.Kind != ast.KindFunctionDeclaration {
		return false
	}
	declarationName := declaration.Name()
	if declarationName == nil || declarationName.Text() != optionsOverDefaultsName {
		return false
	}
	if !mapped_module.IsDeclaredIn(ruleContext.Program, networkRequestOptionsModule, declaration) {
		return false
	}

	declaredSignature := ruleContext.TypeChecker.GetSignatureFromDeclaration(declaration)
	if declaredSignature == nil {
		return false
	}
	declaredParameters := checker.ParametersOfSignature(declaredSignature)
	if optionsArgumentIndex >= len(declaredParameters) {
		return false
	}
	// A rest parameter receives the options inside an array, so its declared type is not theirs.
	parameterDeclaration := declaredParameters[optionsArgumentIndex].ValueDeclaration()
	if parameterDeclaration == nil || parameterDeclaration.Kind != ast.KindParameter ||
		parameterDeclaration.AsParameterDeclaration().DotDotDotToken != nil {
		return false
	}
	parameterType := ruleContext.TypeChecker.GetTypeOfSymbol(declaredParameters[optionsArgumentIndex])
	returnType := ruleContext.TypeChecker.GetReturnTypeOfSignature(declaredSignature)
	if parameterType == nil || returnType == nil {
		return false
	}
	return checker.CheckerIsTypeAssignableTo(ruleContext.TypeChecker, returnType, parameterType)
}
