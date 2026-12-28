package rules

import "maps"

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

// The files the rows of an access table share: a lending library's loans, whose table says who holds one, the service
// that compares it with the caller by hand and never imports the table, and the few names of Nexus's and Base's both
// read.
const (
	fingerprintRowLoanTableFile = "source/loan/LoanAccess.ts"
	fingerprintRowLoanService   = "source/loan/LoanService.ts"
	fingerprintRowSessionFile   = "libraries/base/source/foundation/access-control/SessionContext.ts"
	fingerprintRowSession       = "export interface AccountContextInterface { readonly profileId: string }\n"
	fingerprintRowActByFile     = "source/loan/ToActBy.ts"
	fingerprintRowActBy         = "import { Caller } from '@nexus/source/api/Access';\n" +
		"export const ToActBy = Caller.profileId;\n"
	fingerprintRowLoanTable = "import { Access } from '@nexus/source/api/Access';\n" +
		"import { LoanEntitySchema } from './Loan';\nimport { ToActBy } from './ToActBy';\n" +
		"export const LoanAccess = Access.fromEntity(LoanEntitySchema, " +
		"{ relationships: { Holder: { holderProfileId: ToActBy } } });\n"
	fingerprintRowComparesByHand = "import type { AccountContextInterface } from " +
		"'@base/source/foundation/access-control/SessionContext';\nimport type { LoanType } from './Loan';\n" +
		"export const isMine = (loan: LoanType, account: AccountContextInterface) =>\n" +
		"\tloan.holderProfileId === account.profileId;\n"
)

// loanTableFiles is the lending library with files over its own.
func loanTableFiles(files map[string]string) map[string]string {
	library := map[string]string{
		"tsconfig.json": withPaths(fingerprintRowBaseMappings),
		"libraries/nexus/source/schema/Schema.ts": "export interface SchemaInterface<Output> " +
			"{ readonly read: () => Output }\n" +
			"export declare function entity<Fields>(identifier: string, fields: Fields): {\n" +
			"\treadonly fields: Fields;\n\treadonly row: { [Key in keyof Fields]: " +
			"Fields[Key] extends SchemaInterface<infer Output> ? Output : never };\n};\n" +
			"export declare function text(): SchemaInterface<string>;\n",
		"libraries/nexus/source/api/Access.ts": "export const Caller = " +
			"{ profileId: { caller: 'ProfileId' } } as const;\n" +
			"export declare function accessFromEntity(entity: object, said: object): object;\n" +
			"export const Access = { fromEntity: accessFromEntity };\n",
		"source/loan/Loan.ts": "import * as Schema from '@nexus/source/schema/Schema';\n" +
			"export const LoanEntitySchema = Schema.entity('Loan', { holderProfileId: Schema.text() });\n" +
			"export type LoanType = (typeof LoanEntitySchema)['row'];\n",
		fingerprintRowSessionFile: fingerprintRowSession,
		fingerprintRowActByFile:   fingerprintRowActBy,
	}
	maps.Copy(library, files)
	return library
}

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
	{
		rule:   "base/consistency-no-hand-compared-caller",
		data:   "an access table in a file the comparison never imports",
		files:  loanTableFiles(nil),
		judged: fingerprintRowLoanService,
		source: fingerprintRowComparesByHand,
		edit:   writing(fingerprintRowLoanTableFile, fingerprintRowLoanTable),
	},
	{
		rule:   "base/consistency-no-hand-compared-caller",
		data:   "the const a table holds the column to",
		files:  loanTableFiles(map[string]string{fingerprintRowLoanTableFile: fingerprintRowLoanTable}),
		judged: fingerprintRowLoanService,
		source: fingerprintRowComparesByHand,
		edit:   writing(fingerprintRowActByFile, "export const ToActBy = 'nobody';\n"),
	},
	{
		rule: "base/consistency-no-hand-compared-caller",
		data: "whether Base declares a name the caller's own is known by",
		files: loanTableFiles(map[string]string{
			fingerprintRowLoanTableFile: fingerprintRowLoanTable,
			fingerprintRowSessionFile:   "export const session = 1;\n",
		}),
		judged: "source/loan/LoanNames.ts",
		source: "export const profileId = 'loan';\n",
		edit:   writing(fingerprintRowSessionFile, fingerprintRowSession),
	},
}
