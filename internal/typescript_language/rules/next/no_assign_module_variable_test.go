package next

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const assignModuleFile = "/repository/source/Thing.ts"

func TestNoAssignModuleVariableFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"a let declaration", "let module = {};\n"},
		{"a const declaration", "const module = {};\n"},
		{"a var declaration", "var module = {};\n"},
		// The declarator that matters is not always the first one, and a rule that inspected only
		// declarations[0] would pass every other fixture here while missing this.
		{"the second name in a list", "let a = 1, module = {};\n"},
		{"declared without an initializer", "let module;\n"},
		// Inside a function the statement is nested rather than top level, which is the shape a
		// listener keyed to source-file children rather than to the node kind would miss.
		{"inside a function body", "export function run() {\n    let module = {};\n}\n"},
		// Upstream listens on every VariableDeclaration, and a loop head's declaration is one, so each
		// loop that declares its variable reports.
		{"a for-of head", "export function run(modules: string[]) {\n    for (const module of modules) {}\n}\n"},
		{"a for-in head", "export function run(table: object) {\n    for (const module in table) {}\n}\n"},
		{"a for head", "export function run() {\n    for (let module = 0; module < 1; module++) {}\n}\n"},
		{
			"a for head's second name",
			"export function run() {\n    for (let a = 0, module = 1; a < module; a++) {}\n}\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.Run(test, NoAssignModuleVariable, assignModuleFile, testCase.sourceText),
				"noAssignModuleVariable",
			)
		})
	}
}

func TestNoAssignModuleVariableStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// The decision this rule makes is "does this declaration bind the name `module`", and the
		// way to get it wrong is to match the text `module` anywhere it appears. Every case below
		// contains the word and none of them binds it.
		{"a name that merely starts with it", "const moduleName = 'x';\nexport const Name = moduleName;\n"},
		{"a name that merely contains it", "const myModule = {};\nexport const Thing = myModule;\n"},
		{"a property called module", "export const Settings = { module: true };\n"},
		{"a string containing the word", "export const Message = 'module';\n"},
		{"an import binding", "import module from 'node:module';\nexport const Loaded = module;\n"},
		// A destructured binding never introduces the name by spelling it, so a rule that read the
		// name off a binding pattern rather than off an identifier would fire here wrongly.
		{
			"a destructured property named module",
			"const { module: renamed } = imported;\nexport const Value = renamed;\n",
		},
		{"a function parameter named module", "export function run(module: unknown) {\n    return module;\n}\n"},
		// Each loop head's silent counterpart: the loop declares a different name, destructures, or
		// writes an existing binding without declaring one. A caught error is a catch clause's own
		// binding in ESTree, not a VariableDeclaration, so upstream leaves it alone too.
		{
			"a for-of head declaring another name",
			"export function run(modules: string[]) {\n    for (const name of modules) {}\n}\n",
		},
		{
			"a for-of head destructuring module",
			"export function run(rows: { module: string }[]) {\n    for (const { module } of rows) {}\n}\n",
		},
		{
			"a for-in head declaring another name",
			"export function run(table: object) {\n    for (const key in table) {}\n}\n",
		},
		{
			"a for head declaring another name",
			"export function run() {\n    for (let index = 0; index < 1; index++) {}\n}\n",
		},
		{
			"a loop writing a module it did not declare",
			"export function run(modules: string[], module: string) {\n" +
				"    for (module of modules) {}\n    return module;\n}\n",
		},
		{"a caught error named module", "export function run() {\n    try {} catch (module) {}\n}\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.Run(test, NoAssignModuleVariable, assignModuleFile, testCase.sourceText),
			)
		})
	}
}

// TestNoAssignModuleVariableReportsTheDeclaration holds the span: a statement's whole declaration, and a loop
// head's declaration alone, the node ESTree's VariableDeclaration covers in each.
func TestNoAssignModuleVariableReportsTheDeclaration(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		reported   string
	}{
		{"a statement", "let module = {};\n", "let module = {};"},
		{"a for-of head", "export function run(modules: string[]) {\n    for (const module of modules) {}\n}\n",
			"const module"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoAssignModuleVariable, assignModuleFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "noAssignModuleVariable")
			diagnostic := result.Diagnostics[0]
			reported := strings.TrimSpace(result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
			if reported != testCase.reported {
				test.Errorf("reported %q, want %q", reported, testCase.reported)
			}
		})
	}
}
