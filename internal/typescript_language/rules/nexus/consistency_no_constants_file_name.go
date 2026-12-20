package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// consistencyNoConstantsFileNameText is the rule's message, whose wording lives in
// `policy/messages/typescript/consistency-no-constants-file-name.json`.
var consistencyNoConstantsFileNameText = policy.MessageOf(
	"nexus/consistency-no-constants-file-name",
	"constantsFileName",
)

// ConsistencyNoConstantsFileName refuses a file whose name ends in the word `constants`: `Constants.ts`,
// `FlexConstants.ts`, `HealthMetricConstants.tsx` and `health-metric-constants.ts` are each reported once, at the
// file's start. A file of values named for their kind holds values with no home, apart from the code that gives them
// their meaning, so each value belongs in the file of its main user, exported from there, where a reader finds it
// beside what it means.
//
// The words are internal/text_rules/file_name_words', cut as nexus/consistency-no-utils-file-name cuts them, and only
// the last is held to the word, whole and in any case (file_name_words.ConstantsWord): `ConstantsMap.ts` is a map,
// `myconstants.ts` holds no word `constants`, and `Constant.ts` is named for one.
//
// Which files are judged is the file-name rules' one answer (typeScriptFileNameWords): a file under the project root
// and under no folder whose files are someone else's, whose name is neither a generated file's nor one Next.js reads or
// writes by its exact spelling.
//
// The rule reads only the path, so it decides on a string and declines the file before any node is visited. It has no
// fix, since where each value belongs is a reading of who uses it.
var ConsistencyNoConstantsFileName = rule.Rule[ProjectRootOptions]{
	Name:       "nexus/consistency-no-constants-file-name",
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
			// checkout's own folders, and the folder rules judge nothing then too.
			return nil
		}
		fileName, words, judged := typeScriptFileNameWords(
			settings.ProjectRoot,
			ruleContext.SourceFile.FileName().AsString(),
		)
		if !judged {
			return nil
		}
		word, found := file_name_words.ConstantsWord(words)
		if !found {
			// Declining costs one walk of the name. Listening would cost a walk of the whole file to learn the
			// same thing.
			return nil
		}
		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				ruleContext.ReportRange(node.Loc.WithEnd(node.Loc.Pos()), rule.Message{
					Id: consistencyNoConstantsFileNameText.Id,
					Description: consistencyNoConstantsFileNameText.Render(map[string]string{
						"fileName": fileName,
						"word":     word,
					}),
				})
			},
		}
	},
}
