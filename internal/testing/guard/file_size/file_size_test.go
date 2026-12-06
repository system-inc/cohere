// Package file_size holds the guard that every test file past its line, every fixture and test package past 50 KB, and
// every data file past 50 KB is listed with its reason (#ch4b1dj). It reads the size of every file the repository
// holds, so it lives beside guard rather than in it: guard's key in the integrate job judges only the Go and module
// files its guards read, and a size read beside them is one that key can't vouch for, which refused #559's
// integration (J-z5ez94a). Here it runs under go's own test key, which holds every file it stats, so an edit anywhere
// reruns this package alone (wholeTreeReaders names it, unkeyed).
package file_size

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// sizeLimitBytes is the line past which a fixture, or a test package's fixtures together, ask whether they are the
// right test, and the size past which any other file but hand-written source must be named in productDataFiles.
const sizeLimitBytes = 50 * 1024

// testFileLimitLines is the line past which a test file asks whether it is the right test. A test file is counted in
// lines rather than bytes, since its length is cases a reader has to hold, and a long line costs a reader no more
// than a short one.
const testFileLimitLines = 2000

// handWrittenExtensions are the kinds of file a person writes as source or documentation. One of them over the bar
// is a review question rather than this guard's, unless its opening says a generator wrote it.
var handWrittenExtensions = []string{".go", ".swift", ".mjs", ".js", ".ts", ".md"}

// generatedHeaderBytes and generatedHeaderLines bound where a generated file's header is looked for: its first ten
// lines, within its first 4 KB, since a minified bundle's first line can run for the whole file.
const (
	generatedHeaderBytes = 4 * 1024
	generatedHeaderLines = 10
)

// listedTestFile is a test file, a fixture or a test package's fixtures past its line on purpose.
type listedTestFile struct {
	// path is relative to the module root, with forward slashes: a file's own path, or for a package the
	// directory that holds its fixtures, its testdata or a Swift Tests directory.
	path string

	// reason says why the size is the point: what its breadth proves that a smaller test could not, in a sentence
	// a reviewer can judge.
	reason string
}

// listedTestFiles, listedFixtures and listedFixturePackages are the test files, fixtures and test packages kept past
// their line with a reason (#1mcvp3r's Keep). An entry is an answer, not a ceiling, so it carries none; an entry
// whose file or package is gone or back under its line fails, so no list holds a question nobody asks any more.
var (
	listedTestFiles = []listedTestFile{}
	listedFixtures  = []listedTestFile{
		{
			path:   "internal/format/yaml/cst/testdata/eemeli_yaml/corpus_answers.json",
			reason: "eemeli/yaml's tokens over the Prettier yaml corpus files 72 mutants need, cut in #539",
		},
		{
			path:   "internal/format/yaml/unist/testdata/yaml_unist_parser/corpus_answers.json",
			reason: "yaml-unist-parser's trees over the Prettier yaml corpus files 65 mutants need, cut in #539",
		},
		{
			path:   "internal/format/printing/testdata/oracle/TestTextAgreesWithUpstream.json",
			reason: "upstream's text utilities over the first cases of a seed that 20 mutants need, cut in #1mcvp3r",
		},
		{
			path: "internal/format/css/postcss/testdata/postcss_scss/vendored_answers.json",
			reason: "postcss-scss's trees over the 8 of Prettier's 90 scss fixtures that 44 mutants need, cut in " +
				"#545; each answer is a whole file's tree",
		},
		{
			path: "internal/format/css/selector/testdata/postcss_selector_parser/random_answers.json",
			reason: "postcss-selector-parser's trees over the first 250 selectors of a seed and four far rows that " +
				"20 mutants need, cut in #1mcvp3r",
		},
		{
			path:   "internal/format/estree/testdata/oracle/TestConvertAgreesWithPrettier.json",
			reason: "the fork's estree trees over seven fixtures, each the only catch of one of 33 mutants (#545)",
		},
		{
			path: "internal/format/yaml/testdata/oracle/TestFormatFixturesMatchOracle.json",
			reason: "the fork's yaml output over the format fixtures under four option sets, each set catching a " +
				"mutant no other does (#1mcvp3r)",
		},
		{
			path:   "internal/format/yaml/compose/testdata/eemeli_yaml/suite_answers.json",
			reason: "eemeli/yaml's documents over the yaml-test-suite cases 83 mutants need, cut in #539",
		},
		{
			path: "internal/format/markdown/mdast/testdata/oracle/TestDocumentTreesMatchUpstream.json",
			reason: "mdast-util-from-markdown's trees over five documents, each the only catch of a mutant among 32, " +
				"cut in #545",
		},
		{
			path: "internal/format/doc/testdata/upstream_utilities/utilities_answers.json",
			reason: "upstream's doc utilities over the first specs of a seed and three far rows that 22 mutants " +
				"need, cut in #1mcvp3r",
		},
		{
			path: "internal/format/css/testdata/oracle/TestPrettierScssFixturesMatchTheFork.json",
			reason: "the fork's output for Prettier's scss tests under the defaults, and under the other option sets " +
				"only the fixtures catching what nothing else does, cut in #545",
		},
		{
			path:   "internal/format/yaml/cst/testdata/eemeli_yaml/suite_answers.json",
			reason: "eemeli/yaml's tokens over the yaml-test-suite cases 72 mutants need, cut in #539",
		},
		{
			path: "internal/format/css/testdata/oracle/TestParseAgreesWithPrettierCssParser.json",
			reason: "the fork's parse glue trees over the smallest cover of 24 glue mutants, 7 caught by nothing " +
				"else, cut in #545",
		},
		{
			path: "internal/format/printing/testdata/upstream_core/core_answers.json",
			reason: "upstream printAstToDoc's comment attachment over the first toy programs of a seed that 20 " +
				"mutants need, cut in #1mcvp3r",
		},
		{
			path: "internal/format/css/testdata/oracle/TestPrettierFixturesMatchTheFork.json",
			reason: "the fork's output for Prettier's css tests under the defaults, and under the other option sets " +
				"only the fixtures catching what nothing else does, cut in #545 by 41 mutants",
		},
		{
			path:   "internal/format/yaml/unist/testdata/yaml_unist_parser/suite_answers.json",
			reason: "yaml-unist-parser's trees over the yaml-test-suite cases 65 mutants need, cut in #539",
		},
		{
			path: "internal/format/markdown/micromark/testdata/micromark_js/TestDocumentEventsMatchUpstream.json",
			reason: "Upstream micromark's event streams over five whole documents, each the only document catching " +
				"one of 41 mutants (#549); an answer is a document's whole stream",
		},
		{
			path: "internal/typescript_language/option_schema/testdata/samples.json",
			reason: "Ajv's verdict on option lists drawn from every ported schema in both directions, accepted and " +
				"refused at a keyword and path; Go cannot compute them, and TestValidatorAgreesWithAjv reads every " +
				"one.",
		},
		{
			path: "internal/typescript_language/registry/testdata/eslint-corpus/eslint-10.8.1/no-empty-function.json",
			reason: "ESLint 10.8.1's 2,332 rows for the rule, generated upstream over every function kind and " +
				"option, with ESLint's verdict on each.",
		},
		{
			path: "internal/typescript_language/registry/testdata/eslint-corpus/eslint-10.8.1/no-unreachable-loop.json",
			reason: "ESLint 10.8.1's 1,629 rows for the rule, generated upstream over every loop shape, with " +
				"ESLint's verdict on each.",
		},
		{
			path:   "internal/typescript_language/registry/testdata/eslint-corpus/eslint-10.8.1/no-invalid-this.json",
			reason: "ESLint 10.8.1's 572 rows for the rule, its whole upstream suite with verdicts.",
		},
		{
			path:   "internal/typescript_language/registry/testdata/eslint-corpus/eslint-10.8.1/no-extra-boolean-cast.json",
			reason: "ESLint 10.8.1's 508 rows for the rule, its whole upstream suite with verdicts and fix output.",
		},
		{
			path:   "internal/typescript_language/registry/testdata/typescript-eslint-corpus/typescript-eslint-8.71.0/prefer-nullish-coalescing.json",
			reason: "Typescript-eslint 8.71.0's 620 rows for the rule, its whole upstream suite with verdicts.",
		},
		{
			path:   "internal/typescript_language/registry/testdata/typescript-eslint-corpus/typescript-eslint-8.71.0/no-unused-vars.json",
			reason: "Typescript-eslint 8.71.0's 581 rows for the rule, its whole upstream suite with verdicts.",
		},
		{
			path: "internal/typescript_language/registry/testdata/typescript-eslint-corpus/typescript-eslint-8.71.0/no-floating-promises.json",
			reason: "Typescript-eslint 8.71.0's 181 rows for the rule, its whole upstream suite with verdicts and " +
				"each finding's suggestions.",
		},
		{
			path: "internal/typescript_language/registry/testdata/typescript-eslint-corpus/typescript-eslint-8.71.0/consistent-type-imports.json",
			reason: "Typescript-eslint 8.71.0's rows for the rule as a mode matrix, its whole upstream suite with " +
				"verdicts and fix output.",
		},
		{
			path: "internal/typescript_language/registry/testdata/eslint-plugin-react-hooks-corpus/eslint-plugin-react-hooks-7.1.1/exhaustive-deps.json",
			reason: "Eslint-plugin-react-hooks 7.1.1's 315 rows for the rule, its whole upstream suite with " +
				"verdicts.",
		},
		{
			path: "internal/typescript_language/ecmascript/regexp/testdata/node_property_members.txt",
			reason: "Each Unicode property's members as Node reports them, the remainder after #348's cut, which the " +
				"regexp rules are held to.",
		},
		{
			path: "internal/typescript_language/rules/tailwind/collapse/testdata/signature_record_public.txt",
			reason: "Tailwind's own signature text for the classes the collapse port is held to, readable so a red " +
				"names the class, already cut by shape per root from the whole 5.2 MB record to 1,887 classes, with " +
				"the unknown ratchet naming every class the port leaves unknown (bc38503a, the collapse owner's).",
		},
		{
			path:   "internal/go_language/copied/upstream_text/testdata/upstream/std@go1.27.0/go/build/build.go",
			reason: "Upstream's file byte for byte, its size is Go's, and it's the reference our copy is held to.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/default/cohere_tests.json",
			reason: "Cohere's Prettier fork's whole printed stylesheet, at 80 columns and two spaces, for each of " +
				"the 1,690 string constants in cohere's css test files, which the port's " +
				"TestCssPrinterAgreesWithTheFork holds Go's printer to; the fork is gone from cohere, so the answers " +
				"can't be recorded again.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/narrow/cohere_tests.json",
			reason: "The fork's printing of the same 1,690 css test constants in the narrow mode (24 columns, tabs, " +
				"single quotes, no trailing commas), the second option set TestCssPrinterAgreesWithTheFork reads, " +
				"whole texts the fork can't answer again.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/default/cohere_internal_format_css_testdata.json",
			reason: "The fork's printing at 80 columns of the 494 stylesheets under cohere's " +
				"internal/format/css/testdata, Prettier's own css and scss tests, frozen in forkcorpus; each answer " +
				"is a whole file, and TestCssPrinterAgreesWithTheFork reads every one.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/narrow/cohere_internal_format_css_testdata.json",
			reason: "The fork's printing of the same 494 Prettier css and scss tests in the narrow mode, whole files " +
				"TestCssPrinterAgreesWithTheFork reads and the fork can't answer again.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/default/truncations.json",
			reason: "The fork's printing at 80 columns of the 1,676 truncations of the postcss parse fixtures it " +
				"prints, cut to the answers TestCssPrinterAgreesWithTheFork reads past a shared refusal, under " +
				"fork_answers' 1 MiB a file.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/narrow/truncations.json",
			reason: "The same 1,676 truncations printed in the narrow mode, cut the same way, the narrow half of " +
				"what TestCssPrinterAgreesWithTheFork compares there.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/default/cohere_internal_typescript_language_rules_tailwind.json",
			reason: "The fork's printing at 80 columns of the 40 stylesheets under cohere's tailwind rules, " +
				"Tailwind's own framework css among them, each a whole file TestCssPrinterAgreesWithTheFork reads.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/narrow/cohere_internal_typescript_language_rules_tailwind.json",
			reason: "The same 40 tailwind stylesheets printed whole in the narrow mode, for " +
				"TestCssPrinterAgreesWithTheFork.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/default/generated.json",
			reason: "The fork's printing at 80 columns of the 1,432 texts seed 20261006 generates, cut to the " +
				"answers TestCssPrinterAgreesWithTheFork reads past a shared refusal; the seed's breadth is the " +
				"case for them, and the fork can't answer again.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/narrow/generated.json",
			reason: "The same 1,432 generated texts printed in the narrow mode, cut the same way, for " +
				"TestCssPrinterAgreesWithTheFork.",
		},
		{
			path: "adamic/cohere/css/testdata/forkanswers/default/parse_fixtures.json",
			reason: "The fork's printing at 80 columns of the 526 postcss and postcss-scss parse fixtures stage 1 " +
				"keeps in parse_fixtures, every one TestCssPrinterAgreesWithTheFork compares.",
		},
		{
			path:   "adamic/cohere/css/testdata/forkanswers/narrow/parse_fixtures.json",
			reason: "The same 526 parse fixtures printed in the narrow mode, for TestCssPrinterAgreesWithTheFork.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/defaults/generated_tame.json",
			reason: "Cohere's Prettier fork's output at 120 columns and four spaces for the 1,946 tame documents of " +
				"3,000 seeded ones (1,812 printed whole, 134 refused), which the port's TestPrinterUpstreamPreflight " +
				"units hold to exactly their cases; the fork is gone from cohere, so it can't answer again.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/narrow/generated_tame.json",
			reason: "The fork's output for the same 1,946 tame documents at 80 columns and two spaces, the narrow " +
				"mode TestPrinterUpstreamPreflight reads.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/tight/generated_tame.json",
			reason: "The fork's output for the same 1,946 tame documents with no bracket spacing, the tight mode " +
				"TestPrinterUpstreamPreflight reads.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/tabs/generated_tame.json",
			reason: "The fork's output for the same 1,946 tame documents indented with tabs, the tabs mode " +
				"TestPrinterUpstreamPreflight reads.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/defaults/generated_wild.json",
			reason: "The fork's answers at 120 columns for the 1,054 wild documents of the same seed, 904 refusals " +
				"kept whole with their messages and 150 printed, the syntax edges TestPrinterUpstreamPreflight " +
				"holds the port's refusals to.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/narrow/generated_wild.json",
			reason: "The fork's answers for the same 1,054 wild documents in the narrow mode, for " +
				"TestPrinterUpstreamPreflight.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/tight/generated_wild.json",
			reason: "The fork's answers for the same 1,054 wild documents in the tight mode, for " +
				"TestPrinterUpstreamPreflight.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/tabs/generated_wild.json",
			reason: "The fork's answers for the same 1,054 wild documents in the tabs mode, for " +
				"TestPrinterUpstreamPreflight.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/defaults/width.json",
			reason: "The fork's output at 120 columns for 497 width cases, a string of 70 to 140 of each of seven " +
				"characters of differing display width, which TestPrinterUpstreamPreflight holds the port's line " +
				"breaking to at every column across the boundary.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/narrow/width.json",
			reason: "The fork's output for the same 497 width cases at 80 columns, crossing the narrow mode's " +
				"boundary, for TestPrinterUpstreamPreflight.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/tight/width.json",
			reason: "The fork's output for the same 497 width cases in the tight mode, for " +
				"TestPrinterUpstreamPreflight.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/tabs/width.json",
			reason: "The fork's output for the same 497 width cases in the tabs mode, for " +
				"TestPrinterUpstreamPreflight.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/defaults/deep.json",
			reason: "The fork's output at 120 columns for the parser's 12 deep shapes at depth 60, already cut from " +
				"hundreds deep, where every level breaks under each option set; TestPrinterUpstreamPreflight reads " +
				"it, and TestPrinterPreflightDeepCaseCatchesOneByte plants a change in one of its answers.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata/forkanswers/tight/deep.json",
			reason: "The fork's output for the same 12 depth-60 shapes in the tight mode, for " +
				"TestPrinterUpstreamPreflight.",
		},
		{
			path: "adamic/cohere/json/testdata/corpus.pin",
			reason: "The path and SHA256 of each of the 1,689 texts in the json port's corpus, cohere's and " +
				"TypeScript's json files with generated and provisioned ones, which the port's oracles.CorpusCases " +
				"holds the corpus to before any comparison, so a moved or edited input fails by name.",
		},
		{
			path: "adamic/cohere/lint/helpers/comments/testdata/consumers.json",
			reason: "The 2,126 sources cohere's own rule tests assert for the 24 rules that consume the comment " +
				"helpers, captured by capture.py from Go's harness, which the port's TestConsumerCommentHelpers " +
				"shards run on Go, Node and the sanitized native alike.",
		},
		{
			path: "adamic/cohere/lint/helpers/testdata/catalog.json",
			reason: "Go cohere's resolved policy message catalog for every rule at pinned cohere 0183ccf8, which the " +
				"port's TestHelpersMatchCohere requires to equal the Go oracle's export byte for byte and renders " +
				"every message from.",
		},
		{
			path: "adamic/cohere/lint/helpers/testdata/descriptors.json",
			reason: "Go's option target descriptor for every registered rule that takes options, which " +
				"TestHelpersMatchCohere requires to equal the Go oracle's export byte for byte before " +
				"strict_options.ts is checked against them.",
		},
		{
			path: "adamic/cohere/lint/regex/testdata/corpus.json",
			reason: "The 2,105 deduplicated inputs, controls, identifiers and comments from 100 source files, that " +
				"the port's TestFixedPatterns runs every fixed regular expression of cohere's lint rules over in Go " +
				"and in the port, match for match.",
		},
		{
			path: "adamic/cohere/lint/regex/testdata/corpus_comments.a",
			reason: "The comments part of corpus.json as Adamic source, which corpus.a joins with the controls and " +
				"identifiers for the runner, held to corpus.json's order by TestCorpusPartsJoinInOrder.",
		},
		{
			path: "adamic/cohere/lint/regex/testdata/shapes/fixtures.json",
			reason: "A fixture for each of the 81 rows of the regex table: the rule's Go and JavaScript pattern, its " +
				"inputs, and both engines' whole matches and UTF-16 spans, which the port's TestShapeFixtures " +
				"shards hold the translations to.",
		},
		{
			path: "adamic/cohere/lint/regex/testdata/shapes/census-review.json",
			reason: "The review record CENSUS.md names for the regex census between two cohere pins: the old and new " +
				"rows, the diffs that added and removed a site, and all 66 line-only moves with their commits. No " +
				"test reads it; it is the evidence that no pattern changed silently.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/auditcorpus/GAPS.md.txt",
			reason: "markdown_blocks' GAPS.md frozen at adamic f46a5cb7d3, a document of the audit corpus the " +
				"fork's markdown answers were recorded for, kept whole so the corpus never follows an edit the fork " +
				"can't answer.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/ast/contexts.json",
			reason: "Cohere's Prettier fork's answers for 183 contexts, of blockForkCut's documents and the test's " +
				"own generated ones, which the port's TestMarkdownAstPreprocessing holds it to; the fork is gone " +
				"from cohere, so it can't answer again.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/decode/corpus.json",
			reason: "The fork's decoding of the 81 whole documents of the audit corpus, which the port's " +
				"TestMarkdownSourceDecoding shards hold the decoder to.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/decode/entities.json",
			reason: "The fork's decoding of each of the 2,125 named entities in cohere's micromark entity table, so " +
				"TestMarkdownSourceDecoding holds every entity, not a sample, to the fork.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/events/sequences.json",
			reason: "The fork's micromark tokenizer events for the 258 sequence cases of the numeric enumeration, " +
				"each a whole event stream, which TestTokenizerEventsUnion holds the port's tokenizer to.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/frontmatter/corpus.json",
			reason: "The front matter the fork's markdown parser found in each of the 81 audit corpus documents, " +
				"which TestFrontMatterStage reads.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/frontmatter/grid.json",
			reason: "The fork's front matter for the 3,072 inputs of the delimiter, language, value and suffix grid, " +
				"every combination TestFrontMatterStage holds the port to.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/frontmatter/unicode.json",
			reason: "The fork's one answer for front matter holding every Unicode scalar up to U+FFFF, about 440 KB " +
				"on its own, so TestFrontMatterStage checks UTF-16 blanking across every range without 65,536 " +
				"one-character cases.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/mdast/events.json",
			reason: "The fork's mdast compiler on Go's events for each of 91 documents, which the port's " +
				"TestNativeMdastConstruction shards hold its tree building to.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/mdast/trees.json",
			reason: "The fork's own mdast parse of each of the same 91 documents, whole trees, the other question " +
				"TestNativeMdastConstruction asks.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/path/paths.json",
			reason: "The fork's AstPath observations in 29 answers of about 17 KB, over blockForkCut's documents, " +
				"generated ones and the key witness, which the port's TestMarkdownAstPath shards hold it to.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/text/tokens.json",
			reason: "The fork's splitText tokens for every input of the 96 recorded text groups, each token's type, " +
				"kind and flags, which TestMarkdownTextSplittingForkAnswers holds the port to.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata/forkanswers/width/widths.json",
			reason: "The fork's display width for every input of the 114 width groups, which the width oracle, " +
				"oracles/width.go, holds the port's widths to.",
		},
		{
			path: "adamic/cohere/markdown_blocks/testdata/forkanswers/layout/documents.json",
			reason: "The fork's printing of the canonical document Go's list oracle builds for each of 4,074 " +
				"documents of the six layout families, which TestMarkdownLayoutForkAnswers holds to the union of " +
				"their questions.",
		},
		{
			path: "adamic/cohere/markdown_blocks/testdata/forkanswers/layout/markdown.json",
			reason: "The fork's whole formatting, embedded languages off, of the same 4,074 layout documents, the " +
				"other question TestMarkdownLayoutForkAnswers asks of each.",
		},
		{
			path: "adamic/cohere/markdown_blocks/testdata/forkanswers/layout/whitespace.json",
			reason: "The fork's classification of the whitespace nodes in each of the 943 whitespace-family " +
				"documents that hold any, read by TestMarkdownLayoutForkAnswers.",
		},
		{
			path: "adamic/cohere/markdown_blocks/testdata/forkanswers/preflight/auto.json",
			reason: "The fork's whole formatting of each of the 81 audit corpus documents with embedded languages " +
				"formatted, which TestWholeDocumentOraclePreflightUnion holds the port to.",
		},
		{
			path: "adamic/cohere/markdown_blocks/testdata/forkanswers/preflight/off.json",
			reason: "The fork's whole formatting of the same 81 documents with embedded languages left alone, for " +
				"TestWholeDocumentOraclePreflightUnion.",
		},
	}
	listedFixturePackages = []listedTestFile{
		{
			path: "internal/go_language/testdata",
			reason: "136 fixtures, each named by a go_language test, one per end-to-end or engine case, the largest " +
				"31 KB; half the bytes are expected streams and rewritten trees, kept readable, never digested",
		},
		{
			path: "internal/format/graphql/testdata",
			reason: "Graphql-js's parses and the fork's printed answers, cut in #545 to the smallest cover of 61 " +
				"mutants",
		},
		{
			path: "internal/format/markdown/testdata",
			reason: "The fork's markdown answers, cut to the rows 56 mutants need; each of the format test's option " +
				"sets catches a mutant no other does, and printer_cases holds the 18 cases the 19 that no golden " +
				"reached need (#gnejse1)",
		},
		{
			path: "internal/format/markdown/micromark/testdata",
			reason: "Upstream micromark's event streams over CommonMark and GFM spec examples and each construct's " +
				"edges, cut in #539 to two catching rows per mutant across 184 mutants",
		},
		{
			path: "internal/format/yaml/unist/testdata",
			reason: "Yaml-unist-parser 3.2.0's trees over the suite, the corpus and hand-written edges, cut in #539 " +
				"to the rows 65 mutants need",
		},
		{
			path: "internal/format/yaml/compose/testdata",
			reason: "Eemeli/yaml 2.9.0's documents over the suite, the corpus and hand-written edges, cut in #539 to " +
				"the rows 83 mutants need",
		},
		{
			path: "internal/format/yaml/cst/testdata",
			reason: "Eemeli/yaml 2.9.0's tokens over the suite, the corpus and hand-written edges, cut in #539 to " +
				"the rows 72 mutants need",
		},
		{
			path: "internal/format/yaml/testdata",
			reason: "The yaml-test-suite and Prettier's yaml tests (shared with cst, compose and unist) and the " +
				"fork's answers over them, cut by 26 printer mutants in #539; each of the format golden's four " +
				"option sets catches a mutant no other does",
		},
		{
			path: "internal/format/css/testdata",
			reason: "Prettier's own css and scss tests, vendored whole (MIT), with the fork's answers over them " +
				"under the defaults, and under the other option sets only the fixtures that catch what nothing else " +
				"does; 41 mutants, cut in #545, and the answers can never be recorded again",
		},
		{
			path: "internal/gitignore/testdata",
			reason: "Git's own answers (check-ignore and each index) recorded once over 18 trees we wrote, so the " +
				"matcher is held to git without running it, beside the program that recorded them",
		},
		{
			path: "internal/text_rules/conformance/testdata",
			reason: "The text rules' cross-engine corpus: about 490 cases in 14 families, each one verdict " +
				"TypeScript, Go and Swift are all held to, one small file per language per case",
		},
		{
			path: "internal/go_language/check/parity/staticcheck_fixtures/testdata",
			reason: "Staticcheck v0.8.1's every check testdata folder byte for byte (161 folders, 368 files), the " +
				"record TestReadReadsStaticchecksFixtures counts its 1,204 diag notes over, and the upstream a " +
				"refresh diffs against.",
		},
		{
			path: "internal/go_language/rules/vet/unreachable/testdata",
			reason: "X/tools' unreachable fixture and its golden file copied byte for byte (41 KB), which " +
				"RequireUpstreamWantsWithFixes holds the port's findings and fixes to, and a version bump recopies " +
				"whole; cohere's own parity, layout and differences fixtures are 14 KB of it.",
		},
		{
			path: "internal/go_language/rules/vet/printf/testdata",
			reason: "X/tools' printf fixtures copied byte for byte (60 KB, a.go alone 46 KB), which " +
				"RequireUpstreamWants holds the port to, findings and facts, and a version bump recopies whole; " +
				"cohere's own parity fixtures are 31 KB of it.",
		},
		{
			path: "internal/go_language/rules/vet/asm_decl/testdata",
			reason: "X/tools' asmdecl fixtures copied byte for byte (100 KB, an assembly file per architecture), " +
				"which RequireUpstreamWants runs on every upstream target, want for want, and a version bump " +
				"recopies whole; cohere's own parity and differences fixtures are 29 KB of it.",
		},
		{
			path: "internal/go_language/copied/upstream_text/testdata",
			reason: "Upstream's own source, recorded byte for byte at the version each copy in this module is of " +
				"(x/tools and the Go release), with their licenses and SHA256SUMS: the reference every_copy holds " +
				"each copy to outside its marked changes, read from the repository since a test may not read the " +
				"module cache or a toolchain, so its size is upstream's.",
		},
		{
			path: "internal/typescript_language/registry/testdata",
			reason: "Upstream's own RuleTester rows, recorded per rule with each row's verdict, message id and fix " +
				"output (ESLint 10.8.1, typescript-eslint 8.71.0, eslint-plugin-react 7.37.5, react-hooks 7.1.1), " +
				"which TestCohereAgreesWithEsLintsCorpora replays whole, so a rule's parity is measured against " +
				"upstream's entire suite with verdicts no Go test can compute.",
		},
		{
			path: "internal/typescript_language/rules/react/conformance/testdata",
			reason: "React Compiler's own fixtures vendored unchanged, one upstream case per file, the oracle the " +
				"conformance scorer holds the react-compiler rules to, firing and clean.",
		},
		{
			path: "internal/typescript_language/rules/adamic/testdata",
			reason: "308 hand-written programs, each under 2.2 KB and one refused or accepted shape with its Node " +
				"probe, over the line only as their sum.",
		},
		{
			path: "internal/typescript_language/rules/tailwind/collapse/testdata",
			reason: "Tailwind 4.3.3's own answers, from a JavaScript engine no Go test can run, for every part of " +
				"the engine the collapse rules port (class list, signatures, theme, value parser, candidates, data " +
				"types, descriptors, variants, readings, class order), each fixture already answered under #1mcvp3r " +
				"by a cut, a generator or a kept reason, plus the two generated source trees and themes those " +
				"answers are harvested from.",
		},
		{
			path: "internal/typescript_language/rules/tailwind/testdata",
			reason: "Eslint-plugin-better-tailwindcss's own class-literal listener run over every case in " +
				"cases.json, recorded since a Go test can't run the plugin, plus the 58 strict-variant edge cases " +
				"its printer is held to.",
		},
		{
			path: "internal/typescript_language/rules/tailwind/vendored/testdata",
			reason: "Tailwind 4.3.3's index.css, theme.css and utilities.css vendored byte for byte with their " +
				"license, the framework stylesheets every theme in these tests imports, so no test reads " +
				"node_modules.",
		},
		{
			path: "adamic/cohere/css/testdata",
			reason: "The css port's frozen copies of the 283 cohere files the fork's answers were recorded for " +
				"(forkcorpus, read in place of the live files, which follow cohere), its parse fixtures and the " +
				"fork's smaller answers, copied byte for byte from adamic 7cd9a8fbe7; the fork is gone, so its " +
				"inputs stay as they were asked.",
		},
		{
			path: "adamic/cohere/graphql/printer/testdata",
			reason: "The fork's smaller graphql answers under four option sets, argument lists of 1 to 40, " +
				"Prettier's format cases and the narrow and tabs deep shapes, which TestPrinterUpstreamPreflight " +
				"holds to exactly the cases each mode asks, so none can go without a case going too.",
		},
		{
			path: "adamic/cohere/lint/regex/testdata",
			reason: "Two small Adamic programs for each of the 81 regex table rows under shapes, the static entry " +
				"and the runtime one the port's TestShapeFixtures shards build and run, 162 in all, with the " +
				"corpus's controls, identifiers and file hashes; over the line only as their sum.",
		},
		{
			path: "adamic/cohere/markdown_blocks/oracles/testdata",
			reason: "The fork's smaller markdown answers (chunks, escapes, numeric references, event columns, " +
				"identifiers and malformed events) and the audit corpus's gaps documents frozen at their bytes, " +
				"each read by its own family's union test against recordings the fork can't make again.",
		},
		{
			path: "adamic/cohere/markdown_blocks/testdata",
			reason: "26 small probes and libraries, the largest 9 KB, through which each grain family asks Go and " +
				"Node its questions, over the line only as their sum.",
		},
	}
)

// productDataFile is one file cohere commits over the bar because something reads it as it stands.
type productDataFile struct {
	// path is relative to the module root, with forward slashes.
	path string

	// ceilingKilobytes is the size the file may grow to before its entry is looked at again: its size when it
	// was listed, rounded up to the next 10 KB.
	ceilingKilobytes int64

	// reason says what reads the file and why it cannot be generated at build time or be smaller.
	reason string
}

// productDataFiles is every file over the bar that is neither a test file, a fixture nor hand-written source. An
// entry is not a pass to grow: past its ceiling it fails, and so does an entry whose file is gone or back under the
// bar. A listed file is held to its entry whatever its kind, which is how the notices are held, since they are built
// output with no generated header to tell them from documentation.
var productDataFiles = []productDataFile{
	{
		path:             "adamic/cohere/lint/inventory/inventory.json",
		ceilingKilobytes: 21160,
		reason: "The Adamic port's inventory of cohere's 504 lint rules and 2,725 helpers with what each needs, " +
			"written by adamic's inventory command against a TypeScript checkout and cohere's own rule tests, which " +
			"a build has neither of. lint/helpers/testdata/generate.py reads it, and the json port's " +
			"TestPortMatchesGoCohereInventory formats it as its corpus's largest case. Copied byte for byte from " +
			"adamic 7cd9a8fbe7.",
	},
	{
		path:             "swift_language/Sources/CohereSwift/Policy/PolicyWords.generated.swift",
		ceilingKilobytes: 2670,
		reason: "Policy/Words.txt byte for byte as a string, which the Swift build compiles in; the generator, " +
			"`go run ./policy/tools/generate`, is Go, and a Go and a Swift test fail while the two differ.",
	},
	{
		path:             "policy/Words.txt",
		ceilingKilobytes: 1460,
		reason: "The folder-words rule's dictionary, embedded by policy/words.go and compiled into cohere-swift; " +
			"its generator, policy/tools/generate_words/generate_words.mjs, is Node, merging two npm cspell " +
			"dictionaries with HouseWords.txt.",
	},
	{
		path:             "internal/typescript_language/option_schema/schemas.json",
		ceilingKilobytes: 1330,
		reason: "Every ported rule's upstream options schema, embedded by option_schema/compiler.go and validated " +
			"against at run time, written by extract.mjs from the installed ESLint plugins, which a build does not " +
			"have.",
	},
	{
		path:             "modules/unicode_properties/internal/ucd/17.0.0.zip",
		ceilingKilobytes: 580,
		reason: "The pinned subset of Unicode 17.0.0's UCD.zip that unicode_properties' generator reads, committed " +
			"so generation needs no download (the module's README gives both digests).",
	},
	{
		path:             "modules/unicode_properties/tables_generated.go",
		ceilingKilobytes: 540,
		reason: "The ECMAScript Unicode property tables the regexp rules read, generated from the committed UCD " +
			"subset, since a Go build runs no generator; TestUnicodePropertiesFresh keeps it current.",
	},
	{
		path:             "documentation/generated/rules.json",
		ceilingKilobytes: 560,
		reason: "The rule data the cohere website vendors at a pinned commit; its generator, " +
			"internal/documentation_data, is Go, reading the registry and the rule tests.",
	},
	{
		path:             "documentation/generated/sets.json",
		ceilingKilobytes: 340,
		reason: "The rule-set data the cohere website vendors at a pinned commit; its generator, " +
			"internal/documentation_data, is Go, reading the sets as the loader resolves them.",
	},
	{
		path:             "adamic/cohere/lint/helpers/readiness.json",
		ceilingKilobytes: 290,
		reason: "The lint helpers' ledger over the frozen 198-rule cohort, each rule with the helpers it still " +
			"needs, which the comments helpers' capture.py reads to choose the rules whose tests it records. Copied " +
			"byte for byte from adamic 7cd9a8fbe7.",
	},
	{
		path:             "adamic/cohere/lint/helpers/comments/readiness.json",
		ceilingKilobytes: 280,
		reason: "The same 198-rule ledger after the comment helpers, 62 rules ready and 136 still blocked with " +
			"what blocks each, the record the comments README's counts come from; no test reads it. Copied byte " +
			"for byte from adamic 7cd9a8fbe7.",
	},
	{
		path:             "command/cohere/default.pgo",
		ceilingKilobytes: 260,
		reason: "The CPU profile a release's Go is compiled with (release/packaging/profile.go), trained by " +
			"train_profile.sh from fixed trees and committed so a build from a commit reproduces.",
	},
	{
		path:             "THIRD_PARTY_NOTICES.md",
		ceilingKilobytes: 230,
		reason: "The credits every package ships beside its code (release/packaging/license.go), generated by " +
			"internal/release/notices and held current by TestTheCommittedNoticesAreCurrent.",
	},
	{
		path:             "libraries/typescript_shim/checker/shim.go",
		ceilingKilobytes: 120,
		reason: "Re-exports of typescript-go's internal checker package by go:linkname, which cohere cannot import " +
			"otherwise, generated by internal/types/tools/generate_shims, since a Go build runs no generator.",
	},
	{
		path:             "internal/typescript_language/rules/tailwind/collapse/framework_statics_table.go",
		ceilingKilobytes: 110,
		reason: "Every static utility Tailwind 4.3.3 registers, with its declarations, read by the collapse rules, " +
			"generated against the framework's design systems, which a Go build does not have.",
	},
	{
		path:             "internal/typescript_language/rules/tailwind/collapse/descriptor_base_table.go",
		ceilingKilobytes: 110,
		reason: "The half of the descriptor table measured to be a fact about Tailwind 4.3.3 rather than a " +
			"repository, read by the collapse rules, generated against the framework's design systems, which a Go " +
			"build does not have.",
	},
	{
		path:             "schema/NexusCohere.schema.json",
		ceilingKilobytes: 90,
		reason: "The Nexus settings schema every package ships for editors to validate against, generated by " +
			"internal/settings_schema from the loader's types, whose test fails until the committed file matches.",
	},
	{
		path:             "documentation/generated/NexusCohere.schema.json",
		ceilingKilobytes: 90,
		reason: "The website's copy of the Nexus settings schema, vendored by the site at a pinned commit; its " +
			"generator, internal/documentation_data, is Go.",
	},
	{
		path:             "schema/Cohere.schema.json",
		ceilingKilobytes: 90,
		reason: "The settings schema every package ships for editors to validate against, generated by " +
			"internal/settings_schema from the loader's types, whose test fails until the committed file matches.",
	},
	{
		path:             "documentation/generated/Cohere.schema.json",
		ceilingKilobytes: 90,
		reason: "The website's copy of the settings schema, vendored by the site at a pinned commit; its " +
			"generator, internal/documentation_data, is Go.",
	},
	{
		path:             "schema/CohereOutput.schema.json",
		ceilingKilobytes: 95,
		reason: "The contract `cohere --json` writes to, published for programs that read it and held to the output " +
			"types by TestOutputSchemaMatchesTheTypes, so it grows by a field each time the output does.",
	},
	{
		path:             "internal/typescript_language/rules/tailwind/collapse/framework_suggestions_part_1_table.go",
		ceilingKilobytes: 60,
		reason: "Part 1 of Tailwind 4.3.3's suggestion recipes, from which BuildClassList rebuilds getClassList() at " +
			"run time, enumerated by Node against the framework, which a Go build does not have.",
	},
	{
		path:             "libraries/typescript_shim/ast/shim_part_2.go",
		ceilingKilobytes: 60,
		reason: "Part 2 of the aliases re-exporting typescript-go's internal ast package, which cohere cannot import " +
			"otherwise, generated by internal/types/tools/generate_shims, since a Go build runs no generator.",
	},
	{
		path:             "internal/typescript_language/rules/tailwind/collapse/framework_root_properties_table.go",
		ceilingKilobytes: 60,
		reason: "Every property a Tailwind 4.3.3 functional root's classes declare, the bound the collapse rules " +
			"hold a class they cannot compile to, enumerated by Node against the framework, which a Go build does " +
			"not have.",
	},
	{
		path:             "internal/go_language/rules/vet/std_version/symbols_part_2_generated.go",
		ceilingKilobytes: 60,
		reason: "Part 2 of the standard library's symbols with their versions, which the std_version port reads in " +
			"place of x/tools' internal manifest, written from `$GOROOT/api` up to go.mod's pin so it is the same " +
			"under any toolchain.",
	},
	{
		path:             "libraries/typescript_shim/ast/shim_part_1.go",
		ceilingKilobytes: 60,
		reason: "Part 1 of the aliases re-exporting typescript-go's internal ast package, which cohere cannot import " +
			"otherwise, generated by internal/types/tools/generate_shims, since a Go build runs no generator.",
	},
}

// A test file past 2,000 lines, a fixture past 50 KB, and a test package whose fixtures add up past 50 KB each ask
// whether they are the right test, and pass only listed with the reason their size is the point (#ch4b1dj, Kirk's
// litmus in #1mcvp3r). The lines are a question rather than a ceiling: the answer is to delete the test, cut it to
// the cases that matter, generate its input, or keep it with its reason, never to split it, which is why a package's
// fixtures are summed, so one fixture cut into parts asks the same question it did whole.
//
// A test file is any `*_test.go`, and any Swift source under a directory named Tests, Swift's convention for its test
// targets. A fixture is any file under a directory named testdata, and any other file under a Tests directory; its
// package is the first such directory on its path, so nested data counts toward the package that owns it.
//
// Every other data file past 50 KB is product data this file names, with a ceiling and a reason. Product data is what
// the binary embeds or ships and reads as it stands; it may be large, but only on purpose, so a data file over the bar
// that productDataFiles does not name fails, as does a named one past its ceiling, gone, or back under the bar, the way
// a dead suppression fails. Hand-written source and documentation (handWrittenExtensions, with no "Code generated" or
// "DO NOT EDIT" in their opening lines) are left out: a large hand-written file is a review question, not this
// guard's. Generated code is data, and is listed.
//
// The walk is guard's gofmt_test.go's, and skips only what cohere does not own:
//   - the TypeScript submodule at libraries/typescript_go, which is upstream's;
//   - directories whose name begins with a dot: `.git`, and `.cache`, which holds snapshots and worktrees of other
//     trees, and Swift's `.build`, which is its build output, among them;
//   - node_modules, which is npm's.
func TestEveryTestFileAndFixturePastItsLineIsListedWithItsReason(test *testing.T) {
	test.Parallel()

	// This package sits three directories below the module root.
	module, absolutePathError := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}

	// A listed fixture has answered its question, so it leaves its package's sum, which asks about the rest. Were
	// it summed too, keeping one fixture would take a second reason for its package.
	listedFixturePaths := map[string]bool{}
	for _, entry := range listedFixtures {
		listedFixturePaths[entry.path] = true
	}

	var testFilesSeen int
	testFileLines := map[string]int64{}
	fixtureBytes := map[string]int64{}
	packageFixtureBytes := map[string]int64{}
	packageFixtureCounts := map[string]int64{}
	oversizedProductFiles := map[string]int64{}
	walkError := filepath.WalkDir(module, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() {
			if path != module && (path == filepath.Join(module, filepath.FromSlash(typescript_submodule.Path)) ||
				strings.HasPrefix(entry.Name(), ".") || entry.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		// A symbolic link's size is its target's name, and what it points at is walked where it lives, if cohere
		// owns it.
		if !entry.Type().IsRegular() {
			return nil
		}
		relative, relativeError := filepath.Rel(module, path)
		if relativeError != nil {
			return relativeError
		}
		relative = filepath.ToSlash(relative)
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		if directory := fixtureDirectory(relative); directory != "" {
			testFilesSeen++
			if information.Size() > sizeLimitBytes {
				fixtureBytes[relative] = information.Size()
			}
			if !listedFixturePaths[relative] {
				packageFixtureBytes[directory] += information.Size()
				packageFixtureCounts[directory]++
			}
			return nil
		}
		if isTestFile(relative) {
			testFilesSeen++
			// A file has no more lines than bytes, so only one longer than the line in bytes is read.
			if information.Size() <= testFileLimitLines {
				return nil
			}
			contents, readError := os.ReadFile(path)
			if readError != nil {
				return readError
			}
			if lines := lineCount(contents); lines > testFileLimitLines {
				testFileLines[relative] = lines
			}
			return nil
		}
		if information.Size() > sizeLimitBytes {
			oversizedProductFiles[relative] = information.Size()
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	// A walk that found no test file examined nothing, and its clean answer would mean nothing.
	if testFilesSeen == 0 {
		test.Fatal("found no test file and no file under testdata, so a clean answer would mean nothing")
	}

	askEach(
		test,
		"%d test files disagree with listedTestFiles. One past 2,000 lines asks whether it is the right test: "+
			"delete it, cut it to the cases that matter, generate its input in the test, or list it with the "+
			"reason its length is the point; splitting it answers nothing",
		"listedTestFiles",
		listedTestFiles,
		testFileLines,
		func(_ string, lines int64) string { return fmt.Sprintf("%d lines", lines) },
	)
	askEach(
		test,
		"%d fixtures disagree with listedFixtures. One past 50 KB asks whether it is the right test: delete it, "+
			"cut it to the cases that matter, generate it in the test, or list it with the reason its size is the "+
			"point; splitting it answers nothing",
		"listedFixtures",
		listedFixtures,
		fixtureBytes,
		func(_ string, size int64) string { return fmt.Sprintf("%d bytes", size) },
	)
	oversizedPackages := map[string]int64{}
	for directory, size := range packageFixtureBytes {
		if size > sizeLimitBytes {
			oversizedPackages[directory] = size
		}
	}
	askEach(
		test,
		"%d test packages disagree with listedFixturePackages. Fixtures adding up past 50 KB ask the same question "+
			"of their package, so cutting one into parts cannot quiet it: delete, cut or generate them, or list the "+
			"package with the reason their size is the point",
		"listedFixturePackages",
		listedFixturePackages,
		oversizedPackages,
		func(directory string, size int64) string {
			return fmt.Sprintf("%d bytes in %d fixtures", size, packageFixtureCounts[directory])
		},
	)

	var problems []string
	listed := map[string]bool{}
	for _, entry := range productDataFiles {
		listed[entry.path] = true
		size, oversized := oversizedProductFiles[entry.path]
		switch {
		case !oversized:
			problems = append(problems, entry.path+" is listed, but is gone or no longer over 50 KB; remove its entry")
		case size > entry.ceilingKilobytes*1024:
			problems = append(problems, fmt.Sprintf(
				"%s is %d KB, past its ceiling of %d KB; look at it again, then its ceiling and reason",
				entry.path,
				kilobytesRoundedUp(size),
				entry.ceilingKilobytes,
			))
		}
	}
	for path, size := range oversizedProductFiles {
		if listed[path] {
			continue
		}
		handWritten, handWrittenError := isHandWritten(filepath.Join(module, filepath.FromSlash(path)))
		if handWrittenError != nil {
			test.Fatal(handWrittenError)
		}
		if !handWritten {
			problems = append(problems, fmt.Sprintf(
				"%s is %d KB and not listed in productDataFiles; make it smaller, "+
					"or list it with a ceiling and the reason it is committed",
				path,
				kilobytesRoundedUp(size),
			))
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		test.Errorf(
			"%d product files over 50 KB disagree with productDataFiles:\n  %s",
			len(problems),
			strings.Join(problems, "\n  "),
		)
	}
}

// fixtureDirectory is the directory holding a fixture's package's fixtures, the first testdata directory on its
// module-relative path, or failing that the first Tests directory unless the file is Swift source, which there is a
// test file. It is empty for a file that is no fixture.
func fixtureDirectory(relative string) string {
	directories := strings.Split(relative, "/")
	directories = directories[:len(directories)-1]
	if index := slices.Index(directories, "testdata"); index >= 0 {
		return strings.Join(directories[:index+1], "/")
	}
	if index := slices.Index(directories, "Tests"); index >= 0 && !strings.HasSuffix(relative, ".swift") {
		return strings.Join(directories[:index+1], "/")
	}
	return ""
}

// isTestFile reports whether a module-relative path that is no fixture is a test file: Go's `*_test.go`, or Swift
// source under a Tests directory.
func isTestFile(relative string) bool {
	directories := strings.Split(relative, "/")
	return strings.HasSuffix(relative, "_test.go") ||
		(strings.HasSuffix(relative, ".swift") && slices.Contains(directories[:len(directories)-1], "Tests"))
}

// lineCount is how many lines a file holds, counting a last line with no newline, as an editor shows them.
func lineCount(contents []byte) int64 {
	lines := int64(bytes.Count(contents, []byte("\n")))
	if len(contents) > 0 && contents[len(contents)-1] != '\n' {
		lines++
	}
	return lines
}

// askEach fails the test on every measured path its list does not name, largest first, and on every listed path no
// longer measured, being gone or back under its line, or listed with no reason, so a list never keeps an answer to a
// question nobody asks any more. measured holds only what is past the line; question takes the count of disagreements.
func askEach(
	test *testing.T,
	question string,
	listName string,
	listed []listedTestFile,
	measured map[string]int64,
	describe func(path string, measure int64) string,
) {
	test.Helper()

	listedPaths := map[string]bool{}
	var stale []string
	for _, entry := range listed {
		listedPaths[entry.path] = true
		if _, past := measured[entry.path]; !past {
			stale = append(stale, fmt.Sprintf(
				"%s is listed in %s, but is gone or back under the line; remove its entry",
				entry.path,
				listName,
			))
		}
		if strings.TrimSpace(entry.reason) == "" {
			stale = append(stale, fmt.Sprintf(
				"%s is listed in %s with no reason; say why its size is the point",
				entry.path,
				listName,
			))
		}
	}
	unlisted := make([]string, 0, len(measured))
	for path := range measured {
		if !listedPaths[path] {
			unlisted = append(unlisted, path)
		}
	}
	slices.SortFunc(unlisted, func(left, right string) int {
		return cmp.Or(cmp.Compare(measured[right], measured[left]), strings.Compare(left, right))
	})
	lines := make([]string, 0, len(unlisted)+len(stale))
	for _, path := range unlisted {
		lines = append(lines, fmt.Sprintf("%s (%s)", path, describe(path, measured[path])))
	}
	slices.Sort(stale)
	lines = append(lines, stale...)
	if len(lines) > 0 {
		test.Errorf(question+":\n  %s", len(lines), strings.Join(lines, "\n  "))
	}
}

// isHandWritten reports whether a file is source or documentation a person writes: one of handWrittenExtensions whose
// opening lines carry no generated header, matched without regard to case, since generators write "Do not edit" too.
func isHandWritten(path string) (bool, error) {
	if !slices.Contains(handWrittenExtensions, filepath.Ext(path)) {
		return false, nil
	}
	// Read whole, since only files over the bar that no entry names reach here, a few dozen of them.
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return false, readError
	}
	lines := strings.SplitN(string(contents[:min(len(contents), generatedHeaderBytes)]), "\n", generatedHeaderLines+1)
	for _, line := range lines[:min(len(lines), generatedHeaderLines)] {
		lowered := strings.ToLower(line)
		if strings.Contains(lowered, "code generated") || strings.Contains(lowered, "do not edit") {
			return false, nil
		}
	}
	return true, nil
}

// kilobytesRoundedUp is a size in whole KB, rounded up, so a file one byte past the bar reads as 51 KB rather than 50.
func kilobytesRoundedUp(size int64) int64 {
	return (size + 1023) / 1024
}
