package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// literalGraphQlModule is the module nexus's gql lives in, as every file imports it.
const literalGraphQlModule = "@nexus/source/protocols/graphql/GraphQlClient"

// literalGraphQlFunction is the name the module exports gql as.
const literalGraphQlFunction = "gql"

// literalGraphQlText is the rule's one message, whose wording lives in
// `policy/messages/correctness-require-literal-graphql.json`.
var literalGraphQlText = policy.MessageOf("nexus/correctness-require-literal-graphql", "nonLiteralText")

// CorrectnessRequireLiteralGraphql reports a query handed to nexus's gql as anything but literal text. nexus's gql
// types its query by parsing the text in TypeScript's types, against the project's schema, so the type it answers is
// only as good as the text it can read: a string built by interpolation or concatenation, or held as a `string`, is
// a plain `string` to the checker, and a query typed from it is typed from nothing. A fragment goes in as a typed
// value instead, never spliced into the text.
//
//	invalid: gql(`query Post { post(id: "${postId}") { id } }`);
//	invalid: gql('query Post { post { ' + fields + ' } }');
//	invalid: gql(document);                                (document: string)
//	invalid: gql`${PostFields} query Post { post { ...PostFields } }`;
//	valid:   gql('query Post { post { id } }');
//	valid:   gql(`query Post($id: ID!) { post(id: $id) { id } }`);
//	valid:   gql`query Post { post { id } }`;
//	valid:   gql(PostQuery);                               (const PostQuery = 'query Post { post { id } }')
//
// # What it reports
//
// A call of gql whose first argument, through parentheses, is neither written as literal text, a string literal or a
// template literal with no substitution, nor typed as it. An expression whose type, as the checker reads it, is one
// string literal type is the text the parser reads, so it passes: a `const` bound to a string, a call declared to
// answer one literal, or a template whose substitutions are all constants, which the checker folds into one string.
// Anything else is reported at the argument: a template with a substitution typed `string`, a concatenation, a
// spread, or a name or a call whose type is `string`, a union of string literals, or a template literal type, none of
// which tells the parser one text. The arguments after it are never read, since that is where a fragment goes in as a
// value. A call with no argument has no text to judge and is left to the compiler.
//
// A tagged template, gql`...`, the form the module's older tag takes, is reported at its first substitution, and one
// with none is literal text and never reported.
//
// gql is known by the symbol the checker resolves the callee to, through any import alias, `import { gql as graphQl }`,
// or a namespace import, `GraphQl.gql(...)`: a symbol named gql declared in the file the program's `paths` map the
// module to, the module's own gql or one it re-exports as gql, met anywhere along the callee's chain of aliases. A
// function of the program's own named gql, a parameter of that name, or Structure's generated gql resolves elsewhere
// and is never judged. A callee is asked of the checker only when its name is one the file's imports bind: a named
// import of gql, under any local name, or a namespace import.
//
// # No fix
//
// The text a substitution or a concatenation builds is known only when the code runs, and a fragment written as a
// typed value is a change to the query's shape, which is the author's to write.
//
// # Which programs
//
// Only one whose `paths` map the module's name, `@nexus/source/protocols/graphql/GraphQlClient`, as every Structure
// project's do, and only a gql declared at the path they map it to, so a copy of nexus the program doesn't reach by
// its alias is never judged. Whether the callee resolves there is read through the checker from the module the file
// imports, which is in its import closure, so the rule reads nothing of the program but its compiler options.
//
// # Which files
//
// Every file that imports gql or a namespace, tests among them, since a test's query is typed the same way.
var CorrectnessRequireLiteralGraphql = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-literal-graphql",

	// gql is known by the symbol its callee resolves to, and text that is not written literal by its type.
	NeedsTypeChecker: true,

	// Whether a declaration is the module's is where the program's `paths` map its name. The declaration itself is
	// in the module the file imports gql from, in its import closure.
	ProgramReads: rule.ReadsCompilerOptions,

	// A file in a program whose `paths` don't map the module, or that imports neither gql nor a namespace, is
	// declined.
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
