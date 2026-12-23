package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// accessibleNameRow is one piece of JSX a page draws.
type accessibleNameRow struct {
	name  string
	drawn string
}

// runAccessibleNameRow runs the rule on a page drawing a row's JSX, under a Structure project's settings.
func runAccessibleNameRow(test *testing.T, row accessibleNameRow) rule_testing.Result {
	test.Helper()
	return runAccessibleName(test, accessibleNameFiles(accessibleNamePage(row.drawn), nil), accessibleNameFile,
		rule.Configured(accessibleNameOptions))
}

func TestReactElementRequireAccessibleNameFires(test *testing.T) {
	test.Parallel()
	plain := []accessibleNameRow{
		{"a button holding an icon", `<button><CloseIcon /></button>`},
		{"a button holding nothing", `<button />`},
		{"a button holding an empty element", `<button><span className="dot" /></button>`},
		{"a button holding only a space", `<button>{' '}&nbsp;</button>`},
		{"a button holding a comment", `<button>{/* close */}</button>`},
		{"a button holding a condition between icons",
			`<button>{properties.isOpen ? <CloseIcon /> : <StarIcon />}</button>`},
		{"a button holding a conditional icon", `<button>{properties.isOpen && <CloseIcon />}</button>`},
		{"a button holding an icon or nothing", `<button>{properties.isOpen ? <CloseIcon /> : null}</button>`},
		{"a button holding a fragment of icons", `<button><><CloseIcon /><StarIcon /></></button>`},
		{"a button holding a component from an svg file", `<button><Logo /></button>`},
		{"a button holding a component of its own that takes an svg's properties", `<button><ProjectIcon /></button>`},
		{"a button holding an icon held in a const", `<button><PropertyIcon /></button>`},
		{"a button holding one of two kinds of icon", `<button><EitherIcon /></button>`},
		{"a button holding an image with an empty alt", `<button><img src="/a.png" alt="" /></button>`},
		{"a button holding an image component with an empty alt", `<button><Image src="/a.png" alt="" /></button>`},
		{"a button whose words are hidden from a screen reader",
			`<button><span aria-hidden="true">Close</span></button>`},
		{"a button whose words are hidden by a bare attribute", `<button><span aria-hidden>Close</span></button>`},
		{"a button with an empty label", `<button aria-label=""><CloseIcon /></button>`},
		{"a button with an empty label in braces", `<button aria-label={''}><CloseIcon /></button>`},
		{"a button said not to be hidden", `<button aria-hidden="false"><CloseIcon /></button>`},
		{"a link holding an icon", `<a href="/"><CloseIcon /></a>`},
		{"a button whose children attribute is an icon", `<button children={<CloseIcon />} />`},
		{"a listed link holding an icon", `<Link href="/"><ProjectIcon /></Link>`},
		// The link is what's drawn, so it's reported once, on the link.
		{"a listed button drawn as a link", `<Button asChild><a href="/"><CloseIcon /></a></Button>`},
		// The tip describes the button and is said only while it's open.
		{"a button with a tip of its own around it", `<Pill hint="Close"><button><CloseIcon /></button></Pill>`},
		// The parent's label is its own, since it doesn't draw its child as itself.
		{"a button inside a named element", `<div aria-label="Tools"><button><CloseIcon /></button></div>`},
	}
	for _, row := range plain {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runAccessibleNameRow(test, row), "unnamedControl")
		})
	}

	named := []accessibleNameRow{
		{"a listed button with only an icon", `<Button icon={CloseIcon} />`},
		{"a listed button drawn as an element that is no control",
			`<Button asChild><span><CloseIcon /></span></Button>`},
		{"a listed button whose tip is an element", `<Button icon={CloseIcon} tip={<b>Close</b>} />`},
		{"a listed button whose tip is empty", `<Button icon={CloseIcon} tip="" />`},
		{"a listed button whose tip is null", `<Button icon={CloseIcon} tip={null} />`},
	}
	for _, row := range named {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runAccessibleNameRow(test, row), "unnamedComponent")
		})
	}
}

func TestReactElementRequireAccessibleNameStaysSilent(test *testing.T) {
	test.Parallel()
	rows := []accessibleNameRow{
		{"a button with a label", `<button aria-label="Close"><CloseIcon /></button>`},
		{"a button with a label read from a value", `<button aria-label={properties.label}><CloseIcon /></button>`},
		{"a button labelled by another element", `<button aria-labelledby="heading"><CloseIcon /></button>`},
		{"a button with a title", `<button title="Close"><CloseIcon /></button>`},
		{"a button holding words", `<button><CloseIcon />Close</button>`},
		{"a button holding words at depth", `<button><CloseIcon /><span><b>Close</b></span></button>`},
		{"a button holding a string", `<button>{properties.label}</button>`},
		{"a button holding a branded string", `<button>{properties.branded}</button>`},
		{"a button holding a type parameter that is a string", `<button>{properties.words}</button>`},
		{"a button holding a number", `<button>{properties.count}</button>`},
		{"a button holding a template", "<button>{`${properties.label}`}</button>"},
		{"a button holding words in both branches", `<button>{properties.isOpen ? 'Close' : 'Open'}</button>`},
		{"a button holding a label with a default", `<button>{properties.optionalLabel ?? 'Close'}</button>`},
		{"a button holding a named icon", `<button><CloseIcon alt="Close" /></button>`},
		{"a button holding an image with an alt", `<button><img src="/a.png" alt="Close" /></button>`},
		{"a button holding a labelled element", `<button><span aria-label="Close" /></button>`},
		{"a button holding an svg with a title", `<button><svg><title>Close</title></svg></button>`},
		{"a button whose children attribute is words", `<button children="Close" />`},
		{"a button that spreads its caller's properties", `<button {...properties}><CloseIcon /></button>`},
		{"a button hidden from a screen reader", `<button aria-hidden="true"><CloseIcon /></button>`},
		{"a button hidden at times", `<button aria-hidden={properties.isOpen}><CloseIcon /></button>`},
		{"an anchor that is no link", `<a><CloseIcon /></a>`},
		{"a component the settings don't list", `<Pill><CloseIcon /></Pill>`},
		{"a listed button named by its tip", `<Button icon={CloseIcon} tip="Close" />`},
		{"a listed button named by a tip read from a value", `<Button icon={CloseIcon} tip={properties.label} />`},
		{"a listed button named by one of two tips",
			`<Button icon={CloseIcon} tip={properties.isOpen ? 'Close' : 'Open'} />`},
		{"a listed button holding words", `<Button icon={CloseIcon}>Close</Button>`},
		{"a listed button whose child is named",
			`<Button asChild><a href="/" aria-label="Home"><CloseIcon /></a></Button>`},
		{"a listed button that names its child",
			`<Button asChild aria-label="Home"><a href="/"><CloseIcon /></a></Button>`},
		{"a listed button whose tip names its child",
			`<Button asChild tip="Home"><a href="/"><CloseIcon /></a></Button>`},
		{"a listed button that spreads onto its child",
			`<Button asChild {...properties}><a href="/"><CloseIcon /></a></Button>`},
	}
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := runAccessibleNameRow(test, row)
			rule_testing.ExpectClean(test, result)
			if count := result.Notes[accessibleNameUnknownNote]; count != 0 {
				test.Errorf("counted %d as unknown, want a control known to be named or left alone", count)
			}
		})
	}
}

// A control whose words can't be told is counted, never reported and never passed over in silence.
func TestReactElementRequireAccessibleNameCountsWhatItCannotTell(test *testing.T) {
	test.Parallel()
	rows := []accessibleNameRow{
		{"children from a property", `<button>{properties.node}</button>`},
		{"a string that may be missing", `<button>{properties.optionalLabel}</button>`},
		{"a value of any type", `<button>{properties.anything}</button>`},
		{"a component that draws its own", `<button><Badge /></button>`},
		{"a component that may be an icon", `<button><MixedIcon /></button>`},
		{"words in one branch", `<button>{properties.isOpen ? 'Close' : <CloseIcon />}</button>`},
		{"words drawn at times", `<button><CloseIcon />{properties.isOpen && 'Close'}</button>`},
		{"words hidden at times", `<button><span aria-hidden={properties.isOpen}>Close</span></button>`},
		{"a label that may be missing", `<button aria-label={properties.optionalLabel}><CloseIcon /></button>`},
		{"an icon that spreads properties", `<button><CloseIcon {...properties} /></button>`},
		{"children set as HTML", `<button dangerouslySetInnerHTML={{ __html: properties.label }} />`},
		{"an element that shows its own value", `<button><input value="Close" /></button>`},
		{"a list of children", `<button>{[properties.node]}</button>`},
		{"a control inside a label", `<label>Close <button><CloseIcon /></button></label>`},
		{"a control a label may point at", `<button id="close"><CloseIcon /></button>`},
		{"a tip that may be an element", `<Button icon={CloseIcon} tip={properties.node} />`},
		{"a tip that may be missing", `<Button icon={CloseIcon} tip={properties.optionalLabel} />`},
	}
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := runAccessibleNameRow(test, row)
			rule_testing.ExpectClean(test, result)
			if count := result.Notes[accessibleNameUnknownNote]; count != 1 {
				test.Errorf("counted %d as unknown, want 1 (all: %v)", count, result.Notes)
			}
		})
	}
}

// The rule on a file of its own with no settings, the pair the documentation shows.
func TestReactElementRequireAccessibleNameOnPlainElements(test *testing.T) {
	test.Parallel()
	button := func(attributes string) string {
		return "declare function closeDialog(): void;\nexport const closeButton = (\n    <button" + attributes +
			" onClick={closeDialog}>\n        <svg viewBox=\"0 0 24 24\" />\n    </button>\n);\n"
	}
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, ReactElementRequireAccessibleName,
		"CloseButton.tsx", button("")), "unnamedControl")
	rule_testing.ExpectClean(test, rule_testing.RunTyped(test, ReactElementRequireAccessibleName,
		"CloseButton.tsx", button(` aria-label="Close"`)))
}

// The finding sits on the tag, so a comment over the element silences it, and its words name the property that could
// name a listed component.
func TestReactElementRequireAccessibleNameMessage(test *testing.T) {
	test.Parallel()
	result := runAccessibleNameRow(test, accessibleNameRow{drawn: `<Button icon={CloseIcon} />`})
	rule_testing.ExpectFindings(test, result, "unnamedComponent")
	found := result.Diagnostics[0]
	if got := result.SourceFile.Text()[found.Range.Pos():found.Range.End()]; got != "Button" {
		test.Errorf("the finding covers %q, want the tag", got)
	}
	for _, words := range []string{"<Button>", "give it a tip that is plain text"} {
		if !strings.Contains(found.Message.Description, words) {
			test.Errorf("the message %q doesn't say %q", found.Message.Description, words)
		}
	}
}

// A component is known by the module and export it comes from, however a file spells it, and a look-alike isn't it.
func TestReactElementRequireAccessibleNameKnowsAComponentByItsExport(test *testing.T) {
	test.Parallel()
	page := func(imports string, tag string) string {
		return "import { CloseIcon } from 'icons';\n" + imports +
			"\nexport const page = <" + tag + " icon={CloseIcon} />;\n"
	}
	barrel := map[string]string{
		"source/Barrel.ts": "export { Button as Pressable } from '@structure/source/components/buttons/Button';\n",
	}
	besideButton := "libraries/structure/source/components/buttons/Beside.tsx"
	// The module's component is declared as Inner and exported by the statement given.
	inner := func(exported string) string {
		return strings.Replace(accessibleNameButton, "export function Button(", "function Inner(", 1) + exported + "\n"
	}
	exportedAs := func(exported string) map[string]string {
		return map[string]string{accessibleNameButtonFile: inner(exported)}
	}
	insideButton := func(module string, drawn string) string {
		return "import { CloseIcon } from 'icons';\n" + module + drawn + "\n"
	}
	rows := []struct {
		name     string
		fileName string
		source   string
		edits    map[string]string
		wants    bool
	}{
		{"a renamed import", accessibleNameFile,
			page("import { Button as Press } from '@structure/source/components/buttons/Button';", "Press"), nil, true},
		{"a namespace", accessibleNameFile,
			page("import * as Buttons from '@structure/source/components/buttons/Button';", "Buttons.Button"),
			nil, true},
		{"a barrel", accessibleNameFile, page("import { Pressable } from '../Barrel';", "Pressable"), barrel, true},
		{"a relative import beside the module", besideButton,
			page("import { Button } from './Button';", "Button"), nil, true},
		{"a relative import of a component exported under another name", besideButton,
			page("import { Button } from './Button';", "Button"), exportedAs("export { Inner as Button };"), true},
		{"the component inside its own module", accessibleNameButtonFile,
			insideButton(accessibleNameButton, "export const drawn = <Button icon={CloseIcon} />;"), nil, true},
		{"the component inside its own module, exported under another name", accessibleNameButtonFile,
			insideButton(inner("export { Inner as Button };"),
				"export const drawn = <Inner icon={CloseIcon} />;"), nil, true},
		{"a component the module declares by the name and doesn't export", accessibleNameButtonFile,
			insideButton(inner("export { Inner as Button };"),
				"export function Outer() {\n    function Button(properties: ButtonProperties) {\n"+
					"        return <Inner {...properties} />;\n    }\n    return <Button icon={CloseIcon} />;\n}"),
			nil, false},
		// Only the first is reported: the second is a component of its own that shadows the listed name.
		{"a listed name an inner component shadows", accessibleNameFile,
			page("import { Button } from '@structure/source/components/buttons/Button';", "Button") +
				"export function Inner() {\n    function Button(properties: { icon: unknown }) {\n" +
				"        return <b>{String(properties.icon)}</b>;\n    }\n    return <Button icon={CloseIcon} />;\n}\n",
			nil, true},
		{"a component of the same name from another module", accessibleNameFile,
			page("import { Button } from '../Button';", "Button"),
			map[string]string{"source/Button.tsx": accessibleNameButton}, false},
	}
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := accessibleNameFiles("export {};\n", row.edits)
			files[row.fileName] = row.source
			result := runAccessibleName(test, files, row.fileName, rule.Configured(accessibleNameOptions))
			if row.wants {
				rule_testing.ExpectFindings(test, result, "unnamedComponent")
			} else {
				rule_testing.ExpectClean(test, result)
			}
		})
	}

	test.Run("a relative import of the module's default export", func(test *testing.T) {
		test.Parallel()
		files := accessibleNameFiles("export {};\n", exportedAs("export default Inner;"))
		files[besideButton] = page("import Button from './Button';", "Button")
		rule_testing.ExpectFindings(test, runAccessibleName(test, files, besideButton,
			rule.Configured(ReactElementRequireAccessibleNameOptions{
				Components: []AccessibleNameComponent{{
					Module: "@structure/source/components/buttons/Button", Export: "default",
				}},
			})), "unnamedControl")
	})
	test.Run("a package's default export", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test, runAccessibleName(test,
			accessibleNameFiles("import Picture from 'next/image';\n"+
				"export const page = <Picture src=\"/a.png\" alt=\"Close\" />;\n", nil),
			accessibleNameFile, rule.Configured(ReactElementRequireAccessibleNameOptions{
				Components: []AccessibleNameComponent{{Module: "next/image", Export: "default"}},
			})), "unnamedControl")
	})
	test.Run("no settings, so the plain elements alone", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test, runAccessibleName(test,
			accessibleNameFiles(accessibleNamePage(`<div><Button icon={CloseIcon} /><button /></div>`), nil),
			accessibleNameFile, rule.Given[ReactElementRequireAccessibleNameOptions]{}), "unnamedControl")
	})
}

// An entry whose module is there but exports no such component is said in a note, in a file that imports the module and
// in the module's own. One whose module the program doesn't have says nothing.
func TestReactElementRequireAccessibleNameNotesAnEntryTheModuleDoesNotExport(test *testing.T) {
	test.Parallel()
	buttonModule := "@structure/source/components/buttons/Button"
	rows := []struct {
		name     string
		entry    AccessibleNameComponent
		fileName string
		want     int
	}{
		{"a name the module doesn't export, where it's imported",
			AccessibleNameComponent{Module: buttonModule, Export: "PressButton"}, accessibleNameFile, 1},
		{"a name the module doesn't export, in the module",
			AccessibleNameComponent{Module: buttonModule, Export: "PressButton"}, accessibleNameButtonFile, 1},
		{"a name the module exports only as a type",
			AccessibleNameComponent{Module: buttonModule, Export: "ButtonProperties"}, accessibleNameFile, 1},
		{"a name a package doesn't export",
			AccessibleNameComponent{Module: "widgets", Export: "Pellet"}, accessibleNameFile, 1},
		{"a name the module exports",
			AccessibleNameComponent{Module: buttonModule, Export: "Button"}, accessibleNameFile, 0},
		{"a module the file doesn't import",
			AccessibleNameComponent{Module: buttonModule, Export: "PressButton"}, accessibleNameLinkFile, 0},
		{"a module the program doesn't have",
			AccessibleNameComponent{Module: "@other/Button", Export: "Button"}, accessibleNameFile, 0},
	}
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := runAccessibleName(test, accessibleNameFiles(accessibleNamePage(`<div />`), nil), row.fileName,
				rule.Configured(ReactElementRequireAccessibleNameOptions{
					Components: []AccessibleNameComponent{row.entry},
				}))
			rule_testing.ExpectClean(test, result)
			if count := result.Notes[accessibleNameNoExportNote(row.entry)]; count != row.want {
				test.Errorf("noted %d, want %d (all: %v)", count, row.want, result.Notes)
			}
		})
	}
}

// A test's JSX is a fixture, so a button one draws without a name, to test what becomes of it, is left alone.
func TestReactElementRequireAccessibleNameLeavesTestsAlone(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"source/pages/Page.Test.tsx", "source/pages/tests/Fixture.tsx"} {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			files := accessibleNameFiles("export {};\n", nil)
			files[fileName] = "export const page = <button />;\n"
			result := runAccessibleName(test, files, fileName, rule.Configured(accessibleNameOptions))
			// Compared here rather than through ExpectClean, whose clean cases the documentation shows as correct code.
			if len(result.Diagnostics) != 0 {
				test.Errorf("reported %d in a test, want none", len(result.Diagnostics))
			}
		})
	}
}

// Without a checker the rule judges nothing, rather than crashing or reading every component as a stranger.
func TestReactElementRequireAccessibleNameDeclinesWithoutAChecker(test *testing.T) {
	test.Parallel()
	if !ReactElementRequireAccessibleName.NeedsTypeChecker {
		test.Fatal("the rule must declare NeedsTypeChecker")
	}
	result := rule_testing.Run(test, ReactElementRequireAccessibleName, accessibleNameFile,
		"export const page = <button />;\n")
	// Compared here rather than through ExpectClean, whose clean cases the documentation shows as correct code.
	if len(result.Diagnostics) != 0 {
		test.Errorf("reported %d without a checker, want none", len(result.Diagnostics))
	}
}

func TestReactElementRequireAccessibleNameRefusesAnEntryThatNamesNothing(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		raw   string
		names string
	}{
		{"no module", `{"components": [{"export": "Button"}]}`, "components[0].module"},
		{"a module holding a space", `{"components": [{"module": "a b", "export": "Button"}]}`, "components[0].module"},
		{"no export", `{"components": [{"module": "a"}]}`, "components[0].export"},
		{"an empty property", `{"components": [{"module": "a", "export": "B", "nameProperties": [""]}]}`,
			"components[0].nameProperties[0]"},
		{"a key the rule doesn't have", `{"components": [{"module": "a", "export": "B", "tips": ["tip"]}]}`, "tips"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			_, decodeError := decodeReactElementRequireAccessibleNameOptions([]byte(row.raw))
			if decodeError == nil || !strings.Contains(decodeError.Error(), row.names) {
				test.Errorf("decoding %s answered %v, want a refusal naming %s", row.raw, decodeError, row.names)
			}
		})
	}
	decoded, decodeError := decodeReactElementRequireAccessibleNameOptions([]byte(
		`{"components": [{"module": "a", "export": "B", "nameProperties": ["tip"]}]}`))
	if decodeError != nil || len(decoded.Components) != 1 || decoded.Components[0].NameProperties[0] != "tip" {
		test.Errorf("a whole entry decoded to %+v, %v", decoded, decodeError)
	}
}
