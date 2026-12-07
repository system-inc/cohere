package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// kebabCaseFolderNameAtProject is the rule's options as a run rooted at `/project` decodes them.
var kebabCaseFolderNameAtProject = ProjectRootOptions{ProjectRoot: "/project"}

// kebabCaseFolderNameFinding is the full text the rule reports for folder, asking for replacement.
func kebabCaseFolderNameFinding(folder string, replacement string) string {
	return `Folder name "` + folder + `" is not kebab-case. Use "` + replacement + `" instead. A folder's name is ` +
		"read on every import line and every path, and one spelling for every folder, lowercase words joined by " +
		"hyphens as `net-worth` is, means nobody guesses which of `markdown_blocks`, `markdownBlocks` and " +
		"`markdown-blocks` a folder uses."
}

// Each flagged file is reported once, at its start, naming its outermost folder that is not kebab-case and the
// kebab-case spelling it asks for.
func TestConsistencyRequireKebabCaseFolderNameFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName    string
		folder      string
		replacement string
	}{
		{"/project/adamic/markdown_blocks/Heading.ts", "markdown_blocks", "markdown-blocks"},
		{"/project/source/serviceTypes/Thing.ts", "serviceTypes", "service-types"},
		{"/project/source/ProfileImages/Thing.tsx", "ProfileImages", "profile-images"},
		{"/project/source/URLSession/Thing.ts", "URLSession", "url-session"},
		{"/project/source/oauth2Client/Thing.ts", "oauth2Client", "oauth2-client"},
		{"/project/source/Components/Thing.tsx", "Components", "components"},
		{"/project/source/net--worth/Thing.ts", "net--worth", "net-worth"},
		{"/project/source/-drafts/Thing.ts", "-drafts", "drafts"},
		{"/project/source/text_formatOptions/Thing.mts", "text_formatOptions", "text-format-options"},
		// A route group's name inside its parentheses is judged, and the parentheses stay.
		{"/project/app/(mainLayout)/page.tsx", "(mainLayout)", "(main-layout)"},
		{"/project/app/(main_layout)/about/page.tsx", "(main_layout)", "(main-layout)"},
		// A private folder's name after its underscore is the project's own, and the underscore stays.
		{"/project/app/_formFields/Thing.tsx", "_formFields", "_form-fields"},
		{"/project/app/_form_fields/Thing.tsx", "_form_fields", "_form-fields"},
		// A folder inside an App Router folder is still the project's.
		{"/project/app/[id]/netWorth/page.tsx", "netWorth", "net-worth"},
		// A folder inside a dot folder is still the project's.
		{"/project/.storybook/Decorators/Theme.tsx", "Decorators", "decorators"},
		// A dotted folder is a route handler's URL only where the program shows the handler, and this harness hands
		// no program, so its dot is reported.
		{"/project/source/products.csv/Thing.ts", "products.csv", "products-csv"},
		{"/project/app/api/products.csv/route.ts", "products.csv", "products-csv"},
		// Two folders that fail are one finding, for the outermost.
		{"/project/markdown_blocks/serviceTypes/Thing.ts", "markdown_blocks", "markdown-blocks"},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequireKebabCaseFolderName,
				testCase.fileName,
				"export const Value = 1;\n",
				kebabCaseFolderNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, "folderNotKebabCase")
			want := kebabCaseFolderNameFinding(testCase.folder, testCase.replacement)
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
			if position := result.Diagnostics[0].Range; position.Pos() != 0 || position.End() != 0 {
				test.Errorf("finding at %d to %d, want zero width at the file's start", position.Pos(), position.End())
			}
		})
	}
}

// A dynamic segment whose parameter is not camelCase is reported with the camelCase parameter it asks for, its
// brackets kept.
func TestConsistencyRequireKebabCaseFolderNameAsksForACamelCaseParameter(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName    string
		folder      string
		replacement string
	}{
		{"/project/app/[entity_key]/page.tsx", "[entity_key]", "[entityKey]"},
		{"/project/app/[...Slug]/page.tsx", "[...Slug]", "[...slug]"},
		{"/project/app/[[...slug-path]]/page.tsx", "[[...slug-path]]", "[[...slugPath]]"},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequireKebabCaseFolderName,
				testCase.fileName,
				"export const Value = 1;\n",
				kebabCaseFolderNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, "parameterNotCamelCase")
			want := `Dynamic segment "` + testCase.folder + `" names its parameter in something other than ` +
				`camelCase. Use "` + testCase.replacement + `" instead. The name inside the brackets is the key ` +
				"the code reads off `params`, an identifier, and an identifier is camelCase."
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
		})
	}
}

// Kebab-case folders, App Router folders, a private folder with a kebab-case name, dot folders and a file's own name
// all pass. The baseline first: the same run on a snake_case folder reports, so a clean case below is clean for its
// own shape, not because the options or the harness judge nothing.
func TestConsistencyRequireKebabCaseFolderNameStaysSilent(test *testing.T) {
	test.Parallel()

	baseline := rule_testing.RunWithOptions(
		test,
		ConsistencyRequireKebabCaseFolderName,
		"/project/source/format_options/Thing.ts",
		"export const Value = 1;\n",
		kebabCaseFolderNameAtProject,
	)
	rule_testing.ExpectFindings(test, baseline, "folderNotKebabCase")

	cases := []string{
		"/project/source/workspace/Thing.ts",
		"/project/source/net-worth/by-payee/Thing.ts",
		"/project/source/social-media-v2/Thing.ts",
		"/project/source/v2/Thing.ts",
		"/project/source/2024/Thing.ts",
		// Run-together words are kebab-case: whether they are separated is another rule's question.
		"/project/source/formatoptions/Thing.ts",
		// A private folder whose name after the underscore is kebab-case.
		"/project/app/_components/Thing.tsx",
		"/project/app/_form-fields/Thing.tsx",
		// A dynamic segment whose parameter is camelCase, in each of its three spellings.
		"/project/app/[id]/page.tsx",
		"/project/app/[entityKey]/page.tsx",
		"/project/app/[...slugPath]/page.tsx",
		"/project/app/[[...slugPath]]/page.tsx",
		// A route group whose name inside its parentheses is kebab-case.
		"/project/app/(os-layout)/page.tsx",
		// The App Router folders told by their punctuation alone.
		"/project/app/(..)photoView/page.tsx",
		"/project/app/@modalSlot/page.tsx",
		// Dot folders, whose names a tool reads.
		"/project/.storybook/Preview.tsx",
		"/project/.github/workflows/Thing.ts",
		// A file's own name is not a folder.
		"/project/source/FormatOptions.ts",
		"/project/format_options.ts",
	}
	for _, fileName := range cases {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequireKebabCaseFolderName,
				fileName,
				"export const Value = 1;\n",
				kebabCaseFolderNameAtProject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// Only the project's own folders are judged: not the checkout's name, not a file outside the root, and nothing
// below node_modules, even under a folder of the project's that fails.
func TestConsistencyRequireKebabCaseFolderNameJudgesOnlyTheProjectsFolders(test *testing.T) {
	test.Parallel()

	inside := rule_testing.RunWithOptions(
		test,
		ConsistencyRequireKebabCaseFolderName,
		"/checkouts/Go_Engine/source/format_options/Thing.ts",
		"export const Value = 1;\n",
		ProjectRootOptions{ProjectRoot: "/checkouts/Go_Engine"},
	)
	rule_testing.ExpectFindings(test, inside, "folderNotKebabCase")

	cases := []struct {
		projectRoot string
		fileName    string
	}{
		{"/checkouts/Go_Engine", "/checkouts/Go_Engine/source/Thing.ts"},
		{"/checkouts/Go_Engine/", "/checkouts/Go_Engine/Thing.ts"},
		{"/project", "/elsewhere/format_options/Thing.ts"},
		// A sibling whose name starts with the root's is not inside it.
		{"/project", "/project_options/source/Thing.ts"},
		{"/project", "/project/node_modules/SomePackage/format_options/index.ts"},
		{"/project", "/project/format_options/node_modules/somepackage/index.ts"},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequireKebabCaseFolderName,
				testCase.fileName,
				"export const Value = 1;\n",
				ProjectRootOptions{ProjectRoot: testCase.projectRoot},
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// kebabCaseFolderNameGoModule is a go.mod the Go-package fixtures stand their module on.
const kebabCaseFolderNameGoModule = "module example.com/fixture\n\ngo 1.24\n"

// kebabCaseFolderNameAtFixture is the rule's options as a run rooted at a fixture's own directory decodes them.
func kebabCaseFolderNameAtFixture(directory string) ProjectRootOptions {
	return ProjectRootOptions{ProjectRoot: directory}
}

// A folder that is a Go package, or sits inside one, is Go's build's to name, told from the tree on disk, so these run
// with a program. The plain TypeScript tree comes first, the baseline that reports, and the same folder name where the
// module or the Go file is missing is still reported with its fix.
func TestConsistencyRequireKebabCaseFolderNameLeavesAGoPackagesFoldersToGo(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		// subject is the file the rule is run on, and replacement the name it asks for, empty for none.
		subject     string
		replacement string
	}{
		{
			name: "a plain TypeScript tree",
			files: map[string]string{
				"markdown_blocks/Heading.ts": "export const Value = 1;\n",
			},
			subject:     "markdown_blocks/Heading.ts",
			replacement: "markdown-blocks",
		},
		{
			name: "a Go package's own folder",
			files: map[string]string{
				"go.mod":                     kebabCaseFolderNameGoModule,
				"markdown_blocks/blocks.go":  "package markdown_blocks\n",
				"markdown_blocks/Heading.ts": "export const Value = 1;\n",
			},
			subject: "markdown_blocks/Heading.ts",
		},
		{
			name: "a folder inside a Go package",
			files: map[string]string{
				"go.mod":                           kebabCaseFolderNameGoModule,
				"parser/parser.go":                 "package parser\n",
				"parser/cases/format_options/x.ts": "export const Value = 1;\n",
			},
			subject: "parser/cases/format_options/x.ts",
		},
		{
			name: "a Go package's testdata of fixtures",
			files: map[string]string{
				"go.mod":                                 kebabCaseFolderNameGoModule,
				"text_rules/rules.go":                    "package text_rules\n",
				"text_rules/testdata/Cases_A/Heading.ts": "export const Value = 1;\n",
			},
			subject: "text_rules/testdata/Cases_A/Heading.ts",
		},
		{
			name: "Go files in no module",
			files: map[string]string{
				"markdown_blocks/blocks.go":  "package markdown_blocks\n",
				"markdown_blocks/Heading.ts": "export const Value = 1;\n",
			},
			subject:     "markdown_blocks/Heading.ts",
			replacement: "markdown-blocks",
		},
		{
			name: "a module's folder that holds no Go",
			files: map[string]string{
				"go.mod":                     kebabCaseFolderNameGoModule,
				"markdown_blocks/Heading.ts": "export const Value = 1;\n",
			},
			subject:     "markdown_blocks/Heading.ts",
			replacement: "markdown-blocks",
		},
		{
			name: "a Go package below the folder that fails",
			files: map[string]string{
				"go.mod":                            kebabCaseFolderNameGoModule,
				"markdown_blocks/parser/parser.go":  "package parser\n",
				"markdown_blocks/parser/Heading.ts": "export const Value = 1;\n",
			},
			subject:     "markdown_blocks/parser/Heading.ts",
			replacement: "markdown-blocks",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithOptionsFor(
				test,
				ConsistencyRequireKebabCaseFolderName,
				testCase.files,
				testCase.subject,
				kebabCaseFolderNameAtFixture,
			)
			if testCase.replacement == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "folderNotKebabCase")
			want := `Use "` + testCase.replacement + `" instead.`
			if got := result.Diagnostics[0].Message.Description; !strings.Contains(got, want) {
				test.Errorf("message = %q, want it to ask %s", got, want)
			}
		})
	}
}

// A dotted folder below an `app` folder that directly holds a route handler answers at a URL named for it, so a
// kebab-case name and one extension pass. The baseline first: the same folder holding no handler reports. These run
// with a program, since whether the folder holds a handler is read from the tree.
func TestConsistencyRequireKebabCaseFolderNameLetsARouteHandlerFolderCarryAnExtension(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		// subject is the file the rule is run on, and replacement the name it asks for, empty for none.
		subject     string
		replacement string
	}{
		{
			name:        "a dotted App Router folder holding no route handler",
			files:       map[string]string{"app/api/products.csv/Feed.ts": "export const Value = 1;\n"},
			subject:     "app/api/products.csv/Feed.ts",
			replacement: "products-csv",
		},
		{
			name:    "a route handler serving a file",
			files:   map[string]string{"app/api/products.csv/route.ts": "export const Value = 1;\n"},
			subject: "app/api/products.csv/route.ts",
		},
		{
			name:    "a route handler written in TSX",
			files:   map[string]string{"app/ip-addresses/me.json/route.tsx": "export const Value = 1;\n"},
			subject: "app/ip-addresses/me.json/route.tsx",
		},
		{
			name: "a file beside a route handler",
			files: map[string]string{
				"app/api/shared-workers/web-socket-shared-worker.js/route.ts":  "export const Value = 1;\n",
				"app/api/shared-workers/web-socket-shared-worker.js/Script.ts": "export const Value = 1;\n",
			},
			subject: "app/api/shared-workers/web-socket-shared-worker.js/Script.ts",
		},
		{
			name:        "a route handler's folder whose name is not kebab-case",
			files:       map[string]string{"app/api/Products.CSV/route.ts": "export const Value = 1;\n"},
			subject:     "app/api/Products.CSV/route.ts",
			replacement: "products.csv",
		},
		{
			name:        "a route handler's folder in snake_case",
			files:       map[string]string{"app/api/product_feed.csv/route.ts": "export const Value = 1;\n"},
			subject:     "app/api/product_feed.csv/route.ts",
			replacement: "product-feed.csv",
		},
		{
			name:        "a route handler's folder with two extensions",
			files:       map[string]string{"app/api/products.csv.gz/route.ts": "export const Value = 1;\n"},
			subject:     "app/api/products.csv.gz/route.ts",
			replacement: "products-csv-gz",
		},
		{
			name:        "a route handler outside an App Router tree",
			files:       map[string]string{"source/products.csv/route.ts": "export const Value = 1;\n"},
			subject:     "source/products.csv/route.ts",
			replacement: "products-csv",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithOptionsFor(
				test,
				ConsistencyRequireKebabCaseFolderName,
				testCase.files,
				testCase.subject,
				kebabCaseFolderNameAtFixture,
			)
			if testCase.replacement == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "folderNotKebabCase")
			want := `Use "` + testCase.replacement + `" instead.`
			if got := result.Diagnostics[0].Message.Description; !strings.Contains(got, want) {
				test.Errorf("message = %q, want it to ask %s", got, want)
			}
		})
	}
}

// kebabCaseFolderNameFingerprintOf is the rule's program fingerprint over a fixture rooted at its own directory, read
// through the Program the walk hands the rule, viewed under its own reads.
func kebabCaseFolderNameFingerprintOf(test *testing.T, files map[string]string, subject string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ConsistencyRequireKebabCaseFolderName
	probe.Run = func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		fingerprint = ConsistencyRequireKebabCaseFolderName.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, subject, kebabCaseFolderNameAtFixture)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is the Go packages among the folders a verdict reads and the dotted App Router folders holding a
// route handler, proven both ways: the failing folder becoming a package or a handler joining a dotted folder moves it,
// and an edit that changes neither leaves it, so the findings cache replays across it.
func TestConsistencyRequireKebabCaseFolderNameFingerprintsTheGoPackagesItReads(test *testing.T) {
	test.Parallel()
	const subject = "markdown_blocks/Heading.ts"
	base := map[string]string{
		"go.mod":                       kebabCaseFolderNameGoModule,
		"markdown_blocks/Heading.ts":   "export const Value = 1;\n",
		"source/Other.ts":              "export const Other = 1;\n",
		"app/api/products.csv/Feed.ts": "export const Value = 1;\n",
	}
	edited := func(changes map[string]string) map[string]string {
		files := map[string]string{}
		for name, contents := range base {
			files[name] = contents
		}
		for name, contents := range changes {
			files[name] = contents
		}
		return files
	}
	original := kebabCaseFolderNameFingerprintOf(test, base, subject)

	moves := map[string]map[string]string{
		"the failing folder becoming a Go package": edited(map[string]string{
			"markdown_blocks/blocks.go": "package markdown_blocks\n",
		}),
		"a route handler joining a dotted App Router folder": edited(map[string]string{
			"app/api/products.csv/route.ts": "export const Value = 1;\n",
		}),
	}
	for name, files := range moves {
		if kebabCaseFolderNameFingerprintOf(test, files, subject) == original {
			test.Errorf("%s left the fingerprint unchanged, so a stale finding would replay", name)
		}
	}

	holds := map[string]map[string]string{
		"a Go file in a folder no verdict reads": edited(map[string]string{"source/source.go": "package source\n"}),
		"an edit to the subject":                 edited(map[string]string{subject: "export const Value = 2;\n"}),
		"a route handler in a folder with no dot": edited(map[string]string{
			"app/api/health/route.ts": "export const Value = 1;\n",
		}),
	}
	for name, files := range holds {
		if kebabCaseFolderNameFingerprintOf(test, files, subject) != original {
			test.Errorf("%s moved the fingerprint, so the findings cache walks a file whose verdict cannot change",
				name)
		}
	}
}

// Reading the tree with a fingerprint keeps the rule in the findings cache's derived class, replayed while the
// fingerprint holds, rather than walked on every file of every run.
func TestConsistencyRequireKebabCaseFolderNameStaysCached(test *testing.T) {
	test.Parallel()
	entry := rule_testing.EntryOf(test, ConsistencyRequireKebabCaseFolderName)
	_, _, _, derived, uncacheable := program.CacheClasses([]rule.Entry{entry})
	if len(derived) != 1 || len(uncacheable) != 0 {
		test.Errorf("the rule is in %d derived and %d uncacheable, want the derived class alone", len(derived),
			len(uncacheable))
	}
}

// With no project root, nothing is judged, rather than the whole path judged against a guess. Run bound, so the docs
// capture never shows a file in a failing folder as a clean example.
func TestConsistencyRequireKebabCaseFolderNameJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()

	unconfigured := rule.Bind(ConsistencyRequireKebabCaseFolderName, rule.Given[ProjectRootOptions]{})
	result := rule_testing.RunBound(test, unconfigured, "/project/format_options/Thing.ts", "export const Value = 1;\n")
	rule_testing.ExpectClean(test, result)
}

// The registration's decoder takes the root a run discovered for a bare severity, and refuses any option element and
// a base that knows no root.
func TestConsistencyRequireKebabCaseFolderNameDecodesTheRunsRoot(test *testing.T) {
	test.Parallel()

	var entry rule.Entry
	for _, registered := range rule.Registered() {
		if registered.Name == ConsistencyRequireKebabCaseFolderName.Name {
			entry = registered
		}
	}
	if entry.Bind == nil {
		test.Fatalf("%s is not registered with a decoder", ConsistencyRequireKebabCaseFolderName.Name)
	}
	bound, bindError := entry.Bind(nil, rule.OptionsBase{ProjectRoot: "/checkouts/Go_Engine"})
	if bindError != nil {
		test.Fatalf("binding at a root: %v", bindError)
	}
	inside := rule_testing.RunBound(
		test,
		bound,
		"/checkouts/Go_Engine/json_lines/Thing.ts",
		"export const Value = 1;\n",
	)
	rule_testing.ExpectFindings(test, inside, "folderNotKebabCase")
	atRoot := rule_testing.RunBound(test, bound, "/checkouts/Go_Engine/source/Thing.ts", "export const Value = 1;\n")
	rule_testing.ExpectClean(test, atRoot)

	if _, elementError := entry.Bind([]byte(`{}`), rule.OptionsBase{ProjectRoot: "/project"}); elementError == nil {
		test.Error("an option element decoded, and the rule takes none")
	}
	if _, rootError := entry.Bind(nil, rule.OptionsBase{}); rootError == nil {
		test.Error("a base with no project root decoded, and the rule would judge against a guess")
	}
}
