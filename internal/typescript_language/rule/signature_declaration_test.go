package rule_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// signatureDeclarationProbe reports, for each call in the subject file, SignatureDeclarationOf its resolved signature
// as the finding's message id.
var signatureDeclarationProbe = rule.Rule[rule.NoOptions]{
	Name:             "test/signature-declaration",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				described := rule.SignatureDeclarationOf(
					ruleContext.Program,
					ruleContext.TypeChecker.GetResolvedSignature(node),
				)
				ruleContext.ReportNode(node, rule.Message{Id: fmt.Sprintf("%s body=%t abstract=%t source=%t",
					described.Kind, described.HasBody, described.Abstract, described.InProgramSource)})
			},
		}
	},
}

// TestSignatureDeclarationOfTellsATypePositionFromABody answers each call's signature as scalars: a function type
// alias, an abstract method and a concrete method in a program file, a function type in a declaration file, and
// lib's Array.isArray, a method signature in a default library. Then each row edits what the reader reads, the
// declaration it describes, and the answer moves with it: the alias becomes a function with a body, the abstract
// method a concrete one, and the declaration file's type moves into a source file.
func TestSignatureDeclarationOfTellsATypePositionFromABody(test *testing.T) {
	test.Parallel()
	const caller = "import type { Guard, AmbientGuard } from './Types.ts';\n" +
		"import { isText, Reader } from './Types.ts';\n" +
		"declare const guard: Guard;\n" +
		"declare const ambient: AmbientGuard;\n" +
		"declare const reader: Reader;\n" +
		"export const answers = [isText('a'), guard('a'), ambient('a'), reader.check('a'), Array.isArray('a')];\n"
	for name, fixture := range map[string]struct {
		types string
		want  []string
	}{
		"before the edits": {
			types: "export type Guard = (value: unknown) => value is string;\n" +
				"export function isText(value: unknown): value is string { return typeof value === 'string'; }\n" +
				"export abstract class Reader { abstract check(value: unknown): value is string; }\n" +
				"export type { AmbientGuard } from './Ambient.ts';\n",
			want: []string{
				"KindFunctionDeclaration body=true abstract=false source=true",
				"KindFunctionType body=false abstract=false source=true",
				"KindFunctionType body=false abstract=false source=false",
				"KindMethodDeclaration body=false abstract=true source=true",
				"KindMethodSignature body=false abstract=false source=false",
			},
		},
		"after the edits": {
			types: "export function isText(value: unknown): value is string { return typeof value === 'string'; }\n" +
				"export const guard = isText;\n" +
				"export type Guard = typeof guard;\n" +
				"export class Reader {\n" +
				"    check(value: unknown): value is string { return typeof value === 'string'; }\n" +
				"}\n" +
				"export type AmbientGuard = (value: unknown) => value is string;\n",
			want: []string{
				"KindFunctionDeclaration body=true abstract=false source=true",
				"KindFunctionDeclaration body=true abstract=false source=true",
				"KindFunctionType body=false abstract=false source=true",
				"KindMethodDeclaration body=true abstract=false source=true",
				"KindMethodSignature body=false abstract=false source=false",
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, signatureDeclarationProbe, map[string]string{
				"Ambient.d.ts": "export type AmbientGuard = (value: unknown) => value is string;\n",
				"Types.ts":     fixture.types,
				"Case.ts":      caller,
			}, "Case.ts")
			got := result.MessageIds()
			slices.Sort(got)
			want := slices.Clone(fixture.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				test.Errorf("the reader answers %q, want %q", got, want)
			}
		})
	}
}
