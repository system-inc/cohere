package nexus

import (
	"path"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequirePascalCaseFileNameText are the rule's two messages, whose wording lives in
// `policy/messages/consistency-require-pascal-case-file-name.json`: one naming the PascalCase spelling, and one for a
// name with no letter to capitalize first, where no spelling can be offered.
var consistencyRequirePascalCaseFileNameText = struct {
	spelled   policy.MessageHandle
	unspelled policy.MessageHandle
}{
	spelled:   policy.MessageOf("nexus/consistency-require-pascal-case-file-name", "fileNotPascalCase"),
	unspelled: policy.MessageOf("nexus/consistency-require-pascal-case-file-name", "fileNotPascalCaseUnspelled"),
}

// pascalCaseFileExtensions are the TypeScript extensions whose files the rule judges, Adamic's `.a` among them, since
// an Adamic file is the TypeScript it is read as. A JavaScript file is often a tool's, written in the tool's own
// convention, and the house writes its source in TypeScript.
var pascalCaseFileExtensions = []string{".ts", ".tsx", ".mts", ".cts", source_name.AdamicExtension}

// toolConfigurationMarker is the dotted part a tool's configuration file carries just before its extension:
// `next.config.ts`, `open-next.config.ts`, `vitest.node.config.ts`.
const toolConfigurationMarker = "config"

// ConsistencyRequirePascalCaseFileName reports a TypeScript file whose stem, its name up to the first dot, is not
// PascalCase: a capital first, then letters and digits only (#c3rekvk). `astArena.ts` asks for `AstArena.ts`,
// `my-file.ts` for `MyFile.ts`, and `Board.node.test.ts` passes, its stem `Board`. A file is named for what it holds,
// so its name reads as the thing it holds, and one casing means nobody guesses between `astArena.ts`, `ast-arena.ts`
// and `AstArena.ts`. A stem opening on a brand policy/Brands.json lists, spelled as listed, passes as the identifier
// rules pass it (isUpperCamelCaseName): `iMessageBridge.ts` holds `iMessageBridge`.
//
// The files judged are the ones nexus/consistency-no-utils-file-name and nexus/consistency-no-abbreviated-file-name
// judge (typeScriptFileNameWords): under the project root and under no folder whose files are someone else's, not a
// generated file's, and not one Next.js reads or writes by its exact spelling, `page.tsx`, `not-found.tsx` and
// `next-env.d.ts` among them. Beside those, a name a framework or a tool chooses is left alone, each told by
// structure, never by a list of paths, and each one the folder and file casing census of 2026-12-06 found in the
// house's trees (#c3rekvk):
//
//   - A tool's configuration file, whose last dotted part before the extension is `config`: the tool finds
//     `next.config.ts` by its name, and the name before the marker is the tool's own (`open-next`, `vitest.node`).
//     The census found 16.
//   - A Next.js project entry, `middleware.ts` or `instrumentation.ts`, at the project root or in its `src` folder,
//     where Next reads it by name (next_js.IsProjectEntryFile). The census found 4.
//   - A locale's translation table, `en.ts` or `zh-TW.ts` in a translations folder, named for the locale's tag, which
//     nexus/localization-no-untranslated-value reads off the name (isLocaleTable). The census found 938.
//
// The rule reads only the path, so it decides on a string and declines the file before any node is visited. The
// finding sits at the file's start, once.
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
		fileName, judged := pascalCaseFileNameJudged(settings.ProjectRoot, filePath)
		if !judged {
			// Declining costs one walk of the path. Listening would cost a walk of the whole file to learn the
			// same thing.
			return nil
		}
		stem, rest, _ := strings.Cut(fileName, ".")
		if isUpperCamelCaseName(stem) {
			return nil
		}
		message := consistencyRequirePascalCaseFileNameText.unspelled
		values := map[string]string{"fileName": fileName}
		// The suggestion folds underscores into word boundaries, so a hyphen is folded into one first.
		replacement := upperCamelCaseSuggestion(strings.ReplaceAll(stem, "-", "_"))
		if isUpperCamelCaseName(replacement) {
			message = consistencyRequirePascalCaseFileNameText.spelled
			values["replacement"] = replacement + "." + rest
		}
		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				ruleContext.ReportRange(node.Loc.WithEnd(node.Loc.Pos()), rule.Message{
					Id:          message.Id,
					Description: message.Render(values),
				})
			},
		}
	},
}

// pascalCaseFileNameJudged is a file's own name, and false for a file the rule leaves alone: one the file-name rules
// leave alone (typeScriptFileNameWords), one that is no TypeScript, one whose name has no stem before its first dot,
// and one whose name a framework or a tool chooses (the rule's doc comment names each).
func pascalCaseFileNameJudged(projectRoot string, filePath string) (string, bool) {
	fileName, _, judged := typeScriptFileNameWords(projectRoot, filePath)
	if !judged || !slices.Contains(pascalCaseFileExtensions, path.Ext(fileName)) {
		return "", false
	}
	dotted := strings.Split(fileName, ".")
	stem := dotted[0]
	if stem == "" {
		return "", false
	}
	// The last part is the extension, so a configuration file has at least three: a name, the marker and the
	// extension.
	if len(dotted) >= 3 && dotted[len(dotted)-2] == toolConfigurationMarker {
		return "", false
	}
	folders, _ := foldersInProject(projectRoot, filePath)
	if next_js.IsProjectEntryFile(stem, folders) || isLocaleTable(path.Dir(filePath), stem) {
		return "", false
	}
	return fileName, true
}
