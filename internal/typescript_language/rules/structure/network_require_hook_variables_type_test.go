package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// documentVariablesSubject is the hook file each typed case judges.
const documentVariablesSubject = "source/api/PostsRequest.ts"

// documentVariablesModuleFile is where the fixture's `paths` map `@nexus/source/protocols/graphql/GraphQlDocument`.
const documentVariablesModuleFile = "libraries/nexus/source/protocols/graphql/GraphQlDocument.ts"

// documentVariablesTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const documentVariablesTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// documentVariablesUnmappedTsconfig is the same project with no `paths`, so nexus's file is in the program but no
// alias maps its module.
const documentVariablesUnmappedTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"moduleDetection": "force",
		"types": []
	},
	"include": ["**/*.ts"]
}`

// documentVariablesModule stands in for nexus's GraphQlDocument: a typed document, the variables it takes, and the
// result it answers, a second type from the same module that isn't the variables.
const documentVariablesModule = `
export interface GraphQlDocumentInterface<Result, Variables> {
    readonly result?: Result;
    readonly variables?: Variables;
}
export type GraphQlDocumentResultType<Document> =
    Document extends GraphQlDocumentInterface<infer Result, never> ? Result : never;
export type GraphQlDocumentVariablesType<Document> =
    Document extends GraphQlDocumentInterface<unknown, infer Variables> ? Variables : never;
`

// documentVariablesNetworkService is the NetworkService the hooks call.
const documentVariablesNetworkService = `
export declare const networkService: {
    useGraphQlQuery(document: unknown, variables?: unknown, options?: unknown): unknown;
    useGraphQlMutation(document: unknown, options?: unknown): unknown;
};
`

// documentVariablesHeader opens each hook file: the NetworkService and the documents its hooks send.
const documentVariablesHeader = "import { networkService } from './NetworkService';\n" +
	"import type { GraphQlDocumentInterface } from '@nexus/source/protocols/graphql/GraphQlDocument';\n" +
	"declare const PostsDocument: GraphQlDocumentInterface<{ posts: string[] }, { path: string }>;\n" +
	"declare const SavePostDocument: GraphQlDocumentInterface<{ saved: boolean }, { input: string }>;\n"

// documentVariablesImport is the import of nexus's variables type by its own name.
const documentVariablesImport = "import type { GraphQlDocumentVariablesType } from " +
	"'@nexus/source/protocols/graphql/GraphQlDocument';\n"

// postsRequestWith is a query hook whose variables parameter is typed variablesType.
func postsRequestWith(variablesType string) string {
	return "export function usePostsRequest(variables: " + variablesType + ") {\n" +
		"    return networkService.useGraphQlQuery(PostsDocument, variables);\n}\n"
}

// documentVariablesFiles is the fixture's program under tsconfig, with source as the hook file and any other files a
// case adds.
func documentVariablesFiles(tsconfig string, source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":                tsconfig,
		documentVariablesModuleFile:    documentVariablesModule,
		"source/api/NetworkService.ts": documentVariablesNetworkService,
	}
	for name, contents := range others {
		files[name] = contents
	}
	files[documentVariablesSubject] = documentVariablesHeader + source
	return files
}

// hookVariablesDeclarations follow documentVariablesHeader in each hook file of the first two tests: nexus's variables
// type, the document their hooks send, the options type, and a domain type that isn't variables.
const hookVariablesDeclarations = documentVariablesImport +
	"declare const Document:\n" +
	"    GraphQlDocumentInterface<unknown, { identifier: string; slug: string; input: string }>;\n" +
	"type InferUseGraphQlQueryOptions<T> = { enabled?: boolean; document?: T };\n" +
	"type UserProfileType = { displayName: string };\n"

// runHookVariables runs the rule on a hook file holding sourceText after the declarations every case shares, in a
// program whose `paths` map nexus.
func runHookVariables(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	files := documentVariablesFiles(documentVariablesTsconfig, hookVariablesDeclarations+sourceText, nil)
	return rule_testing.RunTypedFiles(test, NetworkRequireHookVariablesType, files, documentVariablesSubject)
}

func TestNetworkRequireHookVariablesTypeFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"a variables parameter typed inline",
			"export function useUserRequest(variables: { identifier: string }) {\n" +
				"    return networkService.useGraphQlQuery(Document, variables);\n}\n",
			[]string{"inlineVariablesType"},
		},
		{
			"a variables parameter typed with an unrelated named type",
			"export function useUserRequest(variables: UserProfileType) {\n" +
				"    return networkService.useGraphQlQuery(Document, variables);\n}\n",
			[]string{"inlineVariablesType"},
		},
		{
			"a parameter named input typed inline",
			"export function useSaveRequest(input: { input: string }) {\n" +
				"    return networkService.useGraphQlMutation(Document, input);\n}\n",
			[]string{"inlineVariablesType"},
		},
		// The second arm, and the case people actually write: a parameter named for the thing it
		// fetches rather than for being variables, whose inline type gives it away.
		{
			"a differently named parameter whose inline type holds identifier",
			"export function useUserRequest(user: { identifier: string }) {\n" +
				"    return networkService.useGraphQlQuery(Document, user);\n}\n",
			[]string{"inlineVariablesType"},
		},
		{
			"a differently named parameter whose inline type holds pagination",
			"export function useUserRequest(page: { pagination: string }) {\n" +
				"    return networkService.useGraphQlQuery(Document, page);\n}\n",
			[]string{"inlineVariablesType"},
		},
		{
			"the rebuild, property for property",
			"export function useUserRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, { identifier: variables.identifier, slug: variables.slug });\n}\n",
			[]string{"unnecessaryVariablesDestructuring"},
		},
		{
			"a single-property rebuild",
			"export function useUserRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, { identifier: variables.identifier });\n}\n",
			[]string{"unnecessaryVariablesDestructuring"},
		},
		// Both defects at once, which is the shape that actually appears: someone writes the type
		// by hand and rebuilds the object in the same breath.
		{
			"an inline type and a rebuild together",
			"export function useUserRequest(variables: { identifier: string }) {\n" +
				"    return networkService.useGraphQlQuery(Document, { identifier: variables.identifier });\n}\n",
			[]string{"inlineVariablesType", "unnecessaryVariablesDestructuring"},
		},
		{
			"a suspense query is judged like a query",
			"export function useUserRequest(variables: { identifier: string }) {\n" +
				"    return networkService.useSuspenseGraphQlQuery(Document, variables);\n}\n",
			[]string{"inlineVariablesType"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runHookVariables(test, testCase.sourceText), testCase.wantIds...)
		})
	}
}

func TestNetworkRequireHookVariablesTypeStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// The shape the rule asks for, in both directions.
		{
			"a query's document variables type passed through",
			"export function useUserRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, variables);\n}\n",
		},
		{
			"a mutation's document variables type passed through",
			"export function useSaveRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlMutation(Document, variables);\n}\n",
		},
		// The options parameter belongs to another rule. Judging it here would report the generated
		// options type as a wrong variables type, so this fails if the exemption is dropped.
		{
			"an options parameter is not judged as variables",
			"export function useUserRequest(options?: InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, options);\n}\n",
		},
		// The options exemption's own boundary, and it needs an inline type to reach. A parameter
		// named options carrying a named type is silent whether or not the exemption exists, since
		// the fallback arm only judges inline types, so the case above measures nothing about it.
		// Found by dropping the exemption and watching the suite stay green.
		//
		// An inline options type holding `id` is what a hand-written option shape actually looks
		// like, and it is exactly what the second arm would flag as a variables object.
		{
			"an options parameter typed inline is still not judged as variables",
			"export function useUserRequest(options?: { id?: string; enabled?: boolean }) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, options);\n}\n",
		},
		{
			"a parameter named queryOptions typed inline is exempt too",
			"export function useUserRequest(queryOptions?: { pagination?: string }) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, queryOptions);\n}\n",
		},
		// The second arm's boundary. Same shape as a firing case, differing only in whether the
		// inline type carries a telltale property, so this fails if the property list is widened
		// to "any inline type".
		{
			"a differently named parameter whose inline type has no GraphQL property",
			"export function useUserRequest(user: { displayName: string }) {\n" +
				"    return networkService.useGraphQlQuery(Document, user);\n}\n",
		},
		{
			"a differently named parameter with an unrelated named type",
			"export function useUserRequest(user: UserProfileType) {\n" +
				"    return networkService.useGraphQlQuery(Document, user);\n}\n",
		},
		{
			"an unannotated variables parameter",
			"export function useUserRequest(variables) {\n" +
				"    return networkService.useGraphQlQuery(Document, variables);\n}\n",
		},
		// A rename is not a rebuild. Collapsing this to the parameter would change what is sent, so
		// the rule must leave it alone.
		{
			"a renaming object literal is not a rebuild",
			"export function useUserRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, { identifier: variables.slug });\n}\n",
		},
		// A spread plus an addition is the parameter plus something, not a copy of it.
		// A bare spread is a pass-through written the long way, not a property-by-property rebuild,
		// and the rule must not claim it rebuilds anything. Found by making a spread count as a
		// rebuild property and watching the suite stay green: every other spread fixture here adds
		// something, so nothing measured the spread-only shape.
		{
			"a bare spread of the variables parameter is not a rebuild",
			"export function useUserRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, { ...variables });\n}\n",
		},
		{
			"a spread with an addition is not a rebuild",
			"export function useUserRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, { ...variables, slug: 'x' });\n}\n",
		},
		{
			"a literal that reads off something other than the variables parameter",
			"declare const other: { identifier: string };\n" +
				"export function useUserRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, { identifier: other.identifier });\n}\n",
		},
		// The rebuild check is queries only, because a mutation's second argument is not variables.
		{
			"a mutation is not checked for a rebuild",
			"export function useSaveRequest(variables: GraphQlDocumentVariablesType<typeof Document>) {\n" +
				"    return networkService.useGraphQlMutation(Document, { input: variables.input });\n}\n",
		},
		{
			"graphQlRequest imposes nothing",
			"export function useUserRequest(variables: { identifier: string }) {\n" +
				"    return networkService.graphQlRequest(Document, variables);\n}\n",
		},
		{
			"a hook that never calls NetworkService",
			"export function useUserRequest(variables: { identifier: string }) {\n    return variables;\n}\n",
		},
		{
			"a file with no hooks",
			"export const value = 1;\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runHookVariables(test, testCase.sourceText))
		})
	}
}

// TestNetworkRequireHookVariablesTypeReadsNexusDocumentVariables holds the typed document's own variables type,
// nexus's GraphQlDocumentVariablesType, known by symbol. Each case that fires sits after a silent one written the
// same way but for the one thing that makes it fire, so a case that fires for some other reason shows.
func TestNetworkRequireHookVariablesTypeReadsNexusDocumentVariables(test *testing.T) {
	test.Parallel()

	lookAlikeFile := map[string]string{
		"source/api/GraphQlLookAlike.ts": "export type GraphQlDocumentVariablesType<Document> = { path: string };\n",
	}
	reExportingFile := map[string]string{
		"source/api/GraphQl.ts": "export type { GraphQlDocumentVariablesType } from " +
			"'@nexus/source/protocols/graphql/GraphQlDocument';\n",
	}
	cases := []struct {
		name     string
		tsconfig string
		source   string
		others   map[string]string
		wantIds  []string
	}{
		// The form Structure's hooks write, for a query and for a mutation.
		{
			"a query's variables typed by nexus's GraphQlDocumentVariablesType", documentVariablesTsconfig,
			documentVariablesImport + postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			nil, nil,
		},
		{
			"a mutation's variables typed by nexus's GraphQlDocumentVariablesType", documentVariablesTsconfig,
			documentVariablesImport +
				"export function useSavePostRequest(\n" +
				"    variables: GraphQlDocumentVariablesType<typeof SavePostDocument>,\n) {\n" +
				"    return networkService.useGraphQlMutation(SavePostDocument, variables);\n}\n",
			nil, nil,
		},
		// Any type argument is accepted: the rule asks for the document's own variables type, not for which document.
		{
			"nexus's GraphQlDocumentVariablesType with any type argument", documentVariablesTsconfig,
			documentVariablesImport + postsRequestWith("GraphQlDocumentVariablesType<typeof SavePostDocument>"),
			nil, nil,
		},
		// Known by symbol, so the name it is imported under doesn't matter, nor a file that passes it on.
		{
			"nexus's GraphQlDocumentVariablesType imported under another name", documentVariablesTsconfig,
			"import type { GraphQlDocumentVariablesType as VariablesOf } from " +
				"'@nexus/source/protocols/graphql/GraphQlDocument';\n" +
				postsRequestWith("VariablesOf<typeof PostsDocument>"),
			nil, nil,
		},
		{
			"nexus's GraphQlDocumentVariablesType re-exported by a project file", documentVariablesTsconfig,
			"import type { GraphQlDocumentVariablesType } from './GraphQl';\n" +
				postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			reExportingFile, nil,
		},
		// A type of the same name declared anywhere but nexus's module is a look-alike, in the hook's file or
		// another.
		{
			"a GraphQlDocumentVariablesType declared in the hook's file", documentVariablesTsconfig,
			"type GraphQlDocumentVariablesType<Document> = { path: string };\n" +
				postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			nil, []string{"inlineVariablesType"},
		},
		{
			"nexus's GraphQlDocumentVariablesType, beside a look-alike file", documentVariablesTsconfig,
			documentVariablesImport + postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			lookAlikeFile, nil,
		},
		{
			"a GraphQlDocumentVariablesType imported from a look-alike file", documentVariablesTsconfig,
			"import type { GraphQlDocumentVariablesType } from './GraphQlLookAlike';\n" +
				postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			lookAlikeFile, []string{"inlineVariablesType"},
		},
		// The name is part of the match: another type from nexus's module is not the variables.
		{
			"nexus's GraphQlDocumentVariablesType, before another of the module's types", documentVariablesTsconfig,
			documentVariablesImport + postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			nil, nil,
		},
		{
			"another type from nexus's module", documentVariablesTsconfig,
			"import type { GraphQlDocumentResultType } from '@nexus/source/protocols/graphql/GraphQlDocument';\n" +
				postsRequestWith("GraphQlDocumentResultType<typeof PostsDocument>"),
			nil, []string{"inlineVariablesType"},
		},
		// A local alias of nexus's type is a type of the hook's own, named for neither convention.
		{
			"a local alias of nexus's GraphQlDocumentVariablesType", documentVariablesTsconfig,
			documentVariablesImport +
				"type PostsVariables = GraphQlDocumentVariablesType<typeof PostsDocument>;\n" +
				postsRequestWith("PostsVariables"),
			nil, []string{"inlineVariablesType"},
		},
		// The module is the one the program's `paths` map its name to. Without them the same file, reached by a
		// relative path, is not nexus's module to the rule.
		{
			"nexus's module reached by a relative path in a program that maps it", documentVariablesTsconfig,
			"import type { GraphQlDocumentVariablesType } from " +
				"'../../libraries/nexus/source/protocols/graphql/GraphQlDocument';\n" +
				postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			nil, nil,
		},
		{
			"nexus's file in a program whose paths don't map it", documentVariablesUnmappedTsconfig,
			"import type { GraphQlDocumentVariablesType } from " +
				"'../../libraries/nexus/source/protocols/graphql/GraphQlDocument';\n" +
				postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			nil, []string{"inlineVariablesType"},
		},
		// Codegen's names are a second statement of the document's variables, declared beside the hook or generated
		// into a file of their own, and fire like any other named type.
		{
			"a query's variables typed by nexus's type, before codegen's query name", documentVariablesTsconfig,
			documentVariablesImport + postsRequestWith("GraphQlDocumentVariablesType<typeof PostsDocument>"),
			nil, nil,
		},
		{
			"codegen's query variables name", documentVariablesTsconfig,
			"type PostsQueryVariablesType = { path: string };\n" + postsRequestWith("PostsQueryVariablesType"),
			nil, []string{"inlineVariablesType"},
		},
		{
			"codegen's query variables name imported from a generated file", documentVariablesTsconfig,
			"import type { PostsQueryVariablesType } from './GraphQlOperations.generated';\n" +
				postsRequestWith("PostsQueryVariablesType"),
			map[string]string{
				"source/api/GraphQlOperations.generated.ts": "export type PostsQueryVariablesType = { path: string };\n",
			},
			[]string{"inlineVariablesType"},
		},
		{
			"a mutation's variables typed by nexus's type, before codegen's mutation name", documentVariablesTsconfig,
			documentVariablesImport +
				"export function useSavePostRequest(\n" +
				"    variables: GraphQlDocumentVariablesType<typeof SavePostDocument>,\n) {\n" +
				"    return networkService.useGraphQlMutation(SavePostDocument, variables);\n}\n",
			nil, nil,
		},
		{
			"codegen's mutation variables name", documentVariablesTsconfig,
			"type SavePostMutationVariablesType = { input: string };\n" +
				"export function useSavePostRequest(variables: SavePostMutationVariablesType) {\n" +
				"    return networkService.useGraphQlMutation(SavePostDocument, variables);\n}\n",
			nil, []string{"inlineVariablesType"},
		},
		// A plain object type is the defect itself, nexus's type imported beside it or not.
		{
			"a plain object type beside nexus's import", documentVariablesTsconfig,
			documentVariablesImport + postsRequestWith("{ path: string }"),
			nil, []string{"inlineVariablesType"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := documentVariablesFiles(testCase.tsconfig, testCase.source, testCase.others)
			result := rule_testing.RunTypedFiles(test, NetworkRequireHookVariablesType, files, documentVariablesSubject)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}
