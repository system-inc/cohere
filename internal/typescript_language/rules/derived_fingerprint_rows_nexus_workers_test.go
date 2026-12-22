package rules

import "maps"

// The files the worker rules' rows share: a worker whose main reaches a file through Start.ts, which imports it for a
// type alone or uses it.
const (
	fingerprintRowWorkerConfiguration = "workers/orders/wrangler.toml"
	fingerprintRowWorkerMain          = "workers/orders/OrdersWorkerMain.ts"
	fingerprintRowWorkerStart         = "workers/orders/Start.ts"
	fingerprintRowWorkerRegion        = "workers/orders/Region.ts"
	fingerprintRowStartsMain          = "import { start } from './Start';\nexport default { start };\n"
	fingerprintRowReadsRegion         = "export const Region = process.env.REGION;\n"
	fingerprintRowLoadsWords          = "import { Words } from './translations/en';\nexport const Region = Words;\n"
	fingerprintRowTypesRegion         = "import { Region } from './Region';\nexport type RegionType = typeof Region;\nexport const start = () => 1;\n"
	fingerprintRowUsesRegion          = "import { Region } from './Region';\nexport const start = () => Region;\n"
	fingerprintRowWorkerWords         = "workers/orders/translations/en.ts"
	fingerprintRowOtherWorker         = "workers/orders/Other.ts"
	fingerprintRowStartsNothing       = "export default {};\n"
)

// fingerprintRowWorker is a worker whose main uses Region.ts through Start.ts, with Node's globals declared, and files
// beside them, or in their place.
func fingerprintRowWorker(files map[string]string) map[string]string {
	worker := map[string]string{
		"types/globals.d.ts":              fingerprintRowNodeGlobals,
		fingerprintRowWorkerConfiguration: fingerprintRowWrangler("OrdersWorkerMain.ts"),
		fingerprintRowWorkerMain:          fingerprintRowStartsMain,
		fingerprintRowWorkerStart:         fingerprintRowUsesRegion,
		fingerprintRowWorkerWords:         "export const Words = 'Order';\n",
	}
	maps.Copy(worker, files)
	return worker
}

// nexusWorkerFingerprintRows are the rows of nexus's derived rules that judge what runs on a Cloudflare worker.
var nexusWorkerFingerprintRows = []fingerprintRow{
	{
		rule:   "nexus/correctness-no-node-global-on-workerd",
		data:   "how a file between the worker's main and the judged one uses its import",
		files:  fingerprintRowWorker(map[string]string{fingerprintRowWorkerStart: fingerprintRowTypesRegion}),
		judged: fingerprintRowWorkerRegion,
		source: fingerprintRowReadsRegion,
		edit:   writing(fingerprintRowWorkerStart, fingerprintRowUsesRegion),
	},
	{
		rule: "nexus/correctness-no-node-global-on-workerd",
		data: "the config's flag that gives a worker Node's globals",
		files: fingerprintRowWorker(map[string]string{
			fingerprintRowWorkerConfiguration: fingerprintRowWrangler("OrdersWorkerMain.ts") +
				"compatibility_flags = [\"nodejs_compat\"]\n",
		}),
		judged: fingerprintRowWorkerRegion,
		source: fingerprintRowReadsRegion,
		edit:   writing(fingerprintRowWorkerConfiguration, fingerprintRowWrangler("OrdersWorkerMain.ts")),
	},
	{
		rule: "nexus/correctness-no-node-global-on-workerd",
		data: "the config's define that replaces the read",
		files: fingerprintRowWorker(map[string]string{
			fingerprintRowWorkerConfiguration: fingerprintRowWrangler("OrdersWorkerMain.ts") +
				"\n[define]\n\"process.env.REGION\" = \"'us'\"\n",
		}),
		judged: fingerprintRowWorkerRegion,
		source: fingerprintRowReadsRegion,
		edit:   writing(fingerprintRowWorkerConfiguration, fingerprintRowWrangler("OrdersWorkerMain.ts")),
	},
	{
		rule: "nexus/correctness-no-node-global-on-workerd",
		data: "the main a wrangler config names",
		files: fingerprintRowWorker(map[string]string{
			fingerprintRowWorkerConfiguration: fingerprintRowWrangler("Other.ts"),
			fingerprintRowOtherWorker:         fingerprintRowStartsNothing,
		}),
		judged: fingerprintRowWorkerRegion,
		source: fingerprintRowReadsRegion,
		edit:   writing(fingerprintRowWorkerConfiguration, fingerprintRowWrangler("OrdersWorkerMain.ts")),
	},
	{
		// A program with the byte encodings leaves Buffer to nexus/consistency-no-node-buffer.
		rule: "nexus/correctness-no-node-global-on-workerd",
		data: "the file nexus's byte encodings map to",
		files: fingerprintRowWorker(map[string]string{
			"types/globals.d.ts":                              "declare const Buffer: { from(text: string): unknown };\n",
			"libraries/nexus/source/encoding/ByteEncoding.ts": "export {};\n",
		}),
		judged: fingerprintRowWorkerRegion,
		source: "export const Region = Buffer.from('a');\n",
		edit:   removing("libraries/nexus/source/encoding/ByteEncoding.ts"),
	},
	{
		rule: "nexus/correctness-no-node-global-on-workerd",
		data: "a declaration that makes the global the program's own",
		files: fingerprintRowWorker(map[string]string{
			"types/globals.d.ts": "export {};\n",
			"source/Globals.ts": "export {};\ndeclare global {\n" +
				"    var process: { env: Record<string, string | undefined> };\n}\n",
		}),
		judged:     fingerprintRowWorkerRegion,
		source:     fingerprintRowReadsRegion,
		edit:       writing("source/Globals.ts", "export {};\n"),
		movesTypes: true,
	},
	{
		rule:   "nexus/boundary-no-worker-translations-import",
		data:   "how a file between the worker's main and the judged one uses its import",
		files:  fingerprintRowWorker(map[string]string{fingerprintRowWorkerStart: fingerprintRowTypesRegion}),
		judged: fingerprintRowWorkerRegion,
		source: fingerprintRowLoadsWords,
		edit:   writing(fingerprintRowWorkerStart, fingerprintRowUsesRegion),
	},
	{
		// A worker that renders an email answers no client, so its words are left. Mail.ts holds the package in the
		// program either way, since a declaration file joining it moves every file's type fingerprint.
		rule: "nexus/boundary-no-worker-translations-import",
		data: "another file of the worker's that renders an email",
		files: fingerprintRowWorker(map[string]string{
			"node_modules/@react-email/render/package.json": `{ "name": "@react-email/render", "version": "1.0.0", ` +
				`"types": "index.d.ts" }`,
			"node_modules/@react-email/render/index.d.ts": "export declare function render(): string;\n",
			"source/Mail.ts": "import { render } from '@react-email/render';\nexport const Mail = render;\n",
		}),
		judged: fingerprintRowWorkerRegion,
		source: fingerprintRowLoadsWords,
		edit: writing(fingerprintRowWorkerMain, "import { render } from '@react-email/render';\n"+
			"import { start } from './Start';\nexport default { start, render };\n"),
	},
	{
		rule: "nexus/boundary-no-worker-translations-import",
		data: "the main a wrangler config names",
		files: fingerprintRowWorker(map[string]string{
			fingerprintRowWorkerConfiguration: fingerprintRowWrangler("Other.ts"),
			fingerprintRowOtherWorker:         fingerprintRowStartsNothing,
		}),
		judged: fingerprintRowWorkerRegion,
		source: fingerprintRowLoadsWords,
		edit:   writing(fingerprintRowWorkerConfiguration, fingerprintRowWrangler("OrdersWorkerMain.ts")),
	},
	{
		rule: "nexus/boundary-no-worker-translations-import",
		data: "where the judged file's import resolves",
		files: fingerprintRowWorker(map[string]string{
			"tsconfig.json":   withPaths(`"@words/*": ["./overrides/*", "./workers/orders/translations/*"]`),
			"overrides/en.ts": "export const Words = 'Override';\n",
		}),
		judged:     fingerprintRowWorkerRegion,
		source:     "import { Words } from '@words/en';\nexport const Region = Words;\n",
		edit:       removing("overrides/en.ts"),
		movesTypes: true,
	},
}
