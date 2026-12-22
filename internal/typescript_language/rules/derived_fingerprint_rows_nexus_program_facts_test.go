package rules

import "strings"

// The files the rows here share: the folder Nexus keeps its Clock in, and all the clock capability needs of a value.
const (
	fingerprintRowTimeFolder   = "libraries/nexus/source/time/"
	fingerprintRowClockMembers = "{ nowInMilliseconds(): number; elapsedInMilliseconds(): number; nowAsDate(): Date; " +
		"schedule(): void; scheduleRepeating(): void }"
	// The overload a union of two functions picks for a string is the one its first member writes first.
	fingerprintRowClockFirst = "{ (input: string): " + fingerprintRowClockMembers + "; (input: unknown): string };\n"
	fingerprintRowClockLast  = "{ (input: unknown): string; (input: string): " + fingerprintRowClockMembers + " };\n"
	fingerprintRowClockPick  = "declare const flag: boolean;\nconst chosen = flag ? mike : zulu;\n" +
		"export const Clock = chosen('one');\n"
)

// clockFingerprintRow is a row of a clock the judged file never imports. The edit gives Clock.ts's own type the member
// that reads the time, so the finding on the judged file comes to name that member and to carry a fix.
func clockFingerprintRow(data string, files map[string]string, edited string, after string) fingerprintRow {
	return fingerprintRow{
		rule:   "nexus/correctness-require-clock",
		data:   data,
		files:  files,
		judged: "source/orders/Orders.ts",
		source: "export const reach = () => Date.now();\n",
		edit:   writing(edited, after),
	}
}

// nexusProgramFactsFingerprintRows are rows whose edit moves the type of a mapped module, and neither a file's text nor
// where an import resolves: what the program itself says of its files (program_facts). The clock's rule stands for
// every rule keyed on import_closure.Fingerprint, which holds them.
var nexusProgramFactsFingerprintRows = []fingerprintRow{
	// A default import from a module of a CommonJS file is an object holding its default export, and of a module's the
	// export itself.
	clockFingerprintRow("the module format of a file the mapped module imports", map[string]string{
		"tsconfig.json": strings.NewReplacer(`"ESNext"`, `"NodeNext"`, `"bundler"`, `"NodeNext"`).
			Replace(fingerprintRowConfiguration),
		"package.json":                        `{ "name": "fixture", "type": "module" }`,
		fingerprintRowTimeFolder + "Clock.ts": "import held from './kit/Kit.js';\nexport const Clock = held;\n",
		fingerprintRowTimeFolder + "kit/Kit.ts": "declare const held: " + fingerprintRowClockMembers +
			";\nexport default held;\n",
		fingerprintRowTimeFolder + "kit/package.json": `{ "type": "commonjs" }`,
	}, fingerprintRowTimeFolder+"kit/package.json", `{ "type": "module" }`),
	// First.ts loads before either and nothing here reaches it, so its import says which of the two comes first.
	clockFingerprintRow("the load order of two files the mapped module imports", map[string]string{
		"First.ts":                           "import './" + fingerprintRowTimeFolder + "Zulu';\n",
		fingerprintRowTimeFolder + "Mike.ts": "export declare const mike: " + fingerprintRowClockFirst,
		fingerprintRowTimeFolder + "Zulu.ts": "export declare const zulu: " + fingerprintRowClockLast,
		fingerprintRowTimeFolder + "Clock.ts": "import { mike } from './Mike';\nimport { zulu } from './Zulu';\n" +
			fingerprintRowClockPick,
	}, "First.ts", "import './"+fingerprintRowTimeFolder+"Mike';\n"),
	clockFingerprintRow("the load order of a file the mapped module imports and a global", map[string]string{
		"First.ts":                            "export {};\n",
		"Global.d.ts":                         "declare const zulu: " + fingerprintRowClockLast,
		fingerprintRowTimeFolder + "Mike.ts":  "export declare const mike: " + fingerprintRowClockFirst,
		fingerprintRowTimeFolder + "Clock.ts": "import { mike } from './Mike';\n" + fingerprintRowClockPick,
	}, "First.ts", "import './"+fingerprintRowTimeFolder+"Mike';\n"),
}
