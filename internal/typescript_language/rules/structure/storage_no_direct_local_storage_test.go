package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const localStorageFile = "/repository/source/components/Panel.tsx"
const localStorageServiceFile = "/repository/source/services/local-storage/LocalStorageService.ts"
const localStorageInternalFile = "/repository/source/services/local-storage/internal/LocalStorageServiceUtilities.ts"

// localStorageGetterReadingTheGlobal names an accessor localStorage and reads the global inside it, so
// the name is skipped and the read is reported.
const localStorageGetterReadingTheGlobal = "export const holder = {\n" +
	"\tget localStorage(): unknown { return localStorage.getItem('k'); },\n" +
	"};\n"

func TestStorageNoDirectLocalStorageFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantId     string
	}{
		{
			"a direct method call",
			"export function run() { return localStorage.getItem('key'); }\n",
			"directLocalStorage",
		},
		{
			"a direct assignment",
			"export function run() { localStorage.setItem('key', 'value'); }\n",
			"directLocalStorage",
		},
		{
			"the identifier held in a variable",
			"export function run() { const storage = localStorage; return storage; }\n",
			"directLocalStorage",
		},
		{
			"the identifier passed as an argument",
			"declare function persist(storage: unknown): void;\nexport function run() { persist(localStorage); }\n",
			"directLocalStorage",
		},
		{
			"the identifier as an object value",
			"export function run() { return { storage: localStorage }; }\n",
			"directLocalStorage",
		},
		{
			"a window method call",
			"export function run() { return window.localStorage.getItem('key'); }\n",
			"windowLocalStorage",
		},
		// The case the original cannot see, and the reason this rule diverges from the gate.
		// `window.localStorage` passed as a value falls between the original's two branches: its
		// window branch needs an outer member access and its identifier branch skips anything whose
		// parent is one. There is exactly one occurrence in the tree, and it is a real violation.
		{
			"window.localStorage passed as a value",
			"declare function persist(options: { storage: unknown }): void;\n" +
				"export function run() { persist({ storage: window.localStorage }); }\n",
			"windowLocalStorage",
		},
		{
			"window.localStorage held in a variable",
			"export function run() { const storage = window.localStorage; return storage; }\n",
			"windowLocalStorage",
		},
		// Shorthand names the key and reads the global in one identifier, so it is a use.
		{
			"a shorthand property reading the global",
			"export function run() { return { localStorage }; }\n",
			"directLocalStorage",
		},
		// An accessor's own name is skipped and its body is not. Exactly one finding, which the test
		// below pins to the read.
		{
			"a getter named localStorage that reads the global",
			localStorageGetterReadingTheGlobal,
			"directLocalStorage",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.Run(test, StorageNoDirectLocalStorage, localStorageFile,
				testCase.sourceText), testCase.wantId)
		})
	}
}

func TestStorageNoDirectLocalStorageStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		// The shape the rule asks for.
		{
			"the service",
			localStorageFile,
			"declare const localStorageService: { get(key: string): unknown };\n" +
				"export function run() { return localStorageService.get('key'); }\n",
		},
		// The exemptions, which are what make the rule satisfiable: the service has to reach the
		// real thing or the rule forbids what it recommends.
		{
			"the service implementation",
			localStorageServiceFile,
			"export function run() { return localStorage.getItem('key'); }\n",
		},
		{
			"the service internal utilities",
			localStorageInternalFile,
			"export function run() { return window.localStorage.getItem('key'); }\n",
		},
		// A property named localStorage is a name rather than a use, in each of the places a name
		// can appear.
		{
			"a property key named localStorage",
			localStorageFile,
			"export function run() { return { localStorage: 1 }; }\n",
		},
		{
			"a type member named localStorage",
			localStorageFile,
			"export interface StorageInterface { localStorage: unknown }\n",
		},
		{
			"a parameter named localStorage",
			localStorageFile,
			"export function run(localStorage: unknown) { return 1; }\n",
		},
		{
			"a getter named localStorage that throws",
			localStorageFile,
			"export const blockedWindow = {\n" +
				"\taddEventListener: function(): void {},\n" +
				"\tget localStorage(): Storage {\n" +
				"\t\tthrow new DOMException('The operation is insecure.', 'SecurityError');\n" +
				"\t},\n" +
				"};\n",
		},
		{
			"a setter named localStorage in an object literal",
			localStorageFile,
			"export const holder = { set localStorage(value: unknown) {} };\n",
		},
		{
			"a getter and setter pair named localStorage in a class",
			localStorageFile,
			"export class Holder {\n" +
				"\tget localStorage(): unknown { return 1; }\n" +
				"\tset localStorage(value: unknown) {}\n" +
				"}\n",
		},
		// A localStorage property on something that is not window is somebody's own field.
		{
			"a localStorage property on another object",
			localStorageFile,
			"declare const host: { localStorage: unknown };\nexport function run() { return host.localStorage; }\n",
		},
		{
			"a file with no storage at all",
			localStorageFile,
			"export const value = 1;\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.Run(test, StorageNoDirectLocalStorage, testCase.fileName,
				testCase.sourceText))
		})
	}
}

// The getter row's one finding lands on the read inside the body, not on the accessor's name.
func TestStorageNoDirectLocalStorageReportsTheReadInsideAGetter(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, StorageNoDirectLocalStorage, localStorageFile, localStorageGetterReadingTheGlobal)
	if len(result.Diagnostics) != 1 {
		test.Fatalf("wanted 1 finding, got %d: %v", len(result.Diagnostics), result.MessageIds())
	}
	readPosition := strings.Index(localStorageGetterReadingTheGlobal, "localStorage.getItem")
	if result.Diagnostics[0].Range.Pos() != readPosition ||
		result.Diagnostics[0].Range.End() != readPosition+len("localStorage") {
		test.Errorf("finding spans %d to %d, wanted the read at %d to %d",
			result.Diagnostics[0].Range.Pos(), result.Diagnostics[0].Range.End(),
			readPosition, readPosition+len("localStorage"))
	}
}
