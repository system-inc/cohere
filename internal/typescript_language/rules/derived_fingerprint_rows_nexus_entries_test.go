package rules

import (
	"maps"
	"strings"
)

// The files the entry rules' rows share: nexus's Enter modules, each where the configuration's `paths` map its name, a
// main that enters nothing, one that starts with a module beside it and a module that enters for a main, and an Enter
// module's text beside the module it enters through.
const (
	fingerprintRowEnterBuild      = "libraries/nexus/source/environment/EnterBuildEnvironment.ts"
	fingerprintRowEnterCloudflare = "libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment.ts"
	fingerprintRowUnentered       = "import { RootLayout } from '@structure/source/layouts/RootLayout';\n" +
		"export const Entry = RootLayout;\n"
	fingerprintRowEntersWorker = "import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n" +
		"export const Prepared = true;\n"
	fingerprintRowStartsWithSetup = "import './Setup';\n" + fingerprintRowUnentered

	fingerprintRowEntersBuild   = "import '@nexus/source/environment/EnterBuildEnvironment';\nexport const Orders = 1;\n"
	fingerprintRowEnters        = "export function enterEnvironment(): void {}\n"
	fingerprintRowStartsSetup   = "import './Setup';\n"
	fingerprintRowSetupIsModule = "import './Setup';\nexport const Started = true;\n"
	fingerprintRowSetsUpOrders  = "import './orders/Orders';\nexport {};\n"
	fingerprintRowWorksAtLoad   = "export const Orders: number[] = [];\nOrders.push(1);\n"

	fingerprintRowEnvironment = "libraries/nexus/source/environment/Environment.ts"
	fingerprintRowEntering    = "libraries/nexus/source/environment/Entering.ts"
	fingerprintRowEnterNode   = "libraries/nexus/source/environment/EnterNodeEnvironment.ts"
	fingerprintRowEntersNode  = "import '@nexus/source/environment/EnterNodeEnvironment';\nexport const Orders = 1;\n"
)

// fingerprintRowWrangler is a Worker's wrangler config naming main as its entry.
func fingerprintRowWrangler(main string) string {
	return "name = \"orders\"\nmain = \"" + main + "\"\ncompatibility_date = \"2026-07-26\"\n"
}

// withEnterModule is files with nexus's environment beside them: the entering function in a file of its own, an Enter
// module that calls it from there, and Environment.ts exporting it.
func withEnterModule(files map[string]string) map[string]string {
	entered := map[string]string{
		fingerprintRowEntering:    "export function enterEnvironment(): void {}\n",
		fingerprintRowEnterNode:   "import { enterEnvironment } from './Entering';\nenterEnvironment();\nexport {};\n",
		fingerprintRowEnvironment: "export { enterEnvironment } from './Entering';\n",
	}
	maps.Copy(entered, files)
	return entered
}

// nexusEntryFingerprintRows are the rows of nexus's derived rules that judge which files a program starts from.
var nexusEntryFingerprintRows = []fingerprintRow{
	// The finding is there on both sides of the edit under one message, with a fix only once the file is a module.
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "the package.json that makes a file with no import a module, which decides the fix",
		files: map[string]string{
			"tsconfig.json": strings.NewReplacer(`"ESNext"`, `"NodeNext"`, `"bundler"`, `"NodeNext"`,
				`"force"`, `"auto"`).Replace(fingerprintRowConfiguration),
			"package.json":                 `{ "name": "fixture" }`,
			fingerprintRowEnterCloudflare:  "export {};\n",
			"workers/orders/wrangler.toml": fingerprintRowWrangler("OrdersWorkerMain.ts"),
		},
		judged:     "workers/orders/OrdersWorkerMain.ts",
		source:     "const Entry = 1;\nvoid Entry;\n",
		edit:       writing("package.json", `{ "name": "fixture", "type": "module" }`),
		movesTypes: true,
	},
	{
		rule: "nexus/correctness-no-enter-module-outside-entry",
		data: "a barrel between Environment.ts and the entering function",
		files: withEnterModule(map[string]string{
			fingerprintRowEnvironment:                      "export * from './Barrel';\n",
			"libraries/nexus/source/environment/Barrel.ts": "export {};\n",
		}),
		judged: "source/orders/Orders.ts",
		source: fingerprintRowEntersNode,
		edit: writing("libraries/nexus/source/environment/Barrel.ts",
			"export { enterEnvironment } from './Entering';\n"),
	},
	{
		rule:   "nexus/correctness-no-enter-module-outside-entry",
		data:   "an importer, which makes a script a module",
		files:  withEnterModule(map[string]string{}),
		judged: "scripts/Seed.ts",
		source: "import '@nexus/source/environment/EnterNodeEnvironment';\nconsole.log('seeded');\n",
		edit:   writing("source/orders/Reader.ts", "import '../../scripts/Seed';\nexport {};\n"),
	},
	{
		rule: "nexus/correctness-no-enter-module-outside-entry",
		data: "a package.json script that preloads the module",
		files: withEnterModule(map[string]string{
			"package.json":   `{ "scripts": { "start": "node --import ./source/Preload.ts ./source/Main.ts" } }`,
			"source/Main.ts": "export {};\n",
		}),
		judged: "source/Preload.ts",
		source: fingerprintRowEntersNode,
		edit:   writing("package.json", `{ "scripts": { "start": "node ./source/Main.ts" } }`),
	},
	{
		rule: "nexus/correctness-no-enter-module-outside-entry",
		data: "the file Environment's name maps to",
		files: map[string]string{
			fingerprintRowEnterBuild: "export {};\n",
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowEntersBuild,
		edit:   writing(fingerprintRowEnvironment, fingerprintRowEnters),
	},
	{
		rule: "nexus/correctness-no-enter-module-outside-entry",
		data: "whether an importer's importer starts the program",
		files: map[string]string{
			fingerprintRowEnvironment: fingerprintRowEnters,
			fingerprintRowEnterBuild:  "export {};\n",
			"source/Main.ts":          fingerprintRowStartsSetup,
			"source/Setup.ts":         fingerprintRowSetsUpOrders,
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowEntersBuild,
		edit:   writing("source/Main.ts", fingerprintRowSetupIsModule),
	},
	{
		rule: "nexus/correctness-no-enter-module-outside-entry",
		data: "the main a wrangler config names",
		files: map[string]string{
			fingerprintRowEnvironment:     fingerprintRowEnters,
			fingerprintRowEnterBuild:      "export {};\n",
			"source/orders/wrangler.toml": fingerprintRowWrangler("Orders.ts"),
			"source/orders/Other.ts":      "export const Other = 1;\n",
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowEntersBuild,
		edit:   writing("source/orders/wrangler.toml", fingerprintRowWrangler("Other.ts")),
	},
	{
		rule: "nexus/correctness-no-enter-module-outside-entry",
		data: "the main package.json names",
		files: map[string]string{
			fingerprintRowEnvironment: fingerprintRowEnters,
			fingerprintRowEnterBuild:  "export {};\n",
			"package.json":            `{ "main": "source/orders/Orders.ts" }`,
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowEntersBuild,
		edit:   writing("package.json", "{}"),
	},
	{
		rule: "nexus/correctness-no-enter-module-outside-entry",
		data: "whether the imported module enters",
		files: map[string]string{
			fingerprintRowEnvironment: fingerprintRowEnters,
			"source/EnterOrders.ts":   "export const Entered = false;\n",
		},
		judged: "source/orders/Orders.ts",
		source: "import '../EnterOrders';\nexport const Orders = 1;\n",
		edit: writing("source/EnterOrders.ts", "import { enterEnvironment } from "+
			"'@nexus/source/environment/Environment';\nenterEnvironment();\nexport const Entered = true;\n"),
		movesTypes: true,
	},
	{
		rule:       "nexus/correctness-no-enter-module-outside-entry",
		data:       "where the judged file's import resolves",
		files:      map[string]string{fingerprintRowEnvironment: fingerprintRowEnters},
		judged:     "source/orders/Orders.ts",
		source:     fingerprintRowEntersBuild,
		edit:       writing(fingerprintRowEnterBuild, "export {};\n"),
		movesTypes: true,
	},
	{
		rule: "nexus/correctness-no-load-time-work",
		data: "whether an importer's importer starts the program",
		files: map[string]string{
			"source/Main.ts":  fingerprintRowStartsSetup,
			"source/Setup.ts": fingerprintRowSetsUpOrders,
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowWorksAtLoad,
		edit:   writing("source/Main.ts", fingerprintRowSetupIsModule),
	},
	{
		rule:   "nexus/correctness-no-load-time-work",
		data:   "a file that imports the judged one by name",
		files:  map[string]string{"source/Main.ts": "import './orders/Orders';\n"},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowWorksAtLoad,
		edit: writing("source/Other.ts",
			"import { Orders } from './orders/Orders';\nexport const count = Orders.length;\n"),
	},
	{
		rule:   "nexus/correctness-no-load-time-work",
		data:   "the main package.json names",
		files:  map[string]string{"package.json": `{ "main": "source/orders/Orders.ts" }`},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowWorksAtLoad,
		edit:   writing("package.json", "{}"),
	},
	{
		rule: "nexus/correctness-no-load-time-work",
		data: "the main a wrangler config names",
		files: map[string]string{
			"source/orders/wrangler.toml": fingerprintRowWrangler("Orders.ts"),
			"source/orders/Other.ts":      "export const Other = 1;\n",
		},
		judged: "source/orders/Orders.ts",
		source: fingerprintRowWorksAtLoad,
		edit:   writing("source/orders/wrangler.toml", fingerprintRowWrangler("Other.ts")),
	},
	{
		rule: "nexus/correctness-no-load-time-work",
		data: "whether a scenes file's importer loads it",
		files: map[string]string{
			"source/tests/Orders.WebBrowser.Test.tsx": "import type { Opened } from './Orders.WebBrowser.Scenes';\n" +
				"export type OpenedType = typeof Opened;\n",
		},
		judged: "source/tests/Orders.WebBrowser.Scenes.tsx",
		source: "export const Opened: number[] = [];\nOpened.push(1);\n",
		edit: writing("source/tests/Orders.WebBrowser.Test.tsx",
			"import { Opened } from './Orders.WebBrowser.Scenes';\nexport const Read = Opened;\n"),
	},
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "the file EnterCloudflareWorkerEnvironment maps to",
		files: map[string]string{
			"workers/orders/wrangler.toml": fingerprintRowWrangler("OrdersWorkerMain.ts"),
		},
		judged: "workers/orders/OrdersWorkerMain.ts",
		source: fingerprintRowUnentered,
		edit:   writing(fingerprintRowEnterCloudflare, "export {};\n"),
	},
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "whether the module the main imports first enters",
		files: map[string]string{
			fingerprintRowEnterCloudflare:  "export {};\n",
			"workers/orders/wrangler.toml": fingerprintRowWrangler("OrdersWorkerMain.ts"),
			"workers/orders/Setup.ts":      fingerprintRowEntersWorker,
		},
		judged:     "workers/orders/OrdersWorkerMain.ts",
		source:     fingerprintRowStartsWithSetup,
		edit:       writing("workers/orders/Setup.ts", "export const Prepared = true;\n"),
		movesTypes: true,
	},
	// The main is reported on both sides of the edit, under the name of the module the fix writes.
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "whether Base's preload enters, which the main doesn't import",
		files: map[string]string{
			"tsconfig.json": strings.Replace(fingerprintRowConfiguration, `"paths": {`,
				`"paths": { "@base/*": ["./libraries/base/*"],`, 1),
			fingerprintRowEnterCloudflare:                               "export {};\n",
			"workers/orders/wrangler.toml":                              fingerprintRowWrangler("OrdersWorkerMain.ts"),
			"libraries/base/source/foundation/startup/WorkerPreload.ts": "export const Prepared = true;\n",
		},
		judged: "workers/orders/OrdersWorkerMain.ts",
		source: fingerprintRowUnentered,
		edit:   writing("libraries/base/source/foundation/startup/WorkerPreload.ts", fingerprintRowEntersWorker),
	},
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "the main a wrangler config names",
		files: map[string]string{
			fingerprintRowEnterCloudflare:       "export {};\n",
			"workers/orders/wrangler.toml":      fingerprintRowWrangler("OtherWorkerMain.ts"),
			"workers/orders/OtherWorkerMain.ts": "export default {};\n",
		},
		judged: "workers/orders/OrdersWorkerMain.ts",
		source: fingerprintRowUnentered,
		edit:   writing("workers/orders/wrangler.toml", fingerprintRowWrangler("OrdersWorkerMain.ts")),
	},
}
