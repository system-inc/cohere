package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// literalTextSubject is the file each case judges, a page.
const literalTextSubject = "source/pages/Page.tsx"

// The stand-ins the cases' program holds beside the localization fixtures: Structure's notifications provider, a
// project's own provider of the same shape, Nexus's untranslated, a component, and the JSX namespace.
const (
	literalTextNotificationsFile          = "libraries/structure/source/components/notifications/NotificationsProvider.tsx"
	literalTextLookAlikeNotificationsFile = "source/hooks/useNotifications.ts"
	literalTextUntranslatedFile           = "libraries/structure/libraries/nexus/source/localization/Translations.ts"
	literalTextCardFile                   = "source/components/Card.tsx"
	literalTextJsxFile                    = "source/Jsx.d.ts"
)

// literalTextNotifications stands in for Structure's notifications provider: the hook answers a context whose
// addNotification takes a notification's properties.
const literalTextNotifications = `
export interface NotificationInterface {
    title?: unknown;
    content?: unknown;
    dismissTimeout?: number;
    [property: string]: unknown;
}
interface NotificationsContextInterface {
    addNotification: (notification: NotificationInterface) => void;
}
export function useNotifications(): NotificationsContextInterface {
    return { addNotification: function() {} };
}
`

// literalTextUntranslated stands in for Nexus's untranslated, the call a brand or a code name is wrapped in.
const literalTextUntranslated = `
export function untranslated(value: string): string {
    return value;
}
`

// literalTextCard is a component taking any attribute.
const literalTextCard = `
export function Card(properties: Record<string, unknown>): JSX.Element {
    return <div>{String(properties.title)}</div>;
}
`

// literalTextJsx is the JSX namespace the fixture's elements are typed against, since it holds no React.
const literalTextJsx = `
declare namespace JSX {
    interface Element {}
    interface IntrinsicElements {
        [name: string]: Record<string, unknown>;
    }
}
`

// literalTextNextScriptFile stands in for Next's script component, as a project's node_modules holds it.
const literalTextNextScriptFile = "node_modules/next/script.d.ts"

// literalTextNextScript declares Next's script component.
const literalTextNextScript = `
export default function Script(properties: Record<string, unknown>): JSX.Element;
`

// literalTextLookAlikeScriptFile is a component of a project's own named Script.
const literalTextLookAlikeScriptFile = "source/components/Script.tsx"

// literalTextLookAlikeScript is that component, which renders its children as text.
const literalTextLookAlikeScript = `
export default function Script(properties: Record<string, unknown>): JSX.Element {
    return <p>{String(properties.children)}</p>;
}
`

// literalTextImports bring in the hook, the page's translations, the providers, untranslated and the components.
const literalTextImports = "import NextScript from 'next/script';\n" +
	"import Script from '../components/Script';\n" +
	"import { useTranslations } from '@structure/source/localization/hooks/useTranslations';\n" +
	"import { useNotifications } from '@structure/source/components/notifications/NotificationsProvider';\n" +
	"import { useNotifications as useLocalNotifications } from '../hooks/useNotifications';\n" +
	"import { untranslated } from '../../libraries/structure/libraries/nexus/source/localization/Translations';\n" +
	"import { Card } from '../components/Card';\n" +
	"import { PageTranslations } from './translations/PageTranslations';\n\n"

// literalTextPage is a page whose body is the case's: it holds the translations, the notifications, and values of
// each kind to read.
func literalTextPage(body string) string {
	return literalTextImports +
		"export function Page(properties: { count: number; open: boolean; name: string }) {\n" +
		"    const translations = useTranslations(PageTranslations);\n" +
		"    const notifications = useNotifications();\n" +
		"    const localNotifications = useLocalNotifications();\n" +
		"    void localNotifications;\n    void untranslated;\n    void Card;\n" +
		"    void NextScript;\n    void Script;\n" +
		body + "\n}\n"
}

// literalTextFiles is the case's program, its page holding body.
func literalTextFiles(body string) map[string]string {
	files := localizationFiles(literalTextSubject, literalTextPage(body))
	files[literalTextNotificationsFile] = literalTextNotifications
	files[literalTextLookAlikeNotificationsFile] = literalTextNotifications
	files[literalTextUntranslatedFile] = literalTextUntranslated
	files[literalTextCardFile] = literalTextCard
	files[literalTextJsxFile] = literalTextJsx
	files[literalTextNextScriptFile] = literalTextNextScript
	files[literalTextLookAlikeScriptFile] = literalTextLookAlikeScript
	return files
}

// The rule's message ids, as the cases name them.
const (
	literalTextChildId        = "literalChild"
	literalTextAttributeId    = "literalAttribute"
	literalTextNotificationId = "literalNotification"
)

// literalTextCase is one page body, with the text each finding covers, in order, and the message it is reported
// under, both empty where the case is quiet, and the names the case's options add.
type literalTextCase struct {
	name     string
	body     string
	reported []string
	ids      []string
	names    []string
}

// literalTextFiringCases are each position holding English, each way its value can hold a literal.
func literalTextFiringCases() []literalTextCase {
	cases := []literalTextCase{
		{name: "JSX text", body: "    return <h1>Welcome</h1>;",
			reported: []string{"Welcome"}, ids: []string{literalTextChildId}},
		{name: "JSX text across lines, covered without its whitespace",
			body:     "    return (\n        <p>\n            Read on\n        </p>\n    );",
			reported: []string{"Read on"}, ids: []string{literalTextChildId}},
		{name: "JSX text holding only an entity that decodes to a letter", body: "    return <p>&eacute;</p>;",
			reported: []string{"&eacute;"}, ids: []string{literalTextChildId}},
		{name: "a string among an element's children", body: "    return <p>{'Welcome'}</p>;",
			reported: []string{"'Welcome'"}, ids: []string{literalTextChildId}},
		{name: "a string among a fragment's children", body: "    return <>{'Welcome'}</>;",
			reported: []string{"'Welcome'"}, ids: []string{literalTextChildId}},
		{name: "a conditional's branch",
			body:     "    return <p>{properties.open ? 'Close' : translations.Page.title}</p>;",
			reported: []string{"'Close'"}, ids: []string{literalTextChildId}},
		{name: "the right of `&&`", body: "    return <p>{properties.open && 'Close'}</p>;",
			reported: []string{"'Close'"}, ids: []string{literalTextChildId}},
		{name: "either side of `||` and `??`",
			body: "    return <p>{properties.name || 'Anonymous'}" +
				"{(properties.open ? undefined : 'Shut') ?? properties.name}</p>;",
			reported: []string{"'Anonymous'", "'Shut'"}, ids: []string{literalTextChildId, literalTextChildId}},
		{name: "either side of a concatenation", body: "    return <p>{'Hello ' + properties.name + ' items'}</p>;",
			reported: []string{"'Hello '", "' items'"}, ids: []string{literalTextChildId, literalTextChildId}},
		{name: "a template with text", body: "    return <p>{`${properties.count} items`}</p>;",
			reported: []string{"`${properties.count} items`"}, ids: []string{literalTextChildId}},
		{name: "a template with no substitution", body: "    return <p>{`Welcome`}</p>;",
			reported: []string{"`Welcome`"}, ids: []string{literalTextChildId}},
		{name: "a template's substitution", body: "    return <p>{`${properties.open ? 'Open' : '-'}`}</p>;",
			reported: []string{"'Open'"}, ids: []string{literalTextChildId}},
		{name: "the children of a project's own component named Script",
			body:     "    return <Script>{'window.ready = true;'}Ready</Script>;",
			reported: []string{"'window.ready = true;'", "Ready"},
			ids:      []string{literalTextChildId, literalTextChildId}},
		{name: "a string through parentheses, `as` and `satisfies`",
			body:     "    return <p>{(('Welcome' as string) satisfies string)}</p>;",
			reported: []string{"'Welcome'"}, ids: []string{literalTextChildId}},
		{name: "an attribute's string", body: "    return <Card title=\"Welcome\" />;",
			reported: []string{"\"Welcome\""}, ids: []string{literalTextAttributeId}},
		{name: "an attribute's braced string", body: "    return <Card label={'Welcome'} />;",
			reported: []string{"'Welcome'"}, ids: []string{literalTextAttributeId}},
		{name: "an attribute's conditional",
			body:     "    return <Card heading={properties.open ? translations.Page.title : 'Closed'} />;",
			reported: []string{"'Closed'"}, ids: []string{literalTextAttributeId}},
		{name: "an intrinsic element's attributes",
			body: "    return <form><img alt=\"A sunset\" /><input placeholder=\"Search\" />" +
				"<button aria-label=\"Close\" /></form>;",
			reported: []string{"\"A sunset\"", "\"Search\"", "\"Close\""},
			ids:      []string{literalTextAttributeId, literalTextAttributeId, literalTextAttributeId}},
		{name: "an attribute the option names", body: "    return <Card caption=\"Welcome\" />;",
			reported: []string{"\"Welcome\""}, ids: []string{literalTextAttributeId}, names: []string{"caption"}},
		{name: "a notification's key",
			body: "    notifications.addNotification({ title: 'Saved', content: translations.Page.body });\n" +
				"    return null;",
			reported: []string{"'Saved'"}, ids: []string{literalTextNotificationId}},
		{name: "a notification's keys through a conditional and `as`",
			body: "    notifications.addNotification({ title: properties.open ? 'Saved' : 'Failed', " +
				"content: `${properties.count} saved` } as { title: string; content: string });\n    return null;",
			reported: []string{"'Saved'", "'Failed'", "`${properties.count} saved`"},
			ids:      []string{literalTextNotificationId, literalTextNotificationId, literalTextNotificationId}},
		{name: "a notification's quoted key", body: "    notifications.addNotification({ 'title': 'Saved' });\n" +
			"    return null;", reported: []string{"'Saved'"}, ids: []string{literalTextNotificationId}},
		{name: "a notification's key the option names",
			body:     "    notifications.addNotification({ caption: 'Saved' });\n    return null;",
			reported: []string{"'Saved'"}, ids: []string{literalTextNotificationId}, names: []string{"caption"}},
	}
	// Each of the rule's own names, as an attribute.
	for _, name := range localizationNoLiteralTextNames {
		cases = append(cases, literalTextCase{name: "the attribute " + name,
			body:     "    return <Card " + name + "=\"Words\" />;",
			reported: []string{"\"Words\""}, ids: []string{literalTextAttributeId}})
	}
	return cases
}

// runLiteralTextCase runs one case, with its options where it names any.
func runLiteralTextCase(test *testing.T, files map[string]string, names []string) rule_testing.Result {
	test.Helper()
	if names == nil {
		return rule_testing.RunTypedFiles(test, LocalizationNoLiteralText, files, literalTextSubject)
	}
	return rule_testing.RunTypedFilesWithOptions(test, LocalizationNoLiteralText, files, literalTextSubject,
		LocalizationNoLiteralTextOptions{Names: names})
}

// TestLocalizationNoLiteralTextReports: each literal holding a letter in a position is reported, on the literal, under
// the message for its position, naming the attribute or the key.
func TestLocalizationNoLiteralTextReports(test *testing.T) {
	test.Parallel()
	for _, firingCase := range literalTextFiringCases() {
		test.Run(firingCase.name, func(test *testing.T) {
			test.Parallel()
			files := literalTextFiles(firingCase.body)
			expectLocalizationProgramTypeChecks(test, files, literalTextSubject)
			result := runLiteralTextCase(test, files, firingCase.names)
			rule_testing.ExpectFindings(test, result, firingCase.ids...)
			for index, diagnostic := range result.Diagnostics {
				reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				if reported != firingCase.reported[index] {
					test.Fatalf("finding %d covers %q, want %q", index, reported, firingCase.reported[index])
				}
			}
		})
	}
}

// TestLocalizationNoLiteralTextNamesTheAttributeOrKey: an attribute's finding and a notification key's say which.
func TestLocalizationNoLiteralTextNamesTheAttributeOrKey(test *testing.T) {
	test.Parallel()
	body := "    notifications.addNotification({ content: 'Saved' });\n    return <Card placeholder=\"Search\" />;"
	result := rule_testing.RunTypedFiles(test, LocalizationNoLiteralText, literalTextFiles(body), literalTextSubject)
	rule_testing.ExpectFindings(test, result, literalTextNotificationId, literalTextAttributeId)
	for index, want := range []string{"`content`", "`placeholder`"} {
		if !strings.Contains(result.Diagnostics[index].Message.Description, want) {
			test.Fatalf("finding %d says %q, which doesn't name %s", index,
				result.Diagnostics[index].Message.Description, want)
		}
	}
}

// literalTextQuietCases are each allowance in each position, and each value or position the rule leaves alone.
func literalTextQuietCases() []literalTextCase {
	return []literalTextCase{
		{name: "words read by reach, in each position",
			body: "    notifications.addNotification({ title: translations.Page.title, " +
				"content: translations.Page.body });\n" +
				"    return <Card title={translations.Page.title}>{translations.Page.body}</Card>;"},
		{name: "untranslated, in each position",
			body: "    notifications.addNotification({ title: untranslated('Stripe') });\n" +
				"    return <Card title={untranslated('Stripe')}>{untranslated('JSON')}</Card>;"},
		{name: "no letters, in each position",
			body: "    notifications.addNotification({ title: '#1', content: `${properties.count} / 100` });\n" +
				"    return <Card title=\"100%\" label={'/'}>{properties.count} / 100 &middot; &nbsp;%</Card>;"},
		{name: "an attribute off the list",
			body: "    return <Card className=\"flex items-center\" caption=\"Welcome\" />;"},
		{name: "an intrinsic element's attributes off the list",
			body: "    return <input type=\"text\" name=\"email\" autoComplete=\"email\" />;"},
		{name: "a call's arguments",
			body: "    return <p>{properties.name.replace('Icon', 'Glyph')}{properties.count.toLocaleString('en-US')}</p>;"},
		{name: "a conditional's condition and a comparison",
			body: "    return <p>{properties.name === 'admin' ? translations.Page.title : translations.Page.body}</p>;"},
		{name: "the left of `&&`, which renders only when it holds nothing",
			body: "    return <p>{(properties.open ? 'Open' : '') && translations.Page.title}</p>;"},
		{name: "an element in a child's value",
			body: "    return <p>{properties.open ? <Card /> : translations.Page.title}</p>;"},
		{name: "a notification's key off the list",
			body: "    notifications.addNotification({ dismissTimeout: 5000, kind: 'Saved' });\n    return null;"},
		{name: "a notification handed by name",
			body: "    const saved = { title: 'Saved' };\n    notifications.addNotification(saved);\n    return null;"},
		{name: "a look-alike provider's addNotification",
			body: "    localNotifications.addNotification({ title: 'Saved' });\n    return null;"},
		{name: "the code in a script, a style and Next's script component",
			body: "    return <><script>window.ready = true;</script><style>{'.title { color: red; }'}</style>" +
				"<NextScript id=\"analytics\">{`window.dataLayer = [];`}</NextScript></>;"},
		{name: "a string outside every position",
			body: "    const label = 'Welcome';\n    void label;\n    return <Card data-label=\"Welcome\" />;"},
	}
}

// TestLocalizationNoLiteralTextStaysQuiet: each allowance passes in each position, and each value or position the
// rule leaves alone is left alone.
func TestLocalizationNoLiteralTextStaysQuiet(test *testing.T) {
	test.Parallel()
	for _, quietCase := range literalTextQuietCases() {
		test.Run(quietCase.name, func(test *testing.T) {
			test.Parallel()
			files := literalTextFiles(quietCase.body)
			expectLocalizationProgramTypeChecks(test, files, literalTextSubject)
			result := runLiteralTextCase(test, files, quietCase.names)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// literalTextFixture is a test's fixture component, rendered by the test runner and asserted on, holding English.
const literalTextFixture = "export function CapturingButton() {\n" +
	"    return <button type=\"button\">Captured</button>;\n}\n"

// TestLocalizationNoLiteralTextLeavesTestsAlone: test material, by test_material.IsTestMaterial, is left alone, a test
// with a tier before its marker or none, a scenes file and a fixture in a `tests` folder, while a product file and a
// file named like a test without being one, a lowercase `.test` name among them (#jgqqgmw), hold the same fixture
// reported.
func TestLocalizationNoLiteralTextLeavesTestsAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name    string
		subject string
		want    []string
	}{
		{"a test", "source/components/primitives/Slot.Test.tsx", nil},
		{"a lowercase marker, no test", "source/components/primitives/Slot.test.tsx", []string{literalTextChildId}},
		{"a tier's test", "source/components/dialogs/Dialog.WebBrowser.Test.tsx", nil},
		{"a product file", "source/components/primitives/Slot.tsx", []string{literalTextChildId}},
		{"a name holding the marker in its middle", "source/components/orders/Order.Test.Helpers.tsx",
			[]string{literalTextChildId}},
		// A web browser test's scenes file renders only inside its test's page, and every file in a `tests` folder is
		// test material, a fixture's JSX among them (test_material.IsTestMaterial, #bkzsp8p).
		{"a web browser test's scenes file", "source/components/dialogs/tests/Dialog.WebBrowser.Scenes.tsx", nil},
		{"a scenes file of either spelling", "source/components/dialogs/Dialog.Scene.tsx", nil},
		{"a fixture in a tests folder", "source/components/dialogs/tests/Fixture.tsx", nil},
		{"the same fixture beside the product", "source/components/dialogs/Fixture.tsx",
			[]string{literalTextChildId}},
	}
	for _, fileCase := range cases {
		test.Run(fileCase.name, func(test *testing.T) {
			test.Parallel()
			files := literalTextFiles("    return null;")
			delete(files, literalTextSubject)
			files[fileCase.subject] = literalTextFixture
			expectLocalizationProgramTypeChecks(test, files, fileCase.subject)
			result := rule_testing.RunTypedFiles(test, LocalizationNoLiteralText, files, fileCase.subject)
			if fileCase.want == nil {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fileCase.want...)
			reported := result.SourceFile.Text()[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
			if reported != "Captured" {
				test.Fatalf("the finding covers %q, want %q", reported, "Captured")
			}
		})
	}
}

// TestLocalizationNoLiteralTextJudgesOnlyTsxOfAProgramReadingStructure: a page is judged where the program's `paths`
// map Structure's useTranslations to a file, and nowhere else, and a `.ts` file holds no position.
func TestLocalizationNoLiteralTextJudgesOnlyTsxOfAProgramReadingStructure(test *testing.T) {
	test.Parallel()
	page := "export function Page() {\n    return <h1>Welcome</h1>;\n}\n"
	cases := []struct {
		name     string
		tsconfig string
		subject  string
		source   string
		want     []string
	}{
		{"mapped", localizationTsconfig, literalTextSubject, page, []string{literalTextChildId}},
		{"mapped to a folder without the hook",
			strings.Replace(localizationTsconfig, "./libraries/structure/*", "./vendor/structure/*", 1),
			literalTextSubject, page, nil},
		{"not mapped",
			strings.Replace(localizationTsconfig, `"@structure/*": ["./libraries/structure/*"]`, "", 1),
			literalTextSubject, page, nil},
		{"a .ts file", localizationTsconfig, "source/pages/usePage.ts",
			"import { useNotifications } from '@structure/source/components/notifications/NotificationsProvider';\n" +
				"export function usePage() {\n    useNotifications().addNotification({ title: 'Saved' });\n}\n", nil},
	}
	for _, gateCase := range cases {
		test.Run(gateCase.name, func(test *testing.T) {
			test.Parallel()
			files := literalTextFiles("    return null;")
			delete(files, literalTextSubject)
			files[gateCase.subject] = gateCase.source
			files["tsconfig.json"] = gateCase.tsconfig
			expectLocalizationProgramTypeChecks(test, files, gateCase.subject)
			result := rule_testing.RunTypedFiles(test, LocalizationNoLiteralText, files, gateCase.subject)
			if gateCase.want == nil {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, gateCase.want...)
		})
	}
}
