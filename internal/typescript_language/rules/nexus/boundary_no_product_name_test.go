package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// productNameFixture is the program every row runs in: the subject and a library whose exports spell a product's name,
// so a reference to one is someone else's name.
func productNameFixture(subjectFileName string, source string) map[string]string {
	return map[string]string{
		subjectFileName: source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], ` +
			`"jsx": "preserve", "types": [] }, "include": ["**/*.ts", "**/*.tsx"] }`,
		"node_modules/product-kit/index.d.ts": `export declare class PhiClient {}
export declare const loomVersion: number;
`,
		"node_modules/@ahra/kit/index.d.ts": `export declare class AhraKit {}
`,
	}
}

// productNameReports runs the rule on one file of the fixture and gives the text of every finding's range and its id.
func productNameReports(test *testing.T, subjectFileName string, source string) []string {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, BoundaryNoProductName, productNameFixture(subjectFileName, source),
		subjectFileName)
	reported := []string{}
	for _, diagnostic := range result.Diagnostics {
		reported = append(reported, diagnostic.Message.Id+" "+strings.TrimSpace(
			result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]))
	}
	return reported
}

// A product's word in a name, a comment or a string, and a product's domain in a comment or a string, are each
// reported at what names the product, with the place's own message.
func TestBoundaryNoProductNameReportsAProductsName(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"a class", `export class PhiApi {}`, []string{"productNameInName PhiApi"}},
		{"a word inside a name", `export const isPhi = true;`, []string{"productNameInName isPhi"}},
		{"ahra's capitals", `export const AHRA_ROOT = 1;`, []string{"productNameInName AHRA_ROOT"}},
		{"AhraOS", `export interface AhraOSInterface { value: number }`, []string{"productNameInName AhraOSInterface"}},
		{"Loom in lowercase", `export function loomJob(): void {}`, []string{"productNameInName loomJob"}},
		{
			"a comment",
			"// Mirrors the Phi backend's validation.\nexport const value = 1;",
			[]string{"productNameInComment Phi"},
		},
		{"a backticked name in a comment", "/** Calls `PhiApi.read`. */\nexport const value = 1;",
			[]string{"productNameInComment PhiApi"}},
		{"a string", `export const signal = 'ahra-signal: own-child';`, []string{"productNameInString ahra"}},
		{"a domain in a string", `export const home = 'https://www.phi.health/start';`,
			[]string{"productNameInString phi.health"}},
		{"Connected's domain", `export const site = 'connected.app';`, []string{"productNameInString connected.app"}},
		{"ahra's domain in a comment", "// Sent from ahra.ai.\nexport const value = 1;",
			[]string{"productNameInComment ahra.ai"}},
		{"a regular expression", `export const command = /^ahra\s/;`, []string{"productNameInString ahra"}},
		{"a word after an escape", `export const signature = '\nPhi';`, []string{"productNameInString Phi"}},
		{"a template's text", "export const label = `Drafted by Ahra for ${'you'}`;",
			[]string{"productNameInString Ahra"}},
		{"an import specifier", `import { AhraKit } from '@ahra/kit'; export const kit = AhraKit;`,
			[]string{"productNameInString ahra"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := productNameReports(test, "subject.ts", testCase.source); !slices.Equal(got, testCase.want) {
				test.Errorf("reported %q, want %q", got, testCase.want)
			}
		})
	}

	test.Run("JSX text", func(test *testing.T) {
		test.Parallel()
		got := productNameReports(test, "subject.tsx", "export const Note = () => <p>Drafted by Ahra</p>;")
		if !slices.Equal(got, []string{"productNameInString Ahra"}) {
			test.Errorf("reported %q, want the JSX text's Ahra", got)
		}
	})

	test.Run("a file's name", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunWithOptions(test, BoundaryNoProductName, "/project/source/AhraClient.ts",
			"export const value = 1;\n", consistencyNoFileNameAtProject)
		rule_testing.ExpectFindings(test, result, "productNameInFileName")
	})

	test.Run("the message", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunTypedFiles(test, BoundaryNoProductName,
			productNameFixture("subject.ts", `export class PhiApi {}`), "subject.ts")
		rule_testing.ExpectFindings(test, result, "productNameInName")
		want := `Identifier "PhiApi" names Phi, a product. Nexus, Base and Structure are shared by every ` +
			`product's projects, so none names a product: an example takes a neutral name, as ExampleApi and ` +
			`example.com do, and what a product owns lives in its own project.`
		if got := result.Diagnostics[0].Message.Description; got != want {
			test.Errorf("message = %q, want %q", got, want)
		}
	})
}

// Lowercase phi, the golden ratio, the bare word connected, an ordinary word holding a product's letters, a non-English
// word whose ASCII run only holds them, a domain with a letter beside it, a reference to a name another package
// declares, and the generated-code marker say nothing.
func TestBoundaryNoProductNameLeavesWhatNamesNoProduct(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
	}{
		{"phi, the golden ratio", `export const goldenGap = 'gap-phi'; export const ratio = '--phi';`},
		{"phi in a name", `export const phiRatio = 1.618;`},
		{"isConnected", `export const isConnected = true;`},
		{"connected in prose", "// Waits until every peer is connected.\nexport const value = 1;"},
		{"heirloom", `export const heirloomCount = 1;`},
		{"looming", "// The looming deadline.\nexport const value = 1;"},
		{"a Czech word", `export const label = 'Probíhá nahrávání';`},
		{"a Vietnamese word", `export const sessions = 'Phiên'; export const vouchers = 'Phiếu giảm giá';`},
		{"a domain inside a longer one", `export const site = 'myahra.ai'; export const other = 'phi.healthy';`},
		{"a reference to another package's name", `import { PhiClient } from 'product-kit'; export const client = ` +
			`PhiClient;`},
		{"the generated-code marker", "// Code generated by the Phi exporter. DO NOT EDIT.\nexport const value = 1;"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := productNameReports(test, "subject.ts", testCase.source); len(got) != 0 {
				test.Errorf("reported %q, want nothing", got)
			}
		})
	}

	test.Run("a file named neutrally", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunWithOptions(test, BoundaryNoProductName, "/project/source/ExampleClient.ts",
			"export const goldenRatio = 'phi';\n", consistencyNoFileNameAtProject)
		rule_testing.ExpectClean(test, result)
	})
}

// A JSON file a program imports is data, never the library's own TypeScript source, so its keys and values are not
// read: Nexus's HTML character references hold `"Phi": "Φ"`, the entity's own name. The importing file stays quiet,
// and so does the JSON file the program holds as a source file once `resolveJsonModule` is on.
func TestBoundaryNoProductNameLeavesAnImportedJsonFileAlone(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "bundler", "resolveJsonModule": true, "types": [] }, ` +
			`"include": ["**/*.ts", "**/*.json"] }`,
		"references.json": `{ "Phi": "\u03a6", "phi": "\u03c6" }`,
		"subject.ts":      "import references from './references.json';\nexport const capital = references.Phi;\n",
	}
	for _, subject := range []string{"subject.ts", "references.json"} {
		test.Run(subject, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, BoundaryNoProductName, files, subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}
