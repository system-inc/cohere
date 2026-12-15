package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const optionsDeclarations = "import { networkService } from './NetworkService.ts';\n" +
	"declare const Document: unknown;\n" +
	"type InferUseGraphQlQueryOptions<T> = { enabled?: boolean; document?: T };\n" +
	"type InferUseGraphQlMutationOptions<T> = { onSuccess?: () => void; document?: T };\n" +
	"type OtherOptionsType = { enabled?: boolean };\n" +
	"type UserQueryVariablesType = { identifier: string };\n"

const optionsFile = "/repository/source/api/UserRequest.ts"

func TestNetworkRequireHookOptionsParameterFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"a query hook with no parameters at all",
			"export function useUserRequest() {\n    return networkService.useGraphQlQuery(Document);\n}\n",
			[]string{"missingOptionsParameter"},
		},
		{
			"a query hook whose only parameter is variables",
			"export function useUserRequest(variables: UserQueryVariablesType) {\n" +
				"    return networkService.useGraphQlQuery(Document, variables);\n}\n",
			[]string{"missingOptionsParameter"},
		},
		{
			"a mutation hook with no options parameter",
			"export function useSaveRequest() {\n    return networkService.useGraphQlMutation(Document);\n}\n",
			[]string{"missingOptionsParameter"},
		},
		{
			"an arrow hook with no options parameter",
			"export const useUserRequest = () => {\n    return networkService.useGraphQlQuery(Document);\n};\n",
			[]string{"missingOptionsParameter"},
		},
		// The signature promises control the call silently drops, which is the worse of the two
		// failures and why it has its own id.
		{
			"a query hook that accepts options and does not forward them",
			"export function useUserRequest(options?: InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document);\n}\n",
			[]string{"optionsParameterNotPassedThrough"},
		},
		{
			"a mutation hook that accepts options and does not forward them",
			"export function useSaveRequest(options?: InferUseGraphQlMutationOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlMutation(Document);\n}\n",
			[]string{"optionsParameterNotPassedThrough"},
		},
		// Forwarded at the wrong position. The option reaches the call and lands in the variables
		// slot, so it is dropped exactly as if it were never passed.
		{
			"options forwarded in the variables position of a three-argument query",
			"export function useUserRequest(variables: UserQueryVariablesType, " +
				"options?: InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, options, variables);\n}\n",
			[]string{"optionsParameterNotPassedThrough"},
		},
		{
			"an options parameter typed with something else",
			"export function useUserRequest(options?: OtherOptionsType) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, options);\n}\n",
			[]string{"incorrectOptionsParameterType"},
		},
		{
			"an untyped options parameter",
			"export function useUserRequest(options?: unknown) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, options);\n}\n",
			[]string{"incorrectOptionsParameterType"},
		},
		// A qualified type name is not accepted. Matching the last segment would let an import from
		// the wrong place satisfy a rule that exists to pin one specific generated type.
		{
			"an options parameter typed with a qualified name",
			"declare namespace Wrong { type InferUseGraphQlQueryOptions<T> = { document?: T } }\n" +
				"export function useUserRequest(options?: Wrong.InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, options);\n}\n",
			[]string{"incorrectOptionsParameterType"},
		},
		// Both defects at once: wrong type and never forwarded.
		{
			"a wrongly typed options parameter that is also not forwarded",
			"export function useUserRequest(options?: OtherOptionsType) {\n" +
				"    return networkService.useGraphQlQuery(Document);\n}\n",
			[]string{"incorrectOptionsParameterType", "optionsParameterNotPassedThrough"},
		},
		// Judged per call, not per hook. Two calls each missing options is two findings, and this
		// case fails if the rule collapses a hook to one verdict.
		{
			"a hook making two calls, neither given options",
			"export function useUserRequest() {\n" +
				"    networkService.useGraphQlQuery(Document);\n" +
				"    return networkService.useGraphQlMutation(Document);\n}\n",
			[]string{"missingOptionsParameter", "missingOptionsParameter"},
		},
		// A destructured last parameter has no single name, so it is not the options parameter and
		// the hook reads as having none.
		{
			"a destructured last parameter",
			"export function useUserRequest({ options }: " +
				"{ options?: InferUseGraphQlQueryOptions<typeof Document> }) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, options);\n}\n",
			[]string{"missingOptionsParameter"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.Run(test, NetworkRequireHookOptionsParameter, optionsFile,
				optionsDeclarations+testCase.sourceText), testCase.wantIds...)
		})
	}
}

func TestNetworkRequireHookOptionsParameterStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// The shape the rule asks for, in the three-argument query form.
		{
			"a query forwarding options third with variables second",
			"export function useUserRequest(variables: UserQueryVariablesType, " +
				"options?: InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, variables, options);\n}\n",
		},
		{
			"a query forwarding options third with undefined second",
			"export function useUserRequest(options?: InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, options);\n}\n",
		},
		// The position derivation's other branch: a query whose second argument already looks like
		// options is satisfied at position two. This is the case a fixed "options are third" rule
		// would report wrongly, so it is the boundary the derivation exists for.
		{
			"a query forwarding options second, with no variables",
			"export function useUserRequest(options?: InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, options);\n}\n",
		},
		{
			"a mutation forwarding options second",
			"export function useSaveRequest(options?: InferUseGraphQlMutationOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlMutation(Document, options);\n}\n",
		},
		// A hook adding its own defaults forwards everything the caller supplied. A rule accepting
		// only a bare identifier would report this correct code.
		{
			"options forwarded by spread into an object literal",
			"export function useUserRequest(options?: InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, { ...options, enabled: true });\n}\n",
		},
		{
			"a differently named options parameter",
			"export function useUserRequest(queryOptions?: InferUseGraphQlQueryOptions<typeof Document>) {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, queryOptions);\n}\n",
		},
		{
			"an arrow hook forwarding options correctly",
			"export const useUserRequest = (options?: InferUseGraphQlQueryOptions<typeof Document>) => {\n" +
				"    return networkService.useGraphQlQuery(Document, undefined, options);\n};\n",
		},
		// graphQlRequest is not a hook call and takes no options object, so it imposes nothing. A
		// rule that judged all four methods would report every use of it.
		{
			"a hook calling graphQlRequest with no options",
			"export function useUserRequest() {\n    return networkService.graphQlRequest(Document);\n}\n",
		},
		{
			"a hook that never calls NetworkService",
			"export function useUserRequest() {\n    return 1;\n}\n",
		},
		{
			"a file with no hooks",
			"export const value = 1;\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.Run(test, NetworkRequireHookOptionsParameter, optionsFile,
				optionsDeclarations+testCase.sourceText))
		})
	}
}

// hookOptionsHelperSubject is the hook file each typed case judges.
const hookOptionsHelperSubject = "source/api/ReportRequest.ts"

// hookOptionsHelperModuleFile is where the fixture's `paths` map
// `@structure/source/services/network/NetworkRequestOptions`.
const hookOptionsHelperModuleFile = "libraries/structure/source/services/network/NetworkRequestOptions.ts"

// hookOptionsHelperTsconfig is a project that reaches Structure by its alias, as every Structure project does.
const hookOptionsHelperTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"moduleDetection": "force",
		"types": [],
		"paths": { "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["**/*.ts"]
}`

// hookOptionsHelperUnmappedTsconfig is the same project with no `paths`, so Structure's file is in the program but
// no alias maps its module.
const hookOptionsHelperUnmappedTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"moduleDetection": "force",
		"types": []
	},
	"include": ["**/*.ts"]
}`

// hookOptionsHelperModuleReturning stands in for Structure's NetworkRequestOptions: the helper that lays a hook's
// options over its defaults, returning returnType, and a second helper of the same shape under another name.
func hookOptionsHelperModuleReturning(returnType string) string {
	return "export declare function optionsOverDefaults<OptionsType extends object>(\n" +
		"    defaults: NoInfer<OptionsType>,\n" +
		"    options: OptionsType | undefined,\n" +
		"): " + returnType + ";\n" +
		"export declare function optionsBesideDefaults<OptionsType extends object>(\n" +
		"    defaults: NoInfer<OptionsType>,\n" +
		"    options: OptionsType | undefined,\n" +
		"): OptionsType;\n"
}

// hookOptionsHelperModule is Structure's helper as its contract reads: the options' own type comes back.
var hookOptionsHelperModule = hookOptionsHelperModuleReturning("OptionsType")

// hookOptionsHelperRestModule is a helper at Structure's module that gathers every argument into a rest parameter and
// returns the array, so its declared return is assignable to the declared type of the parameter the options reach.
const hookOptionsHelperRestModule = "export declare function optionsOverDefaults<OptionsType extends object>(\n" +
	"    ...options: OptionsType[]\n" +
	"): OptionsType[];\n"

// hookOptionsHelperNetworkService is the NetworkService the hooks call.
const hookOptionsHelperNetworkService = `
export declare const networkService: {
    useGraphQlQuery(document: unknown, variables?: unknown, options?: unknown): unknown;
    useGraphQlMutation(document: unknown, options?: unknown): unknown;
};
`

// hookOptionsHelperHeader opens each hook file: the NetworkService, the document its hooks send, and the generated
// option types, every property optional as the real ones are.
const hookOptionsHelperHeader = "import { networkService } from './NetworkService';\n" +
	"declare const ReportDocument: { readonly kind: 'Report' };\n" +
	"type InferUseGraphQlQueryOptions<T> = { enabled?: boolean; keepPreviousData?: boolean; document?: T };\n" +
	"type InferUseGraphQlMutationOptions<T> = { onSuccess?: () => void; document?: T };\n"

// hookOptionsHelperImport is the import of Structure's helper by its own name.
const hookOptionsHelperImport = "import { optionsOverDefaults } from " +
	"'@structure/source/services/network/NetworkRequestOptions';\n"

// reportRequestForwarding is a query hook whose call is given optionsArgument in the options position.
func reportRequestForwarding(optionsArgument string) string {
	return "export function useReportRequest(options?: InferUseGraphQlQueryOptions<typeof ReportDocument>) {\n" +
		"    return networkService.useGraphQlQuery(ReportDocument, undefined, " + optionsArgument + ");\n}\n"
}

// reportRequestLaidOverDefaults is a query hook whose call is given its options laid over a default by helper.
func reportRequestLaidOverDefaults(helper string) string {
	return reportRequestForwarding(helper + "({ keepPreviousData: true }, options)")
}

// TestNetworkRequireHookOptionsParameterFollowsStructureOptionsOverDefaults covers options handed to Structure's
// optionsOverDefaults, known by the function the call resolves to and trusted only as far as its declared types say
// the options come back. Each case that fires sits after a silent one written the same way but for the one thing it
// tests.
func TestNetworkRequireHookOptionsParameterFollowsStructureOptionsOverDefaults(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		tsconfig string
		module   string
		source   string
		others   map[string]string
		wantIds  []string
	}{
		{
			"options laid over defaults by Structure's helper", hookOptionsHelperTsconfig, hookOptionsHelperModule,
			hookOptionsHelperImport + reportRequestLaidOverDefaults("optionsOverDefaults"),
			nil, nil,
		},
		{
			"Structure's helper spread beside a property the hook sets", hookOptionsHelperTsconfig,
			hookOptionsHelperModule,
			hookOptionsHelperImport +
				reportRequestForwarding("{ ...optionsOverDefaults({ keepPreviousData: true }, options), "+
					"enabled: false }"),
			nil, nil,
		},
		{
			"Structure's helper in a mutation hook", hookOptionsHelperTsconfig, hookOptionsHelperModule,
			hookOptionsHelperImport +
				"export function useSaveReportRequest(\n" +
				"    options?: InferUseGraphQlMutationOptions<typeof ReportDocument>,\n) {\n" +
				"    return networkService.useGraphQlMutation(ReportDocument, optionsOverDefaults({}, options));\n}\n",
			nil, nil,
		},
		{
			"Structure's helper imported under another name", hookOptionsHelperTsconfig, hookOptionsHelperModule,
			"import { optionsOverDefaults as overDefaults } from " +
				"'@structure/source/services/network/NetworkRequestOptions';\n" +
				reportRequestLaidOverDefaults("overDefaults"),
			nil, nil,
		},
		{
			"Structure's helper read off a namespace import", hookOptionsHelperTsconfig, hookOptionsHelperModule,
			"import * as RequestOptions from '@structure/source/services/network/NetworkRequestOptions';\n" +
				reportRequestLaidOverDefaults("RequestOptions.optionsOverDefaults"),
			nil, nil,
		},
		// A function of the same name and signature declared anywhere but Structure's module is a look-alike, in
		// the hook's file or in another file of the project.
		{
			"a look-alike helper declared in the hook's file", hookOptionsHelperTsconfig, hookOptionsHelperModule,
			"declare function optionsOverDefaults<OptionsType extends object>(\n" +
				"    defaults: NoInfer<OptionsType>,\n    options: OptionsType | undefined,\n): OptionsType;\n" +
				reportRequestLaidOverDefaults("optionsOverDefaults"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
		{
			"a look-alike helper imported from another project file", hookOptionsHelperTsconfig,
			hookOptionsHelperModule,
			"import { optionsOverDefaults } from '../utilities/RequestDefaults';\n" +
				reportRequestLaidOverDefaults("optionsOverDefaults"),
			map[string]string{"source/utilities/RequestDefaults.ts": hookOptionsHelperModule},
			[]string{"optionsParameterNotPassedThrough"},
		},
		// The module is the one the program's `paths` map its name to. Without them the same file, reached by a
		// relative path, is not Structure's module to the rule.
		{
			"Structure's module reached by a relative path in a program that maps it", hookOptionsHelperTsconfig,
			hookOptionsHelperModule,
			"import { optionsOverDefaults } from " +
				"'../../libraries/structure/source/services/network/NetworkRequestOptions';\n" +
				reportRequestLaidOverDefaults("optionsOverDefaults"),
			nil, nil,
		},
		{
			"Structure's file in a program whose paths don't map it", hookOptionsHelperUnmappedTsconfig,
			hookOptionsHelperModule,
			"import { optionsOverDefaults } from " +
				"'../../libraries/structure/source/services/network/NetworkRequestOptions';\n" +
				reportRequestLaidOverDefaults("optionsOverDefaults"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
		// The name is part of the match: another function of the module, however alike, is not trusted.
		{
			"another helper of Structure's module", hookOptionsHelperTsconfig, hookOptionsHelperModule,
			"import { optionsBesideDefaults } from '@structure/source/services/network/NetworkRequestOptions';\n" +
				reportRequestLaidOverDefaults("optionsBesideDefaults"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
		// The helper must be handed the hook's options; defaults alone reach the call without them.
		{
			"Structure's helper handed no options", hookOptionsHelperTsconfig, hookOptionsHelperModule,
			hookOptionsHelperImport +
				reportRequestForwarding("optionsOverDefaults({ keepPreviousData: true }, undefined)"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
		// The contract is what the helper's declared types say. A helper at Structure's module whose return is not
		// the options' type may drop them, and is reported whatever its body does.
		{
			"Structure's helper returning only part of the options", hookOptionsHelperTsconfig,
			hookOptionsHelperModuleReturning("Partial<OptionsType>"),
			hookOptionsHelperImport + reportRequestLaidOverDefaults("optionsOverDefaults"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
		// Instantiated with options whose every property is optional, `{}` would be assignable to them, so this is
		// the case that tells the declared signature from the one instantiated at the call.
		{
			"Structure's helper returning an empty object type", hookOptionsHelperTsconfig,
			hookOptionsHelperModuleReturning("{}"),
			hookOptionsHelperImport + reportRequestLaidOverDefaults("optionsOverDefaults"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
		{
			"Structure's helper returning nothing", hookOptionsHelperTsconfig, hookOptionsHelperModuleReturning("void"),
			hookOptionsHelperImport + reportRequestLaidOverDefaults("optionsOverDefaults"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
		// A rest parameter receives the options inside an array, so the array it returns is not the options, though
		// its declared type matches the parameter's. The options go first, where the rest parameter is declared.
		{
			"Structure's helper taking the options in a rest parameter", hookOptionsHelperTsconfig,
			hookOptionsHelperRestModule,
			hookOptionsHelperImport + reportRequestForwarding("optionsOverDefaults(options)"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
		// Only Structure's helper is followed. Any other call handed the options may drop them.
		{
			"options handed to a local wrapper", hookOptionsHelperTsconfig, hookOptionsHelperModule,
			"declare function ignore(options: unknown): undefined;\n" + reportRequestForwarding("ignore(options)"),
			nil, []string{"optionsParameterNotPassedThrough"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"tsconfig.json":                testCase.tsconfig,
				hookOptionsHelperModuleFile:    testCase.module,
				"source/api/NetworkService.ts": hookOptionsHelperNetworkService,
			}
			for name, contents := range testCase.others {
				files[name] = contents
			}
			files[hookOptionsHelperSubject] = hookOptionsHelperHeader + testCase.source
			result := rule_testing.RunTypedFiles(
				test, NetworkRequireHookOptionsParameter, files, hookOptionsHelperSubject,
			)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}
