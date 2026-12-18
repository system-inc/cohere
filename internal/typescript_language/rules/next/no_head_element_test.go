package next

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

func TestNoHeadElementReports(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		source   string
	}{
		{
			name:     "paired head",
			fileName: "pages/Index.tsx",
			source:   `export const C = () => <head><title>x</title></head>;`,
		},
		{
			name:     "self closing head",
			fileName: "components/Shell.tsx",
			source:   `export const C = () => <div><head /></div>;`,
		},
		{
			// The exemption is a substring test on the whole path, so a directory merely named
			// something-app does not exempt. Pinned because tightening it to a segment test would
			// silently change which files run.
			name:     "a directory whose name ends in app",
			fileName: "src/myapp2/Shell.tsx",
			source:   `export const C = () => <head><title>x</title></head>;`,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoHeadElement, testCase.fileName, testCase.source)
			rule_testing.ExpectFindings(test, result, messageNoHeadElement.Id)
		})
	}
}

func TestNoHeadElementIsSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		source   string
	}{
		{
			// The App Router owns the document shell, so upstream skips the whole file.
			name:     "inside an app directory",
			fileName: "app/(os-layout)/Page.tsx",
			source:   `export const C = () => <head><title>x</title></head>;`,
		},
		{
			name:     "app directory deeper in the path",
			fileName: "projects/www/app/Shell.tsx",
			source:   `export const C = () => <head><title>x</title></head>;`,
		},
		{
			// The Head component is the replacement the rule pushes toward and must never itself
			// report. Capitalisation is the whole difference, so this is the case a text-only
			// comparison would get wrong.
			name:     "the next/head component",
			fileName: "components/Shell.tsx",
			source: `import Head from 'next/head';
export const C = () => <Head><title>x</title></Head>;`,
		},
		{
			name:     "no head at all",
			fileName: "components/Shell.tsx",
			source:   `export const C = () => <div><h1>x</h1></div>;`,
		},
		{
			name:     "member expression name",
			fileName: "components/Shell.tsx",
			source:   `export const C = () => <Foo.head />;`,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoHeadElement, testCase.fileName, testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// The rule hands next_js the file's path from the project root (#cqzwpnc): IsInApplicationDirectory tests for
// `app/`, which a checkout folder named like www-connected-app holds, and a planted root there must judge as the
// plain root does.
func TestNoHeadElementJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectTheSameWhereverTheProjectSits(
		test,
		NoHeadElement,
		[]string{"/work/www-connected-app", "/work/app/project"},
		"/pages/Index.tsx",
		"export const C = () => <head><title>x</title></head>;\n",
		rule.Given[rule.NoOptions]{},
		true,
	)
	rule_testing.ExpectTheSameWhereverTheProjectSits(
		test,
		NoHeadElement,
		[]string{"/work/www-connected-app", "/work/app/project"},
		"/app/Layout.tsx",
		"export const C = () => <head><title>x</title></head>;\n",
		rule.Given[rule.NoOptions]{},
		false,
	)
}
