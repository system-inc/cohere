package nexus

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/language"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequirePascalCaseFileNameText are the rule's five messages, whose wording lives in
// `policy/messages/consistency-require-pascal-case-file-name.json`: one naming the PascalCase spelling, one for a
// name with no letter to capitalize first, where no spelling can be offered, one for a stem whose last word is
// `Implementation`, and two for a PascalCase stem whose role segments are not, with and without a spelling.
var consistencyRequirePascalCaseFileNameText = struct {
	spelled          policy.MessageHandle
	unspelled        policy.MessageHandle
	implementation   policy.MessageHandle
	segment          policy.MessageHandle
	segmentUnspelled policy.MessageHandle
}{
	spelled:        policy.MessageOf("nexus/consistency-require-pascal-case-file-name", "fileNotPascalCase"),
	unspelled:      policy.MessageOf("nexus/consistency-require-pascal-case-file-name", "fileNotPascalCaseUnspelled"),
	implementation: policy.MessageOf("nexus/consistency-require-pascal-case-file-name", "implementationFileName"),
	segment:        policy.MessageOf("nexus/consistency-require-pascal-case-file-name", "roleSegmentNotPascalCase"),
	segmentUnspelled: policy.MessageOf(
		"nexus/consistency-require-pascal-case-file-name",
		"roleSegmentNotPascalCaseUnspelled",
	),
}

// pascalCaseFileExtensions are the TypeScript extensions whose files the rule judges, Adamic's `.a` among them, since
// an Adamic file is the TypeScript it is read as. A JavaScript file is often a tool's, written in the tool's own
// convention, and the house writes its source in TypeScript.
var pascalCaseFileExtensions = []string{".ts", ".tsx", ".mts", ".cts", source_name.AdamicExtension}

// toolConfigurationMarker is the dotted part a tool's configuration file carries just before its extension:
// `next.config.ts`, `open-next.config.ts`, `vitest.node.config.ts`.
const toolConfigurationMarker = "config"

// reactHookPrefix opens a React hook's name, `useWindowSize`, which is how React's own lint rules tell a hook.
const reactHookPrefix = "use"

// migrationTimestamp opens a timestamped migration's name, `2026-05-24-22-42-56-`, the year, month, day, hour, minute
// and second it was written, so the runner that applies migrations in name order applies them in the order written.
var migrationTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}-[0-9]{2}-[0-9]{2}-[0-9]{2}-`)

// ConsistencyRequirePascalCaseFileName reports a TypeScript file whose stem, its name up to the first dot, is not
// PascalCase: a capital first, then letters and digits only (#c3rekvk). `astArena.ts` asks for `AstArena.ts`, and
// `my-file.ts` for `MyFile.ts`. A file is named for what it holds, so its name reads as the thing it holds, and one
// casing means nobody guesses between `astArena.ts`, `ast-arena.ts` and `AstArena.ts`.
//
// Every dotted part between the stem and the extension, a role segment, is PascalCase too, spelled as its kind
// (#jgqqgmw, Kirk's ask): `Board.node.test.ts` asks for `Board.Node.Test.ts`, `Dialog.web-browser.test.tsx` for
// `Dialog.WebBrowser.Test.tsx`, and `ApiWorkerSchema.generated.ts` for `ApiWorkerSchema.Generated.ts`, so the name and
// the code say one idea one way. The extension is the compiler's grammar and is not a segment, and neither is a
// declaration file's `d`, which tsc reads only in lowercase (`Environment.d.ts`). A stem that is not PascalCase is
// told the whole name's spelling, its segments spelled too, so one finding names the file once. A generated file's
// stem and words are its generator's and are not judged, but its role segments are, `Generated` among them.
//
// The files judged are the ones nexus/consistency-no-utils-file-name and nexus/consistency-no-abbreviated-file-name
// judge (typeScriptFileNameWords): under the project root and under no folder whose files are someone else's, with a
// generated file judged for its role segments alone, as above. Beside those, a name a framework or a tool chooses is
// left alone, each told by structure, never by a list of paths, and each one the folder and file casing census of
// 2026-12-06 found in the house's trees (#c3rekvk):
//
//   - A Next.js special file, which Next reads by its name: a route or convention file, `page.tsx`, `route.ts`,
//     `layout.tsx`, `not-found.tsx`, `error.tsx` or `global-error.tsx` (next_js.IsConventionFile), and a project
//     entry, `middleware.ts` or `instrumentation.ts`, at the project root or in its `src` folder
//     (next_js.IsProjectEntryFile). The census found 740.
//   - A declaration file Next.js writes, `next-env.d.ts` (next_js.IsWrittenByNext), which the next build rewrites
//     under that name. The census found 5.
//   - A tool's configuration file, whose last dotted part before the extension is `config`: the tool finds
//     `next.config.ts` by its name, and the name before the marker is the tool's own (`open-next`, `vitest.node`).
//     The census found 16.
//   - A locale's translation table in a translations folder, `en.ts`, `ckb.ts` or `zh-TW.ts`, named for the
//     locale's BCP 47 tag, the name nexus/localization-no-untranslated-value finds a set's English by
//     (isLocaleTable). The tag is validated as one, so `api.ts` or `fs.ts` there is still the project's own
//     name. The census found 938.
//
// Three more are taste rather than a tool's requirement, each held for Kirk's confirmation when the rule turns on
// (#c3rekvk), and each its own predicate so it comes out alone:
//
//   - A React hook's file, a stem of `use` and a PascalCase rest, when the file exports a function of exactly that
//     name (exportsFunctionNamed), so the file is named for the hook it holds. The census found 507.
//   - A timestamped migration, a stem of migrationTimestamp and a PascalCase rest, which its runner orders by name.
//     The census found 73.
//   - A stem opening on a brand policy/Brands.json lists, spelled as listed, with a PascalCase rest or none
//     (opensOnListedBrand): `iMessageWherePlace.ts` keeps the brand as its owner spells it. The census found 12.
//
// An `index` file is the project's own name and judged: the census found no tool requiring one.
//
// A stem whose last word is `Implementation`, after some other word, is reported too, whatever its casing, naming the
// stem without it (#ftpcgxt): an interface carries the `Interface` suffix so that the class implementing it takes the
// plain name, and nexus/consistency-require-type-suffix tells the class so, while no rule ties a class's file to its
// name. Only the last word, so `ImplementationNotes.ts` passes. It is judged apart from the casing, so a stem that is
// neither PascalCase nor free of the word reports both, and a name a framework or a tool chooses is judged by neither.
// `Impl` is an abbreviation, which nexus/consistency-no-abbreviated-file-name refuses.
//
// The rule decides on the path before any node is visited and declines most files there. Only a hook-shaped stem
// listens, to read the file's exports. Each finding sits at the file's start, once.
var ConsistencyRequirePascalCaseFileName = rule.Rule[ProjectRootOptions]{
	Name:       "nexus/consistency-require-pascal-case-file-name",
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,
	Run: func(
		ruleContext rule.Context,
		options rule.Given[ProjectRootOptions],
	) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}
		settings, configured := options.Read()
		if !configured {
			// No root was handed in, so a folder of someone else's inside the project cannot be told from the
			// checkout's own folders, as nexus/consistency-no-utils-file-name declines then too.
			return nil
		}
		filePath := ruleContext.SourceFile.FileName().AsString()
		fileName, generated, judged := pascalCaseFileNameJudged(settings.ProjectRoot, filePath)
		if !judged {
			// Declining costs one walk of the path. Listening would cost a walk of the whole file to learn the
			// same thing.
			return nil
		}
		stem, _, _ := strings.Cut(fileName, ".")
		rest, segmentsSpelled, unspelledSegment := spelledRoleSegments(fileName)
		segment := roleSegmentMessage(fileName, stem, rest, segmentsSpelled, unspelledSegment)
		if generated {
			// A generated file's stem and words are its generator's, so only its role segments are judged.
			if segment == nil {
				return nil
			}
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					ruleContext.ReportRange(node.Loc.WithEnd(node.Loc.Pos()), *segment)
				},
			}
		}
		var implementation *rule.Message
		if plainStem, endsInImplementation := stemWithoutImplementation(stem); endsInImplementation {
			implementation = &rule.Message{
				Id: consistencyRequirePascalCaseFileNameText.implementation.Id,
				Description: consistencyRequirePascalCaseFileNameText.implementation.Render(map[string]string{
					"fileName":    fileName,
					"replacement": plainStem + "." + rest,
				}),
			}
		}
		casing := !isPascalCase(stem) && !isTimestampedMigration(stem) && !opensOnListedBrand(stem)
		if !casing && implementation == nil && segment == nil {
			return nil
		}
		message := consistencyRequirePascalCaseFileNameText.unspelled
		values := map[string]string{"fileName": fileName}
		// The suggestion folds underscores into word boundaries, so a hyphen is folded into one first.
		replacement := upperCamelCaseSuggestion(strings.ReplaceAll(stem, "-", "_"))
		if isPascalCase(replacement) || opensOnListedBrand(replacement) {
			message = consistencyRequirePascalCaseFileNameText.spelled
			values["replacement"] = replacement + "." + rest
		}
		hook := isReactHookName(stem)
		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				start := node.Loc.WithEnd(node.Loc.Pos())
				if implementation != nil {
					ruleContext.ReportRange(start, *implementation)
				}
				if casing && !(hook && exportsFunctionNamed(ruleContext.SourceFile, stem)) {
					// The stem's finding names the whole name's spelling, its segments spelled too.
					ruleContext.ReportRange(start, rule.Message{
						Id:          message.Id,
						Description: message.Render(values),
					})
					return
				}
				if segment != nil {
					ruleContext.ReportRange(start, *segment)
				}
			},
		}
	},
}

// stemWithoutImplementation is a file's stem with its last word removed, and whether that word is `Implementation`,
// in any case, after some other word: `StoreImplementation` gives `Store`, and `store-implementation` gives `store`,
// the separator before the word dropped with it. The words are cut as the file-name rules cut them
// (file_name_words.Words), so `ImplementationNotes` and a stem that is the word alone give false.
func stemWithoutImplementation(stem string) (string, bool) {
	words, judged := file_name_words.Words(stem, file_name_words.LanguageTypeScript)
	if !judged || len(words) < 2 || !strings.EqualFold(words[len(words)-1], implementationSuffix) {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(stem), strings.ToLower(implementationSuffix)) {
		// The last word is followed by something no word holds, a digit or a separator, so it is not where the stem
		// ends: `StoreImplementation2` is named for something else.
		return "", false
	}
	return strings.TrimRight(stem[:len(stem)-len(implementationSuffix)], "-_"), true
}

// pascalCaseFileNameJudged is a file's own name, whether it is a generated file's, and false for a file the rule leaves
// alone: one under no folder of the project's own (typeScriptFileNameWords's folders), one of Next's convention files
// or next-env.d.ts, one that is no TypeScript, one whose name has no stem before its first dot, and one whose name a
// framework or a tool chooses (the rule's doc comment names each). A generated file is judged, for its role segments
// alone.
func pascalCaseFileNameJudged(projectRoot string, filePath string) (string, bool, bool) {
	folders, under := foldersInProject(projectRoot, filePath)
	if !under || file_name_words.InForeignFolder(folders) {
		return "", false, false
	}
	fileName := path.Base(filePath)
	dotted := strings.Split(fileName, ".")
	stem := dotted[0]
	if stem == "" || !slices.Contains(pascalCaseFileExtensions, path.Ext(fileName)) {
		return "", false, false
	}
	if next_js.IsConventionFile(stem) || next_js.IsWrittenByNext(fileName) {
		return "", false, false
	}
	// The last part is the extension, so a configuration file has at least three: a name, the marker and the
	// extension.
	if len(dotted) >= 3 && dotted[len(dotted)-2] == toolConfigurationMarker {
		return "", false, false
	}
	if next_js.IsProjectEntryFile(stem, folders) ||
		isLocaleTable(path.Dir(rule.PathFromRoot(projectRoot, filePath)), stem) {
		return "", false, false
	}
	return fileName, file_name_words.IsGeneratedTypeScript(fileName), true
}

// declarationMarker is the dotted part tsc reads before a declaration file's extension, `.d.ts`, `.d.mts` and
// `.d.cts`, in lowercase only, so it is the compiler's grammar and no role segment.
const declarationMarker = "d"

// spelledRoleSegments is everything in a file's name after its stem, from its first role segment to its extension,
// with each role segment spelled in PascalCase (`node.Test.ts` gives `Node.Test.ts`), whether any segment needed it,
// and the first segment that opens on no letter to capitalize, which has no spelling to offer. A segment opening on a
// brand policy/Brands.json lists, spelled as listed, is spelled already, as a stem is.
func spelledRoleSegments(fileName string) (string, bool, string) {
	dotted := strings.Split(fileName, ".")
	spelled := slices.Clone(dotted[1:])
	changed := false
	unspelled := ""
	// The last part is the extension, the compiler's grammar and no segment.
	for index := 0; index < len(spelled)-1; index++ {
		segment := spelled[index]
		if (segment == declarationMarker && index == len(spelled)-2) || isPascalCase(segment) ||
			opensOnListedBrand(segment) {
			continue
		}
		changed = true
		// The suggestion folds underscores into word boundaries, so a hyphen is folded into one first.
		suggestion := upperCamelCaseSuggestion(strings.ReplaceAll(segment, "-", "_"))
		if !isPascalCase(suggestion) && !opensOnListedBrand(suggestion) {
			if unspelled == "" {
				unspelled = segment
			}
			continue
		}
		spelled[index] = suggestion
	}
	return strings.Join(spelled, "."), changed, unspelled
}

// roleSegmentMessage is the finding for a name whose role segments are not PascalCase, naming the whole name spelled
// when every segment has a spelling and the segment that has none otherwise, and nil when every segment is spelled.
func roleSegmentMessage(fileName string, stem string, rest string, changed bool, unspelled string) *rule.Message {
	if !changed {
		return nil
	}
	if unspelled != "" {
		return &rule.Message{
			Id: consistencyRequirePascalCaseFileNameText.segmentUnspelled.Id,
			Description: consistencyRequirePascalCaseFileNameText.segmentUnspelled.Render(map[string]string{
				"fileName": fileName,
				"segment":  unspelled,
			}),
		}
	}
	return &rule.Message{
		Id: consistencyRequirePascalCaseFileNameText.segment.Id,
		Description: consistencyRequirePascalCaseFileNameText.segment.Render(map[string]string{
			"fileName":    fileName,
			"replacement": stem + "." + rest,
		}),
	}
}

// isLocaleTable reports whether a file is one locale's translation table: in a translation set's directory
// (isTranslationsDirectory, the directories nexus/localization-no-untranslated-value reads), with a stem that is a BCP
// 47 tag golang.org/x/text/language parses and knows. Knowing it is the tag's language carrying a likely region in
// CLDR's data, which the languages of a translation set do, `en`, `ckb` and `zh-TW` among them, and which a
// well-formed code no translation set uses, `api` or `qaa`, does not.
func isLocaleTable(directory string, stem string) bool {
	if !isTranslationsDirectory(directory) {
		return false
	}
	tag, parseError := language.Parse(stem)
	if parseError != nil {
		return false
	}
	_, baseConfidence := tag.Base()
	_, regionConfidence := tag.Region()
	return baseConfidence == language.Exact && regionConfidence != language.No
}

// isReactHookName reports whether a stem is a React hook's name: `use` and then a PascalCase rest, `useWindowSize`.
// Held for Kirk's confirmation at the turn-on (#c3rekvk).
func isReactHookName(stem string) bool {
	rest, hasPrefix := strings.CutPrefix(stem, reactHookPrefix)
	return hasPrefix && isPascalCase(rest)
}

// isTimestampedMigration reports whether a stem is a timestamped migration's name, migrationTimestamp and then a
// PascalCase rest, `2026-05-24-22-42-56-CreateKingdomSchemaTables`. Held for Kirk's confirmation at the turn-on
// (#c3rekvk).
func isTimestampedMigration(stem string) bool {
	timestamp := migrationTimestamp.FindString(stem)
	return timestamp != "" && isPascalCase(strings.TrimPrefix(stem, timestamp))
}

// opensOnListedBrand reports whether a stem opens on a brand policy/Brands.json lists, spelled exactly as listed, with
// a PascalCase rest or none, `iMessageWherePlace`. Held for Kirk's confirmation at the turn-on (#c3rekvk).
func opensOnListedBrand(stem string) bool {
	brand, opensOnBrand := policy.Brands.LeadingBrand(stem)
	if !opensOnBrand {
		return false
	}
	rest := strings.TrimPrefix(stem, brand)
	return rest == "" || isPascalCase(rest)
}

// exportsFunctionNamed reports whether a file exports, under its own name, a function named name: a function
// declaration with `export`, an exported const whose value is a function (isFunctionValued), or a top-level function or
// such a const named in a local `export { ... }` without renaming it. A default export reaches no importer by its
// name, so it does not count.
func exportsFunctionNamed(sourceFile *ast.SourceFile, name string) bool {
	locallyDeclared := false
	for _, statement := range sourceFile.Statements.Nodes {
		declares := declaresFunctionNamed(statement, name)
		if declares && module.IsExportedByName(statement.Modifiers()) {
			return true
		}
		locallyDeclared = locallyDeclared || declares
	}
	if !locallyDeclared {
		return false
	}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindExportDeclaration {
			continue
		}
		declaration := statement.AsExportDeclaration()
		if declaration.ModuleSpecifier != nil || declaration.ExportClause == nil ||
			declaration.ExportClause.Kind != ast.KindNamedExports {
			continue
		}
		for _, specifier := range declaration.ExportClause.AsNamedExports().Elements.Nodes {
			exportSpecifier := specifier.AsExportSpecifier()
			exported := exportSpecifier.Name()
			local := exported
			if exportSpecifier.PropertyName != nil {
				local = exportSpecifier.PropertyName
			}
			if exported != nil && local != nil && exported.Text() == name && local.Text() == name {
				return true
			}
		}
	}
	return false
}

// declaresFunctionNamed reports whether a top-level statement declares a function named name: a function declaration,
// or a variable statement holding a const of that name whose value is a function.
func declaresFunctionNamed(statement *ast.Node, name string) bool {
	switch statement.Kind {
	case ast.KindFunctionDeclaration:
		declared := statement.AsFunctionDeclaration().Name()
		return declared != nil && declared.Text() == name
	case ast.KindVariableStatement:
		declarationList := statement.AsVariableStatement().DeclarationList
		if declarationList == nil {
			return false
		}
		for _, declaration := range declarationList.AsVariableDeclarationList().Declarations.Nodes {
			variable := declaration.AsVariableDeclaration()
			declared := variable.Name()
			if declared != nil && declared.Kind == ast.KindIdentifier && declared.Text() == name &&
				isFunctionValued(variable.Initializer) {
				return true
			}
		}
	}
	return false
}
