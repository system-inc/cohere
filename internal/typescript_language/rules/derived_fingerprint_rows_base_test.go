package rules

// The files Base's rows share: the worker runtime that makes a program Base's, where the configuration's `paths` map
// its name, and a module importing a worker.
const (
	fingerprintRowBaseRuntime  = "libraries/base/source/foundation/base/BaseWorkerRuntime.ts"
	fingerprintRowBaseRuns     = "export class BaseWorkerRuntime {}\n"
	fingerprintRowBaseModule   = "source/modules/commerce/CommerceService.ts"
	fingerprintRowBaseWorker   = "workers/api/ApiWorker.ts"
	fingerprintRowWorkerClass  = "export class ApiWorker {}\n"
	fingerprintRowImportsApi   = "import { ApiWorker } from '@project/workers/api/ApiWorker';\nexport const worker = new ApiWorker();\n"
	fingerprintRowBaseMappings = `"@base/*": ["./libraries/base/*"], "@project/*": ["./overrides/*", "./*"]`
)

// baseFingerprintRows are the rows of Base's derived rules.
var baseFingerprintRows = []fingerprintRow{
	{
		rule: "base/boundary-no-module-worker-import",
		data: "the file Base's worker runtime maps to",
		files: map[string]string{
			"tsconfig.json":          withPaths(fingerprintRowBaseMappings),
			fingerprintRowBaseWorker: fingerprintRowWorkerClass,
		},
		judged: fingerprintRowBaseModule,
		source: fingerprintRowImportsApi,
		edit:   writing(fingerprintRowBaseRuntime, fingerprintRowBaseRuns),
	},
	{
		rule: "base/boundary-no-module-worker-import",
		data: "the workers folder package.json names",
		files: map[string]string{
			"tsconfig.json":           withPaths(fingerprintRowBaseMappings),
			"package.json":            `{ "name": "fixture", "base": { "workersFolder": "jobs" } }`,
			fingerprintRowBaseRuntime: fingerprintRowBaseRuns,
			fingerprintRowBaseWorker:  fingerprintRowWorkerClass,
		},
		judged: fingerprintRowBaseModule,
		source: fingerprintRowImportsApi,
		edit:   writing("package.json", `{ "name": "fixture", "base": { "workersFolder": "workers" } }`),
	},
	{
		rule: "base/boundary-no-module-worker-import",
		data: "where the import resolves",
		files: map[string]string{
			"tsconfig.json":                         withPaths(fingerprintRowBaseMappings),
			fingerprintRowBaseRuntime:               fingerprintRowBaseRuns,
			fingerprintRowBaseWorker:                fingerprintRowWorkerClass,
			"overrides/" + fingerprintRowBaseWorker: fingerprintRowWorkerClass,
		},
		judged:     fingerprintRowBaseModule,
		source:     fingerprintRowImportsApi,
		edit:       removing("overrides/" + fingerprintRowBaseWorker),
		movesTypes: true,
	},
}
