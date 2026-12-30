package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The two rules on a hook's result never judge one variable: each row says which findings each rule makes of the same
// source, where no row has both.
func TestAnApiHooksResultIsJudgedByOneRule(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		statement string
		older     []string
		newer     []string
	}{
		"an Api hook's result, named for its function": {
			statement: "const shelfPrintApiWrite = useShelfApiWrite(ShelfApi.Print);\n    void shelfPrintApiWrite;",
		},
		"an Api hook's result, named for its hook": {
			statement: "const shelfApiWrite = useShelfApiWrite(ShelfApi.Print);\n    void shelfApiWrite;",
			newer:     []string{apiHookMessageId},
		},
		"an Api hook's result, named for nothing": {
			statement: "const data = useShelfApiWrite(ShelfApi.Print);\n    void data;",
			newer:     []string{apiHookMessageId},
		},
		"an Api hook's result by a renamed import": {
			statement: "const data = useIt(ShelfApi.Read);\n    void data;",
			newer:     []string{apiHookMessageId},
		},
		"an Api hook given a single name": {
			statement: "const data = useApiRead(ShelfApiReadFunction);\n    void data;",
			older:     []string{"hookResultNamingGeneric"},
		},
		"an Api hook's name, given text": {
			statement: "const widget = useApiText(ShelfApi.Name);\n    void widget;",
			older:     []string{"hookResultNamingMismatch"},
		},
		"another hook given an Api's function": {
			statement: "const widgetResult = useShelf(ShelfApi.Read);\n    void widgetResult;",
			older:     []string{"hookResultNamingBadSuffix"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiHookFiles(apiHookSubject, apiHookBody(row.statement))
			expectCompiles(test, files, "the row")
			rule_testing.ExpectFindings(test,
				rule_testing.RunTypedFiles(test, ReactHookRequireResultNaming, files, apiHookSubject), row.older...)
			rule_testing.ExpectFindings(test,
				rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName, files, apiHookSubject),
				row.newer...)
		})
	}
}

// With no checker the older rule goes by the source alone, and leaves what looks like an Api hook's result.
func TestReactHookRequireResultNamingLeavesWhatLooksLikeAnApiHooksResult(test *testing.T) {
	test.Parallel()
	const declarations = "declare const ShelfApi: { Print: unknown };\ndeclare const hooks: { useShelf(given: " +
		"unknown): unknown };\n" +
		"declare function useShelfApiWrite(given: unknown): unknown;\ndeclare function useShelf(given: unknown): " +
		"unknown;\n"
	run := func(statement string) rule_testing.Result {
		return rule_testing.Run(test, ReactHookRequireResultNaming, resultNamingFile,
			declarations+apiHookBody(statement))
	}
	rule_testing.ExpectClean(test, run("const shelfPrintApiWrite = useShelfApiWrite(ShelfApi.Print);"))
	rule_testing.ExpectFindings(test, run("const widget = useShelf(ShelfApi.Print);"), "hookResultNamingMismatch")
	rule_testing.ExpectFindings(test, run("const widget = useShelfApiWrite('text');"), "hookResultNamingMismatch")
}
