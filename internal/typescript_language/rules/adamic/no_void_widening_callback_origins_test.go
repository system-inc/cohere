package adamic

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

/*
 * callbackOrigins, proven on a package laid out as pnpm installs one, its files in the store under node_modules/.pnpm
 * and node_modules/<name> a link to them. `hookish` declares a memoizing hook and a memo inside a namespace a module
 * exports, as @types/react declares React's useCallback and useMemo, so the hook is named by its holder chain.
 */

// hookishStore is where the fake `hookish` package's files sit in the store.
const hookishStore = "node_modules/.pnpm/hookish@3.1.0/node_modules/hookish"

// hookishDeclarations is a module exporting a namespace, as @types/react's index.d.ts is written.
const hookishDeclarations = `export = Hookish;
export as namespace Hookish;
declare namespace Hookish {
	type DependencyList = readonly unknown[];
	function useCallback<T extends Function>(callback: T, deps: DependencyList): T;
	function useMemo<T>(factory: () => T, deps: DependencyList): T;
}
`

// hookishOptions names hookish's useCallback at the version the fixture installs.
var hookishOptions = NoVoidWideningOptions{CallbackOrigins: []PackageAllowance{
	{Package: "hookish", Version: "3.1.0", Declaration: "Hookish.useCallback"},
}}

// hookishHead is what every case's file opens with: the package's import, a listener whose return is read, a
// function with an empty body, and a const annotated void over a function returning a value.
const hookishHead = `import Hookish from 'hookish';
function listen(handler: (event: number) => any): void { void handler; }
function onFrame(): void {}
const hidden: () => void = () => 'x';
`

// writeHookish is writeAdamicSupport, then the link pnpm makes from node_modules to the store.
func writeHookish(test *testing.T) func(directory string) {
	return func(directory string) {
		writeAdamicSupport(test)(directory)
		store := filepath.Join(".pnpm", "hookish@3.1.0", "node_modules", "hookish")
		if linkError := os.Symlink(store, filepath.Join(directory, "node_modules", "hookish")); linkError != nil {
			test.Fatal(linkError)
		}
	}
}

// runHookish runs no-void-widening on Case.ts beside hookish installed at version, under options.
func runHookish(
	test *testing.T,
	source string,
	version string,
	options rule.Given[NoVoidWideningOptions],
) rule_testing.Result {
	test.Helper()
	files := map[string]string{
		hookishStore + "/package.json": `{ "name": "hookish", "version": "` + version + `", "types": "index.d.ts" }`,
		hookishStore + "/index.d.ts":   hookishDeclarations,
		"Case.ts":                      source,
	}
	return rule_testing.RunTypedFilesWithSetupGiven(test, NoVoidWidening, files, "Case.ts", options, writeHookish(test))
}

// TestNoVoidWideningTrustsANamedCallbackOrigin: with the option, a call of the package's named hook is proven as its
// first argument is: an empty arrow written at the call is proven, as an existing function with an empty body is, and
// a body forwarding a hidden value is reported, as an existing const annotated void is. The memo beside the hook, a
// program's own hook of the same name, the hook at a version the option does not name, and the hook with the option
// unset are each unproven, so even the empty arrow through them is reported.
func TestNoVoidWideningTrustsANamedCallbackOrigin(test *testing.T) {
	test.Parallel()
	configured := rule.Configured(hookishOptions)
	emptyArrow := hookishHead + "const handle = Hookish.useCallback(() => {}, []);\nlisten(handle);\n"
	for name, fixture := range map[string]struct {
		source  string
		version string
		options rule.Given[NoVoidWideningOptions]
		wantIds []string
	}{
		"an empty arrow through the hook, proven": {emptyArrow, "3.1.0", configured, nil},
		"an arrow forwarding a hidden value through the hook, reported": {
			hookishHead + "const handle = Hookish.useCallback((): void => hidden(), []);\nlisten(handle);\n",
			"3.1.0", configured, []string{"voidWidening"},
		},
		"an existing function with an empty body through the hook, judged as it, proven": {
			hookishHead + "const handle = Hookish.useCallback(onFrame, []);\nlisten(handle);\n",
			"3.1.0", configured, nil,
		},
		"an existing const annotated void through the hook, judged as it, reported": {
			hookishHead + "const handle = Hookish.useCallback(hidden, []);\nlisten(handle);\n",
			"3.1.0", configured, []string{"voidWidening"},
		},
		"an empty arrow made by the memo, reported": {
			hookishHead + "const handle = Hookish.useMemo(() => (): void => {}, []);\nlisten(handle);\n",
			"3.1.0", configured, []string{"voidWidening"},
		},
		"the memo of a factory with an empty body, reported": {
			// The factory's body proves the factory, never the value the memo hands back.
			hookishHead + "const handle = Hookish.useMemo<() => void>((): any => {}, []);\nlisten(handle);\n",
			"3.1.0", configured, []string{"voidWidening"},
		},
		"an empty arrow through the program's own hook of the same name, reported": {
			hookishHead + "function useCallback<T extends Function>(callback: T, deps: readonly unknown[]): T {\n" +
				"    void deps;\n    return callback;\n}\n" +
				"const handle = useCallback(() => {}, []);\nlisten(handle);\n",
			"3.1.0", configured, []string{"voidWidening"},
		},
		"an empty arrow through the hook at another version, reported": {
			emptyArrow, "3.2.0", configured, []string{"voidWidening"},
		},
		"an empty arrow through the hook with the option unset, reported": {
			emptyArrow, "3.1.0", rule.Given[NoVoidWideningOptions]{}, []string{"voidWidening"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runHookish(test, fixture.source, fixture.version, fixture.options)
			rule_testing.ExpectFindings(test, result, fixture.wantIds...)
		})
	}
}

// TestNoVoidWideningRefusesAMalformedCallbackOrigin: an entry missing its version is refused when the options are
// read, naming the field and the entry, since it would match nothing and leave the hook unproven unseen.
func TestNoVoidWideningRefusesAMalformedCallbackOrigin(test *testing.T) {
	test.Parallel()
	_, decodeError := DecodeNoVoidWideningOptions(
		[]byte(`{"callbackOrigins": [{"package": "hookish", "version": "", "declaration": "Hookish.useCallback"}]}`),
	)
	if decodeError == nil || decodeError.Error() != `callbackOrigins[0]: version "" is not a version, such as `+
		"`0.45.4`" {
		test.Fatalf("got %v, want the empty version refused", decodeError)
	}
}
