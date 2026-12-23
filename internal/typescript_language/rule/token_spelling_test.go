package rule_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A parameter is spelled by its tokens: spacing, line breaks and comments change nothing of it, and any token does. It
// ends where it ends, whatever quote or slash it holds, though quotes and a comment follow it.
func TestTokenSpellingReadsTokensAlone(test *testing.T) {
	test.Parallel()
	const root = "/project"
	cases := map[string]struct {
		parameter string
		want      string
	}{
		"Plain.ts":     {"order: string", "order : string"},
		"Spaced.ts":    {"order  :string", "order : string"},
		"Broken.ts":    {"order:\n\tstring", "order : string"},
		"Commented.ts": {"/* the order */ order /* its name */ : /** why */ string", "order : string"},
		"Lined.ts":     {"// the order\norder: string", "order : string"},
		"Optional.ts":  {"order?: string", "order ? : string"},
		"Keyed.ts":     {"order: keyof string", "order : keyof string"},
		"Listed.ts":    {"order: readonly string[]", "order : readonly string [ ]"},
		"Pattern.ts":   {"{ name,count }: Held", "{ name , count } : Held"},
		"Quoted.ts":    {"order: 'a  // b'", "order : 'a  // b'"},
		"Escaped.ts":   {"ord\\u0065r: string", "ord\\u0065r : string"},
		"Typed.ts":     {"order: `order-${string}`", "order : `order-${ string }`"},
		"Filled.ts":    {"order = `${ shop }'s /* no */ ${shop}`", "order = `${ shop }'s /* no */ ${ shop }`"},
		"Whole.ts":     {"order = `it's // here`", "order = `it's // here`"},
		"Quote.ts":     {"order = /'/", "order = /'/"},
		"Backtick.ts":  {"order = /`/ /* why */", "order = /`/"},
		"Starred.ts":   {"order = [/[/*]/, /* one */ 1]", "order = [ /[/*]/ , 1 ]"},
		"Divided.ts":   {"order = 6 /* six */ / 3 / 2", "order = 6 / 3 / 2"},
		"Text.tsx":     {"order = <b>it's</b>", "order = < b > it's </ b >"},
		"Nested.tsx":   {"order = <b a=\"'\"> <i /> </b>", "order = < b a = \"'\" > < i / > </ b >"},
	}
	files := map[string]string{
		root + "/tsconfig.json": `{ "compilerOptions": { "target": "ES2022", "lib": ["ES2022"], "module": "ESNext", ` +
			`"moduleResolution": "bundler", "types": [], "noEmit": true, "jsx": "preserve" }, "include": ["*"] }`,
	}
	for name, testCase := range cases {
		files[root+"/"+name] = "export function place(" + testCase.parameter + ") { // it's `here` */\n}\n" +
			"const shop = 'corner';\n"
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: root + "/tsconfig.json",
		CurrentDirectory:      root,
		FileSystem:            program.NewMemoryFileSystem(files),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	for name, testCase := range cases {
		sourceFile := graph.Program.GetSourceFile(tspath.RootedFilePath(root + "/" + name))
		if sourceFile == nil {
			test.Fatalf("%s is not in the program", name)
		}
		if got := rule.TokenSpelling(sourceFile.Statements.Nodes[0].Parameters()[0]); got != testCase.want {
			test.Errorf("%s: %q is spelled %q, want %q", name, testCase.parameter, got, testCase.want)
		}
	}
}
