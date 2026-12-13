package nexus

import (
	"maps"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// literalGraphQlSubject is the file each case judges, a module of the product.
const literalGraphQlSubject = "source/posts/PostQueries.ts"

// literalGraphQlModuleFile is where the fixture's `paths` map `@nexus/source/protocols/graphql/GraphQlClient`.
const literalGraphQlModuleFile = "libraries/nexus/source/protocols/graphql/GraphQlClient.ts"

// literalGraphQlTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const literalGraphQlTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// literalGraphQlUnmappedTsconfig is a project whose `paths` don't map nexus, so a file reaches the module by a
// relative path alone.
const literalGraphQlUnmappedTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": []
	},
	"include": ["**/*.ts"]
}`

// literalGraphQlModuleFixture stands in for nexus's GraphQlClient module: a gql taken both as a call, the typed form,
// and as a tag, the older form, beside another export.
const literalGraphQlModuleFixture = `
export function gql(text: string | TemplateStringsArray, ...values: unknown[]): string {
    return typeof text === 'string' ? text : text.join(String(values.length));
}
export function graphQlField(data: Record<string, unknown>, field: string): unknown {
    return data[field];
}
`

// literalGraphQlReexportingModuleFixture stands in for a GraphQlClient that re-exports gql from a file beside it,
// literalGraphQlTagFile, whose fixture is literalGraphQlModuleFixture.
const (
	literalGraphQlReexportingModuleFixture = "export { gql } from './GraphQlTag';\n"
	literalGraphQlTagFile                  = "libraries/nexus/source/protocols/graphql/GraphQlTag.ts"
)

// literalGraphQlWorld is a module of the product that exports a gql of its own, as Structure's generated one is.
const literalGraphQlWorld = `
export function gql(text: string | TemplateStringsArray, ...values: unknown[]): string {
    return typeof text === 'string' ? text : text.join(String(values.length));
}
`

// literalGraphQlRelay is a module of the product that re-exports nexus's gql.
const literalGraphQlRelay = "export { gql } from '@nexus/source/protocols/graphql/GraphQlClient';\n"

// literalGraphQlImport is the import every case that calls nexus's gql opens with.
const literalGraphQlImport = "import { gql } from '@nexus/source/protocols/graphql/GraphQlClient';\n"

// literalGraphQlFiles is the fixture's program with source as the subject at subject.
func literalGraphQlFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json":          literalGraphQlTsconfig,
		literalGraphQlModuleFile: literalGraphQlModuleFixture,
		"source/world/World.ts":  literalGraphQlWorld,
		"source/world/Relay.ts":  literalGraphQlRelay,
		subject:                  source,
	}
}

// literalGraphQlMessage is the rule's whole message, as a reader sees it.
const literalGraphQlMessage = "`gql` from '@nexus/source/protocols/graphql/GraphQlClient' types its query from the " +
	"text, parsing it in TypeScript's types against the schema, so the text is written whole: a string, a " +
	"template with no `${}` in it, or a value whose type is one string literal, as a `const` bound to a string. " +
	"Text built by interpolation or concatenation, or held as a `string`, a union of strings or a template type, " +
	"is not one text to the checker, and the query typed from it is typed from nothing. A fragment goes in as a " +
	"typed value instead. There is no fix, since what the text would be is known only when the code runs."

// literalGraphQlPair is one form the rule judges, as a pair: firing, a source the rule reports, with the text of each
// span it reports, in order, and silent, the same program with the one change that makes it quiet. subject is the
// judged file, literalGraphQlSubject when empty, and files the fixture's program's files each source runs in with
// other text, by name.
type literalGraphQlPair struct {
	name     string
	subject  string
	files    map[string]string
	firing   string
	reported []string
	silent   string
}

// literalGraphQlPairs are each form of text handed to gql, each way a file reaches gql, and each program and file the
// rule judges or declines, every one a firing source beside its silent twin.
func literalGraphQlPairs() []literalGraphQlPair {
	// field is text known only when the code runs: a template that substitutes a constant is folded to one string
	// literal type by the checker, which the parser reads.
	field := "declare const field: string;\n"
	literal := literalGraphQlImport + "export const query = gql('query Post { post { id } }');\n"
	oneLiteralParameter := literalGraphQlImport +
		"export function query(document: 'query Post { post { id } }'): string {\n    return gql(document);\n}\n"
	built := literalGraphQlImport + field + "export const query = gql(`query Post { post { ${field} } }`);\n"
	return []literalGraphQlPair{
		{name: "a call with a template with a substitution, against a string literal",
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent:   literal},
		{name: "a call with a template with a substitution, against one with none",
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent:   literalGraphQlImport + "export const query = gql(`query Post { post { id } }`);\n"},
		{name: "a call with a concatenation",
			firing: literalGraphQlImport + field +
				"export const query = gql('query Post { post { ' + field + ' } }');\n",
			reported: []string{"'query Post { post { ' + field + ' } }'"},
			silent:   literal},
		{name: "a variable typed string, against a const typed as its one literal",
			firing: literalGraphQlImport + "let document = 'query Post { post { id } }';\n" +
				"document = 'query Post { post { title } }';\nexport const query = gql(document);\n",
			reported: []string{"document"},
			silent: literalGraphQlImport + "const document = 'query Post { post { id } }';\n" +
				"export const query = gql(document);\n"},
		{name: "a parameter typed string, against one typed one literal",
			firing: literalGraphQlImport +
				"export function query(document: string): string {\n    return gql(document);\n}\n",
			reported: []string{"document"},
			silent:   oneLiteralParameter},
		{name: "a parameter typed a union of literals, against one typed one literal",
			firing: literalGraphQlImport + "export function query(\n" +
				"    document: 'query Post { post { id } }' | 'query Post { post { title } }',\n" +
				"): string {\n    return gql(document);\n}\n",
			reported: []string{"document"},
			silent:   oneLiteralParameter},
		{name: "a parameter typed a template literal type, against one typed one literal",
			firing: literalGraphQlImport +
				"export function query(document: `query Post { post { ${string} } }`): string {\n" +
				"    return gql(document);\n}\n",
			reported: []string{"document"},
			silent:   oneLiteralParameter},
		{name: "a template with a substitution typed string, against one substituting a constant",
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: literalGraphQlImport + "const field = 'id';\n" +
				"export const query = gql(`query Post { post { ${field} } }`);\n"},
		{name: "a template asserted as const, typed a template literal type, against one substituting a constant",
			firing: literalGraphQlImport + field +
				"export const query = gql(`query Post { post { ${field} } }` as const);\n",
			reported: []string{"`query Post { post { ${field} } }` as const"},
			silent: literalGraphQlImport + "const field = 'id';\n" +
				"export const query = gql(`query Post { post { ${field} } }` as const);\n"},
		{name: "a call's result typed string, against a call typed one literal",
			firing: literalGraphQlImport +
				"function document(): string {\n    return 'query Post { post { id } }';\n}\n" +
				"export const query = gql(document());\n",
			reported: []string{"document()"},
			silent: literalGraphQlImport +
				"function document(): 'query Post { post { id } }' {\n    return 'query Post { post { id } }';\n}\n" +
				"export const query = gql(document());\n"},
		{name: "a call with a spread",
			firing:   literalGraphQlImport + "const parts = ['query { id }'];\nexport const query = gql(...parts);\n",
			reported: []string{"...parts"},
			silent:   literal},
		{name: "a call with a parenthesized literal",
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent:   literalGraphQlImport + "export const query = gql(('query Post { post { id } }'));\n"},
		{name: "a call with a fragment after the text, which is never read",
			firing: literalGraphQlImport + field +
				"export const query = gql(`query Post { post { ${field} } }`, field + 'Fragment');\n",
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: literalGraphQlImport + field +
				"export const query = gql('query Post { post { ...PostFields } }', field + 'Fragment');\n"},
		{name: "a call with no argument",
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: literalGraphQlImport +
				"// @ts-expect-error: gql takes its text.\nexport const query = gql();\n"},
		{name: "a tagged template with substitutions, reported at the first",
			firing: literalGraphQlImport + field + "const fragment = 'fragment PostFields on Post { id }';\n" +
				"export const query = gql`${fragment} query Post { post { ${field} } }`;\n",
			reported: []string{"fragment"},
			silent:   literalGraphQlImport + "export const query = gql`query Post { post { id } }`;\n"},
		{name: "an aliased import",
			firing: "import { gql as graphQl } from '@nexus/source/protocols/graphql/GraphQlClient';\n" + field +
				"export const query = graphQl(`query Post { post { ${field} } }`);\n",
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: "import { gql as graphQl } from '@nexus/source/protocols/graphql/GraphQlClient';\n" +
				"export const query = graphQl('query Post { post { id } }');\n"},
		{name: "a namespace import",
			firing: "import * as GraphQl from '@nexus/source/protocols/graphql/GraphQlClient';\n" + field +
				"export const query = GraphQl.gql(`query Post { post { ${field} } }`);\n" +
				"export const tagged = (GraphQl).gql`query Post { post { ${field} } }`;\n",
			reported: []string{"`query Post { post { ${field} } }`", "field"},
			silent: "import * as GraphQl from '@nexus/source/protocols/graphql/GraphQlClient';\n" + field +
				"export const query = GraphQl.graphQlField({ post: field }, field);\n"},
		{name: "a parenthesized callee",
			firing: literalGraphQlImport + field +
				"export const query = (gql)(`query Post { post { ${field} } }`);\n",
			reported: []string{"`query Post { post { ${field} } }`"},
			silent:   literalGraphQlImport + "export const query = (gql)('query Post { post { id } }');\n"},
		{name: "a relay that re-exports nexus's gql",
			firing: "import { gql } from '../world/Relay';\n" + field +
				"export const query = gql(`query Post { post { ${field} } }`);\n",
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: "import { gql } from '../world/World';\n" + field +
				"export const query = gql(`query Post { post { ${field} } }`);\n"},
		{name: "a module that re-exports its gql from a file beside it",
			files: map[string]string{
				literalGraphQlModuleFile: literalGraphQlReexportingModuleFixture,
				literalGraphQlTagFile:    literalGraphQlModuleFixture,
			},
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: "import { gql } from '@nexus/source/protocols/graphql/GraphQlTag';\n" + field +
				"export const query = gql(`query Post { post { ${field} } }`);\n"},
		{name: "a local gql with no import",
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: field + "function gql(text: string): string {\n    return text;\n}\n" +
				"export const query = gql(`query Post { post { ${field} } }`);\n"},
		{name: "a parameter named gql shadowing the import",
			firing: literalGraphQlImport + field + "export function query(): string {\n" +
				"    return gql(`query Post { post { ${field} } }`);\n}\n",
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: literalGraphQlImport + field + "export function query(gql: (text: string) => string): string {\n" +
				"    return gql(`query Post { post { ${field} } }`);\n}\n"},
		{name: "another export of the module imported as gql",
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: "import { graphQlField as gql } from '@nexus/source/protocols/graphql/GraphQlClient';\n" + field +
				"export const query = gql({ post: field }, `${field}`);\n"},
		{name: "a gql read off a namespace of another module",
			firing: "import * as GraphQl from '@nexus/source/protocols/graphql/GraphQlClient';\n" + field +
				"export const query = GraphQl.gql(`query Post { post { ${field} } }`);\n",
			reported: []string{"`query Post { post { ${field} } }`"},
			silent: "import * as World from '../world/World';\n" + field +
				"export const query = World.gql(`query Post { post { ${field} } }`);\n"},
		{name: "a test",
			subject:  "source/posts/PostQueries.test.ts",
			firing:   built,
			reported: []string{"`query Post { post { ${field} } }`"},
			silent:   literal},
		{name: "nexus's own source, reaching the module by a relative path",
			subject: "libraries/nexus/source/protocols/graphql/GraphQlQueries.ts",
			firing: "import { gql } from './GraphQlClient';\n" + field +
				"export const query = gql(`query Post { post { ${field} } }`);\n",
			reported: []string{"`query Post { post { ${field} } }`"},
			silent:   "import { gql } from './GraphQlClient';\nexport const query = gql('query Post { post { id } }');\n"},
	}
}

// TestCorrectnessRequireLiteralGraphqlJudgesEachForm runs each pair: the firing source is the positive baseline,
// reported over each span with the whole message and no fix, and its silent twin, one change away, is never reported.
func TestCorrectnessRequireLiteralGraphqlJudgesEachForm(test *testing.T) {
	test.Parallel()
	for _, pair := range literalGraphQlPairs() {
		test.Run(pair.name, func(test *testing.T) {
			test.Parallel()
			subject := pair.subject
			if subject == "" {
				subject = literalGraphQlSubject
			}
			files := literalGraphQlFiles(subject, pair.firing)
			maps.Copy(files, pair.files)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireLiteralGraphql, files, subject)
			wantIds := make([]string, len(pair.reported))
			for index := range wantIds {
				wantIds[index] = "nonLiteralText"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
			for index, diagnostic := range result.Diagnostics {
				reported := pair.firing[diagnostic.Range.Pos():diagnostic.Range.End()]
				if reported != pair.reported[index] {
					test.Fatalf("finding %d spans %q, want %q", index, reported, pair.reported[index])
				}
				if diagnostic.Message.Description != literalGraphQlMessage {
					test.Fatalf("the message reads:\n%s\nwant:\n%s",
						diagnostic.Message.Description, literalGraphQlMessage)
				}
				if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
					test.Fatalf("finding %d carries a fix or a suggestion", index)
				}
			}

			files[subject] = pair.silent
			silentResult := rule_testing.RunTypedFiles(test, CorrectnessRequireLiteralGraphql, files, subject)
			rule_testing.ExpectClean(test, silentResult)
		})
	}
}

// TestCorrectnessRequireLiteralGraphqlJudgesOnlyTheMappedModule: a program whose `paths` don't map the module, or map
// it somewhere other than the copy of nexus a file reaches by a relative path, has no gql of its nexus to judge, so a
// file calling that copy's gql with built text is silent where the same file in the mapped program fires.
func TestCorrectnessRequireLiteralGraphqlJudgesOnlyTheMappedModule(test *testing.T) {
	test.Parallel()
	source := "import { gql } from '../../libraries/nexus/source/protocols/graphql/GraphQlClient';\n" +
		"declare const field: string;\nexport const query = gql(`query Post { post { ${field} } }`);\n"
	elsewhereTsconfig := `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./vendor/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`
	baseline := literalGraphQlFiles(literalGraphQlSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireLiteralGraphql, baseline, literalGraphQlSubject)
	rule_testing.ExpectFindings(test, result, "nonLiteralText")

	cases := []struct {
		name     string
		tsconfig string
	}{
		{"no paths at all", literalGraphQlUnmappedTsconfig},
		{"paths that map nexus elsewhere", elsewhereTsconfig},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := literalGraphQlFiles(literalGraphQlSubject, source)
			files["tsconfig.json"] = programCase.tsconfig
			// The relay reaches nexus by its alias, which these programs don't resolve.
			delete(files, "source/world/Relay.ts")
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireLiteralGraphql, files, literalGraphQlSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}
