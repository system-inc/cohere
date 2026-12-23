package rules

import "strings"

// capabilityShapesModule is one of nexus's modules exporting a capability with some members, by its path.
func capabilityShapesModule(module string, name string, members []string) map[string]string {
	return map[string]string{
		"libraries/nexus/source/" + module + ".ts": "export const shop = 'corner';\n// What a program calls.\n" +
			"export declare const " + name + ": { " + strings.Join(members, "(): void; ") + "(): void };\n",
	}
}

// capabilityShapesFiles is a project holding capabilityShapesModule, a file with the globals the configuration's
// library leaves out, and the judged file, Caller.ts.
func capabilityShapesFiles(
	module string,
	name string,
	members []string,
	caller string,
	globals string,
) map[string]string {
	files := capabilityShapesModule(module, name, members)
	files["tsconfig.json"] = nexusPathsTsconfig
	files["Caller.ts"] = caller
	if globals != "" {
		files["globals.d.ts"] = globals
	}
	return files
}

// ownTextShapesClaimRows are the rules on shapes that read their own file's comments or text, most of them to place an
// edit. The capability rules name the member that stands in for a reach only where nexus's module has it.
var ownTextShapesClaimRows = []shapesClaimRow{
	{
		rule: "nexus/correctness-require-clock",
		files: capabilityShapesFiles("time/Clock", "Clock",
			[]string{"elapsedInMilliseconds", "nowAsDate", "schedule", "scheduleRepeating", "nowInMilliseconds"},
			"export const at = Date.now();\n", ""),
		judged: "Caller.ts",
		edited: capabilityShapesModule("time/Clock", "Clock",
			[]string{"elapsedInMilliseconds", "nowAsDate", "schedule", "scheduleRepeating"}),
	},
	{
		rule: "nexus/correctness-require-environment-variable",
		files: capabilityShapesFiles("environment/EnvironmentVariables", "EnvironmentVariables",
			[]string{"all", "set", "get"},
			"export const at = process.env.HOME;\n", fingerprintRowNodeGlobals),
		judged: "Caller.ts",
		edited: capabilityShapesModule("environment/EnvironmentVariables", "EnvironmentVariables",
			[]string{"all", "set"}),
	},
	{
		rule: "nexus/correctness-require-process-end",
		files: capabilityShapesFiles("system/Process", "Process",
			[]string{"end", "exitWithError"},
			"process.exit(1);\n", fingerprintRowNodeGlobals),
		judged: "Caller.ts",
		edited: capabilityShapesModule("system/Process", "Process",
			[]string{"end"}),
	},
	{
		rule: "nexus/correctness-require-random",
		files: capabilityShapesFiles("security/Random", "Random",
			[]string{"uuid", "fraction"},
			"export const at = Math.random();\n", ""),
		judged: "Caller.ts",
		edited: capabilityShapesModule("security/Random", "Random",
			[]string{"uuid"}),
	},
	{
		rule: "nexus/correctness-require-standard-streams",
		files: capabilityShapesFiles("log/Log", "Log",
			[]string{"error", "warning", "debug", "information"},
			"console.log('started');\n", fingerprintRowNodeGlobals),
		judged: "Caller.ts",
		edited: capabilityShapesModule("log/Log", "Log",
			[]string{"error", "warning", "debug"}),
	},
	{
		rule: "nexus/correctness-require-working-directory",
		files: capabilityShapesFiles("system/Process", "Process",
			[]string{"changeWorkingDirectory", "workingDirectory"},
			"export const at = process.cwd();\n", fingerprintRowNodeGlobals),
		judged: "Caller.ts",
		edited: capabilityShapesModule("system/Process", "Process",
			[]string{"changeWorkingDirectory"}),
	},
	// The fix names Instant's own reading of the text, only where Instant has it.
	{
		rule: "nexus/correctness-require-instant",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/time/Instant.ts": "export const shop = 'corner';\n// A moment.\n" +
				"export interface InstantInterface {\n\treadonly instant: true;\n}\n" +
				"export declare const Instant: { fromRfc3339DateTime(text: string): InstantInterface };\n",
			"Caller.ts": "export const at = new Date('2026-01-16T09:00:00Z');\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"libraries/nexus/source/time/Instant.ts": "export const shop = 'corner';\n" +
				"export interface InstantInterface {\n\treadonly instant: true;\n}\n" +
				"export declare const Instant: { now(): InstantInterface };\n",
		},
	},
	// The capability is named in place of the function only for a member it has.
	{
		rule: "nexus/correctness-no-call-through-current-capability",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/security/Random.ts": "export const shop = 'corner';\n// What draws in effect.\n" +
				"export interface RandomAdapterInterface {\n\treadonly fraction: () => number;\n}\n" +
				"export declare function currentRandom(): RandomAdapterInterface;\n" +
				"export declare const Random: { readonly fraction: () => number };\n",
			"Caller.ts": "import { currentRandom } from '@nexus/source/security/Random';\n" +
				"export const drawn = currentRandom().fraction();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"libraries/nexus/source/security/Random.ts": "export const shop = 'corner';\n" +
				"export interface RandomAdapterInterface {\n\treadonly fraction: () => number;\n}\n" +
				"export declare function currentRandom(): RandomAdapterInterface;\n",
		},
	},
	// A key is named where its type declares it, and here only when nothing does.
	{
		rule: "nexus/boundary-no-product-name",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\n" +
				"export interface OrderType {\n\tisForPhi: string;\n}\n",
			"Caller.ts": "import type { OrderType } from './Order';\n" +
				"export const order: OrderType = { isForPhi: 'late' };\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport type OrderType = Record<string, string>;\n",
		},
	},
	// Brackets are the way past `private`, which the member's declaration says.
	{
		rule:   "@typescript-eslint/dot-notation",
		option: `{"allowPrivateClassPropertyAccess": true}`,
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\n" +
				"export class Order {\n\tprivate total = 1;\n}\n",
			"Caller.ts": "import { Order } from './Order';\nexport const total = new Order()['total'];\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport class Order {\n\ttotal = 1;\n}\n",
		},
	},
	// A template holding one value adds nothing when the value is text already.
	{
		rule: "@typescript-eslint/no-unnecessary-template-expression",
		files: map[string]string{
			"Order.ts":  "export const shop = 'corner';\n// Who placed it.\nexport declare const customer: string;\n",
			"Caller.ts": "import { customer } from './Order';\nexport const label = `${customer}`;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport declare const customer: number;\n",
		},
	},
	// A file's load-time work is its program's own when the file starts it, which how others import it says.
	{
		rule: "nexus/correctness-no-load-time-work",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"Main.ts":       "// Starts the shop.\nimport './Caller';\n",
			"Caller.ts":     fingerprintRowWorksAtLoad,
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Main.ts": "import { Orders } from './Caller';\nexport const count = Orders.length;\n",
		},
	},
}
