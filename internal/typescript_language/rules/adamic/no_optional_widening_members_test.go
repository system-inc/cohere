package adamic

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

/*
 * uncheckedMembers, proven on a package laid out as pnpm installs one, its files in the store under node_modules/.pnpm
 * and node_modules/<name> a link to them. `sqlish` declares a wrapper interface with an optional method its own
 * fragment class leaves off, as drizzle-orm 0.45.4's SQLWrapper and SQL do, and a second optional member the
 * fragment declares, and `reactish` declares a function component type inside a namespace a module exports, as
 * @types/react does, so its member is named by the whole holder chain.
 */

// sqlishStore is where the fake `sqlish` package's files sit in the store.
const sqlishStore = "node_modules/.pnpm/sqlish@1.2.0/node_modules/sqlish"

// sqlishDeclarations is the fake package's one file.
const sqlishDeclarations = `export interface Wrapper {
	getText(): string;
	omitParens?(): boolean;
	label?: string;
}
export declare class Fragment {
	getText(): string;
	label?: string;
}
export declare class Bare {
	getText(): string;
}
export declare function join(...parts: Wrapper[]): Fragment;
`

// sqlishLookAlike is sqlish's wrapper as another file declares it, with the same names.
const sqlishLookAlike = `export interface Wrapper {
	getText(): string;
	omitParens?(): boolean;
}
export declare function join(...parts: Wrapper[]): void;
`

// reactishDeclarations is a module exporting a namespace, as @types/react's index.d.ts is written.
const reactishDeclarations = `export = Reactish;
export as namespace Reactish;
declare namespace Reactish {
	interface FunctionComponent<P = {}> {
		(props: P): string;
		propTypes?: any;
		displayName?: string | undefined;
	}
}
`

// sqlishFiles is the two fake packages in the store, a second package declaring sqlish's wrapper, and a source file
// of the program's own declaring it too, at sqlish's version.
func sqlishFiles(version string) map[string]string {
	return map[string]string{
		sqlishStore + "/package.json": `{ "name": "sqlish", "version": "` + version +
			`", "type": "module", "types": "index.d.ts" }`,
		sqlishStore + "/index.d.ts": sqlishDeclarations,
		"node_modules/.pnpm/reactish@2.0.0/node_modules/reactish/package.json": `{ "name": "reactish", ` +
			`"version": "2.0.0", "types": "index.d.ts" }`,
		"node_modules/.pnpm/reactish@2.0.0/node_modules/reactish/index.d.ts": reactishDeclarations,
		"node_modules/other-sqlish/package.json": `{ "name": "other-sqlish", "version": "1.2.0", "type": "module", ` +
			`"types": "index.d.ts" }`,
		"node_modules/other-sqlish/index.d.ts": sqlishLookAlike,
		"LocalSqlish.ts":                       sqlishLookAlike,
	}
}

// reactishCaller hands a plain function, which declares neither propTypes nor displayName, to reactish's function
// component type.
const reactishCaller = `import type { FunctionComponent } from 'reactish';
declare const section: () => string;
export const component: FunctionComponent = section;`

// sqlishCaller declares what the cases hand the wrapper.
const sqlishCaller = `import { Bare, Fragment, join } from 'sqlish';
declare const fragment: Fragment;
declare const bare: Bare;
`

// sqlishOptions names sqlish's omitParens and reactish's propTypes and displayName at the versions the fixture
// installs.
var sqlishOptions = NoOptionalWideningOptions{UncheckedMembers: []PackageAllowance{
	{Package: "sqlish", Version: "1.2.0", Declaration: "Wrapper.omitParens"},
	{Package: "reactish", Version: "2.0.0", Declaration: "Reactish.FunctionComponent.propTypes"},
	{Package: "reactish", Version: "2.0.0", Declaration: "Reactish.FunctionComponent.displayName"},
}}

// withoutDisplayNameOptions is sqlishOptions with reactish's displayName left out, its propTypes named alone.
var withoutDisplayNameOptions = NoOptionalWideningOptions{UncheckedMembers: sqlishOptions.UncheckedMembers[:2]}

// writeSqlish is writeAdamicSupport, then the links pnpm makes from node_modules to the store.
func writeSqlish(test *testing.T) func(directory string) {
	return func(directory string) {
		writeAdamicSupport(test)(directory)
		for _, linked := range []string{"sqlish@1.2.0/node_modules/sqlish", "reactish@2.0.0/node_modules/reactish"} {
			name := filepath.Base(linked)
			store := filepath.Join(".pnpm", filepath.FromSlash(linked))
			if linkError := os.Symlink(store, filepath.Join(directory, "node_modules", name)); linkError != nil {
				test.Fatal(linkError)
			}
		}
	}
}

// runSqlish runs no-optional-widening on Case.ts beside sqlishFiles at version, under options.
func runSqlish(
	test *testing.T,
	source string,
	version string,
	options rule.Given[NoOptionalWideningOptions],
) rule_testing.Result {
	test.Helper()
	files := sqlishFiles(version)
	files["Case.ts"] = source
	return rule_testing.RunTypedFilesWithSetupGiven(test, NoOptionalWidening, files, "Case.ts", options,
		writeSqlish(test))
}

// TestNoOptionalWideningLeavesANamedDependencyMemberAlone: with the option, a value missing only the package's named
// member is left alone, whether the member sits on an interface or deep in a namespace's holder chain, and
// everything else is judged: another optional member of the same interface, the same member at a version the
// option does not name, the same interface declared by another package or by the program, and, with the option
// unset, the package's member itself.
func TestNoOptionalWideningLeavesANamedDependencyMemberAlone(test *testing.T) {
	test.Parallel()
	configured := rule.Configured(sqlishOptions)
	for name, fixture := range map[string]struct {
		source   string
		version  string
		options  rule.Given[NoOptionalWideningOptions]
		property string
	}{
		"the named member": {
			source:  sqlishCaller + `export const joined = join(fragment); void bare;`,
			version: "1.2.0",
			options: configured,
		},
		"a function component lacking both named members in a namespace a module exports": {
			source:  reactishCaller,
			version: "1.2.0",
			options: configured,
		},
		"a function component lacking both members with propTypes alone named": {
			source:   reactishCaller,
			version:  "1.2.0",
			options:  rule.Configured(withoutDisplayNameOptions),
			property: "displayName",
		},
		"another optional member of the same interface": {
			source:   sqlishCaller + `export const joined = join(bare); void fragment;`,
			version:  "1.2.0",
			options:  configured,
			property: "label",
		},
		"the named member at another version": {
			source:   sqlishCaller + `export const joined = join(fragment); void bare;`,
			version:  "1.3.0",
			options:  configured,
			property: "omitParens",
		},
		// A prerelease of the named version starts with it, and is another version all the same: the whole version
		// is compared, for nominal-class's uncheckedCalls too, which match through the same allowsDeclaration.
		"the named member at a version that starts with the named one": {
			source:   sqlishCaller + `export const joined = join(fragment); void bare;`,
			version:  "1.2.0-beta.1",
			options:  configured,
			property: "omitParens",
		},
		"the named member with the option unset": {
			source:   sqlishCaller + `export const joined = join(fragment); void bare;`,
			version:  "1.2.0",
			property: "omitParens",
		},
		"a look-alike of the program's own": {
			source: `import type { Fragment } from 'sqlish';
import { join } from './LocalSqlish.ts';
declare const fragment: Fragment;
join(fragment);`,
			version:  "1.2.0",
			options:  configured,
			property: "omitParens",
		},
		"the named member the program augments": {
			source: `import { Fragment, join } from 'sqlish';
declare module 'sqlish' {
	interface Wrapper {
		omitParens?(): boolean;
	}
}
declare const fragment: Fragment;
export const joined = join(fragment);`,
			version:  "1.2.0",
			options:  configured,
			property: "omitParens",
		},
		"a look-alike of another package": {
			source: `import type { Fragment } from 'sqlish';
import { join } from 'other-sqlish';
declare const fragment: Fragment;
join(fragment);`,
			version:  "1.2.0",
			options:  configured,
			property: "omitParens",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runSqlish(test, fixture.source, fixture.version, fixture.options)
			if fixture.property == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "optionalWidening")
			if description := result.Diagnostics[0].Message.Description; !strings.Contains(description,
				"`"+fixture.property+"`") {
				test.Errorf("the finding names another property than `%s`: %s", fixture.property, description)
			}
		})
	}
}

// sqlishFingerprintOf is the rule's program fingerprint over the fixture at sqlish's version, with Case.ts as
// given, read through a probe that runs the rule's own ProgramFingerprint with the view the walk hands it.
func sqlishFingerprintOf(test *testing.T, source string, version string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := NoOptionalWidening
	probe.Run = func(ruleContext rule.Context, given rule.Given[NoOptionalWideningOptions]) rule.Listeners {
		fingerprint = NoOptionalWidening.ProgramFingerprint(ruleContext.Program, given)
		return nil
	}
	files := sqlishFiles(version)
	files["Case.ts"] = source
	rule_testing.RunTypedFilesWithSetupGiven(test, probe, files, "Case.ts", rule.Configured(sqlishOptions),
		writeSqlish(test))
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// TestNoOptionalWideningFingerprintsTheInstalledVersion: the findings cache keys the rule on its fingerprint beside
// the file's import closure, and a package.json is in no closure, so the fingerprint is what reruns the rule when an
// install moves the version, and the named member is reported again. An edit to the case, which the closure keys
// already, leaves it.
func TestNoOptionalWideningFingerprintsTheInstalledVersion(test *testing.T) {
	test.Parallel()
	source := sqlishCaller + `export const joined = join(fragment); void bare;`
	installed := sqlishFingerprintOf(test, source, "1.2.0")
	if sqlishFingerprintOf(test, source, "1.3.0") == installed {
		test.Error("sqlish's version moved and the fingerprint held, so its clean verdict would replay")
	}
	if sqlishFingerprintOf(test, source+"\nvoid join;", "1.2.0") != installed {
		test.Error("an edit to the case moved the fingerprint, so the cache walks files whose verdict can't change")
	}
}

// TestNoOptionalWideningOptionsRefuseAnEntryMissingAField: every entry names a package, a version and a dotted
// declaration, and an unknown key is refused.
func TestNoOptionalWideningOptionsRefuseAnEntryMissingAField(test *testing.T) {
	test.Parallel()
	entry := func(fields string) string { return `{"uncheckedMembers": [{` + fields + `}]}` }
	const whole = `"package": "drizzle-orm", "version": "0.45.4", "declaration": "SQLWrapper.shouldOmitSQLParens"`
	for _, row := range []struct{ raw, want string }{
		{entry(whole), ""},
		{entry(`"package": "@types/react", "version": "19.3.4", ` +
			`"declaration": "React.FunctionComponent.propTypes"`), ""},
		{`{"uncheckedMembers": []}`, ""},
		{entry(`"version": "0.45.4", "declaration": "SQLWrapper.shouldOmitSQLParens"`), `package ""`},
		{entry(`"package": "drizzle-orm", "declaration": "SQLWrapper.shouldOmitSQLParens"`), `version ""`},
		{entry(`"package": "drizzle-orm", "version": "0.45.4"`), `declaration ""`},
		{entry(`"package": "drizzle-orm", "version": "0 45", "declaration": "on"`), "not a version"},
		{entry(`"package": "drizzle orm", "version": "0.45.4", "declaration": "on"`), "not a package name"},
		{entry(`"package": "drizzle-orm", "version": "0.45.4", "declaration": "SQLWrapper..on"`), "not a dotted name"},
		{entry(whole + `, "reason": "why"`), `unknown field "reason"`},
		{`{"members": []}`, `unknown field "members"`},
	} {
		_, decodeError := DecodeNoOptionalWideningOptions([]byte(row.raw))
		switch {
		case row.want == "" && decodeError != nil:
			test.Errorf("%s was refused: %v", row.raw, decodeError)
		case row.want != "" && decodeError == nil:
			test.Errorf("%s decoded, want it refused for %s", row.raw, row.want)
		case row.want != "" && !strings.Contains(decodeError.Error(), row.want):
			test.Errorf("%s was refused with %v, want %s", row.raw, decodeError, row.want)
		}
	}
}
