package phantom_brand

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// firstMappedType parses source text the way the rule harness does and returns its first mapped type node.
func firstMappedType(test *testing.T, sourceText string) *ast.Node {
	test.Helper()
	fileName := tspath.NormalizePath("/repository/source/Validated.ts")
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName),
		PathKey:  tspath.PathKey(fileName),
	}, sourceText, core.ScriptKindTS)
	if sourceFile == nil {
		test.Fatal("could not parse")
	}
	var found *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if found == nil && node.Kind == ast.KindMappedType {
			found = node
		}
		node.ForEachChild(visit)
		return found != nil
	}
	sourceFile.AsNode().ForEachChild(visit)
	if found == nil {
		test.Fatalf("no mapped type in %q", sourceText)
	}
	return found
}

// TestMappedAliasReadsOnlyThePhantomShape holds the predicate to its written shape: ValidatedType's mapped type, and
// the same through parentheses or with `-?` or `+readonly`, is held by its alias, and a value other than undefined,
// an optional, writable or `-readonly` member, an `as` clause, or a mapped type no alias holds is none.
func TestMappedAliasReadsOnlyThePhantomShape(test *testing.T) {
	test.Parallel()

	rows := []struct {
		name       string
		sourceText string
		wantAlias  string
	}{
		{"nexus's ValidatedType", "export type ValidatedType<Base, Validation extends 'Email' | 'Phone'> = Base & {\n" +
			"    readonly [Key in Validation]: undefined;\n};\n", "ValidatedType"},
		{"parenthesized in the intersection", "type Brand<Base, Key extends 'A'> = Base & ({ readonly [K in Key]: " +
			"undefined });\n", "Brand"},
		{"the alias's whole type", "type Brand<Key extends 'A'> = { readonly [K in Key]: undefined };\n", "Brand"},
		{"written +readonly and -?", "type Brand<Key extends 'A'> = { +readonly [K in Key]-?: undefined };\n", "Brand"},
		{"valued void or undefined", "type Brand<Key extends 'A'> = { readonly [K in Key]: (void | undefined) };\n",
			"Brand"},
		{"optional", "type Brand<Key extends 'A'> = { readonly [K in Key]?: undefined };\n", ""},
		{"optional written +?", "type Brand<Key extends 'A'> = { readonly [K in Key]+?: undefined };\n", ""},
		{"valued string", "type Brand<Key extends 'A'> = { readonly [K in Key]: string };\n", ""},
		{"valued undefined or string", "type Brand<Key extends 'A'> = { readonly [K in Key]: undefined | string };\n",
			""},
		{"not readonly", "type Brand<Key extends 'A'> = { [K in Key]: undefined };\n", ""},
		{"-readonly", "type Brand<Key extends 'A'> = { -readonly [K in Key]: undefined };\n", ""},
		{"an as clause", "type Brand<Key extends 'A'> = { readonly [K in Key as `x${K}`]: undefined };\n", ""},
		{"in a union", "type Brand<Key extends 'A'> = string | { readonly [K in Key]: undefined };\n", ""},
		{"a type argument", "type Brand<Key extends 'A'> = Box<{ readonly [K in Key]: undefined }>;\n", ""},
		{"no alias", "function take(value: { readonly [K in 'A']: undefined }) {}\n", ""},
	}
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			alias := MappedAlias(firstMappedType(test, row.sourceText))
			got := ""
			if alias != nil {
				got = alias.Name().Text()
			}
			if got != row.wantAlias {
				test.Fatalf("held by alias %q, want %q", got, row.wantAlias)
			}
		})
	}
}
