package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const forbiddenImportFile = "/repository/source/components/Thing.tsx"

func TestNetworkNoForbiddenImportFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
		wantIds    []string
	}{
		{
			"tanstack react-query", forbiddenImportFile,
			"import { useQuery } from '@tanstack/react-query';\nexport const Use = useQuery;\n",
			[]string{"noDirectTanStackQuery"},
		},
		{
			"apollo client", forbiddenImportFile,
			"import { gql } from '@apollo/client';\nexport const Use = gql;\n",
			[]string{"noDirectApollo"},
		},
		// A prefix match, so every package in the scope is caught rather than only the entry point.
		{
			"another apollo package", forbiddenImportFile,
			"import { onError } from '@apollo/client/link/error';\nexport const Use = onError;\n",
			[]string{"noDirectApollo"},
		},
		{
			"tanstack in an ordinary component", "/repository/app/_components/Panel.tsx",
			"import { useQuery } from '@tanstack/react-query';\nexport const Use = useQuery;\n",
			[]string{"noDirectTanStackQuery"},
		},
		// A Providers.tsx has no exemption by name, so it is an ordinary file.
		{
			"tanstack inside a Providers.tsx", "/repository/app/Providers.tsx",
			"import { QueryClient } from '@tanstack/react-query';\nexport const Use = QueryClient;\n",
			[]string{"noDirectTanStackQuery"},
		},
		// A file named after NetworkService outside its module is not NetworkService.
		{
			"tanstack in a file merely named after NetworkService", "/repository/app/_services/MyNetworkService.ts",
			"import { useQuery } from '@tanstack/react-query';\nexport const Use = useQuery;\n",
			[]string{"noDirectTanStackQuery"},
		},
		// NetworkService's module keeps its reads and writes on its own store, so TanStack has no
		// home there either. The module spans internal/ and a vendored Structure folder too.
		{
			"tanstack inside NetworkService.ts", "/repository/source/services/network/NetworkService.ts",
			"import { QueryClient } from '@tanstack/react-query';\nexport const Use = QueryClient;\n",
			[]string{"noDirectTanStackQuery"},
		},
		{
			"tanstack inside NetworkService's provider",
			"/repository/source/services/network/NetworkServiceProvider.tsx",
			"import { QueryClientProvider } from '@tanstack/react-query';\nexport const Use = QueryClientProvider;\n",
			[]string{"noDirectTanStackQuery"},
		},
		{
			"tanstack inside NetworkService's internal cache",
			"/repository/libraries/structure/source/services/network/internal/NetworkServiceCache.ts",
			"import { QueryClient } from '@tanstack/react-query';\nexport const Use = QueryClient;\n",
			[]string{"noDirectTanStackQuery"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.Run(test, NetworkNoForbiddenImport, testCase.fileName,
				testCase.sourceText), testCase.wantIds...)
		})
	}
}

func TestNetworkNoForbiddenImportStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		{
			"the hook a page reads its API with", forbiddenImportFile,
			"import { useApiRead } from '@structure/source/api/functions/hooks/useApiRead';\n" +
				"export const Use = useApiRead;\n",
		},
		// The apollo exemption is deliberately absent, so this is the boundary: the prefix must be
		// the scope rather than any occurrence of the word.
		{
			"a package merely containing the word apollo", forbiddenImportFile,
			"import { thing } from 'apollo-helpers';\nexport const Use = thing;\n",
		},
		// The query library alone keeps a cache of what was read, so its scope's other packages are no concern here.
		{
			"another tanstack package", forbiddenImportFile,
			"import { useReactTable } from '@tanstack/react-table';\nexport const Use = useReactTable;\n",
		},
		// A project with a GraphQL generator of its own has this import, and neither library offers another way.
		{
			"graphql from a generated path", forbiddenImportFile,
			"import { graphql } from '../generated/graphql';\nexport const Use = graphql;\n",
		},
		{"no imports at all", forbiddenImportFile, "export const Value = 1;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.Run(test, NetworkNoForbiddenImport, testCase.fileName,
				testCase.sourceText))
		})
	}
}

// What a finding says to use is what the project has: Structure's Api hooks, imported yet or not, the NetworkService of
// a Structure too old to have both, where a file imports it, or no module, whichever others are there.
func TestNetworkNoForbiddenImportNamesWhatTheProjectHas(test *testing.T) {
	test.Parallel()

	const subject = "source/Panel.tsx"
	const apiHooks = "A page reads its API with `useApiRead` (`" + apiReadHookModule + "`), whose responses " +
		"NetworkService caches and shares, and writes with `useApiWrite` (`" + apiWriteHookModule + "`). "
	const service = "A page sends its requests through Structure's `networkService` (`" + requestServiceModule + "`). "
	const apolloCost = "Apollo adds a client and a cache of its own, which nothing else on the page reads or " +
		"invalidates."
	const secondCache = "TanStack Query adds a client and a cache of its own, so its data goes stale apart from " +
		"everything else on the page."
	const besideTheService = "The page's other reads and writes go through it, and a query written beside it is one " +
		"it knows nothing of."

	for name, project := range map[string]struct {
		modules  []string
		imports  string
		apollo   string
		tanStack string
	}{
		"with both Api hooks": {[]string{apiReadHookModule, apiWriteHookModule, requestServiceModule},
			requestServiceModule, apiHooks + apolloCost, apiHooks + secondCache},
		"with a Structure before the Api hooks": {[]string{requestServiceModule}, requestServiceModule,
			service + apolloCost, service + besideTheService},
		"with the Read hook alone": {[]string{apiReadHookModule, requestServiceModule}, requestServiceModule,
			service + apolloCost, service + besideTheService},
		"with the Write hook alone": {[]string{apiWriteHookModule, requestServiceModule}, requestServiceModule,
			service + apolloCost, service + besideTheService},
		"with both Api hooks and no import of any": {[]string{apiReadHookModule, apiWriteHookModule}, "",
			apiHooks + apolloCost, apiHooks + secondCache},
		"with a NetworkService no file imports": {[]string{requestServiceModule}, "", apolloCost, secondCache},
		"with a Structure of neither":           {[]string{linkModule}, linkModule, apolloCost, secondCache},
		"without Structure's modules":           {nil, "", apolloCost, secondCache},
	} {
		for library, row := range map[string]struct{ source, id, want string }{
			"Apollo": {"import { gql } from '@apollo/client';\nexport const Use = gql;\n",
				"noDirectApollo", "This imports Apollo. " + project.apollo},
			"TanStack Query": {"import { useQuery } from '@tanstack/react-query';\nexport const Use = useQuery;\n",
				"noDirectTanStackQuery", "This imports @tanstack/react-query. " + project.tanStack},
		} {
			test.Run(name+"/"+library, func(test *testing.T) {
				test.Parallel()
				files := unimportedStructure(subject, row.source, project.modules...)
				if project.imports != "" {
					files["source/Other.ts"] = "import '" + project.imports + "';\n"
				}
				result := rule_testing.RunTypedFiles(test, NetworkNoForbiddenImport, files, subject)
				rule_testing.ExpectFindings(test, result, row.id)
				if said := result.Diagnostics[0].Message.Description; said != row.want {
					test.Errorf("said %q, want %q", said, row.want)
				}
			})
		}
	}
}
