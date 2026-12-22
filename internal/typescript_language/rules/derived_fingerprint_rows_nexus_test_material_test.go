package rules

import "maps"

// The files the test material rows share: a test, and a file test support alone would hold.
const (
	fingerprintRowMaterialRun    = "export const Run = 1;\n"
	fingerprintRowMaterialHelper = "export const Helper = 1;\n"
	fingerprintRowOther          = "source/Other.ts"
	fingerprintRowOtherAlone     = "export const Other = 1;\n"
	fingerprintRowReadsSample    = "import { readFileSync } from 'node:fs';\nimport { join } from 'node:path';\n" +
		"import { Run } from '../Run';\nexport const Read = [\n    Run,\n" +
		"    readFileSync(join(import.meta.dirname, '../samples/a.json'), 'utf8'),\n];\n"
	fingerprintRowReadsKit = "import { readdirSync } from 'node:fs';\nimport { join } from 'node:path';\n" +
		"import { Run } from '../Run';\nexport const Read = [\n    Run,\n" +
		"    readdirSync(join(import.meta.dirname, '../kit')),\n];\n"
)

// testSupportFingerprintRow is a row judging Helper.ts, which a test imports: the edit takes away what else reaches it,
// leaving it test support outside a `tests` folder.
func testSupportFingerprintRow(data string, files map[string]string, edited string, after string) fingerprintRow {
	held := map[string]string{
		"source/Run.ts": fingerprintRowMaterialRun,
		"source/tests/Run.Test.ts": "import { Run } from '../Run';\nimport { Helper } from '../Helper';\n" +
			"export const Read = [Run, Helper];\n",
	}
	maps.Copy(held, files)
	return fingerprintRow{
		rule:   "nexus/consistency-require-test-material-in-tests-folder",
		data:   data,
		files:  held,
		judged: "source/Helper.ts",
		source: fingerprintRowMaterialHelper,
		edit:   writing(edited, after),
	}
}

// besideALibrary is row with libraries/kit a repository of its own. A library's files are judged with no survey of test
// support, and Kit.ts is walked before the root's source, so the library asks for its fingerprint first.
func besideALibrary(row fingerprintRow) fingerprintRow {
	row.nested = "libraries/kit"
	return row
}

// nexusTestMaterialFingerprintRows are the rows of nexus/consistency-require-test-material-in-tests-folder, whose
// verdict on a file is a survey of the whole program, the disk beside it among what it reads.
var nexusTestMaterialFingerprintRows = []fingerprintRow{
	besideALibrary(testSupportFingerprintRow("an importer, in an application holding a library of its own repository",
		map[string]string{
			"libraries/kit/Kit.ts": "export const Kit = 1;\n",
			fingerprintRowOther:    "import { Helper } from './Helper';\nexport const Other = Helper;\n",
		}, fingerprintRowOther, fingerprintRowOtherAlone)),
	testSupportFingerprintRow("a product file that imports the judged one", map[string]string{
		fingerprintRowOther: "import { Helper } from './Helper';\nexport const Other = Helper;\n",
	}, fingerprintRowOther, fingerprintRowOtherAlone),
	testSupportFingerprintRow("a product file whose text names the judged one's path", map[string]string{
		fingerprintRowOther: "export const Other = 'source/Helper.ts';\n",
	}, fingerprintRowOther, fingerprintRowOtherAlone),
	testSupportFingerprintRow("a product file that imports an importer of the judged one", map[string]string{
		"source/tests/Run.Test.ts": "import { Run } from '../Run';\nimport { Middle } from '../Middle';\n" +
			"export const Read = [Run, Middle];\n",
		"source/Middle.ts":  "import { Helper } from './Helper';\nexport const Middle = Helper;\n",
		fingerprintRowOther: "import { Middle } from './Middle';\nexport const Other = Middle;\n",
	}, fingerprintRowOther, fingerprintRowOtherAlone),
	{
		rule: "nexus/consistency-require-test-material-in-tests-folder",
		data: "the files in a folder outside the program",
		files: map[string]string{
			"source/Run.ts":         fingerprintRowMaterialRun,
			"source/samples/a.json": "{}\n",
			"source/samples/b.json": "{}\n",
		},
		judged: "source/tests/Run.Test.ts",
		source: fingerprintRowReadsSample,
		edit:   removing("source/samples/b.json"),
	},
	{
		// The finding is there on both sides of the edit, and asks for a rename once the folder holds a test.
		rule: "nexus/consistency-require-test-material-in-tests-folder",
		data: "whether the reported folder holds a test",
		files: map[string]string{
			"source/Run.ts":        fingerprintRowMaterialRun,
			"source/kit/data.json": "{}\n",
		},
		judged: "source/tests/Run.Test.ts",
		source: fingerprintRowReadsKit,
		edit:   writing("source/kit/Extra.Test.ts", "export const Extra = 1;\n"),
	},
	{
		rule: "nexus/consistency-require-test-material-in-tests-folder",
		data: "the submodules .gitmodules names",
		files: map[string]string{
			".gitmodules":         "[submodule \"kit\"]\n\tpath = vendor/kit\n",
			"vendor/kit/Thing.ts": "export const Thing = 1;\n",
		},
		judged: "vendor/kit/Thing.Test.ts",
		source: "import { Thing } from './Thing';\nexport const Read = Thing;\n",
		edit:   writing(".gitmodules", ""),
	},
	{
		// The folder holding the file an import of nexus's Test resolves to is its Test module, whose fakes are
		// product.
		rule: "nexus/consistency-require-test-material-in-tests-folder",
		data: "where another file's import of nexus's Test resolves",
		files: map[string]string{
			"libraries/nexus/source/test/Test.ts": "export const Test = 1;\n",
			"source/Run.ts":                       fingerprintRowMaterialRun,
			"source/tests/Run.Test.ts": "import { Test } from '@nexus/source/test/Test';\n" +
				"export const Read = Test;\n",
		},
		judged: "libraries/nexus/source/test/TestFake.ts",
		source: "export const TestFake = 1;\n",
		edit:   writing("source/tests/Run.Test.ts", "export const Read = 1;\n"),
	},
	{
		// Other.Test.ts keeps the folder reported throughout, so the rule's own fingerprint holds still.
		rule: "nexus/consistency-require-test-material-in-tests-folder",
		data: "where the judged test's import resolves",
		files: map[string]string{
			"tsconfig.json": withPaths(`"@samples/*": ["./source/tests/overrides/*", ` +
				`"./source/samples/*"]`),
			"source/Main.ts":                   "export const Main = 1;\n",
			"source/samples/Values.ts":         "export const Values = 1;\n",
			"source/tests/overrides/Values.ts": "export const Values = 1;\n",
			"source/tests/Other.Test.ts": "import { Values } from '../samples/Values';\n" +
				"export const Read = Values;\n",
		},
		judged:     "source/tests/Run.Test.ts",
		source:     "import { Values } from '@samples/Values';\nexport const Read = Values;\n",
		edit:       removing("source/tests/overrides/Values.ts"),
		movesTypes: true,
	},
}
