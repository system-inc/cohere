package structure

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, one handle per id, whose wording lives in
// `policy/messages/typescript/react-element-require-accessible-name.json`.
var (
	reactElementRequireAccessibleNameText = policy.MessageOf(
		"structure/react-element-require-accessible-name",
		"unnamedControl",
	)
	reactElementRequireAccessibleNamePropertyText = policy.MessageOf(
		"structure/react-element-require-accessible-name",
		"unnamedComponent",
	)
)

// accessibleNameUnknownNote counts a button or link the rule left alone because it couldn't tell whether it has words.
const accessibleNameUnknownNote = "not judged: a button or link whose words can't be told from here"

// accessibleNameNoExportNote is the note a settings entry is counted under, in each file that imports its module and
// in the module's own, when the module is there and exports no such component.
func accessibleNameNoExportNote(component AccessibleNameComponent) string {
	return "the settings name " + component.Export + " of " + component.Module +
		", and that module exports no component of that name"
}

// AccessibleNameComponent is one component that draws a button or a link.
type AccessibleNameComponent struct {
	// Module is the module the component is imported from, written as a file imports it.
	Module string `json:"module"`

	// Export is the name the module exports the component under, `default` for its default export.
	Export string `json:"export"`

	// NameProperties are the component's properties whose text becomes its name when nothing else names it, a tip a
	// button takes its `aria-label` from. Only a string names it, never an element.
	NameProperties []string `json:"nameProperties"`
}

// ReactElementRequireAccessibleNameOptions names the components the rule judges beside the plain `button` and `a`.
type ReactElementRequireAccessibleNameOptions struct {
	// Components are the components that draw a button or a link, each known by its module and export, so a component
	// of the same name from anywhere else isn't judged.
	Components []AccessibleNameComponent `json:"components"`
}

// decodeReactElementRequireAccessibleNameOptions is the rule's options as the config wrote them, refused where an
// entry's module, export or property is empty or holds whitespace, since none of those can be one, so a config with a
// slip fails to load naming the entry rather than judging nothing for it.
func decodeReactElementRequireAccessibleNameOptions(raw []byte) (ReactElementRequireAccessibleNameOptions, error) {
	decoded, decodeError := rule.DecodeOptionsInto[ReactElementRequireAccessibleNameOptions]()(raw)
	if decodeError != nil {
		return decoded, decodeError
	}
	for index, component := range decoded.Components {
		if !isWrittenName(component.Module) {
			return decoded, fmt.Errorf("components[%d].module is %q, which is no module: it is written as a file "+
				"imports the module, with no whitespace", index, component.Module)
		}
		if !isWrittenName(component.Export) {
			return decoded, fmt.Errorf("components[%d].export is %q, which is no export: it is the name the module "+
				"exports the component under, or \"default\"", index, component.Export)
		}
		for propertyIndex, property := range component.NameProperties {
			if !isWrittenName(property) {
				return decoded, fmt.Errorf("components[%d].nameProperties[%d] is %q, which is no property: it is "+
					"written as a JSX attribute, with no whitespace", index, propertyIndex, property)
			}
		}
	}
	return decoded, nil
}

// isWrittenName says whether an option holds a name: something, with no whitespace in it.
func isWrittenName(name string) bool {
	return name != "" && strings.IndexFunc(name, text.IsWhitespace) < 0
}

// ReactElementRequireAccessibleName refuses a button or a link that gives a screen reader nothing to say, so the
// person hears only "button" or "link".
//
//	valid:   <button aria-label="Close"><CloseIcon /></button>
//	valid:   <button>{translations.Dialog.close}</button>
//	valid:   <Button icon={CloseIcon} tip="Close" />           where the settings say `tip` names Button
//	valid:   <button {...properties}><CloseIcon /></button>    the caller may name it
//	invalid: <button><CloseIcon /></button>
//	invalid: <a href="/"><img src="/logo.png" alt="" /></a>
//	invalid: <Button icon={CloseIcon} />
//
// # What is judged
//
// The plain `button`, the plain `a` with an `href`, since one without is no link, and each component the `components`
// option lists. A component is known by its module and export, followed through barrels, renamed imports and
// namespaces, and never by its name alone. An entry whose module a file imports, or is, and that the module doesn't
// export is counted in a note, so a component renamed under the settings doesn't go quiet. An entry whose module the
// program doesn't have is simply not about that program.
//
// # What names one
//
//   - `aria-label`, `aria-labelledby` or `title` holding text;
//   - words among its children, at any depth: JSX text, a value typed as a string or a number, or an element with a
//     name of its own, `alt` among them. What sits inside an `aria-hidden` element isn't said;
//   - for a listed component, a string in one of its `nameProperties`. An element there names nothing.
//
// A tip around a button describes it and doesn't name it, and is said only while it is open.
//
// # What is known to say nothing
//
// An icon, known by its type and not its name: a component imported from an `.svg` file, or one that takes an svg
// element's properties. An image whose `alt` is empty. An element holding only those, or nothing. A listed component's
// other properties aren't read, so an icon given to `icon` is no name.
//
// # What is left alone
//
// A control that spreads properties, since its caller may name it, and one with `aria-hidden`. A component with
// `asChild` draws its child as the control, so a child that is one is judged in its place, with the attributes it is
// handed.
//
// Test material, by test_material.IsTestMaterial, the one notion every rule asks: its JSX is a fixture the test asserts
// on, and no person uses it.
//
// Where the words can't be told, the control is counted in a note and not reported: children from a property, a
// component that draws its own, words in one branch of a condition, a control inside a `label`, and one with an `id`,
// which a `label` elsewhere may point at.
//
// # Known limits
//
// An svg file that draws words with a `title` of its own is read as an icon, and so is a component that takes an svg's
// properties and draws words beside it. A string is taken to hold words, though one typed `string` can be empty.
//
// A listed component isn't recognized through a relative import of its module when that module only exports it again
// from another file, and no note says so. Imported by the name the settings write, it is.
//
// # Not a port
//
// jsx-a11y's control-has-associated-label takes any component without children as a label, so it passes a button
// holding an icon, and its anchor-has-content passes a link holding any element. Those are the shapes this rule is for.
//
// # No fix
//
// Only the author knows what the control does.
var ReactElementRequireAccessibleName = rule.Rule[ReactElementRequireAccessibleNameOptions]{
	Name: "structure/react-element-require-accessible-name",

	// A component is known by what its tag resolves to, an icon by its properties' type, and a child by its own.
	NeedsTypeChecker: true,
	// Whether a file is the module an entry names is where the program's `paths`, a compiler option, map it.
	ProgramReads: rule.ReadsCompilerOptions,

	// Test material is declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(
		ruleContext rule.Context,
		options rule.Given[ReactElementRequireAccessibleNameOptions],
	) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
			ruleContext.TestsRoutes(),
		) {
			return nil
		}
		configured, _ := options.Read()
		judgment := accessibleNameJudgment{
			ruleContext: ruleContext,
			program:     ruleContext.Program,
			components:  configured.Components,
			known:       map[*ast.Symbol]knownComponent{},
			reader:      accessibleWordsReader{typeChecker: ruleContext.TypeChecker},
		}
		judgment.noteMissingExports()
		return rule.Listeners{
			ast.KindJsxOpeningElement:     judgment.check,
			ast.KindJsxSelfClosingElement: judgment.check,
		}
	},
}

// accessibleNameMessage is the finding on a control, naming the properties that could name it where it has some.
func accessibleNameMessage(element string, nameProperties []string) rule.Message {
	if len(nameProperties) == 0 {
		return rule.Message{
			Id:          reactElementRequireAccessibleNameText.Id,
			Description: reactElementRequireAccessibleNameText.Render(map[string]string{"element": element}),
		}
	}
	return rule.Message{
		Id: reactElementRequireAccessibleNamePropertyText.Id,
		Description: reactElementRequireAccessibleNamePropertyText.Render(map[string]string{
			"element":    element,
			"properties": strings.Join(nameProperties, " or "),
		}),
	}
}
