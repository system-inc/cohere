package rules

import "maps"

// The files the entry rules' rows share: nexus's Enter modules, each where the configuration's `paths` map its name, an
// entry that enters first and one that does not, and an Enter module's text beside the module it enters through.
const (
	fingerprintRowEnterBuild      = "libraries/nexus/source/environment/EnterBuildEnvironment.ts"
	fingerprintRowEnterCloudflare = "libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment.ts"
	fingerprintRowUnentered       = "import { RootLayout } from '@structure/source/layouts/RootLayout';\n" +
		"export const Entry = RootLayout;\n"
	fingerprintRowEntered = "import '@nexus/source/environment/EnterBuildEnvironment';\n" + fingerprintRowUnentered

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
		rule:   "nexus/correctness-require-environment-entered-first",
		data:   "the file EnterBuildEnvironment maps to",
		files:  map[string]string{},
		judged: "app/layout.tsx",
		source: fingerprintRowUnentered,
		edit:   writing(fingerprintRowEnterBuild, "export {};\n"),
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
		data: "a layout above the judged one",
		files: map[string]string{
			fingerprintRowEnterBuild: "export {};\n",
			"app/layout.tsx":         fingerprintRowEntered,
		},
		judged: "app/(main)/layout.tsx",
		source: fingerprintRowUnentered,
		edit:   removing("app/layout.tsx"),
	},
	{
		rule: "nexus/correctness-require-environment-entered-first",
		data: "the main a wrangler config names",
		files: map[string]string{
			fingerprintRowEnterCloudflare:  "export {};\n",
			"workers/orders/wrangler.toml": fingerprintRowWrangler("OtherWorkerMain.ts"),
			"workers/orders/OtherWorkerMain.ts": "import " +
				"'@nexus/source/environment/EnterCloudflareWorkerEnvironment';\nexport default {};\n",
		},
		judged: "workers/orders/OrdersWorkerMain.ts",
		source: fingerprintRowUnentered,
		edit:   writing("workers/orders/wrangler.toml", fingerprintRowWrangler("OrdersWorkerMain.ts")),
	},
}
