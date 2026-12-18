package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// sameAsEnglishModule stands in for Structure's or Nexus's marker: an identity function that keeps the
// literal type.
const sameAsEnglishModule = "export function sameAsEnglish<Value extends string>(value: Value): Value {\n" +
	"    return value;\n" +
	"}\n"

// sameAsEnglishImport is a locale file's import of the stand-in, from translations/ beside the root.
const sameAsEnglishImport = "import { sameAsEnglish } from " +
	"'../libraries/structure/source/localization/SameAsEnglish';\n\n"

// runWithSameAsEnglish runs the rule on translations/es.ts holding spanish, beside englishTranslations and the
// stand-in in Structure's localization folder.
func runWithSameAsEnglish(test *testing.T, spanish string) rule_testing.Result {
	test.Helper()
	return runOnTranslations(test, map[string]string{
		"libraries/structure/source/localization/SameAsEnglish.ts": sameAsEnglishModule,
		"translations/en.ts": englishTranslations,
		"translations/es.ts": spanish,
	}, "translations/es.ts")
}

// A value identical to English passes inside Structure's sameAsEnglish and nowhere else, and a marker whose
// argument is not English's value as a string reports, so a stale marker can't hide a missing translation.
// Each quiet case follows the case that proves the same file reports without the marker or with it stale.
func TestLocalizationNoUntranslatedValueReadsSameAsEnglish(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name    string
		spanish string
		wantIds []string
	}{
		// The baseline: the import is there and the value is copied, unmarked.
		{
			"a copied value beside the import",
			sameAsEnglishImport + "export default {\n    Greeting: 'Hello there',\n};\n",
			[]string{"identicalToSource"},
		},
		{
			"a marked value equal to English",
			sameAsEnglishImport + "export default {\n    Greeting: sameAsEnglish('Hello there'),\n};\n",
			nil,
		},
		{
			"a marked value English no longer holds",
			sameAsEnglishImport + "export default {\n    Greeting: sameAsEnglish('Hello'),\n};\n",
			[]string{"staleSameAsEnglish"},
		},
		{
			"a marker one level deep equal to English",
			sameAsEnglishImport +
				"export default {\n    Nested: {\n        Title: sameAsEnglish('Welcome home'),\n    },\n};\n",
			nil,
		},
		{
			"a marker one level deep English no longer holds",
			sameAsEnglishImport +
				"export default {\n    Nested: {\n        Title: sameAsEnglish('Welcome'),\n    },\n};\n",
			[]string{"staleSameAsEnglish"},
		},
		// The import aliased: the local name is the marker, read through the imported one.
		{
			"an aliased marker English no longer holds",
			"import { sameAsEnglish as same } from '../libraries/structure/source/localization/SameAsEnglish';\n\n" +
				"export default {\n    Greeting: same('Hello'),\n};\n",
			[]string{"staleSameAsEnglish"},
		},
		{
			"an aliased marker equal to English",
			"import { sameAsEnglish as same } from '../libraries/structure/source/localization/SameAsEnglish';\n\n" +
				"export default {\n    Greeting: same('Hello there'),\n};\n",
			nil,
		},
		// The argument read through its type-only wrappers, as a value is.
		{
			"a marker whose argument is wrapped and stale",
			sameAsEnglishImport + "export default {\n    Greeting: sameAsEnglish(('Hello') as 'Hello'),\n};\n",
			[]string{"staleSameAsEnglish"},
		},
		{
			"a marker whose argument is wrapped and equal",
			sameAsEnglishImport +
				"export default {\n    Greeting: sameAsEnglish(('Hello there') as 'Hello there'),\n};\n",
			nil,
		},
		{
			"a parenthesized marker English no longer holds",
			sameAsEnglishImport + "export default {\n    Greeting: (sameAsEnglish)('Hello'),\n};\n",
			[]string{"staleSameAsEnglish"},
		},
		{
			"a parenthesized marker equal to English",
			sameAsEnglishImport + "export default {\n    Greeting: (sameAsEnglish)('Hello there'),\n};\n",
			nil,
		},
		// A marker below the length floor is still checked: it claims English's value, so it has to hold it.
		{
			"a short marker English no longer holds",
			sameAsEnglishImport + "export default {\n    Ok: sameAsEnglish('Okay'),\n};\n",
			[]string{"staleSameAsEnglish"},
		},
		{
			"a short marker equal to English",
			sameAsEnglishImport + "export default {\n    Ok: sameAsEnglish('OK'),\n};\n",
			nil,
		},
		// An argument the rule can't read is a marker it can't check.
		{
			"a marker given a name",
			sameAsEnglishImport +
				"const greeting = 'Hello there';\n\nexport default {\n    Greeting: sameAsEnglish(greeting),\n};\n",
			[]string{"staleSameAsEnglish"},
		},
		{
			"a marker given a template with a substitution",
			sameAsEnglishImport +
				"const there = 'there';\n\nexport default {\n    Greeting: sameAsEnglish(`Hello ${there}`),\n};\n",
			[]string{"staleSameAsEnglish"},
		},
		{
			"a marker given a template with no substitution, equal to English",
			sameAsEnglishImport + "export default {\n    Greeting: sameAsEnglish(`Hello there`),\n};\n",
			nil,
		},
		// A key English does not have is not compared, marked or not, as an unmarked one isn't.
		{
			"a marker on a key English does not have",
			sameAsEnglishImport + "export default {\n    LocaleOnly: sameAsEnglish('Hello there'),\n};\n",
			nil,
		},
		// The marker passes the copied value only: a marked key beside a copied one still reports the copy.
		{
			"a marked value beside a copied one",
			sameAsEnglishImport +
				"export default {\n    Greeting: sameAsEnglish('Hello there'),\n    Farewell: 'Goodbye now',\n};\n",
			[]string{"identicalToSource"},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runWithSameAsEnglish(test, testCase.spanish)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// The stale marker's finding names the key and English's value as it is now, so the translator reads what to
// write.
func TestLocalizationNoUntranslatedValueStaleMarkerNamesEnglish(test *testing.T) {
	test.Parallel()

	result := runWithSameAsEnglish(
		test,
		sameAsEnglishImport+"export default {\n    Greeting: sameAsEnglish('Hello'),\n};\n",
	)
	rule_testing.ExpectFindings(test, result, "staleSameAsEnglish")
	description := result.Diagnostics[0].Message.Description
	for _, want := range []string{"'Greeting'", "\"Hello there\"", "'es'"} {
		if !strings.Contains(description, want) {
			test.Fatalf("expected the message to say %s, got %q", want, description)
		}
	}
}

// sameAsEnglish is the marker only as Structure's or Nexus's: imported by name from a file in either's
// localization folder. A function of the same name anywhere else is a call like any other, holding no string
// to compare, so it is left alone. Each look-alike's control, the same stale marker from Structure, reports.
func TestLocalizationNoUntranslatedValueReadsOnlyStructureOrNexusSameAsEnglish(test *testing.T) {
	test.Parallel()

	const stale = "export default {\n    Greeting: sameAsEnglish('Hello'),\n};\n"
	rule_testing.ExpectFindings(test, runWithSameAsEnglish(test, sameAsEnglishImport+stale), "staleSameAsEnglish")

	for _, testCase := range []struct {
		name  string
		files map[string]string
	}{
		{"one in Structure outside its localization folder", map[string]string{
			"libraries/structure/source/utilities/SameAsEnglish.ts": sameAsEnglishModule,
			"translations/es.ts": "import { sameAsEnglish } from " +
				"'../libraries/structure/source/utilities/SameAsEnglish';\n\n" + stale,
		}},
		{"one in a localization folder outside Structure and Nexus", map[string]string{
			"source/localization/SameAsEnglish.ts": sameAsEnglishModule,
			"translations/es.ts": "import { sameAsEnglish } from '../source/localization/SameAsEnglish';\n\n" +
				stale,
		}},
		{"one in the localization folder of another library", map[string]string{
			"libraries/other/source/localization/SameAsEnglish.ts": sameAsEnglishModule,
			"translations/es.ts": "import { sameAsEnglish } from " +
				"'../libraries/other/source/localization/SameAsEnglish';\n\n" + stale,
		}},
		{"one in a library whose name only ends in nexus", map[string]string{
			"libraries/connexus/source/localization/SameAsEnglish.ts": sameAsEnglishModule,
			"translations/es.ts": "import { sameAsEnglish } from " +
				"'../libraries/connexus/source/localization/SameAsEnglish';\n\n" + stale,
		}},
		{"one in Nexus outside its localization folder", map[string]string{
			"libraries/nexus/source/utilities/SameAsEnglish.ts": sameAsEnglishModule,
			"translations/es.ts": "import { sameAsEnglish } from " +
				"'../libraries/nexus/source/utilities/SameAsEnglish';\n\n" + stale,
		}},
		{"one the file declares", map[string]string{
			"translations/es.ts": sameAsEnglishModule + "\n" + stale,
		}},
		{"an import that resolves to nothing", map[string]string{
			"translations/es.ts": "import { sameAsEnglish } from " +
				"'../libraries/structure/source/localization/Missing';\n\n" + stale,
		}},
		{"another name imported from Structure's localization folder", map[string]string{
			"libraries/structure/source/localization/SameAsEnglish.ts": sameAsEnglishModule +
				"export const sameAsGerman = sameAsEnglish;\n",
			"translations/es.ts": "import { sameAsGerman as sameAsEnglish } from " +
				"'../libraries/structure/source/localization/SameAsEnglish';\n\n" + stale,
		}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			testCase.files["translations/en.ts"] = englishTranslations
			rule_testing.ExpectClean(test, runOnTranslations(test, testCase.files, "translations/es.ts"))
		})
	}
}

// sameAsEnglish is the marker as Nexus's too, wherever a repository vendors Nexus: in Structure at
// libraries/nexus/, and under another library at libraries/base/libraries/nexus/. A marker from either is
// read as Structure's is, quiet when it holds English's value and reported when it is stale, and the copied
// value it would have wrapped still reports bare.
func TestLocalizationNoUntranslatedValueReadsNexusSameAsEnglish(test *testing.T) {
	test.Parallel()

	for _, folder := range []string{
		"libraries/nexus/source/localization",
		"libraries/base/libraries/nexus/source/localization",
	} {
		for _, testCase := range []struct {
			name    string
			value   string
			wantIds []string
		}{
			{"a copied value beside the import", "'Hello there'", []string{"identicalToSource"}},
			{"a marked value equal to English", "sameAsEnglish('Hello there')", nil},
			{"a marked value English no longer holds", "sameAsEnglish('Hello')", []string{"staleSameAsEnglish"}},
		} {
			test.Run(folder+"/"+testCase.name, func(test *testing.T) {
				test.Parallel()
				result := runOnTranslations(test, map[string]string{
					folder + "/SameAsEnglish.ts": sameAsEnglishModule,
					"translations/en.ts":         englishTranslations,
					"translations/es.ts": "import { sameAsEnglish } from '../" + folder + "/SameAsEnglish';\n\n" +
						"export default {\n    Greeting: " + testCase.value + ",\n};\n",
				}, "translations/es.ts")
				if len(testCase.wantIds) == 0 {
					rule_testing.ExpectClean(test, result)
					return
				}
				rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			})
		}
	}
}

// The marker is found by Structure's alias as well as by a relative path, since every file outside Structure
// imports it as `@structure/source/...`: the import is resolved, not its specifier read.
func TestLocalizationNoUntranslatedValueResolvesSameAsEnglishThroughAnAlias(test *testing.T) {
	test.Parallel()

	const aliasedConfiguration = `{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "strict": true,
        "noEmit": true,
        "paths": { "@structure/*": ["./libraries/structure/*"] }
    },
    "include": ["./**/*.ts"]
}`
	const aliasedImport = "import { sameAsEnglish } from '@structure/source/localization/SameAsEnglish';\n\n"
	for _, testCase := range []struct {
		name    string
		value   string
		wantIds []string
	}{
		{"stale", "sameAsEnglish('Hello')", []string{"staleSameAsEnglish"}},
		{"equal to English", "sameAsEnglish('Hello there')", nil},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runOnTranslations(test, map[string]string{
				"tsconfig.json": aliasedConfiguration,
				"libraries/structure/source/localization/SameAsEnglish.ts": sameAsEnglishModule,
				"translations/en.ts": englishTranslations,
				"translations/es.ts": aliasedImport + "export default {\n    Greeting: " + testCase.value + ",\n};\n",
			}, "translations/es.ts")
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// A value is read through `as`, `satisfies` and parentheses, which are type-only, on the locale side and the
// English side alike. Reading only a bare literal let a wrapped copy pass without a word, and let a wrapped
// English value drop its key from the comparison. A real translation, wrapped the same way, stays quiet.
func TestLocalizationNoUntranslatedValueReadsThroughTypeOnlyWrappers(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name    string
		english string
		spanish string
		wantIds []string
	}{
		{"a copy asserted as string", englishTranslations,
			"export default {\n    Greeting: 'Hello there' as string,\n};\n", []string{"identicalToSource"}},
		{"a translation asserted as string", englishTranslations,
			"export default {\n    Greeting: 'Hola que tal' as string,\n};\n", nil},
		{"a copy that satisfies string", englishTranslations,
			"export default {\n    Greeting: 'Hello there' satisfies string,\n};\n", []string{"identicalToSource"}},
		{"a copy in parentheses", englishTranslations,
			"export default {\n    Greeting: ('Hello there'),\n};\n", []string{"identicalToSource"}},
		{"an empty value asserted as string", englishTranslations,
			"export default {\n    Greeting: '' as string,\n};\n", []string{"missingTranslation"}},
		{"a copy in a nested object asserted as const", englishTranslations,
			"export default {\n    Nested: {\n        Title: 'Welcome home',\n    } as const,\n};\n",
			[]string{"identicalToSource"}},
		{"a translation in a nested object asserted as const", englishTranslations,
			"export default {\n    Nested: {\n        Title: 'Bienvenido a casa',\n    } as const,\n};\n", nil},
		{"a copy of an English value asserted as string",
			"export default {\n    Greeting: 'Hello there' as string,\n};\n",
			"export default {\n    Greeting: 'Hello there',\n};\n", []string{"identicalToSource"}},
		{"a copy of an English value in parentheses",
			"export default {\n    Greeting: ('Hello there'),\n};\n",
			"export default {\n    Greeting: 'Hello there',\n};\n", []string{"identicalToSource"}},
		{"a translation of an English value asserted as string",
			"export default {\n    Greeting: 'Hello there' as string,\n};\n",
			"export default {\n    Greeting: 'Hola que tal',\n};\n", nil},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runOnTranslations(test, map[string]string{
				"translations/en.ts": testCase.english,
				"translations/es.ts": testCase.spanish,
			}, "translations/es.ts")
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// The translations folder and the marker's folders are read from the project root (#cqzwpnc). Under a root planted in
// a folder named translations, a locale-named file outside every set stays quiet, as under a plain root, and a set's
// own file inside the root still reports. Under a root planted in Structure's or Nexus's localization folder, a
// project's own sameAsEnglish is no marker, so its stale call holds no string and stays quiet, as under a plain root,
// and Structure's marker inside the root is still read.
func TestLocalizationNoUntranslatedValueJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	copied := "export default {\n    Greeting: 'Hello there',\n};\n"
	inTranslations := []string{"work/translations/project"}
	for subject, reports := range map[string]bool{"source/fr.ts": false, "translations/fr.ts": true} {
		rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, LocalizationNoUntranslatedValue, inTranslations,
			map[string]string{"tsconfig.json": translationsConfiguration, subject: copied}, subject,
			rule.Given[rule.NoOptions]{}, reports)
	}

	stale := "export default {\n    Greeting: sameAsEnglish('Hello'),\n};\n"
	inLocalization := []string{
		"work/libraries/structure/source/localization/project",
		"work/nexus/source/localization/project",
	}
	for markerFolder, reports := range map[string]bool{
		"source/markers": false,
		"libraries/structure/source/localization": true,
	} {
		rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, LocalizationNoUntranslatedValue, inLocalization,
			map[string]string{
				"tsconfig.json":                    translationsConfiguration,
				markerFolder + "/SameAsEnglish.ts": sameAsEnglishModule,
				"translations/en.ts":               englishTranslations,
				"translations/es.ts": "import { sameAsEnglish } from '../" + markerFolder + "/SameAsEnglish';\n\n" +
					stale,
			}, "translations/es.ts", rule.Given[rule.NoOptions]{}, reports)
	}
}
