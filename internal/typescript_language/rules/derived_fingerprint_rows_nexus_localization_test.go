package rules

import "testing"

// The files the localization rows share: a French set whose one value is a word English also has, and the English that
// has it.
const (
	fingerprintRowFrench       = "export default { Greeting: 'Message' };\n"
	fingerprintRowEnglishSame  = "export default { Greeting: 'Message' };\n"
	fingerprintRowEnglishOther = "export default { Greeting: 'Memo' };\n"
	fingerprintRowMarker       = "export function sameAsEnglish(value: string): string {\n    return value;\n}\n"
	fingerprintRowMarkerFile   = "source/localization/SameAsEnglish.ts"
)

// nexusLocalizationFingerprintRows are the rows of nexus/localization-no-untranslated-value, which judges a locale's
// values against the English file beside it.
var nexusLocalizationFingerprintRows = []fingerprintRow{
	{
		rule:   "nexus/localization-no-untranslated-value",
		data:   "the text of the English file beside it",
		files:  map[string]string{"source/translations/en.ts": fingerprintRowEnglishOther},
		judged: "source/translations/fr.ts",
		source: fingerprintRowFrench,
		edit:   writing("source/translations/en.ts", fingerprintRowEnglishSame),
	},
	{
		// The rule asks the program for en.ts, which finds this file by any spelling.
		rule:      "nexus/localization-no-untranslated-value",
		data:      "the text of an English file spelled in another case, on a disk that ignores it",
		files:     map[string]string{"source/translations/En.ts": fingerprintRowEnglishOther},
		judged:    "source/translations/fr.ts",
		source:    fingerprintRowFrench,
		edit:      writing("source/translations/En.ts", fingerprintRowEnglishSame),
		foldsCase: true,
	},
	{
		rule:   "nexus/localization-no-untranslated-value",
		data:   "the English file beside it going",
		files:  map[string]string{"source/translations/en.ts": fingerprintRowEnglishOther},
		judged: "source/translations/fr.ts",
		source: fingerprintRowFrench,
		edit:   removing("source/translations/en.ts"),
	},
	{
		// The tables hold what they held, so only where one stands moves the fingerprint.
		rule:   "nexus/localization-no-untranslated-value",
		data:   "the folder an English file stands in",
		files:  map[string]string{"source/elsewhere/translations/en.ts": fingerprintRowEnglishSame},
		judged: "source/translations/fr.ts",
		source: fingerprintRowFrench,
		edit: func(test *testing.T, root string) string {
			test.Helper()
			without := removing("source/elsewhere/translations/en.ts")(test, root)
			return writing("source/translations/en.ts", fingerprintRowEnglishSame)(test, without)
		},
	},
	{
		rule: "nexus/localization-no-untranslated-value",
		data: "where the import of sameAsEnglish resolves",
		files: map[string]string{
			"tsconfig.json": withPaths(`"@words/*": ["./overrides/*", "./libraries/structure/*"]`),
			"libraries/structure/" + fingerprintRowMarkerFile: fingerprintRowMarker,
			"overrides/" + fingerprintRowMarkerFile:           fingerprintRowMarker,
			"source/translations/en.ts":                       fingerprintRowEnglishOther,
		},
		judged: "source/translations/fr.ts",
		source: "import { sameAsEnglish } from '@words/source/localization/SameAsEnglish';\n" +
			"export default { Greeting: sameAsEnglish('Message') };\n",
		edit:       removing("overrides/" + fingerprintRowMarkerFile),
		movesTypes: true,
	},
}
