package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// constantCasingDeclarationSubject is the file each declaration row judges.
const constantCasingDeclarationSubject = "source/Posts.ts"

// constantCasingDeclarationFiles declare the marker as a library does, classes in another file that carry it, and
// same-named interfaces in shapes that are no marker. Every row's subject imports what it reads from them, and a
// consumer imports the subject through a namespace, so an exported camelCase constant is told PascalCase rather than
// told to drop its export.
var constantCasingDeclarationFiles = map[string]string{
	"source/Declaration.ts": "export interface DeclarationInterface {}\n",
	"source/Api.ts": "import type { DeclarationInterface } from './Declaration';\n" +
		"export class ApiFunction implements DeclarationInterface {\n" +
		"    constructor(readonly identifier: string) {}\n}\n" +
		"export class ApiReadFunction extends ApiFunction {}\n" +
		"export class ApiReadStreamFunction extends ApiReadFunction {}\n",
	// A member makes it hold something, so it is no marker.
	"source/WithMember.ts": "export interface DeclarationInterface {\n    readonly declared?: true;\n}\n",
	// An interface that extends the marker is no marker's own declaration.
	"source/Extending.ts": "import type { DeclarationInterface } from './Declaration';\n" +
		"export interface ApiDeclarationInterface extends DeclarationInterface {}\n",
	"source/Consumer.ts": "import * as Posts from './Posts';\nexport const AllPosts = Posts;\n",
}

// constantCasingDeclarationProgram is the declaration files with source as the subject.
func constantCasingDeclarationProgram(source string) map[string]string {
	program := map[string]string{constantCasingDeclarationSubject: source}
	for name, contents := range constantCasingDeclarationFiles {
		program[name] = contents
	}
	return program
}

// A class whose own `implements` list names `DeclarationInterface`, in the marker's shape, or a class up whose
// `extends` chain does, makes its instances declarations, values a module exports and others read: an exported `new`
// of it is data and PascalCase, and a file's own is a local and camelCase (#9epwj86). Every other class's instance
// keeps the instance clause, camelCase whatever its reach.
func TestConsistencyRequireConstantCasingJudgesADeclarationAsData(test *testing.T) {
	test.Parallel()

	const marker = "import type { DeclarationInterface } from './Declaration';\n"
	const imported = "import { ApiFunction, ApiReadFunction, ApiReadStreamFunction } from './Api';\n"
	cases := []struct {
		name    string
		source  string
		wantIds []string
	}{
		{"a class of this file implementing the marker, exported PascalCase",
			marker + "class Query implements DeclarationInterface {}\nexport const PostQuery = new Query();\n", nil},
		{"a class of this file implementing the marker, exported camelCase",
			marker + "class Query implements DeclarationInterface {}\nexport const postQuery = new Query();\n",
			[]string{"requirePascalCaseExported"}},
		{"a class of this file extending one that implements the marker",
			marker + "class Query implements DeclarationInterface {}\nclass PostsQuery extends Query {}\n" +
				"export const AllPostsQuery = new PostsQuery();\n", nil},
		{"an imported class implementing the marker in its own file",
			imported + "export const PingApiFunction = new ApiFunction('Ping');\n", nil},
		{"an imported subclass of it",
			imported + "export const PostApiReadFunction = new ApiReadFunction('Post');\n", nil},
		{"an imported subclass two levels down",
			imported + "export const WatchApiReadStreamFunction = new ApiReadStreamFunction('Watch');\n", nil},
		{"an imported subclass, exported camelCase",
			imported + "export const postApiReadFunction = new ApiReadFunction('Post');\n",
			[]string{"requirePascalCaseExported"}},
		{"the marker through an import alias",
			"import type { DeclarationInterface as Declared } from './Declaration';\n" +
				"class Query implements Declared {}\nexport const PostQuery = new Query();\n", nil},
		{"the marker through a namespace import",
			"import type * as Markers from './Declaration';\n" +
				"class Query implements Markers.DeclarationInterface {}\nexport const PostQuery = new Query();\n", nil},
		{"the marker among other interfaces",
			marker + "interface NamedInterface {\n    readonly name: string;\n}\n" +
				"class Query implements NamedInterface, DeclarationInterface {\n    readonly name = 'Post';\n}\n" +
				"export const PostQuery = new Query();\n", nil},
		{"a file's own declaration, PascalCase",
			imported + "const PostLocal = new ApiReadFunction('Post');\n" +
				"export const Identifier = PostLocal.identifier;\n",
			[]string{"requireCamelCaseLocal"}},
		{"a file's own declaration, camelCase",
			imported + "const postLocal = new ApiReadFunction('Post');\n" +
				"export const Identifier = postLocal.identifier;\n",
			nil},
		{"a class with no marker, exported PascalCase",
			"class NetworkService {}\nexport const NetworkServiceSingleton = new NetworkService();\n",
			[]string{"requireCamelCaseInstance"}},
		{"a class with no marker, exported camelCase",
			"class NetworkService {}\nexport const networkService = new NetworkService();\n", nil},
		{"a same-named interface with a member",
			"import type { DeclarationInterface } from './WithMember';\n" +
				"class Query implements DeclarationInterface {}\nexport const PostQuery = new Query();\n",
			[]string{"requireCamelCaseInstance"}},
		{"a same-named interface this file doesn't export",
			"interface DeclarationInterface {}\nclass Query implements DeclarationInterface {}\n" +
				"export const PostQuery = new Query();\n",
			[]string{"requireCamelCaseInstance"}},
		{"an interface extending the marker",
			"import type { ApiDeclarationInterface } from './Extending';\n" +
				"class Query implements ApiDeclarationInterface {}\nexport const PostQuery = new Query();\n",
			[]string{"requireCamelCaseInstance"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireConstantCasing,
				constantCasingDeclarationProgram(testCase.source), constantCasingDeclarationSubject)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// Without a checker no class can be told to carry the marker, so an instance keeps the instance clause, as it did
// before the marker existed.
func TestConsistencyRequireConstantCasingReadsNoDeclarationWithoutTheChecker(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, ConsistencyRequireConstantCasing, constantCasingFile,
		"export interface DeclarationInterface {}\nclass Query implements DeclarationInterface {}\n"+
			"export const PostQuery = new Query();\n")
	rule_testing.ExpectFindings(test, result, "requireCamelCaseInstance")
}
