package rules

// adamicShapesClaimRows are the adamic plugin's rows.
var adamicShapesClaimRows = []shapesClaimRow{
	// A global may be replaced by a class that extends it, which is read where the class is declared.
	{
		rule: "adamic/no-instanceof-redefinition",
		files: map[string]string{
			"Ledger.ts": "export const shop = 'corner';\n// A map that keeps the books.\n" +
				"export class Ledger<Key, Entry> extends Map<Key, Entry> {}\n",
			"Caller.ts": "import { Ledger } from './Ledger';\nglobalThis.Map = Ledger;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Ledger.ts": "export const shop = 'corner';\nexport class Ledger<Key, Entry> {\n\tkey?: Key;\n" +
				"\tentry?: Entry;\n}\n",
		},
	},
}
