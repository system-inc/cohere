package native

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// TestEmbeddedCodeMatchesTheFork formats markdown whose fences embed TypeScript, JavaScript and JSON,
// natively and through the embedded Prettier fork, and requires the same bytes. It covers what an
// embedded printer is told about its host: upstream's textToDoc sets parentParser on every embed
// (src/main/multiparser.js), and the JavaScript printer reads it to drop the semicolon after the only
// JSX element in a markdown code block (semicolon/semicolon.js).
func TestEmbeddedCodeMatchesTheFork(test *testing.T) {
	test.Parallel()
	source := "# Probe\n\n" +
		"```tsx\n<Component   label=\"one\" onChange={(value) => setValue(value)} />\n```\n\n" +
		"```jsx\n<div className='x'>{ value }</div>\n```\n\n" +
		"```tsx\nconst a = <A />\nconst b = 1\n```\n\n" +
		"```ts\nfunction identity<T,>(value: T) { return value }\n```\n\n" +
		"```json\n{ \"a\": 1, b: [1,2,], }\n```\n\n" +
		"- item\n\n  ```tsx\n  <Nested prop={1} />\n  ```\n"
	options := format_options.Default()
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	oracle := oracle_testing.Open(test, test.Name()).Formatter(options)
	expected := oracle.Format("Probe.md", source)
	if expected.Refused() {
		test.Fatalf("the oracle failed: %v", expected)
	}
	actual, formatError := Formatter{Options: options}.Format("Probe.md", source)
	if formatError != nil {
		test.Fatal(formatError)
	}
	if !expected.Is(actual) {
		test.Fatal(expected.Against(actual))
	}
	// The fork's own output, which ours is now, asserted, so a native printer and an oracle that both lost the
	// rule cannot agree their way past it: the lone JSX elements have no semicolon, the two statements keep theirs.
	for _, substring := range []string{
		"onChange={(value) => setValue(value)} />\n```",
		"<div className=\"x\">{value}</div>\n```",
		"const a = <A />;\nconst b = 1;",
		"    <Nested prop={1} />\n    ```",
	} {
		if !strings.Contains(actual, substring) {
			test.Fatalf("the fork's output lacks %q:\n%s", substring, actual)
		}
	}
}

// graphqlTemplatesSource is unformatted GraphQL in TypeScript templates, the input the corpus cannot
// supply: its gql templates are all already formatted, so they read the same whether the embed works
// or prints them as written.
const graphqlTemplatesSource = `import gql from 'graphql-tag';

const fragment = gql` + "`fragment   UserFields on User{id name  email profile{avatar(size:LARGE) bio}}`" + `;

export const Query = gql` + "`" + `
  # leading comment
  query UserQuery($id: ID!, $first: Int = 10, $after: String, $includeArchivedItemsInTheResultSet: Boolean = false) @cached(ttl: 60) {
    user(id: $id) { ...UserFields
      posts(first: $first, after: $after, includeArchived: $includeArchivedItemsInTheResultSet, orderBy: {field: CREATED_AT, direction: DESC}) {
        edges { node { id title  # trailing comment
          tags } }
        pageInfo{hasNextPage endCursor}
      }
    }
  }

  ${fragment}
` + "`" + `;

const mutation = graphql` +
	"`mutation($input:CreatePostInput!){createPost(input:$input){post{id}errors{field message}}}`" +
	`;

const marked = /* GraphQL */ ` + "`" + `
  query { viewer { login } }
` + "`" + `;

const onlyComments = gql` + "`" + `
  # nothing but a comment

  # and another
` + "`" + `;

const blank = gql` + "`   `" + `;
`

// cssTemplatesSource is unformatted CSS in styled-components and css templates, with expressions in
// a selector, a value, a property name and a declaration of their own: what embed/css.js replaces with
// @prettier-placeholder-N-id tokens before formatting the template as scss.
const cssTemplatesSource = `import styled, { css } from 'styled-components';

const Button = styled.button` + "`" + `
color:red;background:${(properties) => properties.background};
  ${Icon}:hover{opacity:.5}
  &:hover , &:focus{ color : blue }
  ${(properties) => properties.disabled && css` + "`opacity:0.4;cursor:not-allowed`" + `}
  margin-${direction}:4px;
  // an scss line comment
  @media (max-width:${breakpoint}px){padding:0 ${spacing}px}
` + "`" + `;

const Title = styled(Heading).attrs({ level: 2 })` +
	"`font-size:2EM;line-height:1.50;transition:opacity .2s ease-in-out,transform .2s ease-in-out," +
	"color .2s ease-in-out,background-color .2s ease-in-out`" +
	`;

const empty = css` + "`  `" + `;
`

// TestCssTemplatesMatchTheFork is the css embed's acceptance fixture: styled-components and css
// templates formatted through the native scss parser and CSS printer, against the fork, at two widths.
// With the embed not recognizing styled templates, they print as written, and this fails.
func TestCssTemplatesMatchTheFork(test *testing.T) {
	test.Parallel()
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	golden := oracle_testing.Open(test, test.Name())
	for _, width := range []int{120, 80} {
		options := format_options.Default()
		options.PrintWidth = width
		oracle := golden.Formatter(options)
		expected := oracle.Format("Probe.tsx", cssTemplatesSource)
		if expected.Refused() {
			test.Fatalf("printWidth %d: the oracle failed: %v", width, expected)
		}
		actual, formatError := Formatter{Options: options}.Format("Probe.tsx", cssTemplatesSource)
		if formatError != nil {
			test.Fatal(formatError)
		}
		if !expected.Is(actual) {
			test.Fatalf("printWidth %d: %s", width, expected.Against(actual))
		}
		// The fork really formatted the CSS, asked of its output, which ours is now.
		for _, substring := range []string{"    color: red;\n", "font-size: 2em;", "const empty = css``;"} {
			if !strings.Contains(actual, substring) {
				test.Fatalf("printWidth %d: the fork's output lacks %q:\n%s", width, substring, actual)
			}
		}
	}
}

// TestGraphqlTemplatesMatchTheFork is the embed's acceptance fixture: gql and graphql templates and a
// /* GraphQL */ template, formatted through the native GraphQL printer, against the fork. With the
// embed not recognizing these templates, they print as written, and this fails.
//
// It compared at print widths 120 and 80, and was cut (#zs1tjbq) to 120, its first row and plainest case: none of
// the 40 mutants planted in native's routing and embedding failed it at either width (see
// TestPerturbedDocumentsMatchOracle), so 80 caught nothing 120 does not.
func TestGraphqlTemplatesMatchTheFork(test *testing.T) {
	test.Parallel()
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	options := format_options.Default()
	options.PrintWidth = 120
	oracle := oracle_testing.Open(test, test.Name()).Formatter(options)
	expected := oracle.Format("Probe.ts", graphqlTemplatesSource)
	if expected.Refused() {
		test.Fatalf("the oracle failed: %v", expected)
	}
	actual, formatError := Formatter{Options: options}.Format("Probe.ts", graphqlTemplatesSource)
	if formatError != nil {
		test.Fatal(formatError)
	}
	if !expected.Is(actual) {
		test.Fatal(expected.Against(actual))
	}
	// The fork really formatted the GraphQL, asked of its output, which ours is now: the cramped fragment is
	// broken out.
	for _, substring := range []string{
		"fragment UserFields on User {\n",
		"mutation ($input: CreatePostInput!) {",
		"const blank = gql``;",
	} {
		if !strings.Contains(actual, substring) {
			test.Fatalf("the fork's output lacks %q:\n%s", substring, actual)
		}
	}
}

// frontMatterRowsKept are the css fixtures with yaml front matter TestCssYamlFrontMatterMatchesTheFork compares,
// by option set: the ones a mutant needs (see the test).
var frontMatterRowsKept = map[string][]string{
	"house": {
		filepath.Join("front-matter", "custom-parser.css"),
		filepath.Join("front-matter", "embedded-language-formatting", "yaml.css"),
	},
	"defaults": {filepath.Join("yaml", "dirty.css")},
}

// TestCssYamlFrontMatterMatchesTheFork formats css fixtures of Prettier's own whose yaml front matter has a value,
// natively and through the fork, and requires the same bytes (#zmt3tv5). css.Format refuses these alone, with no
// way to reach the yaml printer, and css's own fork test sets them aside for that reason; through native the embed
// has the yaml printer, as upstream's front matter embed does. Both in the house options and Prettier's defaults,
// since tab width and print width reach the embedded yaml.
//
// Every such fixture, 13 of them, under both option sets were 26 rows, and they were cut (#zs1tjbq) to the 3 in
// frontMatterRowsKept, the rows that catch mutants planted in native's routing and embedding: 40 of them, each a
// flipped condition, an off-by-one, a dropped case or a wrong name or option behind a switch, every one run
// against every row. The set keeps, for each mutant it caught, two rows that catch it where the whole set had
// two, and its first row, its plainest case, and after the cut every mutant fails exactly the tests it failed
// before.
func TestCssYamlFrontMatterMatchesTheFork(test *testing.T) {
	test.Parallel()
	fixtures := filepath.Join("..", "css", "testdata", "prettier", "css")
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	golden := oracle_testing.Open(test, test.Name())
	for name, options := range map[string]format_options.Options{
		"house":    format_options.Default(),
		"defaults": format_options.PrettierDefaults(),
	} {
		oracle := golden.Formatter(options)
		formatter := Formatter{Options: options}
		printed := 0
		for _, fixture := range frontMatterRowsKept[name] {
			path := filepath.Join(fixtures, fixture)
			contents, readError := os.ReadFile(path)
			if readError != nil {
				test.Fatal(readError)
			}
			expected := oracle.Format("Probe.css", string(contents))
			actual, nativeError := formatter.Format("Probe.css", string(contents))
			switch {
			case expected.Refused() && nativeError != nil:
			case expected.Refused():
				test.Errorf("%s (%s): the fork refused it (%v) and native printed it", path, name, expected)
			case nativeError != nil:
				test.Errorf("%s (%s): native refused what the fork prints: %v", path, name, nativeError)
			case !expected.Is(actual):
				test.Errorf("%s (%s): %s", path, name, expected.Against(actual))
			default:
				printed++
			}
		}
		// A comparison where both sides refused everything would pass while proving nothing.
		if printed == 0 {
			test.Errorf("%s: no fixture was printed by both, of %d", name, len(frontMatterRowsKept[name]))
		}
		test.Logf("%s: %d of %d front-matter fixtures printed byte-identical to the fork", name, printed,
			len(frontMatterRowsKept[name]))
	}
}
