package structure

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/jsx"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/policy"
)

// boundaryNoProjectThemeValueText is the rule's message, whose wording lives in
// `policy/messages/typescript/boundary-no-project-theme-value.json`.
var boundaryNoProjectThemeValueText = policy.MessageOf(
	"structure/boundary-no-project-theme-value",
	"forbiddenThemeValue",
)

// messageForbiddenThemeValue names the value, the component, and what is allowed instead.
//
// The allowed list is the whole finding. "This value is not allowed" sends the author hunting for
// the theme file; naming the values it can be is the edit.
func messageForbiddenThemeValue(component string, propertyName string, value string, allowed []string) rule.Message {
	return rule.Message{
		Id: boundaryNoProjectThemeValueText.Id,
		Description: boundaryNoProjectThemeValueText.Render(map[string]string{
			"component":    component,
			"propertyName": propertyName,
			"value":        value,
			"allowed":      strings.Join(allowed, ", "),
		}),
	}
}

// themePropertySuffixes maps a JSX property name to the ending of the export that lists its values: a `variant`
// property is checked against `ButtonVariants`, or an older library's `ButtonVariantsInterface`.
var themePropertySuffixes = map[string]string{
	"variant":  "Variants",
	"size":     "Sizes",
	"kind":     "Kinds",
	"position": "Positions",
	"side":     "Sides",
}

// componentAliases names components that render another component's theme.
//
// `AnimatedButton` has no `AnimatedButtonVariants`; it wraps `Button` and takes Button's
// values. Without this the rule finds no theme for it and declines, which is silent rather than
// wrong but leaves the component unguarded. An alias is held to the theme only where its file leads to it
// (themeTiesOf).
var componentAliases = map[string]string{
	"AnimatedButton": "Button",
	"TipButton":      "Button",
	"Tip":            "Popover",
}

// interfaceNameSuffix is the trailing word an older library's theme interfaces carry.
const interfaceNameSuffix = "Interface"

// BoundaryNoProjectThemeValue reports a theme value used in library code that the library does not
// define.
//
//	valid:   <Button variant="Ghost" />        inside libraries/structure, and Ghost is in the theme
//	valid:   <Button variant="Emphasized" />   outside libraries/structure, where projects extend
//	invalid: <Button variant="Emphasized" />   inside libraries/structure
//
// Ported from `structure/boundary-no-project-theme-value`.
//
// # A tag is judged for what it leads to
//
// `<Button>` is the theme's only when it leads to the component the library declares for that theme (themeTiesOf). A
// file's own `Button`, a package's, one handed in as a property and `Day as Button` are other components under its
// name, and `Button as BaseButton` is the theme's under another. So the rule asks the checker which declaration the
// tag names, and where it can't tell, it says nothing.
//
// # The cache is built from the type graph rather than from the filesystem
//
// This is a deliberate divergence from the original and the only one in this rule.
//
// The original discovers its theme files by walking `process.cwd() + "libraries/structure/source"`
// with `readdirSync`, parsing each match with a second `@typescript-eslint/parser` instance, and
// caching the result in a module-level variable. It does that because ESLint hands a rule one file
// at a time and gives it no way to see the others. Cohere has the whole program, so this reads the
// same files out of `ctx.Program` instead.
//
// Two defects are avoided rather than ported, and both are ones this codebase has already paid for:
//
//   - `process.cwd()` makes the verdict depend on where the linter was invoked from. That is the
//     invisible dependency `import-require-path-alias` had, fixed there by taking the root as a
//     required option rather than reading it from the process.
//   - The original wraps its parse in `catch { return {} }`, so an unparseable theme file yields an
//     empty cache and the rule goes quiet. Quiet is indistinguishable from clean, which is the
//     failure this whole tool exists to remove.
//
// # When the names can't be read
//
// A library can change how it writes its names, and a rule that then finds none would look like one that found
// nothing wrong. So it says so, as a skip with its reason:
//
//   - Theme files that give no names at all: every file the rule is offered is skipped, whether or not it's the
//     library's, since no file can be judged. The run's last line then counts the rule among those that skipped
//     every file.
//   - A library with no theme file: the files of its source are skipped, which the coverage says.
//   - Components under the themes' names, and none that imports its theme: every file is skipped, since the rule can
//     tie no component to its names. A program that holds the themes and none of their components, as a project's does
//     that imports a theme's type alone, has nothing wrong with it and isn't skipped.
//   - One set of names that can't be read whole: the theme file that holds it is skipped, a note names the set, and
//     the set is judged nowhere.
//
// Each reason is one sentence for every file, since a run counts the files a rule skipped by reason, and says a rule
// skipped every file only where one reason covers them all.
//
// A program without the library is one the rule isn't about, and it says nothing there. A theme file whose names no
// component takes gets a note, which `--coverage` shows, unless every file is skipped because nothing is tied.
//
// **The two mechanisms were measured against each other rather than assumed equivalent.** The
// program holds one more file whose name ends in `Theme.ts` than the filesystem walk finds, a
// hook's `useTheme.ts`, which the original's `^[A-Z]\w*Theme\.ts$` pattern correctly rejects for
// its lowercase first letter. It exports one hook and no theme interface, so it contributes nothing
// either way and the two mechanisms see the same contributing files. The pattern is reproduced here
// anyway, so the difference stays at zero rather than at "currently harmless".
//
// # A value the library writes into a property's own type
//
// A component may take more than its theme's names, `variant?: ButtonVariantType | 'Custom'`, or give a property a
// type that has nothing to do with the theme it imports. `Custom` is the library's own there, so it's let through
// (libraryWritesValue). The compiler accepts a name the project adds just as well, so it isn't enough that the type
// allows a value: the library has to have written that string. Only a value about to be reported is asked about, so a
// file with nothing to report costs no types.
//
// A string in a theme file doesn't count, any component's. A theme that keeps a list and writes its type out by hand
// has two answers, and the list decides.
//
// A key another of the library's files adds to a theme's interface by `declare module` is reported, a known choice. A
// type that takes an interface's keys doesn't say who wrote each. So is a string the property's type only leads to,
// as `Or<'Custom'>` and `ButtonProperties['variant']` do.
//
// Two theme files of one name give one set between them, and each of their components may use the other's values. A
// theme is known by its component's name, which can't tell the two apart.
//
// # Only inside the library
//
// Every file under `libraries/structure/` is judged. The names, and the components that take them, come from its
// `source/` alone.
//
// A project using its own values is the system working. The boundary is one-directional: the
// library may not reach into the project, and the project may extend the library freely.
var BoundaryNoProjectThemeValue = rule.Rule[rule.NoOptions]{
	Name: "structure/boundary-no-project-theme-value",

	// Every theme file in the program, and what the library's files that declare a component import, the judged one's
	// among them.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsOtherFiles | rule.ReadsModuleResolution,
	// A file's verdict reads its own bytes and path, what the library's themes say and which components are tied to
	// them, which is the fingerprint (#kdee854), and where its tags lead and what those components take, which its
	// types are. See themeFingerprint.
	ProgramFingerprint: themeFingerprint,

	NeedsTypeChecker: true,
	// Of the files between a tag and its declaration it reads which file that is, the declaration's name, and whether
	// it stands at the top of the file. Of a property's type it reads which file writes it, and the strings and the
	// aliases written there. A shape holds all of a file but its plain comments and spacing, so it holds these, and a
	// file that adds a property by `declare module` is among those the types are keyed on.
	TypeReach: rule.TypeReachShapes,

	// A project's own files, and a program without the library, are declined whole.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil || ruleContext.Program == nil {
			return nil
		}
		fileName := ruleContext.SourceFile.FileName().AsString()
		fromRoot := ruleContext.FilePathFromRoot()
		themes := libraryThemesForProgram(ruleContext.Program)
		// Components under the themes' names and none that imports its theme: said on every file, as a skip.
		isNothingTied := themes.declaresThemed && len(themes.ties) == 0
		if !isNothingTied {
			for _, component := range themes.untaken[fileName] {
				ruleContext.Note("names no component takes: " + component)
			}
		}
		switch {
		case !themes.holdsThemeFile:
			if themes.holdsLibrary && isLibrarySource(fromRoot) {
				ruleContext.Skip("no theme file found in the library")
			}
			return nil
		case !themes.holdsNames:
			ruleContext.Skip("Structure's theme files give no names this rule can read")
			return nil
		case isNothingTied:
			ruleContext.Skip("no component in the library imports the theme file its names are in")
			return nil
		case len(themes.unread[fileName]) > 0:
			ruleContext.Skip("a set of names here isn't a plain list, so its values go unjudged")
			for _, set := range themes.unread[fileName] {
				ruleContext.Note("names not read: " + set)
			}
			return nil
		case !FileContextFor(fileName, fromRoot).IsInLibrariesStructure:
			return nil
		}

		if ruleContext.TypeChecker == nil {
			return nil
		}

		// A string counts as the library's own in any of its files but a theme file, where the list decides: a name
		// left in a type beside the list it's gone from belongs back in the list.
		isCountedFile := func(sourceFile *ast.SourceFile) bool {
			path := sourceFile.FileName().AsString()
			pathFromRoot := rule.PathFromRoot(rule.ProjectRoot(ruleContext.Program), path)
			return FileContextFor(path, pathFromRoot).IsInLibrariesStructure && !isThemeFileName(pathFromRoot)
		}
		judge := func(element *ast.Node) {
			tagName, attributes := jsx.ElementParts(element)
			if isIntrinsicTagName(tagName) {
				return
			}
			// Asked once for the element, and only where one of its properties writes a value to judge.
			component, isAsked := "", false
			var declared *ast.Symbol
			for _, property := range attributeNodes(attributes) {
				propertyName, isPlain := jsx.AttributeName(property)
				suffix, isThemeProperty := themePropertySuffixes[propertyName]
				if !isPlain || !isThemeProperty {
					continue
				}
				eachWrittenValue(property.AsJsxAttribute().Initializer, func(written *ast.Node, value string) {
					if !isAsked {
						component, declared = themedComponentNamedBy(themes.ties, ruleContext.TypeChecker, tagName)
						isAsked = true
					}
					allowed := themes.names[component][suffix]
					if len(allowed) == 0 || slices.Contains(allowed, value) ||
						libraryWritesValue(ruleContext.TypeChecker, declared, propertyName, value, isCountedFile) {
						return
					}
					ruleContext.ReportNode(written,
						messageForbiddenThemeValue(ast.EntityNameToString(tagName, nil), propertyName, value, allowed))
				})
			}
		}
		// Two kinds of element carry attributes, and `<Button variant="X" />`, the self-closing one, is what most are
		// written as.
		return rule.Listeners{ast.KindJsxOpeningElement: judge, ast.KindJsxSelfClosingElement: judge}
	},
}

// libraryThemes is what one program's copy of the library says of its themes.
type libraryThemes struct {
	// holdsLibrary is whether the program holds any file of the library's source, and holdsThemeFile any named as a
	// theme.
	holdsLibrary   bool
	holdsThemeFile bool

	// holdsNames is whether any set of names is judged.
	holdsNames bool

	// names are the allowed values, by component and by suffix. A set that can't be read whole isn't among them.
	names map[string]map[string][]string

	// unread are the exports that name a set and can't be read whole, by theme file.
	unread map[string][]string

	// ties are the library's components held to a theme: by the file that declares one and its name there, the
	// component whose names it takes, which is another's for an alias. See themeTiesOf.
	ties map[string]map[string]string

	// declaresThemed is whether a library file declares a component under a theme's name, tied to it or not.
	declaresThemed bool

	// untaken are the components a theme file names and no tie takes the names of, by theme file.
	untaken map[string][]string
}

// themeCache holds the library's themes for one program, so the scan happens once per run.
//
// Keyed on the program pointer rather than on nothing, which is what makes this safe to reuse across
// trees. The original memoized in a module-level variable with no key, correct for a process that
// lints once and exits and wrong for anything that lints twice: the second tree would read the
// first's themes. Pointer identity gives a miss on a new program for free.
//
// A package variable rather than the file cache, and that is a design decision rather than
// convenience. `rule.FileCache` is per-file by construction and its own comment says sharing an
// entry across files would be a bug, which is why it carries no mutex. Run-scoped state does not
// belong there. It cannot live at registration either: the program is built after rules register,
// so there is nothing to key on at that point.
//
// The mutex sits at the only access point and the key is immutable for the run, so this is safe
// under the parallel walk by construction rather than by discipline.
var themeCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	themes  *libraryThemes
}

// libraryThemesForProgram returns the library's themes for this run, computing them at most once.
//
// The rule reads this on every file and does almost no per-node work: measured at 2329ms of setup
// against 0.54ms of listening across 1,862 files, which was 64.5% of all rule time for a rule that
// reports nothing on this tree. The scan was being redone per file, so the cost was the file count
// rather than the work.
func libraryThemesForProgram(program rule.Program) *libraryThemes {
	themeCache.Lock()
	defer themeCache.Unlock()

	if themeCache.program == program.Identity() && themeCache.themes != nil {
		return themeCache.themes
	}

	themes := libraryThemesFromProgram(program)
	themeCache.program = program.Identity()
	themeCache.themes = themes
	return themes
}

// themeFingerprint is the rule's program fingerprint: whether the program holds the library, a theme file and a
// component under a theme's name, the names, every component, suffix and value, in the order a message lists them, and
// the ties. The first three tell apart the programs whose files are skipped for different reasons, or for none.
// Components and suffixes are sorted, since a map has no order; values keep theirs, since the message names them in it.
//
// The ties are no double of what the file's imports already key. A file that names a component does import its way to
// it, and is judged again when the component's file changes. A theme file imports none of its components, though what
// it notes of them turns on the ties, and nor does a file that is skipped because there are none.
//
// Beyond this a verdict reads only where the file's tags lead, which its imports' shapes key, so an edit that moves
// neither replays the file's findings (#kdee854). The sets a theme file can't be read for are left out: that file's
// own bytes say them, and every other file reads only that the set is gone from the names. The rule takes no options,
// so none reach it.
func themeFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	themes := libraryThemesForProgram(program)
	hash := sha256.New()
	fmt.Fprintf(hash, "%t %t %t\n", themes.holdsLibrary, themes.holdsThemeFile, themes.declaresThemed)
	for _, component := range slices.Sorted(maps.Keys(themes.names)) {
		hash.Write([]byte(component))
		hash.Write([]byte{0})
		for _, suffix := range slices.Sorted(maps.Keys(themes.names[component])) {
			hash.Write([]byte(suffix))
			hash.Write([]byte{1})
			for _, value := range themes.names[component][suffix] {
				hash.Write([]byte(value))
				hash.Write([]byte{2})
			}
			hash.Write([]byte{3})
		}
		hash.Write([]byte{4})
	}
	projectRoot := rule.ProjectRoot(program)
	for _, fileName := range slices.Sorted(maps.Keys(themes.ties)) {
		// From the root, so a project moved whole keeps its findings.
		hash.Write([]byte(rule.PathFromRoot(projectRoot, fileName)))
		hash.Write([]byte{5})
		for _, declaredAs := range slices.Sorted(maps.Keys(themes.ties[fileName])) {
			hash.Write([]byte(declaredAs))
			hash.Write([]byte{6})
			hash.Write([]byte(themes.ties[fileName][declaredAs]))
			hash.Write([]byte{7})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// libraryThemesFromProgram reads every set of names the program's theme files export, and which of the library's
// components take them.
//
// Call `libraryThemesForProgram` rather than this: an uncached call rescans every source file in the
// program and this rule runs on 1,862 of them.
func libraryThemesFromProgram(program rule.Program) *libraryThemes {
	themes := &libraryThemes{names: map[string]map[string][]string{}, unread: map[string][]string{}}
	var unreadSets []themeSet
	var libraryFiles []*ast.SourceFile
	// givenBy are the theme files that name each component, whether or not a set can be read, so an alias
	// (componentAliases) whose own set can't be read is never held to another component's names.
	givenBy := map[string]map[string]bool{}

	projectRoot := rule.ProjectRoot(program)
	for _, sourceFile := range program.SourceFiles() {
		if sourceFile == nil {
			continue
		}
		fileName := sourceFile.FileName().AsString()
		fromRoot := rule.PathFromRoot(projectRoot, fileName)
		if !isLibrarySource(fromRoot) {
			continue
		}
		themes.holdsLibrary = true
		libraryFiles = append(libraryFiles, sourceFile)
		if !isThemeFileName(fromRoot) {
			continue
		}
		themes.holdsThemeFile = true
		for _, set := range themeSetsOf(sourceFile) {
			if givenBy[set.component] == nil {
				givenBy[set.component] = map[string]bool{}
			}
			givenBy[set.component][fileName] = true
			if len(set.names) == 0 {
				unreadSets = append(unreadSets, set)
				themes.unread[fileName] = append(themes.unread[fileName], set.declaredAs)
				continue
			}
			if themes.names[set.component] == nil {
				themes.names[set.component] = map[string][]string{}
			}
			// A library can hold two `CalendarTheme.ts` files, and a file both a list and an interface for one set.
			// A name in any of them is allowed, so which file the program lists first decides nothing.
			for _, name := range set.names {
				if !slices.Contains(themes.names[set.component][set.suffix], name) {
					themes.names[set.component][set.suffix] = append(themes.names[set.component][set.suffix], name)
				}
			}
		}
	}

	// A set that one place gives whole and another doesn't is still known by half, so it isn't judged.
	for _, set := range unreadSets {
		delete(themes.names[set.component], set.suffix)
	}
	for _, component := range themes.names {
		themes.holdsNames = themes.holdsNames || len(component) > 0
	}
	themes.ties, themes.declaresThemed = themeTiesOf(program, libraryFiles, givenBy)
	themes.untaken = untakenThemesOf(themes.ties, givenBy)
	return themes
}

// isLibrarySource reports a file of the library's source by fromRoot, its path from the project root, so a checkout
// under a folder named like the library's makes none of the project's files the library's (#cqzwpnc).
func isLibrarySource(fromRoot string) bool {
	return strings.Contains(strings.ReplaceAll(fromRoot, `\`, "/"), "/libraries/structure/source/")
}

// isThemeFileName is the original's `^[A-Z]\w*Theme\.ts$` on the base name, scoped to the library's source
// (isLibrarySource), and takes a `.tsx` too, which a theme is named once it holds an element of its own.
//
// The capital is load-bearing rather than cosmetic: `useTheme.ts` also ends in `Theme.ts` and is a
// hook rather than a theme. It carries no set of names, so including it would change nothing
// today, which is exactly why the pattern is reproduced rather than relaxed to a suffix test.
func isThemeFileName(fromRoot string) bool {
	if !isLibrarySource(fromRoot) {
		return false
	}
	normalizedPath := strings.ReplaceAll(fromRoot, `\`, "/")
	baseName := normalizedPath[strings.LastIndex(normalizedPath, "/")+1:]
	// An Adamic `XTheme.a` is named as the `XTheme.ts` it is (#kwt1htp).
	stem, isTheme := strings.CutSuffix(strings.TrimSuffix(source_name.TreatedAs(baseName), "x"), "Theme.ts")
	if !isTheme || stem == "" || stem[0] < 'A' || stem[0] > 'Z' {
		return false
	}
	// `\w*` between the capital and `Theme`: letters, digits, underscore.
	for _, character := range stem {
		switch {
		case character >= 'a' && character <= 'z':
		case character >= 'A' && character <= 'Z':
		case character >= '0' && character <= '9':
		case character == '_':
		default:
			return false
		}
	}
	return true
}

// componentOfThemeSet turns `ButtonVariants` or `ButtonVariantsInterface` into `Button` for the
// `Variants` suffix.
//
// An empty prefix is rejected, which is what keeps a bare `Variants` from registering a component with no name and
// swallowing every unmatched component into it.
func componentOfThemeSet(declaredAs string, suffix string) (string, bool) {
	remainder := strings.TrimSuffix(declaredAs, interfaceNameSuffix)
	if !strings.HasSuffix(remainder, suffix) {
		return "", false
	}
	componentPrefix := strings.TrimSuffix(remainder, suffix)
	if componentPrefix == "" {
		return "", false
	}
	return componentPrefix, true
}
