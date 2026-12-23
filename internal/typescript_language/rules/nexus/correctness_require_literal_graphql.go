package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// literalGraphQlClientModule is the module nexus's older gql tag lives in, as every file imports it, and
// literalGraphQlClientFunction the name it exports the tag as.
const (
	literalGraphQlClientModule   = "@nexus/source/protocols/graphql/GraphQlClient"
	literalGraphQlClientFunction = "gql"
)

// literalGraphQlDocumentModule is the module nexus's typed gql is declared in, as every file imports it,
// literalGraphQlTagInterface the interface a project's gql is typed as, and literalGraphQlFragmentMember its member
// that types a fragment.
const (
	literalGraphQlDocumentModule = "@nexus/source/protocols/graphql/GraphQlDocument"
	literalGraphQlTagInterface   = "GraphQlTagInterface"
	literalGraphQlFragmentMember = "fragment"
)

// literalGraphQlText is the rule's one message, whose wording lives in
// `policy/messages/typescript/correctness-require-literal-graphql.json`.
var literalGraphQlText = policy.MessageOf("nexus/correctness-require-literal-graphql", "nonLiteralText")

// CorrectnessRequireLiteralGraphql reports a query handed to nexus's gql as anything but literal text. nexus's typed
// gql types its query by parsing the text in TypeScript's types, against the project's schema, so the type it answers
// is only as good as the text it can read: a string built by interpolation or concatenation, or held as a `string`,
// is a plain `string` to the checker, and a query typed from it is typed from nothing. A fragment goes in as a typed
// value instead, made by `gql.fragment` and passed beside the text, never spliced into it.
//
//	invalid: gql(`query Post { post(id: "${postId}") { id } }`);
//	invalid: gql('query Post { post { ' + fields + ' } }');
//	invalid: gql(document);                                (document: string)
//	invalid: gql.fragment(`fragment PostFields on Post { ${field} }`);
//	invalid: gql`${PostFields} query Post { post { ...PostFields } }`;      (the older tag)
//	valid:   gql('query Post { post { id } }');
//	valid:   gql(`query Post { post { ...PostFields } }`, [postFields]);
//	valid:   gql.fragment('fragment PostFields on Post { id }');
//	valid:   gql(PostQuery);                               (const PostQuery = 'query Post { post { id } }')
//
// # Which gql
//
// Two, each judged in a program whose `paths` map its module:
//
//   - The typed gql. nexus exports no one gql: a project binds its own to its schema,
//     `export const gql = graphQlFor(Schema)`, typed as GraphQlTagInterface from
//     `@nexus/source/protocols/graphql/GraphQlDocument`. A callee is that gql when its type, as the checker reads it,
//     is that interface, declared in the file the program's `paths` map the module to, and a call of its `fragment`
//     member is judged too. Its name is never read, so the project's own gql, an import of it from another file
//     under any name, and a `const` it is handed on to are all judged, and a function named gql of another type is
//     not.
//   - The older tag, `gql` from `@nexus/source/protocols/graphql/GraphQlClient`, a function taking a call or a tagged
//     template. It is known by the symbol the checker resolves the callee to, through any import alias,
//     `import { gql as graphQl }`, or a namespace import, `GraphQl.gql(...)`: a symbol named gql declared in the
//     file the program's `paths` map the module to, the module's own gql or one it re-exports as gql, met anywhere
//     along the callee's chain of aliases. A function of the program's own named gql, a parameter of that name, or
//     Structure's generated gql resolves elsewhere and is never judged. A callee is asked of the checker for this
//     tag only when its name is one the file's imports bind: a named import of gql, under any local name, or a
//     namespace import.
//
// # What it reports
//
// A call of either gql whose first argument, through parentheses, is neither written as literal text, a string
// literal or a template literal with no substitution, nor typed as it. An expression whose type, as the checker
// reads it, is one string literal type is the text the parser reads, so it passes: a `const` bound to a string, a
// call declared to answer one literal, or a template whose substitutions are all constants, which the checker folds
// into one string. Anything else is reported at the argument: a template with a substitution typed `string`, a
// concatenation, a spread, or a name or a call whose type is `string`, a union of string literals, or a template
// literal type, none of which tells the parser one text. The arguments after it are never read, since that is where
// fragments go in as values. A call with no argument has no text to judge and is left to the compiler.
//
// A tagged template of the older tag, gql`...`, is reported at its first substitution, and one with none is literal
// text and never reported. The typed gql is a call alone, since a tagged template's strings are typed as
// TemplateStringsArray, never as their text.
//
// # No fix
//
// The text a substitution or a concatenation builds is known only when the code runs, and a fragment written as a
// typed value is a change to the query's shape, which is the author's to write.
//
// # Which programs
//
// Only one whose `paths` map either module's name, as every Structure project's map `@nexus/*`, and only a gql
// declared at the path they map it to, so a copy of nexus the program doesn't reach by its alias is never judged.
// Where a callee's type or symbol was declared is read through the checker from the modules the file imports, which
// are in its import closure, so the rule reads nothing of the program but its compiler options.
//
// # Which files
//
// Every file in a program that maps the typed gql's module, tests among them, since a test's query is typed the same
// way. In a program that maps the older tag's alone, every file that imports gql or a namespace.
var CorrectnessRequireLiteralGraphql = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-literal-graphql",

	// The typed gql is known by its callee's type, the older tag by the symbol its callee resolves to, and text that is
	// not written literal by its type.
	NeedsTypeChecker: true,

	// Whether a declaration is a module's is where the program's `paths` map its name. The declaration itself is in a
	// module the file reaches through its imports, in its import closure.
	ProgramReads: rule.ReadsCompilerOptions,
	TypeReach:    rule.TypeReachShapes,

	// A file in a program whose `paths` map neither module is declined, and so is one in a program that maps the
	// older tag's alone and imports neither gql nor a namespace.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := newLiteralGraphQlJudgment(ruleContext, ruleContext.Program)
		if judgment == nil {
			return nil
		}
		return rule.Listeners{
			ast.KindCallExpression:           judgment.checkCall,
			ast.KindTaggedTemplateExpression: judgment.checkTaggedTemplate,
		}
	},
}
