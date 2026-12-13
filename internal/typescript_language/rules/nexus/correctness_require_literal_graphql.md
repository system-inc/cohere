# `nexus/correctness-require-literal-graphql`

|                        |                        |
| ---------------------- | ---------------------- |
| Plugin                 | cohere-native, `nexus` |
| Auto-fixable           | no                     |
| Needs type information | yes                    |
| Options                | none                   |

## What it checks

A query handed to nexus's `gql` as anything but literal text. `gql` types its query by parsing the text in
TypeScript's types, against the project's schema, so the type it answers is only as good as the text the checker can
read. A string built by interpolation or concatenation, or held as a `string`, is a plain `string` to the checker,
and a query typed from it is typed from nothing. A fragment goes in as a typed value instead, never spliced into the
text. The doc comment on `CorrectnessRequireLiteralGraphql` holds every form it reports.

| Written                                                         | Reported               |
| --------------------------------------------------------------- | ---------------------- |
| `gql('query Post { post { id } }')`                             | no                     |
| ``gql(`query Post { post { id } }`)``                           | no                     |
| ``gql`query Post { post { id } }` ``                            | no                     |
| ``gql(`query Post { post { ${field} } }`)``, `field` a `string` | the argument           |
| `gql('query Post { post { ' + field + ' } }')`                  | the argument           |
| `gql(PostQuery)`, its type one string literal                   | no                     |
| `gql(document)`, its type `string`                              | the argument           |
| `gql(document)`, its type a union of literals                   | the argument           |
| `gql(document)`, its type a template type                       | the argument           |
| ``gql`${PostFields} query Post { ... }` ``, the older tag       | the first substitution |
| ``gql.fragment(`fragment PostFields on Post { ${field} }`)``    | the argument           |

An argument is literal text when it is written as a string or a template with no substitution, or when its type, as
the checker reads it, is one string literal type, the type the parser reads its text from: a `const` bound to a
string, or a template whose substitutions are all constants, which the checker folds into one string. Only the first
argument of a call is read, since the arguments after it are where a fragment goes in as a value.

## Which gql

Two, each judged in a program whose `paths` map its module.

The typed gql. nexus exports no one gql: a project binds its own to its schema, `export const gql = graphQlFor(Schema)`,
typed as `GraphQlTagInterface` from `@nexus/source/protocols/graphql/GraphQlDocument`. A call is judged when its
callee's type, as the checker reads it, is that interface, declared in the file the program's `paths` map the module
to, and so is a call of its `fragment` member. The callee's name is never read, so the project's own gql, an import of
it under any name, and a `const` it is handed on to are all judged, while a function named `gql` of another type, or
an interface of that name declared outside nexus, is not.

The older tag, `gql` from `@nexus/source/protocols/graphql/GraphQlClient`, which takes a call or a tagged template. It
is known by the symbol the checker resolves the callee to, through an aliased import, a namespace import, or a
re-export, the module's own or a module of the program's. A function of the program's own named `gql`, a parameter of
that name, or Structure's generated `gql` resolves elsewhere and is never judged.

A program whose `paths` map neither module is not judged, and neither is a copy of nexus the program reaches by a
relative path while its `paths` map the modules somewhere else.

## Why there is no fix

What built text would be is known only when the code runs, and writing a fragment as a typed value changes the
query's shape, which is the author's to write.
