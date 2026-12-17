package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// translationsReachSubject is the file each case judges, a page's hook.
const translationsReachSubject = "source/pages/usePage.ts"

// translationsReachImports brings in Structure's hook and the page's translations.
const translationsReachImports = "import { useTranslations } from " +
	"'@structure/source/localization/hooks/useTranslations';\n" +
	"import { PageTranslations } from './translations/PageTranslations';\n\n"

// The rule's message ids, as the cases name them.
const (
	translationsReachNotNamedId       = "translationsNotNamed"
	translationsReachNotBoundId       = "translationsNotBound"
	translationsReachAliasedId        = "translationsAliased"
	translationsReachSectionAliasedId = "sectionAliased"
)

// translationsReachCase is one subject, with the text each finding covers, in order, and the message it is reported
// under, both empty where the case is quiet.
type translationsReachCase struct {
	name     string
	source   string
	reported []string
	ids      []string
}

// translationsReachFiles is the case's program, the subject below Structure's hook and the page's translations.
func translationsReachFiles(source string) map[string]string {
	return localizationFiles(translationsReachSubject, translationsReachImports+source)
}

// translationsReachFiringCases are each way a result is bound or aliased that the rule reports.
func translationsReachFiringCases() []translationsReachCase {
	return []translationsReachCase{
		{"the result bound to another name",
			"export function usePage() {\n    const words = useTranslations(PageTranslations);\n" +
				"    return words.Page.title;\n}\n",
			[]string{"words"}, []string{translationsReachNotNamedId}},
		{"the result bound to another name through `as`",
			"export function usePage() {\n" +
				"    const words = useTranslations(PageTranslations) as typeof PageTranslations;\n" +
				"    return words.Page.title;\n}\n",
			[]string{"words"}, []string{translationsReachNotNamedId}},
		{"the result bound to another name through a renamed import",
			"import { useTranslations as useWords } from '@structure/source/localization/hooks/useTranslations';\n" +
				"export function usePage() {\n    const words = useWords(PageTranslations);\n" +
				"    return words.Page.title + String(useTranslations);\n}\n",
			[]string{"words"}, []string{translationsReachNotNamedId}},
		{"the result bound to another name through a namespace import",
			"import * as Hooks from '@structure/source/localization/hooks/useTranslations';\n" +
				"export function usePage() {\n    const words = Hooks.useTranslations(PageTranslations);\n" +
				"    return words.Page.title + String(useTranslations);\n}\n",
			[]string{"words"}, []string{translationsReachNotNamedId}},
		{"the result destructured",
			"export function usePage() {\n    const { Page } = useTranslations(PageTranslations);\n" +
				"    return Page.title;\n}\n",
			[]string{"useTranslations(PageTranslations)"}, []string{translationsReachNotBoundId}},
		{"the result reached into inline",
			"export function usePage() {\n    return useTranslations(PageTranslations).Page.title;\n}\n",
			[]string{"useTranslations(PageTranslations)"}, []string{translationsReachNotBoundId}},
		{"the result held whole under another name",
			"export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const words = translations;\n    return words.Page.title;\n}\n",
			[]string{"words"}, []string{translationsReachAliasedId}},
		{"a section aliased",
			"export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const pageTranslations = translations.Page;\n    return pageTranslations.title;\n}\n",
			[]string{"pageTranslations"}, []string{translationsReachSectionAliasedId}},
		{"a nested section aliased",
			"export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const columnTranslations = translations.Table.Columns;\n    return columnTranslations.name;\n}\n",
			[]string{"columnTranslations"}, []string{translationsReachSectionAliasedId}},
		{"a section aliased by element access",
			"export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const pageTranslations = translations['Page'];\n    return pageTranslations.title;\n}\n",
			[]string{"pageTranslations"}, []string{translationsReachSectionAliasedId}},
		{"a section aliased through parentheses, `as` and `!`",
			"export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const pageTranslations = (translations!.Page as typeof PageTranslations.Page);\n" +
				"    return pageTranslations.title;\n}\n",
			[]string{"pageTranslations"}, []string{translationsReachSectionAliasedId}},
		{"sections destructured from the result",
			"export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const { Page, Table } = translations;\n    return Page.title + Table.empty;\n}\n",
			[]string{"Page", "Table"}, []string{translationsReachSectionAliasedId, translationsReachSectionAliasedId}},
		{"a nested section destructured from a section",
			"export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const { empty, Columns } = translations.Table;\n    return empty + Columns.name;\n}\n",
			[]string{"Columns"}, []string{translationsReachSectionAliasedId}},
	}
}

// TestLocalizationRequireTranslationsReachReports: each binding or alias the rule refuses is reported, on the name
// or the call, under the message for what it is.
func TestLocalizationRequireTranslationsReachReports(test *testing.T) {
	test.Parallel()
	for _, firingCase := range translationsReachFiringCases() {
		test.Run(firingCase.name, func(test *testing.T) {
			test.Parallel()
			files := translationsReachFiles(firingCase.source)
			expectLocalizationProgramTypeChecks(test, files, translationsReachSubject)
			result := rule_testing.RunTypedFiles(test, LocalizationRequireTranslationsReach, files,
				translationsReachSubject)
			rule_testing.ExpectFindings(test, result, firingCase.ids...)
			for index, diagnostic := range result.Diagnostics {
				reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				if strings.TrimSpace(reported) != firingCase.reported[index] {
					test.Fatalf("finding %d covers %q, want %q", index, reported, firingCase.reported[index])
				}
				if firingCase.ids[index] != translationsReachNotBoundId &&
					!strings.Contains(diagnostic.Message.Description, "`"+firingCase.reported[index]+"`") {
					test.Fatalf("the message %q doesn't name %s", diagnostic.Message.Description,
						firingCase.reported[index])
				}
			}
		})
	}
}

// translationsReachQuietCases are the spelling the rule asks for, and each read it leaves alone.
func translationsReachQuietCases() []translationsReachCase {
	return []translationsReachCase{
		{name: "the result bound to translations and read by reach",
			source: "export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    return translations.Page.title;\n}\n"},
		{name: "the result bound to translations through `as`",
			source: "export function usePage() {\n" +
				"    const translations = useTranslations(PageTranslations) as typeof PageTranslations;\n" +
				"    return translations.Page.title;\n}\n"},
		{name: "a word bound to a name of its own",
			source: "export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const title = translations.Page.title;\n    return title;\n}\n"},
		{name: "words destructured from a section",
			source: "export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    const { title, body } = translations.Page;\n    return title + body;\n}\n"},
		{name: "a section handed to a call",
			source: "function titleOf(section: { title: string }): string {\n    return section.title;\n}\n" +
				"export function usePage() {\n    const translations = useTranslations(PageTranslations);\n" +
				"    return titleOf(translations.Page);\n}\n"},
		{name: "a parameter named translations, holding a section",
			source: "export function titleOf(translations: typeof PageTranslations) {\n" +
				"    const pageTranslations = translations.Page;\n    return pageTranslations.title + " +
				"String(useTranslations);\n}\n"},
		{name: "a section of the defaults, which are no result",
			source: "export function usePage() {\n    const pageTranslations = PageTranslations.Page;\n" +
				"    return pageTranslations.title + String(useTranslations);\n}\n"},
		{name: "a section of a local object, which is no result",
			source: "export function usePage() {\n    const translations = { Page: { title: 'Welcome' } };\n" +
				"    const pageTranslations = translations.Page;\n" +
				"    return pageTranslations.title + String(useTranslations);\n}\n"},
		{name: "a look-alike hook of the same name, bound and aliased",
			source: "import { useTranslations as useLocalWords } from '../hooks/useTranslations';\n" +
				"export function usePage() {\n    const words = useLocalWords(PageTranslations);\n" +
				"    const pageTranslations = words.Page;\n    const { Table } = useLocalWords(PageTranslations);\n" +
				"    return pageTranslations.title + Table.empty + String(useTranslations);\n}\n"},
	}
}

// TestLocalizationRequireTranslationsReachStaysQuiet: the spelling the rule asks for passes, and each read it leaves
// alone is left alone.
func TestLocalizationRequireTranslationsReachStaysQuiet(test *testing.T) {
	test.Parallel()
	for _, quietCase := range translationsReachQuietCases() {
		test.Run(quietCase.name, func(test *testing.T) {
			test.Parallel()
			files := translationsReachFiles(quietCase.source)
			expectLocalizationProgramTypeChecks(test, files, translationsReachSubject)
			result := rule_testing.RunTypedFiles(test, LocalizationRequireTranslationsReach, files,
				translationsReachSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// translationsReachGateSource reaches Structure's hook by a relative path rather than the alias, binds its result
// to another name and aliases a section, so only where the program's `paths` map the module decides.
const translationsReachGateSource = "import { useTranslations } from " +
	"'../../libraries/structure/source/localization/hooks/useTranslations';\n" +
	"import { PageTranslations } from './translations/PageTranslations';\n\n" +
	"export function usePage() {\n    const words = useTranslations(PageTranslations);\n" +
	"    const pageTranslations = words.Page;\n    return pageTranslations.title;\n}\n"

// TestLocalizationRequireTranslationsReachJudgesOnlyWhereStructureIsMapped: the same hook is Structure's where the
// program's `paths` map its module to it, and a project's own where they map the module elsewhere or not at all.
func TestLocalizationRequireTranslationsReachJudgesOnlyWhereStructureIsMapped(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name     string
		tsconfig string
		want     []string
	}{
		{"mapped to the hook's folder", localizationTsconfig,
			[]string{translationsReachNotNamedId, translationsReachSectionAliasedId}},
		{"mapped to another folder",
			strings.Replace(localizationTsconfig, "./libraries/structure/*", "./vendor/structure/*", 1), nil},
		{"not mapped",
			strings.Replace(localizationTsconfig, `"@structure/*": ["./libraries/structure/*"]`, "", 1), nil},
	}
	for _, gateCase := range cases {
		test.Run(gateCase.name, func(test *testing.T) {
			test.Parallel()
			files := localizationFiles(translationsReachSubject, translationsReachGateSource)
			files["tsconfig.json"] = gateCase.tsconfig
			expectLocalizationProgramTypeChecks(test, files, translationsReachSubject)
			result := rule_testing.RunTypedFiles(test, LocalizationRequireTranslationsReach, files,
				translationsReachSubject)
			if gateCase.want == nil {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, gateCase.want...)
		})
	}
}
