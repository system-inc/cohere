package rules

import (
	"os"
	"path/filepath"
	"testing"
)

// The packages the allowance rows install: one whose member no-optional-widening is told to leave, one that hands out
// a callback, and one that takes a class.
const (
	fingerprintRowSqlish = "export interface Wrapper { getText(): string; omitParens?(): boolean }\n" +
		"export declare class Fragment { getText(): string }\n" +
		"export declare function join(part: Wrapper): void;\n"
	fingerprintRowHookish = "export = Hookish;\nexport as namespace Hookish;\ndeclare namespace Hookish {\n" +
		"    function useCallback<T extends Function>(callback: T, dependencies: readonly unknown[]): T;\n}\n"
	fingerprintRowTables = "export declare class Column<Data> { readonly name: string; readonly sample: Data }\n" +
		"export declare class Index { readonly name: string }\n" +
		"export declare class IndexBuilderOn {\n" +
		"    on(...columns: [Column<unknown>, ...Column<unknown>[]]): Index;\n}\n" +
		"export declare function index(name: string): IndexBuilderOn;\n"
)

// fingerprintRowManifest is an installed package's package.json.
func fingerprintRowManifest(name string, version string) string {
	return `{ "name": "` + name + `", "version": "` + version + `", "types": "index.d.ts" }`
}

// fingerprintRowTwoCopies are files with name installed twice, at two versions with the same declarations: at the
// root, and under a package named host, whose own declarations import the second copy.
func fingerprintRowTwoCopies(name string, declarations string) map[string]string {
	return map[string]string{
		"node_modules/" + name + "/package.json": fingerprintRowManifest(name, "1.0.0"),
		"node_modules/" + name + "/index.d.ts":   declarations,
		"node_modules/host/package.json":         fingerprintRowManifest("host", "1.0.0"),
		"node_modules/host/index.d.ts": "export type HostedType = " +
			"typeof import('" + name + "');\n",
		"node_modules/host/node_modules/" + name + "/package.json": fingerprintRowManifest(name, "2.0.0"),
		"node_modules/host/node_modules/" + name + "/index.d.ts":   declarations,
		"source/Host.ts": "import type { HostedType } from 'host';\nexport type Hosted = HostedType;\n",
	}
}

// tradingVersions is an edit that swaps the versions of the two copies of name fingerprintRowTwoCopies installs, so the
// versions installed are the same two and only which copy has which moves.
func tradingVersions(name string) func(test *testing.T, root string) string {
	return func(test *testing.T, root string) string {
		test.Helper()
		outer := filepath.Join(root, "node_modules", name, "package.json")
		nested := filepath.Join(root, "node_modules", "host", "node_modules", name, "package.json")
		held := filepath.Join(root, "held.json")
		for _, move := range [][2]string{{outer, held}, {nested, outer}, {held, nested}} {
			if renameError := os.Rename(move[0], move[1]); renameError != nil {
				test.Fatal(renameError)
			}
		}
		return root
	}
}

// adamicWideningFingerprintRows are the rows of Adamic's rules that leave a declaration an installed package holds, at
// the version their options name.
var adamicWideningFingerprintRows = []fingerprintRow{
	{
		rule:   "adamic/no-optional-widening",
		data:   "the version of the installed package the options name",
		files:  fingerprintRowTwoCopies("sqlish", fingerprintRowSqlish),
		judged: "source/orders/Orders.ts",
		source: "import { Fragment, join } from 'sqlish';\ndeclare const fragment: Fragment;\njoin(fragment);\nexport {};\n",
		option: `{"uncheckedMembers": [{"package": "sqlish", "version": "1.0.0", "declaration": "Wrapper.omitParens"}]}`,
		edit:   tradingVersions("sqlish"),
	},
	{
		rule: "adamic/no-optional-widening",
		data: "the initializer of an imported const, two files away",
		files: map[string]string{
			"source/Lib.ts":  "export { Second } from './Deep';\n",
			"source/Deep.ts": "export const Second = { b: 2 };\n",
		},
		judged: "source/Consumer.ts",
		source: "import { Second } from './Lib';\n" +
			"export const wide: { readonly b: number; readonly y?: number } = Second;\n",
		alsoOn: exactConstGuards,
		edit: writing("source/Deep.ts",
			"const source: { b: number } = { b: 2 };\nexport const Second = { ...source };\n"),
		movesTypes: true,
	},
	{
		rule:   "adamic/no-void-widening",
		data:   "the version of the installed package the options name",
		files:  fingerprintRowTwoCopies("hookish", fingerprintRowHookish),
		judged: "source/orders/Orders.ts",
		source: "import Hookish from 'hookish';\n" +
			"function listen(handler: (event: number) => any): void {\n    void handler;\n}\n" +
			"const handle = Hookish.useCallback(() => {}, []);\nlisten(handle);\n",
		option: `{"callbackOrigins": [{"package": "hookish", "version": "1.0.0", "declaration": "Hookish.useCallback"}]}`,
		edit:   tradingVersions("hookish"),
	},
	{
		rule: "adamic/no-void-widening",
		data: "the body of an imported function, two files away",
		files: map[string]string{
			"source/Lib.ts": "export { onFrame } from './Frame';\n",
			"source/Frame.ts": "const hidden: () => void = () => 'x';\nexport function onFrame(): void {\n" +
				"    void hidden;\n}\n",
		},
		judged: "source/orders/Orders.ts",
		source: "import { onFrame } from '../Lib';\n" +
			"function listen(handler: () => number | void): void {\n    void handler;\n}\nlisten(onFrame);\n",
		edit: writing("source/Frame.ts", "const hidden: () => void = () => 'x';\n"+
			"export function onFrame(): void {\n    return hidden();\n}\n"),
		movesTypes: true,
	},
	{
		rule:   "adamic/nominal-class",
		data:   "the version of the installed package the options name",
		files:  fingerprintRowTwoCopies("tables", fingerprintRowTables),
		judged: "source/orders/Orders.ts",
		source: "import { Column, index } from 'tables';\ndeclare const name: Column<string>;\n" +
			"export const byName = index('i').on(name);\n",
		option: `{"uncheckedCalls": [{"package": "tables", "version": "1.0.0", "declaration": "IndexBuilderOn.on"}]}`,
		edit:   tradingVersions("tables"),
	},
	{
		rule: "adamic/nominal-class",
		data: "a base of an imported class, two files away",
		files: map[string]string{
			"source/Shelter.ts": "export class Shelter {\n    admit(name: string): string {\n        return name;\n    }\n}\n",
			"source/Barrel.ts":  "export { Kennel } from './Kennel';\n",
			"source/Kennel.ts":  "import { Shelter } from './Shelter';\nexport class Kennel extends Shelter {}\n",
		},
		judged: "source/orders/Orders.ts",
		source: "import { Kennel } from '../Barrel';\nimport { Shelter } from '../Shelter';\n" +
			"export const shelter: Shelter = new Kennel();\n",
		edit: writing("source/Kennel.ts", "export class Kennel {\n    admit(name: string): string {\n"+
			"        return name;\n    }\n}\n"),
		movesTypes: true,
	},
}
