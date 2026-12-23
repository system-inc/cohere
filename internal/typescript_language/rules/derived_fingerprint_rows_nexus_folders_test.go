package rules

// fingerprintRowGoModule is a Go module's go.mod, and fingerprintRowValue a judged file whose path, not its text, is
// what a folder rule reads.
const (
	fingerprintRowGoModule = "module example.com/fixture\n\ngo 1.25\n"
	fingerprintRowValue    = "export const Value = 1;\n"
	// fingerprintRowReachesNativeJson imports raw JSON's home by a path two levels up.
	fingerprintRowReachesNativeJson = "import { NativeJson } from '../../serialization/NativeJson';\n" +
		"export const native = NativeJson;\n"
)

// nexusFolderFingerprintRows are the rows of nexus's derived rules that judge where a file sits.
var nexusFolderFingerprintRows = []fingerprintRow{
	{
		rule:   "nexus/consistency-require-kebab-case-folder-name",
		data:   "a Go file making the folder a package",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "markdown_blocks/blocks.go": "package blocks\n"},
		judged: "markdown_blocks/Heading.ts",
		source: fingerprintRowValue,
		edit:   removing("markdown_blocks/blocks.go"),
	},
	{
		rule:   "nexus/consistency-require-kebab-case-folder-name",
		data:   "the go.mod whose module holds the package",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "markdown_blocks/blocks.go": "package blocks\n"},
		judged: "markdown_blocks/Heading.ts",
		source: fingerprintRowValue,
		edit:   removing("go.mod"),
	},
	{
		rule:   "nexus/consistency-require-kebab-case-folder-name",
		data:   "an ignore directive in the go.mod",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "markdown_blocks/blocks.go": "package blocks\n"},
		judged: "markdown_blocks/Heading.ts",
		source: fingerprintRowValue,
		edit:   writing("go.mod", fingerprintRowGoModule+"\nignore ./markdown_blocks\n"),
	},
	{
		rule:   "nexus/consistency-require-kebab-case-folder-name",
		data:   "a route handler in a dotted App Router folder",
		files:  map[string]string{"app/products.csv/route.ts": "export const GET = 1;\n"},
		judged: "app/products.csv/data.ts",
		source: fingerprintRowValue,
		edit:   removing("app/products.csv/route.ts"),
	},
	{
		rule: "nexus/consistency-require-kebab-case-folder-name",
		data: "a route handler the tsconfig leaves out",
		files: map[string]string{
			"tsconfig.json":             withoutFiles("**/route.ts"),
			"app/products.csv/route.ts": "export const GET = 1;\n",
		},
		judged: "app/products.csv/data.ts",
		source: fingerprintRowValue,
		edit:   removing("app/products.csv/route.ts"),
	},
	{
		rule:   "nexus/consistency-require-separated-folder-words",
		data:   "a Go file making the folder a package",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "formatoptions/options.go": "package options\n"},
		judged: "formatoptions/Options.ts",
		source: fingerprintRowValue,
		edit:   removing("formatoptions/options.go"),
	},
	{
		rule:   "nexus/consistency-require-separated-folder-words",
		data:   "the go.mod whose module holds the package",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "formatoptions/options.go": "package options\n"},
		judged: "formatoptions/Options.ts",
		source: fingerprintRowValue,
		edit:   removing("go.mod"),
	},
	{
		rule:   "nexus/consistency-require-separated-folder-words",
		data:   "an ignore directive in the go.mod",
		files:  map[string]string{"go.mod": fingerprintRowGoModule, "formatoptions/options.go": "package options\n"},
		judged: "formatoptions/Options.ts",
		source: fingerprintRowValue,
		edit:   writing("go.mod", fingerprintRowGoModule+"\nignore ./formatoptions\n"),
	},
	{
		rule:   "nexus/import-require-path-alias",
		data:   "a module declared by the name of an alias",
		files:  map[string]string{"libraries/nexus/source/Thing.ts": "export const Thing = 1;\n"},
		judged: "application/screens/Screen.ts",
		source: "import { Thing } from '../../libraries/nexus/source/Thing';\nexport const Screen = Thing;\n",
		option: `{"repositoryRoot": ".", "aliasesFromTsconfigPaths": true}`,
		edit: writing("application/names.d.ts",
			"declare module '@nexus/source/Thing' {\n    export const Thing: 1;\n}\n"),
	},
	{
		// The rule measures paths from its repositoryRoot: a root above the project measures them through folders the
		// findings key never names, so renaming one moves the verdict.
		rule:   "nexus/import-require-path-alias",
		data:   "the folders between the repository root and the project",
		folder: "other/project",
		files:  map[string]string{"library/Thing.ts": "export const Thing = 1;\n"},
		judged: "application/screens/Screen.ts",
		source: "import { Thing } from '../../library/Thing';\nexport const Screen = Thing;\n",
		option: `{"repositoryRoot": "../..", "aliases": [{"directory": "inner/project/library", "alias": "@library"}]}`,
		edit:   renamingAbove("inner"),
	},
	{
		// A file with no alias import may reach raw JSON's home by a deep path, and only where there is one.
		rule:   "nexus/import-require-path-alias",
		data:   "raw JSON's home, once it's there",
		judged: "libraries/nexus/source/system/runtime/Early.ts",
		source: fingerprintRowReachesNativeJson,
		option: `{"repositoryRoot": ".", "aliasesFromTsconfigPaths": true}`,
		edit:   writing(fingerprintRowNativeJson, fingerprintRowExportsNativeJson),
	},
	{
		rule:   "nexus/import-require-path-alias",
		data:   "raw JSON's home, once it's gone",
		files:  map[string]string{fingerprintRowNativeJson: fingerprintRowExportsNativeJson},
		judged: "libraries/nexus/source/system/runtime/Early.ts",
		source: fingerprintRowReachesNativeJson,
		option: `{"repositoryRoot": ".", "aliasesFromTsconfigPaths": true}`,
		edit:   removing(fingerprintRowNativeJson),
	},
	{
		// The alias import beside it is proof of the loader only where it reaches a file through the alias.
		rule:   "nexus/import-require-path-alias",
		data:   "the file an alias import beside the home's reaches",
		files:  map[string]string{fingerprintRowNativeJson: fingerprintRowExportsNativeJson},
		judged: "libraries/nexus/source/system/runtime/Early.ts",
		source: "import '@nexus/source/time/Clock';\n" + fingerprintRowReachesNativeJson,
		option: `{"repositoryRoot": ".", "aliasesFromTsconfigPaths": true}`,
		edit:   writing("libraries/nexus/source/time/Clock.ts", "export const Clock = 1;\n"),
	},
}
