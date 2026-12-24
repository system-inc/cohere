package registry

import (
	"encoding/json"
	"path"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// corpusProgram is how a corpus's rows are run: alone, as the row's file under the default tsconfig, or in
// the corpus's fixture project
type corpusProgram struct {
	defaultFilename string

	// fixtures is the fixture project's files by path relative to its root, nil for a corpus without one
	fixtures map[string]string
}

// run builds the row's program and runs the rule on the row's file.
//
// A row alone runs as a script where its authority ran it as one, so its top-level names are global and it
// is strict only if it says so. A CommonJS row runs as a module, as cohere reads a real CommonJS file: its
// top-level names are its own, as in ESLint, and it is strict, which ESLint's CommonJS is not.
//
// A row alone that its authority ran with a browser's globals has the DOM library, which declares them.
func (program corpusProgram) run(test *testing.T, bound rule.Bound, row eslintCorpusRow) rule_testing.Result {
	test.Helper()
	filename := program.defaultFilename
	if row.Filename != "" {
		filename = row.Filename
	}
	if program.fixtures == nil && row.Environment == "browser" {
		files := map[string]string{filename: row.Code, "tsconfig.json": browserTsConfiguration(row.SourceType)}
		return rule_testing.RunTypedVerbatimFilesBound(test, bound, files, filename)
	}
	if program.fixtures == nil {
		if row.SourceType == "script" {
			return rule_testing.RunTypedVerbatimScriptBound(test, bound, filename, row.Code)
		}
		return rule_testing.RunTypedVerbatimBound(test, bound, filename, row.Code)
	}
	files, subject := program.rowFiles(row)
	return rule_testing.RunTypedVerbatimFilesBound(test, bound, files, subject)
}

// runGuarded is run for a rule that asks about other rules, told what guards and options say of each, in a corpus with
// a fixture project.
func (program corpusProgram) runGuarded(
	test *testing.T,
	bound rule.Bound,
	row eslintCorpusRow,
	guards rule_testing.Guards,
	options rule_testing.GuardOptions,
) rule_testing.Result {
	test.Helper()
	files, subject := program.rowFiles(row)
	return rule_testing.RunTypedVerbatimFilesGuarded(test, bound, files, subject, guards, options)
}

// rowFiles is the fixture project with the row's code as the file it names, and which file that is.
func (program corpusProgram) rowFiles(row eslintCorpusRow) (map[string]string, string) {
	filename := program.defaultFilename
	if row.Filename != "" {
		filename = row.Filename
	}
	tsconfig := "tsconfig.json"
	if row.Tsconfig != "" {
		tsconfig = row.Tsconfig
	}
	files, subject := program.projectFiles(tsconfig, filename, row.Code)
	files["tsconfig.json"] = withJsxParserOptions(files["tsconfig.json"], row.ParserOptions)
	return files, subject
}

// browserTsConfiguration is the project a row alone runs in, with the DOM library beside the language's own. A
// script is one by TypeScript's own detection, and every other row is a module.
func browserTsConfiguration(sourceType string) string {
	moduleDetection := "force"
	if sourceType == "script" {
		moduleDetection = "auto"
	}
	return `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"moduleDetection": "` + moduleDetection + `",
		"types": []
	},
	"include": ["**/*.ts"]
}`
}

// withJsxParserOptions writes a row's `jsxPragma` and `jsxFragmentName` parser options as the compiler
// options typescript-eslint 8.74's parser resolves to the same names (rule.JsxPragma), since cohere reads
// them from the tsconfig alone: a pragma as `jsxFactory`, a null pragma as the automatic runtime
// `react-jsx`, and a fragment name as `jsxFragmentFactory`. A row setting neither keeps its tsconfig as
// written, and so does one whose options or tsconfig are not plain JSON.
func withJsxParserOptions(configuration string, parserOptions json.RawMessage) string {
	if len(parserOptions) == 0 {
		return configuration
	}
	var given map[string]json.RawMessage
	if decodeError := json.Unmarshal(parserOptions, &given); decodeError != nil {
		return configuration
	}
	pragma, hasPragma := given["jsxPragma"]
	fragmentName, hasFragmentName := given["jsxFragmentName"]
	if !hasPragma && !hasFragmentName {
		return configuration
	}
	var decoded map[string]json.RawMessage
	if decodeError := json.Unmarshal([]byte(configuration), &decoded); decodeError != nil {
		return configuration
	}
	compilerOptions := map[string]json.RawMessage{}
	if written, isWritten := decoded["compilerOptions"]; isWritten {
		if decodeError := json.Unmarshal(written, &compilerOptions); decodeError != nil {
			return configuration
		}
	}
	if hasPragma {
		if string(pragma) == "null" {
			compilerOptions["jsx"] = json.RawMessage(`"react-jsx"`)
		} else {
			compilerOptions["jsxFactory"] = pragma
		}
	}
	if hasFragmentName && string(fragmentName) != "null" {
		compilerOptions["jsxFragmentFactory"] = fragmentName
	}
	// Ignored: a map of JSON values decoded from text encodes back without error.
	decoded["compilerOptions"], _ = json.Marshal(compilerOptions)
	// Ignored: as above.
	encoded, _ := json.Marshal(decoded)
	return string(encoded)
}

// projectFiles lays out the fixture project as the row's tsconfig sees it: rooted at the tsconfig's
// directory, holding the fixture files under it with the row's code as its file, and the tsconfig as
// tsconfig.json. A tsconfig extending its directory's tsconfig.json keeps that base as tsconfig.base.json.
func (program corpusProgram) projectFiles(tsconfig string, filename string, code string) (map[string]string, string) {
	root := path.Dir(tsconfig)
	inRoot := func(fixturePath string) (string, bool) {
		if root == "." {
			return fixturePath, true
		}
		return strings.CutPrefix(fixturePath, root+"/")
	}
	files := map[string]string{}
	for fixturePath, text := range program.fixtures {
		relative, isUnder := inRoot(fixturePath)
		if isUnder && !strings.HasSuffix(relative, ".json") {
			files[relative] = text
		}
	}
	configuration := program.fixtures[tsconfig]
	if baseName := path.Join(root, "tsconfig.json"); tsconfig != baseName &&
		strings.Contains(configuration, `"./tsconfig.json"`) {
		files["tsconfig.base.json"] = program.fixtures[baseName]
		configuration = strings.ReplaceAll(configuration, `"./tsconfig.json"`, `"./tsconfig.base.json"`)
	}
	// A file outside the tsconfig's directory keeps its path, and the harness says it is not in the program
	subject, _ := inRoot(filename)
	files[subject] = code
	files["tsconfig.json"] = withProjectFile(configuration, subject)
	return files, subject
}

// withProjectFile adds the subject to the tsconfig's files, so a row whose file the fixture project's
// include does not name, a declaration file or an .mts, is in the program as ESLint's parser put it in its
// own. files adds to an include rather than replacing it, and to an include a tsconfig inherits.
func withProjectFile(configuration string, subject string) string {
	var decoded map[string]json.RawMessage
	if decodeError := json.Unmarshal([]byte(configuration), &decoded); decodeError != nil {
		// The vendored fixture tsconfigs are plain JSON, so one that is not is left as written and its
		// build says why
		return configuration
	}
	var files []string
	if listed, isListed := decoded["files"]; isListed {
		if decodeError := json.Unmarshal(listed, &files); decodeError != nil {
			return configuration
		}
	}
	// Ignored: a list of strings encodes without error.
	decoded["files"], _ = json.Marshal(append(files, subject))
	// Ignored: a map of JSON values decoded from text encodes back without error.
	encoded, _ := json.Marshal(decoded)
	return string(encoded)
}

// TestCorpusRowRunsAsItsSourceType asks the program of a lone row whether its file is a script, with a browser's
// globals and without. No vendored browser row's verdict turns on it today, so the replay cannot say.
func TestCorpusRowRunsAsItsSourceType(test *testing.T) {
	test.Parallel()

	scriptProbe := rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{
		Name: "corpus-script-probe",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					if node.AsSourceFile().ExternalModuleIndicator == nil {
						ruleContext.ReportNode(node, rule.Message{Id: "script", Description: "This file is a script."})
					}
				},
			}
		},
	})
	program := corpusProgram{defaultFilename: "Case.ts"}
	for _, environment := range []string{"", "browser"} {
		for sourceType, isScript := range map[string]bool{"": false, "script": true, "commonjs": false} {
			test.Run(environment+"/"+sourceType, func(test *testing.T) {
				test.Parallel()

				row := eslintCorpusRow{Code: "var top = 0;", SourceType: sourceType, Environment: environment}
				result := program.run(test, scriptProbe.Unconfigured, row)
				if ranAsScript := len(result.Diagnostics) == 1; ranAsScript != isScript {
					test.Errorf("a %q row ran as a script: %t, want %t", sourceType, ranAsScript, isScript)
				}
			})
		}
	}
}
