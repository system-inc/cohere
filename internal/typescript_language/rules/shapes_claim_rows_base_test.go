package rules

// nexusPathsTsconfig is a project that imports nexus by its alias, so its `paths` say which files are nexus's.
const nexusPathsTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// baseShapesClaimRows are the base plugin's rows.
var baseShapesClaimRows = []shapesClaimRow{
	// A program is Base's once Base's worker runtime is a file it holds.
	{
		rule: "base/boundary-no-module-worker-import",
		files: map[string]string{
			"tsconfig.json":          withPaths(fingerprintRowBaseMappings),
			fingerprintRowBaseWorker: fingerprintRowWorkerClass,
			fingerprintRowBaseModule: fingerprintRowImportsApi,
		},
		judged: fingerprintRowBaseModule,
		edited: map[string]string{fingerprintRowBaseRuntime: fingerprintRowBaseRuns},
	},
	// A comparison is judged by an access table, by the const the table holds the column to, and by the entity's
	// fields.
	{
		rule: "base/consistency-no-hand-compared-caller",
		files: loanTableFiles(map[string]string{
			fingerprintRowLoanTableFile: "// Who somebody is to a loan.\n" + fingerprintRowLoanTable,
			fingerprintRowLoanService:   fingerprintRowComparesByHand,
		}),
		judged: fingerprintRowLoanService,
		edited: map[string]string{fingerprintRowActByFile: "export const ToActBy = 'nobody';\n"},
	},
	// An adapter may write to the console, and it is one while the module that declares its interface defines a
	// capability by it.
	{
		rule: "base/consistency-no-console",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/capabilities/Capability.ts": "// How a capability finds its adapter.\n" +
				"export interface CapabilityDefinitionInterface<AdapterInterface> {\n" +
				"\treadonly currentAdapter: () => AdapterInterface;\n}\n" +
				"export function defineCapability<AdapterInterface>(\n\tname: string,\n" +
				"\tselect: () => AdapterInterface,\n" +
				"): CapabilityDefinitionInterface<AdapterInterface> {\n\tvoid name;\n" +
				"\treturn { currentAdapter: select };\n}\n",
			"libraries/nexus/source/log/Log.ts": "// Where a line goes.\n" +
				"import { defineCapability } from '../capabilities/Capability';\n" +
				"export interface LogAdapterInterface {\n\treadonly say: (line: string) => void;\n}\n" +
				"declare const logInEnvironment: LogAdapterInterface;\n" +
				"const logs = defineCapability<LogAdapterInterface>('Log', () => logInEnvironment);\n" +
				"export function currentLogAdapter(): LogAdapterInterface {\n\treturn logs.currentAdapter();\n}\n",
			"libraries/nexus/source/log/LogConsoleAdapter.ts": "import type { LogAdapterInterface } from './Log';\n" +
				"export const LogConsoleAdapter: LogAdapterInterface = {\n" +
				"\tsay: function (line) {\n\t\tconsole.log(line);\n\t},\n};\n",
		},
		judged: "libraries/nexus/source/log/LogConsoleAdapter.ts",
		edited: map[string]string{
			"libraries/nexus/source/log/Log.ts": "export interface LogAdapterInterface {\n" +
				"\treadonly say: (line: string) => void;\n}\n" +
				"declare const logInEnvironment: LogAdapterInterface;\n" +
				"export function currentLogAdapter(): LogAdapterInterface {\n\treturn logInEnvironment;\n}\n",
		},
	},
}
