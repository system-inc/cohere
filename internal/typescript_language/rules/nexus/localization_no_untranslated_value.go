package nexus

import (
	"crypto/sha256"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/property"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/policy"
)

// minimumLengthToFlagAsUntranslated is how long a string must be before matching English is taken
// as evidence it was never translated.
//
// Short strings are genuinely the same in many languages. "OK", "Email", and a bare "%" are correct
// translations of themselves, and flagging them teaches translators that the rule cries wolf, which
// costs more than the handful of real findings it would add.
const minimumLengthToFlagAsUntranslated = 4

// untranslatedValuePreviewLength is how much of a value a finding quotes before eliding.
const untranslatedValuePreviewLength = 40

// localizationNoUntranslatedValueMissingTranslationText is the rule's `missingTranslation` message,
// whose wording lives in `policy/messages/typescript/localization-no-untranslated-value.json`.
var localizationNoUntranslatedValueMissingTranslationText = policy.MessageOf(
	"nexus/localization-no-untranslated-value",
	"missingTranslation",
)

func messageMissingTranslation(key string, locale string) rule.Message {
	return rule.Message{
		Id: "missingTranslation",
		Description: localizationNoUntranslatedValueMissingTranslationText.Render(map[string]string{
			"key":    key,
			"locale": locale,
		}),
	}
}

// localizationNoUntranslatedValueAmbiguousEnglishSiblingText is the rule's `ambiguousEnglishSibling`
// message, whose wording lives in `policy/messages/typescript/localization-no-untranslated-value.json`.
var localizationNoUntranslatedValueAmbiguousEnglishSiblingText = policy.MessageOf(
	"nexus/localization-no-untranslated-value",
	"ambiguousEnglishSibling",
)

func messageAmbiguousEnglishSibling(first string, second string) rule.Message {
	return rule.Message{
		Id: "ambiguousEnglishSibling",
		Description: localizationNoUntranslatedValueAmbiguousEnglishSiblingText.Render(map[string]string{
			"first":  first,
			"second": second,
		}),
	}
}

// localizationNoUntranslatedValueMissingEnglishSiblingText is the rule's `missingEnglishSibling`
// message, whose wording lives in `policy/messages/typescript/localization-no-untranslated-value.json`.
var localizationNoUntranslatedValueMissingEnglishSiblingText = policy.MessageOf(
	"nexus/localization-no-untranslated-value",
	"missingEnglishSibling",
)

func messageMissingEnglishSibling(expected string, alternative string) rule.Message {
	return rule.Message{
		Id: "missingEnglishSibling",
		Description: localizationNoUntranslatedValueMissingEnglishSiblingText.Render(map[string]string{
			"expected":    expected,
			"alternative": alternative,
		}),
	}
}

// localizationNoUntranslatedValueIdenticalToSourceText is the rule's `identicalToSource` message,
// whose wording lives in `policy/messages/typescript/localization-no-untranslated-value.json`.
var localizationNoUntranslatedValueIdenticalToSourceText = policy.MessageOf(
	"nexus/localization-no-untranslated-value",
	"identicalToSource",
)

func messageIdenticalToSource(key string, locale string, value string) rule.Message {
	preview := value
	if len(preview) > untranslatedValuePreviewLength {
		preview = text.Shorten(preview, untranslatedValuePreviewLength) + "..."
	}
	return rule.Message{
		Id: "identicalToSource",
		Description: localizationNoUntranslatedValueIdenticalToSourceText.Render(map[string]string{
			"key":     key,
			"preview": preview,
			"locale":  locale,
		}),
	}
}

// localizationNoUntranslatedValueStaleSameAsEnglishText is the rule's `staleSameAsEnglish` message,
// whose wording lives in `policy/messages/typescript/localization-no-untranslated-value.json`.
var localizationNoUntranslatedValueStaleSameAsEnglishText = policy.MessageOf(
	"nexus/localization-no-untranslated-value",
	"staleSameAsEnglish",
)

func messageStaleSameAsEnglish(key string, locale string, englishValue string) rule.Message {
	preview := englishValue
	if len(preview) > untranslatedValuePreviewLength {
		preview = text.Shorten(preview, untranslatedValuePreviewLength) + "..."
	}
	return rule.Message{
		Id: "staleSameAsEnglish",
		Description: localizationNoUntranslatedValueStaleSameAsEnglishText.Render(map[string]string{
			"key":     key,
			"preview": preview,
			"locale":  locale,
		}),
	}
}

// sameAsEnglishName is the name Structure's and Nexus's localization export their marker under: an identity
// function a translator wraps a value in to say the locale's word is English's,
// `minimum: sameAsEnglish('Minimum')`.
const sameAsEnglishName = "sameAsEnglish"

// structureLocalizationFolder is the folder of Structure's source that holds its localization. An import of
// sameAsEnglish is the marker when it resolves to a file in this folder or nexusLocalizationFolder, so a
// function of the same name written anywhere else is a call like any other.
const structureLocalizationFolder = "/libraries/structure/source/localization/"

// nexusLocalizationFolder is the folder of Nexus's source that holds its localization, wherever a repository
// keeps Nexus. Every vendored copy sits in a folder named nexus, `libraries/nexus/` in Structure and
// `libraries/base/libraries/nexus/` in a repository that vendors Base, and Nexus's own checkout is a folder
// named nexus too, so the folder's name followed by `source/localization/` is what identifies it. The leading
// slash keeps the name whole, so a library whose name only ends in nexus is not read as Nexus.
//
// The folder is read from the project root, so a project rooted at Nexus's own checkout, whose folder sits
// above the root, misses it, as does a Nexus checkout under a folder of another name. The marker is a call
// like any other there. What it wraps is never compared, so a right one is quiet as it should be, and one
// left on after English changed is quiet too.
const nexusLocalizationFolder = "/nexus/source/localization/"

// isSameAsEnglishFolder is whether a resolved file sits in a folder whose sameAsEnglish is the marker:
// Structure's localization or Nexus's, read from the project root, so a checkout under a folder named like
// either marks no file of the project's own (#cqzwpnc).
func isSameAsEnglishFolder(projectRoot string, resolvedFileName string) bool {
	fromRoot := rule.PathFromRoot(projectRoot, resolvedFileName)
	return strings.Contains(fromRoot, structureLocalizationFolder) ||
		strings.Contains(fromRoot, nexusLocalizationFolder)
}

// LocalizationNoUntranslatedValue requires a locale file to hold real translations rather than empty
// strings or copied English.
//
//	valid:   export default { Greeting: 'Hola' }                       beside an en.ts saying 'Hello'
//	valid:   export default { Minimum: sameAsEnglish('Minimum') }      the word is the same in this locale
//	invalid: export default { Greeting: '' }                           English has content
//	invalid: export default { Greeting: 'Hello' }                      identical to English
//	invalid: export default { Minimum: sameAsEnglish('Minimum') }      beside an en.ts now saying 'Least'
//
// A value identical to English is often right: Minimum in French, Parameter in German, Database in
// Indonesian. `sameAsEnglish` says so at the value, and the rule accepts a copied value only inside that
// call, the call imported by name from Structure's or Nexus's localization folder. The marker's argument
// has to be English's value at the same key as a string literal, so when English changes the marker
// reports instead of hiding the translation the key now needs. A marker on a key English does not have
// is left alone, as every value on such a key is.
//
// Values are read through `as`, `satisfies` and parentheses on both sides, since those are type-only and
// leave the string underneath unchanged. Reading only a bare literal let `'Hello' as string` pass on
// either side without a word.
//
// Both defects are invisible in the ordinary places a team would look. An empty value renders a
// blank rather than raising, and a copied English string is indistinguishable from a finished
// translation to every tool that counts keys, so a locale can report full coverage while showing a
// reader English. That is the whole reason this is a lint rule and not a spreadsheet review.
//
// The comparison is against the sibling en.ts, read from the program rather than from disk. The
// TypeScript original reads the file with `fs.readFileSync`, parses it with a second parser
// instance, and memoizes the result in a module-level cache keyed by directory. Every part of that
// is machinery we do not need: en.ts is a .ts file in the same directory, so it is already in the
// program and already parsed. Asking the program for it costs a map lookup, it cannot go stale
// against the file being linted, and it does not hold parsed ASTs alive for the process lifetime.
//
// An Adamic translation set's English is en.a, and a set moving to Adamic file by file can hold either,
// so the sibling is looked up with the file's own extension first, then the other; both present is
// reported, since which is English would be a guess (#kwt1htp).
//
// A file with neither English sibling in the program gets one finding at its start, naming the
// siblings it looked for, and no per-key comparison. Declining it silently made a set whose en.ts
// was missing or misnamed read as clean, which is the one result this rule exists to rule out
// (#techtr1); reporting every key instead would be a wall of findings that says nothing about the
// translations, since the comparison basis is what is missing.
//
// No fix. The repair is a translation, which a rule cannot write.
var LocalizationNoUntranslatedValue = rule.Rule[rule.NoOptions]{
	Name: "nexus/localization-no-untranslated-value",

	// The English translation table, en.ts, which this file does not import, and the current directory the
	// fingerprint names those tables against. Where this file's own imports resolve, to find sameAsEnglish
	// in Structure's or Nexus's localization folder, is covered by the findings key, so the fingerprint is
	// unchanged.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	TypeReach:    rule.TypeReachShapes,
	// A file's verdict reads its own bytes and path and its directory's English tables, so every English
	// table in the program is the fingerprint (#31ffaaa). See localizationNoUntranslatedValueFingerprint.
	ProgramFingerprint: localizationNoUntranslatedValueFingerprint,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		localeCode, translationsDirectory, isTranslationFile := translationFileInformation(ruleContext.SourceFile,
			ruleContext.FilePathFromRoot())
		if !isTranslationFile {
			// Deciding on the path alone, before any node is visited, is what keeps this rule free
			// on the overwhelming majority of files that are not locale data.
			return nil
		}

		if ruleContext.Program == nil {
			return nil
		}
		englishSourceFile, both := englishSibling(
			ruleContext.Program,
			translationsDirectory,
			ruleContext.SourceFile.FileName().AsString(),
		)
		fileStart := ruleContext.SourceFile.AsNode().Loc.WithEnd(ruleContext.SourceFile.AsNode().Loc.Pos())
		if both != nil {
			ruleContext.ReportRange(fileStart, messageAmbiguousEnglishSibling(both[0], both[1]))
			return nil
		}
		if englishSourceFile == nil {
			lookedFor := englishSiblingBaseNames(ruleContext.SourceFile.FileName().AsString())
			ruleContext.ReportRange(fileStart, messageMissingEnglishSibling(lookedFor[0], lookedFor[1]))
			return nil
		}
		englishValues := map[string]string{}
		if englishObject := exportedObjectLiteral(englishSourceFile); englishObject != nil {
			collectStringValues(englishObject, "", englishValues)
		}
		if len(englishValues) == 0 {
			return nil
		}
		comparison := localeComparison{
			ruleContext:        ruleContext,
			englishValues:      englishValues,
			localeCode:         localeCode,
			sameAsEnglishNames: sameAsEnglishNames(ruleContext),
		}

		return rule.Listeners{
			ast.KindExportAssignment: func(node *ast.Node) {
				assignment := node.AsExportAssignment()
				// `export = thing` is a different statement wearing the same node kind, and it is
				// not the shape a translation file uses.
				if assignment == nil || assignment.IsExportEquals || assignment.Expression == nil {
					return
				}

				objectLiteral := resolveObjectLiteral(assignment.Expression, ruleContext.SourceFile)
				if objectLiteral == nil {
					return
				}

				reportUntranslated(comparison, objectLiteral, "")
			},
		}
	},
}

// localeComparison is one locale file's comparison against its English table.
type localeComparison struct {
	ruleContext   rule.Context
	englishValues map[string]string
	localeCode    string
	// sameAsEnglishNames are the local names this file binds Structure's or Nexus's sameAsEnglish to, from
	// sameAsEnglishNames.
	sameAsEnglishNames map[string]bool
}

// reportUntranslated walks a locale object against the English values, reporting as it goes.
//
// Nested objects recurse with a dotted prefix, so a key path in a finding reads the same way it is
// written in the file.
func reportUntranslated(comparison localeComparison, objectLiteral *ast.Node, prefix string) {
	forEachStringProperty(objectLiteral, prefix, func(key string, value string, valueNode *ast.Node) {
		englishValue, hasEnglishValue := comparison.englishValues[key]
		// A key English does not have is not this rule's business. It may be locale-specific, or it
		// may be stale, and either way the comparison this rule performs has no basis.
		if !hasEnglishValue {
			return
		}

		if text.TrimWhitespace(value) == "" && text.TrimWhitespace(englishValue) != "" {
			comparison.ruleContext.ReportNode(valueNode, messageMissingTranslation(key, comparison.localeCode))
			return
		}

		if value == englishValue && len(englishValue) >= minimumLengthToFlagAsUntranslated {
			comparison.ruleContext.ReportNode(
				valueNode,
				messageIdenticalToSource(key, comparison.localeCode, englishValue),
			)
		}
	}, func(key string, nested *ast.Node) {
		reportUntranslated(comparison, nested, key)
	}, func(key string, call *ast.Node) {
		reportStaleSameAsEnglish(comparison, key, call)
	})
}

// reportStaleSameAsEnglish reads a call written as a locale value. A sameAsEnglish call is the marker, and it
// reports unless its one argument is English's value at the key as a string literal: a marker that no
// longer matches English would otherwise hide the translation the key now needs, and an argument the rule
// cannot read is a marker it cannot check. Any other call holds no string to compare and is left alone.
func reportStaleSameAsEnglish(comparison localeComparison, key string, call *ast.Node) {
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	if !ast.IsIdentifier(callee) || !comparison.sameAsEnglishNames[callee.Text()] {
		return
	}
	englishValue, hasEnglishValue := comparison.englishValues[key]
	if !hasEnglishValue {
		return
	}
	arguments := call.AsCallExpression().Arguments
	if arguments != nil && len(arguments.Nodes) == 1 {
		argument := unwrapTypeAssertions(arguments.Nodes[0])
		if argument != nil && ast.IsStringLiteralLike(argument) && argument.Text() == englishValue {
			return
		}
	}
	comparison.ruleContext.ReportNode(call, messageStaleSameAsEnglish(key, comparison.localeCode, englishValue))
}

// sameAsEnglishNames are the local names a file binds Structure's or Nexus's sameAsEnglish to: each named
// import of that name, aliased or not, whose module resolves to a file in either localization folder.
//
// The name and the import are enough, with no checker. The values this rule reads sit in an object
// literal at the top of the file, where nothing can shadow an import, so a call through that name is the
// imported function. A namespace import, `Localization.sameAsEnglish(...)`, is not read, and neither is a
// re-export from outside the folder: each is a call like any other, so its value is not compared.
func sameAsEnglishNames(ruleContext rule.Context) map[string]bool {
	names := map[string]bool{}
	for _, declaration := range imports.Declarations(ruleContext.SourceFile) {
		var localNames []string
		for _, element := range imports.BindingsOf(declaration).Named {
			if localName := element.Name(); localName != nil && imports.ImportedNameOf(element) == sameAsEnglishName {
				localNames = append(localNames, localName.Text())
			}
		}
		if len(localNames) == 0 {
			continue
		}
		specifier := declaration.AsImportDeclaration().ModuleSpecifier
		if specifier == nil || !ast.IsStringLiteralLike(specifier) {
			continue
		}
		resolved := ruleContext.Program.ResolveModule(ruleContext.SourceFile, specifier)
		if !isSameAsEnglishFolder(ruleContext.ProjectRoot(), resolved.ResolvedFileName) {
			continue
		}
		for _, localName := range localNames {
			names[localName] = true
		}
	}
	return names
}

// collectStringValues flattens an object literal into dotted key paths, which is how the English
// side is read.
//
// Mutates: into the walk records every key path it finds, so one map gathers a whole nested object
func collectStringValues(objectLiteral *ast.Node, prefix string, into map[string]string) {
	forEachStringProperty(objectLiteral, prefix, func(key string, value string, valueNode *ast.Node) {
		into[key] = value
	}, func(key string, nested *ast.Node) {
		collectStringValues(nested, key, into)
	}, nil)
}

// forEachStringProperty visits one object literal, handing string properties to onString, nested
// object properties to onObject and call properties to onCall when it is given, each with the dotted key
// path already built. A value is read through `as`, `satisfies` and parentheses, which are type-only.
//
// One traversal serves both sides of the comparison. Writing the walk twice is how the English
// reader and the locale reader drift into disagreeing about what counts as a key, which would show
// up as findings on keys that do exist. English passes no onCall: it is the basis of the comparison,
// and a call there has no value to read.
func forEachStringProperty(
	objectLiteral *ast.Node,
	prefix string,
	onString func(key string, value string, valueNode *ast.Node),
	onObject func(key string, nested *ast.Node),
	onCall func(key string, call *ast.Node),
) {
	literal := objectLiteral.AsObjectLiteralExpression()
	if literal == nil || literal.Properties == nil {
		return
	}

	for _, property := range literal.Properties.Nodes {
		// Shorthand properties, spreads, methods, and getters carry no literal string to compare.
		// The original filters to `Property` for the same reason.
		if property.Kind != ast.KindPropertyAssignment {
			continue
		}
		assignment := property.AsPropertyAssignment()
		if assignment == nil || assignment.Initializer == nil {
			continue
		}

		keyName, hasKeyName := propertyKeyName(assignment.Name())
		if !hasKeyName {
			continue
		}
		fullKey := keyName
		if prefix != "" {
			fullKey = prefix + "." + keyName
		}

		initializer := unwrapTypeAssertions(assignment.Initializer)
		if initializer == nil {
			continue
		}
		switch {
		case ast.IsStringLiteralLike(initializer):
			onString(fullKey, initializer.Text(), initializer)
		case initializer.Kind == ast.KindObjectLiteralExpression:
			onObject(fullKey, initializer)
		case initializer.Kind == ast.KindCallExpression && onCall != nil:
			onCall(fullKey, initializer)
		}
	}
}

// propertyKeyName reads the key of a property, whether it was written bare or quoted.
//
// A computed key is skipped, which is why `property.Computed` is absent from the accept set: its
// value is not known from the syntax, so there is no key path to compare against English. The
// remaining four kinds are exactly what this rule read before adoption.
func propertyKeyName(keyNode *ast.Node) (string, bool) {
	return property.Name(keyNode, property.Named|property.Quoted|property.Templated|property.Numeric)
}

// exportedObjectLiteral finds the object a file default-exports, or nil.
func exportedObjectLiteral(sourceFile *ast.SourceFile) *ast.Node {
	if sourceFile == nil {
		return nil
	}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindExportAssignment {
			continue
		}
		assignment := statement.AsExportAssignment()
		if assignment == nil || assignment.IsExportEquals || assignment.Expression == nil {
			continue
		}
		if objectLiteral := resolveObjectLiteral(assignment.Expression, sourceFile); objectLiteral != nil {
			return objectLiteral
		}
	}
	return nil
}

// resolveObjectLiteral unwraps an exported expression down to the object literal underneath.
//
// Four shapes reach here, and all four appear in real translation files:
//
//	export default { ... }
//	export default { ... } satisfies TranslationsType
//	export default { ... } as TranslationsType
//	const Spanish = { ... } as const; export default Spanish
//
// The last one exists because some locale files need their literal-string types preserved through an
// intermediate binding, so a slot validator can compare placeholders against the contract, before
// the widening assertion at export. Following the identifier is what keeps those files linted
// rather than silently skipped, and a file this rule silently skips is a file whose translations
// nobody is checking.
func resolveObjectLiteral(expression *ast.Node, sourceFile *ast.SourceFile) *ast.Node {
	current := unwrapTypeAssertions(expression)
	if current == nil {
		return nil
	}
	if current.Kind == ast.KindObjectLiteralExpression {
		return current
	}

	if ast.IsIdentifier(current) && sourceFile != nil {
		return topLevelObjectLiteralBinding(current.Text(), sourceFile)
	}
	return nil
}

// topLevelObjectLiteralBinding finds `const name = { ... }` among a file's top-level statements.
//
// Only the top level is searched, matching the original. A binding declared inside a block is not
// something an export at the top level could have referred to.
func topLevelObjectLiteralBinding(name string, sourceFile *ast.SourceFile) *ast.Node {
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindVariableStatement {
			continue
		}
		variableStatement := statement.AsVariableStatement()
		if variableStatement == nil || variableStatement.DeclarationList == nil {
			continue
		}
		declarationList := variableStatement.DeclarationList.AsVariableDeclarationList()
		if declarationList == nil || declarationList.Declarations == nil {
			continue
		}
		for _, declaration := range declarationList.Declarations.Nodes {
			variableDeclaration := declaration.AsVariableDeclaration()
			if variableDeclaration == nil || variableDeclaration.Initializer == nil {
				continue
			}
			declarationName := variableDeclaration.Name()
			if declarationName == nil || !ast.IsIdentifier(declarationName) || declarationName.Text() != name {
				continue
			}
			initializer := unwrapTypeAssertions(variableDeclaration.Initializer)
			if initializer != nil && initializer.Kind == ast.KindObjectLiteralExpression {
				return initializer
			}
		}
	}
	return nil
}

// unwrapTypeAssertions strips `as T` and `satisfies T` wrappers, which are type-only and leave the
// value underneath unchanged.
//
// Repeatedly, because `{ ... } as const satisfies TranslationsType` wears both.
func unwrapTypeAssertions(expression *ast.Node) *ast.Node {
	current := expression
	for current != nil {
		switch current.Kind {
		case ast.KindAsExpression:
			asExpression := current.AsAsExpression()
			if asExpression == nil {
				return current
			}
			current = asExpression.Expression
		case ast.KindSatisfiesExpression:
			satisfiesExpression := current.AsSatisfiesExpression()
			if satisfiesExpression == nil {
				return current
			}
			current = satisfiesExpression.Expression
		case ast.KindParenthesizedExpression:
			parenthesized := current.AsParenthesizedExpression()
			if parenthesized == nil {
				return current
			}
			current = parenthesized.Expression
		default:
			return current
		}
	}
	return nil
}

// localeCodeStem is a translation file's name without its extension: a two- or three-letter language
// code, then any region or script subtags (`zh-TW`, `pt-BR`, `zh_Hant`).
//
// Recognizing locale data by its own name, rather than by excluding names that are not, is what keeps a
// helper that happens to sit in a translations directory out of the rule (#xt9hkse). The exclusion list
// this replaced named index.ts, locales.ts and the *Translations, *TranslationsType and *Interface type
// files, and a file it did not name was read as a locale: a type brand kept in a translations directory
// drew missingEnglishSibling once a missing sibling reported. None of the old exclusions can match this
// pattern. Measured against the locales of four projects, it keeps every one.
var localeCodeStem = regexp.MustCompile(`^[a-z]{2,3}(?:[-_][A-Za-z0-9]+)*$`)

// translationFileInformation decides whether a file is locale data this rule should read, returning
// its locale code and the directory its en.ts sits in.
//
// A locale file is one whose stem is a locale code, other than en: en.ts is the basis of the
// comparison, so every value in it is identical to English by definition and the rule would report
// the entire file.
//
// The directory match is on a whole path segment. Matching a bare substring would pull in a
// directory named "translations-archive" and, worse, would silently start linting whatever a future
// directory named that way holds.
//
// The translations folder is read from fromRoot, the file's path from the project root, so a checkout under a folder
// named translations makes none of the project's files locale data (#cqzwpnc). The directory it answers is the
// absolute one, where the English table beside the file is looked up.
func translationFileInformation(sourceFile *ast.SourceFile, fromRoot string) (string, string, bool) {
	fileName := imports.NormalizedFileName(sourceFile)
	lastSlash := strings.LastIndex(fileName, "/")
	if lastSlash < 0 {
		return "", "", false
	}
	directory := fileName[:lastSlash]
	baseName := fileName[lastSlash+1:]

	// An Adamic `.a` translation file is read as the `.ts` it is (#kwt1htp).
	if !strings.HasSuffix(source_name.TreatedAs(baseName), ".ts") {
		return "", "", false
	}
	localeCode := strings.TrimSuffix(source_name.TreatedAs(baseName), ".ts")
	if localeCode == "en" || !localeCodeStem.MatchString(localeCode) {
		return "", "", false
	}

	if !isTranslationsDirectory(tspath.GetDirectoryPath(fromRoot)) {
		return "", "", false
	}

	return localeCode, directory, true
}

// isTranslationsDirectory is whether a directory holds a translation set: one with a `translations` or
// `_translations` path segment. The rule and its fingerprint both ask it, so the English tables the
// fingerprint hashes are exactly the ones a locale file can read.
//
// A whole path segment rather than a bare substring. Matching the substring would pull in a directory
// named "translations-archive" and, worse, would silently start linting whatever a future directory named
// that way holds.
func isTranslationsDirectory(directory string) bool {
	return imports.HasPathSegment(directory, "_translations") || imports.HasPathSegment(directory, "translations")
}

// localizationNoUntranslatedValueFingerprints holds the fingerprint for one program. The walk asks for it
// on every worker that serves a selection, and the answer scans every file the program holds, so it is
// made once per program.
var localizationNoUntranslatedValueFingerprints struct {
	sync.Mutex
	program     rule.ProgramIdentity
	fingerprint [sha256.Size]byte
	made        bool
}

// localizationNoUntranslatedValueFingerprint is the rule's program fingerprint (#31ffaaa): every English
// table in the program, en.ts and en.a in a translations directory, each named relative to the current
// directory and hashed by its shape, sorted by name.
//
// A locale file's verdict reads, beyond its own bytes and path, which English tables sit in its directory
// and what they hold. Both present report ambiguousEnglishSibling with their names, neither present
// reports missingEnglishSibling, and one is read for its values. One value has to serve every file, and
// each file reads its own directory's tables, so every table any locale file could read is in it.
// Presence is in it as much as content: adding, deleting or renaming either name moves it. The text
// of a table with no shape stands in for it. The rule reads a table's nodes alone, so a comment there leaves it.
// A table's name is matched as the program matches a file's: on a disk that ignores case, englishSibling's
// lookup of en.ts finds an En.ts, and an en.ts in a folder spelled another way, so those are tables here too.
// Nothing else outside the file reaches a verdict: recognizing locale data reads only the file's own name.
// The rule takes no options, so none reach it.
func localizationNoUntranslatedValueFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	cache := &localizationNoUntranslatedValueFingerprints
	cache.Lock()
	defer cache.Unlock()
	if cache.made && cache.program == program.Identity() {
		return cache.fingerprint
	}

	type englishTable struct {
		name string
		held [sha256.Size]byte
	}
	var tables []englishTable
	projectRoot := rule.ProjectRoot(program)
	caseSensitive := program.UseCaseSensitiveFileNames()
	for _, sourceFile := range program.SourceFiles() {
		fileName := imports.NormalizedFileName(sourceFile)
		looked := rule.PathFromRoot(projectRoot, fileName)
		if !caseSensitive {
			looked = strings.ToLower(looked)
		}
		baseName := tspath.GetBaseFileName(looked)
		if baseName != "en.ts" && baseName != "en"+source_name.AdamicExtension {
			continue
		}
		if !isTranslationsDirectory(tspath.GetDirectoryPath(looked)) {
			continue
		}
		held, isShaped := program.FileShape(sourceFile)
		if !isShaped {
			held = sourceFile.Text()
		}
		tables = append(
			tables,
			englishTable{name: rule.FingerprintPath(program, fileName), held: sha256.Sum256([]byte(held))},
		)
	}
	slices.SortFunc(
		tables,
		func(first englishTable, second englishTable) int { return strings.Compare(first.name, second.name) },
	)

	hash := sha256.New()
	for _, table := range tables {
		hash.Write([]byte(table.name))
		hash.Write([]byte{0})
		hash.Write(table.held[:])
	}
	copy(cache.fingerprint[:], hash.Sum(nil))
	cache.program, cache.made = program.Identity(), true
	return cache.fingerprint
}

// englishSibling finds a translation file's English table: en with the file's own extension first,
// then the other one, since a set moving to Adamic file by file holds `.ts` and `.a` side by side
// (#kwt1htp). When both en.ts and en.a are in the program, which is English is a guess, so both names
// come back for the rule to report and the file is not compared at all. Neither found returns nil.
func englishSibling(program rule.Program, directory string, fileName string) (*ast.SourceFile, []string) {
	var found *ast.SourceFile
	var names []string
	for _, baseName := range englishSiblingBaseNames(fileName) {
		name := directory + "/" + baseName
		if sourceFile := program.GetSourceFile(name); sourceFile != nil {
			if found == nil {
				found = sourceFile
			}
			names = append(names, name)
		}
	}
	if len(names) > 1 {
		return nil, names
	}
	return found, nil
}

// englishSiblingBaseNames is the English table's base names in the order they are looked up: the
// linted file's own extension first, then the other (#kwt1htp).
func englishSiblingBaseNames(fileName string) []string {
	if source_name.IsAdamic(fileName) {
		return []string{"en" + source_name.AdamicExtension, "en.ts"}
	}
	return []string{"en.ts", "en" + source_name.AdamicExtension}
}
