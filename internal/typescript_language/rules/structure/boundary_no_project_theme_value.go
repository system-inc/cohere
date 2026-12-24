package structure

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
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
// wrong but leaves the component unguarded.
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
//   - A library with no theme file: the library's files are skipped, which the coverage says.
//   - One set of names that can't be read whole: the theme file that holds it is skipped, a note names the set, and
//     the set is judged nowhere.
//
// Each reason is one sentence for every file, since a run counts the files a rule skipped by reason, and says a rule
// skipped every file only where one reason covers them all.
//
// A program without the library is one the rule isn't about, and it says nothing there.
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
// A component may take more than its list, `variant?: ButtonVariantType | 'Custom'`. `Custom` used in the library is
// reported though the compiler accepts it, and that's a known choice: a value the library takes belongs in the
// component's list, which is what the message asks for. The compiler accepts a name the project adds just as well, so
// letting `Custom` through takes reading the property's declared type, to see that the library wrote it there. This
// rule reads no types, and asking for them would cost every file it judges.
//
// # Only inside the library
//
// A project using its own values is the system working. The boundary is one-directional: the
// library may not reach into the project, and the project may extend the library freely.
var BoundaryNoProjectThemeValue = rule.Rule[rule.NoOptions]{
	Name: "structure/boundary-no-project-theme-value",

	// Every theme file in the program.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	// A file's verdict reads its own bytes, its own path, and what the library's themes say, so that is the whole
	// fingerprint (#kdee854). See themeFingerprint.
	ProgramFingerprint: themeFingerprint,

	// A project's own files, and a program without the library, are declined whole.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil || ruleContext.Program == nil {
			return nil
		}
		fileName := ruleContext.SourceFile.FileName().AsString()
		fromRoot := ruleContext.FilePathFromRoot()
		themes := libraryThemesForProgram(ruleContext.Program)
		switch {
		case !themes.holdsThemeFile:
			if themes.holdsLibrary && isLibrarySource(fromRoot) {
				ruleContext.Skip("no theme file found in the library")
			}
			return nil
		case !themes.holdsNames:
			ruleContext.Skip("Structure's theme files give no names this rule can read")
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

		return rule.Listeners{
			ast.KindJsxAttribute: func(node *ast.Node) {
				attribute := node.AsJsxAttribute()
				name := attribute.Name()
				if name == nil || name.Kind != ast.KindIdentifier {
					return
				}
				suffix, isThemeProperty := themePropertySuffixes[name.Text()]
				if !isThemeProperty {
					return
				}

				// A string literal only. `variant={expression}` cannot be checked without evaluating
				// it, and guessing is how a boundary rule starts reporting on correct code.
				if attribute.Initializer == nil || attribute.Initializer.Kind != ast.KindStringLiteral {
					return
				}
				// Decoded as ESLint's parser decodes it, which is the value the ESLint twin reads.
				value := text.UnescapeStringLiteralText(attribute.Initializer.Text())

				componentName := jsxElementNameOf(node)
				if componentName == "" {
					return
				}
				componentTheme, found := themes.names[componentName]
				if !found {
					if aliased, isAlias := componentAliases[componentName]; isAlias {
						componentTheme, found = themes.names[aliased]
					}
				}
				if !found {
					return
				}

				allowed := componentTheme[suffix]
				if len(allowed) == 0 {
					return
				}
				for _, allowedValue := range allowed {
					if allowedValue == value {
						return
					}
				}
				ruleContext.ReportNode(attribute.Initializer,
					messageForbiddenThemeValue(componentName, name.Text(), value, allowed))
			},
		}
	},
}

// jsxElementNameOf returns the component name of the element an attribute belongs to.
//
// Two element kinds carry attributes, and that is a real difference from the original rather than a
// detail. ESTree has one `JSXOpeningElement` for both forms; typescript-go distinguishes a
// self-closing element from an opening one. A port checking a single kind would silently skip every
// `<Button variant="X" />`, which is the dominant form in this codebase.
//
// A qualified name (`<Foo.Bar />`) returns empty. It is not a bare identifier, so it names no
// component in the theme cache, and the original's `JSXIdentifier` check excludes it the same way.
func jsxElementNameOf(attribute *ast.Node) string {
	attributes := attribute.Parent
	if attributes == nil || attributes.Kind != ast.KindJsxAttributes {
		return ""
	}
	element := attributes.Parent
	if element == nil {
		return ""
	}

	// The two-kind split is `jsx.ElementParts`, which answers nil for anything that is not an
	// element and so subsumes the default arm this used to spell out. What stays local is the walk
	// upward from an attribute, which the shelf does not do and which only this rule wants.
	tagName, _ := jsx.ElementParts(element)
	if tagName == nil || tagName.Kind != ast.KindIdentifier {
		return ""
	}
	return tagName.Text()
}

// libraryThemes is what one program's copy of the library says of its themes.
type libraryThemes struct {
	// holdsLibrary is whether the program holds any file of the library's source, and holdsThemeFile any named as a
	// theme.
	holdsLibrary   bool
	holdsThemeFile bool

	// holdsNames is whether any set of names is judged.
	holdsNames bool

	// names are the allowed values, by component and by suffix. A component whose every set is unread is still here,
	// with no set, so an alias (componentAliases) never judges it by another component's names.
	names map[string]map[string][]string

	// unread are the exports that name a set and can't be read whole, by theme file.
	unread map[string][]string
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

// themeFingerprint is the rule's program fingerprint: whether the program holds the library and a theme file, and the
// names, every component, suffix and value, in the order a message lists them. The first two tell a library whose
// themes give no names from a program with no library, where a file's verdict is a skip in the one and nothing in the
// other. Components and suffixes are sorted, since a map has no order; values keep theirs, since the message names
// them in it.
//
// Nothing else outside a file reaches its verdict, so an edit anywhere but a theme file's exported names leaves this
// alone and the file's findings replay (#kdee854). The sets a theme file can't be read for are left out: that file's
// own bytes say them, and every other file reads only that the set is gone from the names. The rule takes no options,
// so none reach it.
func themeFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	themes := libraryThemesForProgram(program)
	hash := sha256.New()
	fmt.Fprintf(hash, "%t %t\n", themes.holdsLibrary, themes.holdsThemeFile)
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
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// libraryThemesFromProgram reads every set of names the program's theme files export.
//
// Call `libraryThemesForProgram` rather than this: an uncached call rescans every source file in the
// program and this rule runs on 1,862 of them.
func libraryThemesFromProgram(program rule.Program) *libraryThemes {
	themes := &libraryThemes{names: map[string]map[string][]string{}, unread: map[string][]string{}}
	var unreadSets []themeSet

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
		if !isThemeFileName(fromRoot) {
			continue
		}
		themes.holdsThemeFile = true
		for _, set := range themeSetsOf(sourceFile) {
			if themes.names[set.component] == nil {
				themes.names[set.component] = map[string][]string{}
			}
			if len(set.names) == 0 {
				unreadSets = append(unreadSets, set)
				themes.unread[fileName] = append(themes.unread[fileName], set.declaredAs)
				continue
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
	return themes
}

// isLibrarySource reports a file of the library's source by fromRoot, its path from the project root, so a checkout
// under a folder named like the library's makes none of the project's files the library's (#cqzwpnc).
func isLibrarySource(fromRoot string) bool {
	return strings.Contains(strings.ReplaceAll(fromRoot, `\`, "/"), "/libraries/structure/source/")
}

// isThemeFileName reproduces the original's `^[A-Z]\w*Theme\.ts$` on the base name, scoped to the
// library's source (isLibrarySource).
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
	if !strings.HasSuffix(source_name.TreatedAs(baseName), "Theme.ts") {
		return false
	}
	if baseName == "" || baseName[0] < 'A' || baseName[0] > 'Z' {
		return false
	}
	// `\w*` between the capital and `Theme`: letters, digits, underscore.
	for index := 1; index < len(source_name.TreatedAs(baseName))-len("Theme.ts"); index++ {
		character := baseName[index]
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
