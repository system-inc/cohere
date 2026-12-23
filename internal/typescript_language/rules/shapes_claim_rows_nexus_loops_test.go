package rules

// nexusLoopShapesClaimRows are the rows of the nexus plugin's rules about loops.
var nexusLoopShapesClaimRows = []shapesClaimRow{
	// A loop's order shows when a function it calls prints, which is read in that function's own file.
	{
		rule: "nexus/performance-no-independent-await-in-loop",
		files: map[string]string{
			"Printer.ts": "declare const console: { log(text: string): void };\n// Prints one row.\n" +
				"export async function renderRow(row: string): Promise<void> {\n\tconsole.log(row);\n}\n",
			"Caller.ts": "import { renderRow } from './Printer';\n" +
				"export async function renderAll(rows: readonly string[]): Promise<void> {\n" +
				"\tfor (const row of rows) {\n\t\tawait renderRow(row);\n\t}\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Printer.ts": "declare const console: { log(text: string): void };\n" +
				"export async function renderRow(row: string): Promise<void> {\n\tvoid row;\n}\n",
		},
	},
}
