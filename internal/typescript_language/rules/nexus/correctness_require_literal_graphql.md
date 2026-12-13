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
read. A string built by interpolation or concatenation, or read from a variable, is a plain `string` to the checker,
and a query typed from it is typed from nothing. A fragment goes in as a typed value instead, never spliced into the
text. The doc comment on `CorrectnessRequireLiteralGraphql` holds every form it reports.

| Written                                        | Reported               |
| ---------------------------------------------- | ---------------------- |
| `gql('query Post { post { id } }')`            | no                     |
| ``gql(`query Post { post { id } }`)``          | no                     |
| ``gql`query Post { post { id } }` ``           | no                     |
| ``gql(`query Post { post { ${field} } }`)``    | the argument           |
| `gql('query Post { post { ' + field + ' } }')` | the argument           |
| `gql(document)`                                | the argument           |
| ``gql`${PostFields} query Post { ... }` ``     | the first substitution |

Only the first argument of a call is read, since the arguments after it are where a fragment goes in as a value.

## Which gql

The one the program's nexus declares in `@nexus/source/protocols/graphql/GraphQlClient`, known by the symbol the
checker resolves the callee to, through an aliased import, a namespace import, or a re-export, the module's own or a
module of the program's. A function of the program's own named `gql`, a parameter of that name, or Structure's
generated `gql` resolves elsewhere and is never judged.

A program whose `paths` don't map the module's name is not judged, and neither is a copy of nexus the program reaches
by a relative path while its `paths` map the module somewhere else.

## Why there is no fix

What built text would be is known only when the code runs, and writing a fragment as a typed value changes the
query's shape, which is the author's to write.
