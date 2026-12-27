package structure

import (
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// apiHookResultNameText is the rule's one message, whose wording lives in
// `policy/messages/typescript/consistency-require-api-hook-result-name.json`.
var apiHookResultNameText = policy.MessageOf(
	"structure/consistency-require-api-hook-result-name",
	"requireFunctionName",
)

// messageApiHookResultName is the finding, rendered when it is reported so the text comes from the current catalog.
func messageApiHookResultName(result apiHookResult) rule.Message {
	return rule.Message{
		Id: apiHookResultNameText.Id,
		Description: apiHookResultNameText.Render(map[string]string{
			"name":       result.name.Text(),
			"hook":       result.hook,
			"function":   result.function,
			"expected":   result.expected,
			"longerName": "first" + withFirstLetter(result.expected, unicode.ToUpper),
		}),
	}
}

// ConsistencyRequireApiHookResultName names a variable that holds what an Api hook returns for the function the hook is
// given, so a reader sees at every use which function it is (#6bf1n2s).
//
//	valid:   const shelfApiRead = useApiRead(ShelfApi.Read)
//	valid:   const shelfLabelsApiPage = useApiPage(ShelfApi.Labels.Read)
//	valid:   const shelfPrintApiWrite = useShelfApiWrite(ShelfApi.Print)
//	valid:   const shelfSuspenseApiRead = useSuspenseApiRead(ShelfApi.Read)
//	valid:   const parentShelfApiRead = useApiRead(ShelfApi.Read)   (it may begin with more)
//	valid:   const { value } = useApiRead(ShelfApi.Read)            (no variable holds the result)
//	valid:   const read = useApiRead(shelfApiReadFunction)          (no path to name it for)
//	invalid: const shelf = useApiRead(ShelfApi.Read)
//	invalid: const shelfReadApiRead = useApiRead(ShelfApi.Read)
//	invalid: const shelfApiWrite = useShelfApiWrite(ShelfApi.Print)
//
// The name is the path as written, `ShelfApi.Labels.Read`, without its first name's Api and without a last Read where
// the hook reads, and then the hook's name from its Api on (apiHookResultName).
//
// A hook is known by its declaration, `use<More>Api<Kind>` whatever an import calls it, and by what it is given, a
// function of Nexus's class ApiReadFunction or ApiWriteFunction (apiHookResultOf). No setting lists any.
//
// The fix renames every reference in the file, and is held wherever that could change what the program means
// (apiHookResultRenameFixes). The finding says the name either way.
var ConsistencyRequireApiHookResultName = rule.Rule[rule.NoOptions]{
	Name: "structure/consistency-require-api-hook-result-name",

	// What the hook was declared as, and the class of what it is given, are the checker's. Both are read off
	// declarations the file's imports lead to, never off their comments or places.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ast.IsSourceFileJS(ruleContext.SourceFile) {
			return nil
		}
		// The file's misnamed results are gathered for the first one found, since only a fix asks which others there
		// are, and nearly every file has none.
		var misnamed []apiHookResult
		return rule.Listeners{
			ast.KindVariableDeclaration: func(node *ast.Node) {
				result, isApiHookResult := apiHookResultOf(ruleContext, node)
				if !isApiHookResult || result.isNamedForItsFunction() {
					return
				}
				if misnamed == nil {
					misnamed = misnamedApiHookResults(ruleContext)
				}
				ruleContext.ReportNodeWithFixes(result.name, messageApiHookResultName(result),
					apiHookResultRenameFixes(ruleContext, result, misnamed)...)
			},
		}
	},
}

// misnamedApiHookResults is every Api hook's result in the file that doesn't have the name it should.
func misnamedApiHookResults(ruleContext rule.Context) []apiHookResult {
	var misnamed []apiHookResult
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindVariableDeclaration {
			if result, isResult := apiHookResultOf(ruleContext, node); isResult && !result.isNamedForItsFunction() {
				misnamed = append(misnamed, result)
			}
		}
		node.ForEachChild(visit)
		return false
	}
	ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return misnamed
}
