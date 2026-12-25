//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// `cohere --fix` keeps an interface it rewrites as a function type, with its comment. Nothing in these projects uses
// the interface, so no type check would miss it, and no later run would say it was gone.
func TestAnInterfaceRewrittenAsAFunctionTypeIsStillThere(test *testing.T) {
	test.Parallel()
	const reader = "interface Reader {\n    (book: string): string; // reads one\n}\n"
	const rewritten = "// reads one\ntype Reader = (book: string) => string;\n"
	const silencing = " {\n    // cohere-disable-next-line @typescript-eslint/no-explicit-any -- kept\n" +
		"    (book: any): string;\n}\n"
	const disable = "// cohere-disable-next-line @typescript-eslint/no-explicit-any -- kept\n"
	const commentBehind = "interface Reader<Book = any> {\n    (book: Book): string; // reads one\n}\n"
	const commentAbove = "interface Reader<Book = any> {\n    /* reads one */\n    (book: Book): string;\n}\n"
	for _, row := range []struct{ name, file, source, want string }{
		{"a global one in a declaration file", "Reader.d.ts", reader, rewritten},
		{"one that nothing in its file uses", "Reader.ts", reader + "export const shelf = 1;\n",
			rewritten + "export const shelf = 1;\n"},
		{"one in declare global", "Reader.ts",
			"declare global {\n    interface Reader {\n        (book: string): string; // reads one\n    }\n}\n" +
				"export const shelf = 1;\n",
			"declare global {\n    // reads one\n    type Reader = (book: string) => string;\n}\n" +
				"export const shelf = 1;\n"},
		{"an exported one", "Reader.ts", "export " + reader,
			"// reads one\nexport type Reader = (book: string) => string;\n"},
		{"a type literal", "Reader.ts", "export type Reader = {\n    (book: string): string; // reads one\n};\n",
			"export type Reader =\n    // reads one\n    (book: string) => string;\n"},
		{"one that extends Function", "Reader.d.ts", strings.Replace(reader, "Reader", "Reader extends Function", 1),
			rewritten},
		// These two are left as they are: `export default type` is no code, and a type with a base has more members.
		{"a default export", "Reader.ts", "export default " + reader, "export default " + reader},
		{"one that extends another", "Reader.d.ts",
			"interface Base {\n    size: number;\n    title: string;\n}\n" +
				strings.Replace(reader, "Reader", "Reader extends Base", 1),
			"interface Base {\n    size: number;\n    title: string;\n}\n" +
				strings.Replace(reader, "Reader", "Reader extends Base", 1)},
		// A comment that silences a line stays on it.
		{"one with a disable comment", "Reader.d.ts", "interface Reader" + silencing, "interface Reader" + silencing},
		{"one under a disable comment", "Reader.d.ts", disable + commentBehind, disable + commentBehind},
		{"one under a disable comment, its own above the member", "Reader.d.ts", disable + commentAbove,
			disable + commentAbove},
		{"an exported one under a disable comment", "Reader.ts", disable + "export " + commentBehind,
			disable + "export " + commentBehind},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := realPathIn(test, test.TempDir(), ".")
			writeTree(test, root, map[string]string{
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"module":"esnext",` +
					`"moduleResolution":"bundler","types":[]},"include":["*.ts"],"exclude":["Cohere.ts"]}`,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"./NexusCohere.jsonc","rules":{` +
					`"@typescript-eslint/prefer-function-type":"error","@typescript-eslint/no-explicit-any":"error"}}`),
				"NexusCohere.jsonc": `{"format":{"tabWidth":4,"singleQuote":true,"printWidth":120,"ignore":[]}}`,
				row.file:            row.source,
			})
			for _, run := range []string{"first", "second"} {
				said, _ := runInProcess(test, root, nil, "--fix", "--no-cache")
				if got := readForTest(test, filepath.Join(root, row.file)); got != row.want {
					test.Fatalf("the %s --fix left\n%s\nwant\n%s\n%s", run, got, row.want, said)
				}
			}
		})
	}
}
