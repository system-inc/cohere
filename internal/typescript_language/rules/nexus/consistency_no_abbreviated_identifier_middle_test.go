package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// platformStandIns stand in for packages the project does not own: React's `ComponentProps` and `ref`, Cloudflare's
// `Env`, and a client whose options spell `args` and `sig` between and beside other words.
const platformStandIns = "declare module 'react' {\n" +
	"    export interface Ref<T> { current: T | null }\n" +
	"    export type ComponentProps<T> = { ref?: Ref<T>; children?: unknown };\n" +
	"}\n" +
	"declare module 'cloudflare:workers' {\n    export interface Env { SECRET: string }\n}\n" +
	"declare module 'signer' {\n" +
	"    export interface SignArgsShape { extraArgsList?: string[]; rawSig?: string; fileExt?: string }\n" +
	"    export function sign(options: SignArgsShape): string;\n" +
	"}\n"

// middleFiles is a typed program around one subject file with the stand-ins installed and loaded.
func middleFiles(source string) map[string]string {
	return map[string]string{
		"subject.ts": source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"types": ["node"] }, "include": ["subject.ts"] }`,
		"node_modules/@types/node/index.d.ts": platformStandIns,
	}
}

// A shortened word is refused wherever it stands in a name this file declares (#fkcn31w). Our type names end in what a
// thing is, so `S3SigV4SignArgsInterface` hid `Args` and `Sig` before `Interface`. Another system's spelling is kept by
// its type and its position, never by a list: Amazon's `amzDate` holds no word we know, the members of an External type
// are the outside service's, a name imported from a package is that package's, and a key its options type declares is
// written as it spells it. Each row names the text every finding covers, in order.
func TestConsistencyNoAbbreviatedIdentifierJudgesAShortenedWordInTheMiddle(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
	}{
		{
			"the names #fkcn31w found",
			"export interface S3SigV4SignArgsInterface { value: string }\n" +
				"export interface S3SigV4SignArgumentsInterface { value: string }\n" +
				"export type AnyFnType = () => void;\nexport interface BindingParamsInterface { value: string }\n" +
				"export type StripEmailInternalPropsType = string;\nexport const FontConfigInputSchema = 1;\n" +
				"export type TeamAvgRatingInputType = number;\nexport interface ConfigInterface { value: string }\n",
			[]string{
				"S3SigV4SignArgsInterface", "S3SigV4SignArgumentsInterface", "AnyFnType", "BindingParamsInterface",
				"StripEmailInternalPropsType", "FontConfigInputSchema", "TeamAvgRatingInputType", "ConfigInterface",
			},
		},
		{
			"the four words, in every form",
			"export const sig = 1;\nexport const rawSig = 2;\nexport const ext = 3;\nexport const fileExt = 4;\n" +
				"export const avgRevenue = 5;\nexport const submitBtnLabel = 6;\n",
			[]string{"sig", "rawSig", "ext", "fileExt", "avgRevenue", "submitBtnLabel"},
		},
		{
			"the names spelled out, and words that hold the same letters",
			"export interface S3SignatureV4SignArgumentsInterface { value: string }\n" +
				"export const text = 1;\nexport const context = 2;\nexport const nextPage = 3;\n" +
				"export const external = 4;\nexport const extension = 5;\nexport const signal = 6;\n" +
				"export const signInput = 7;\nexport const designKind = 8;\n",
			nil,
		},
		{
			"Amazon's own names",
			"export const amzDate = '20261226T000000Z';\nexport const kDate = 1;\nexport const kSigning = 2;\n",
			nil,
		},
		{
			"the members of an External type, MCP's params among them",
			"export interface McpRequestExternalInterface { method: string; params?: { extraArgsList: string[] } }\n" +
				"export type McpMessageExternalType = { params: string; rawSig: string; avgScore: number };\n",
			nil,
		},
		{
			"control, the same members in a type of the project's own",
			"export interface McpRequestInterface { method: string; params?: { extraArgsList: string[] } }\n",
			[]string{"params", "extraArgsList"},
		},
		{
			"React's and Cloudflare's names, imported and used",
			"import type { ComponentProps, Ref } from 'react';\nimport type { Env } from 'cloudflare:workers';\n" +
				"export function show(properties: ComponentProps<string>, reference: Ref<string>, " +
				"environment: Env) { return [properties.ref, reference, environment.SECRET]; }\n",
			nil,
		},
		{
			"a dependency's keys in a literal its options type",
			"import { sign } from 'signer';\n" +
				"export const signed = sign({ extraArgsList: [], rawSig: 'a', fileExt: 'b' });\n",
			nil,
		},
		{
			"control, a key that dependency does not declare",
			"import { sign } from 'signer';\nexport const signed = sign({ rawSig: 'a', ownArgsList: [] });\n",
			[]string{"ownArgsList"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				middleFiles(testCase.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if strings.Join(covered, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}
