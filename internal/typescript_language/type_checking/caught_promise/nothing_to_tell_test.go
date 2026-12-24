package caught_promise_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

// nothingToTellProbe reports whether what is handed to judge has nothing to tell.
var nothingToTellProbe = rule.Rule[rule.NoOptions]{
	Name:             "test-nothing-to-tell",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{ast.KindCallExpression: func(node *ast.Node) {
			if !ast.IsIdentifier(node.Expression()) || node.Expression().Text() != "judge" {
				return
			}
			messageId := "Tells"
			if caught_promise.HasNothingToTell(ruleContext, node.Arguments()[0]) {
				messageId = "Nothing"
			}
			ruleContext.ReportNode(node, rule.Message{Id: messageId, Description: messageId})
		}}
	},
}

// TestWhatAFunctionHasToTell: a function that catches everything itself may still answer how it went, and that answer
// is lost where nothing waits for it.
func TestWhatAFunctionHasToTell(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		want   string
	}{
		"nothing":              {`declare function save(): Promise<void>; judge(save);`, "Nothing"},
		"undefined":            {`declare function save(): Promise<undefined>; judge(save);`, "Nothing"},
		"nothing, or no wait":  {`declare function save(): void | Promise<void>; judge(save);`, "Nothing"},
		"an async arrow's":     {`declare function show(): void; judge(async () => { show(); });`, "Nothing"},
		"whether it went well": {`declare function save(): Promise<boolean>; judge(save);`, "Tells"},
		"an answer or nothing": {`declare function save(): Promise<string | void>; judge(save);`, "Tells"},
		"null":                 {`declare function save(): Promise<null>; judge(save);`, "Tells"},
		"any":                  {`declare function save(): Promise<any>; judge(save);`, "Tells"},
		"unknown":              {`declare function save(): Promise<unknown>; judge(save);`, "Tells"},
		"one of two ways": {
			`declare function save(): Promise<void>; declare function save(name: string): Promise<boolean>; judge(save);`,
			"Tells",
		},
		"no function": {`judge('save');`, "Tells"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, nothingToTellProbe, "file.ts",
				"declare function judge(given: unknown): void;\n"+row.source)
			rule_testing.ExpectFindings(test, result, row.want)
		})
	}
}
