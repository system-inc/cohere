package structure

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// localizationHookFile is where the localization fixtures' `paths` map Structure's useTranslations module.
const localizationHookFile = "libraries/structure/source/localization/hooks/useTranslations.ts"

// localizationHook stands in for Structure's useTranslations: it answers its defaults' shape.
const localizationHook = `
export function useTranslations<T extends object>(defaultTranslations: T): T {
    return defaultTranslations;
}
`

// localizationLookAlikeHookFile is a hook of the same name and signature that a project declares itself.
const localizationLookAlikeHookFile = "source/hooks/useTranslations.ts"

// localizationTranslationsFile is a module's translations, the defaults its pages read.
const localizationTranslationsFile = "source/pages/translations/PageTranslations.ts"

// localizationTranslations are a module's words in two sections, one holding a nested section.
const localizationTranslations = `
export const PageTranslations = {
    Page: { title: 'Welcome', body: 'Read on' },
    Table: { empty: 'Nothing here', Columns: { name: 'Name' } },
};
`

// localizationTsconfig is a project that reaches Structure by its alias, as every Structure project does.
const localizationTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"jsx": "preserve",
		"paths": { "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// localizationFiles is the localization fixtures' program, with the subject at subjectFileName.
func localizationFiles(subjectFileName string, subject string) map[string]string {
	return map[string]string{
		"tsconfig.json":               localizationTsconfig,
		localizationHookFile:          localizationHook,
		localizationLookAlikeHookFile: localizationHook,
		localizationTranslationsFile:  localizationTranslations,
		subjectFileName:               subject,
	}
}

// expectLocalizationProgramTypeChecks fails a case whose program has a type error in a file of its own, since an
// import the checker can't resolve binds no hook, which the rules leave alone, so a quiet case would pass for the
// wrong reason.
func expectLocalizationProgramTypeChecks(test *testing.T, files map[string]string, subjectFileName string) {
	test.Helper()
	probe := rule.Rule[rule.NoOptions]{
		Name:             "test/program-type-check",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					for _, sourceFile := range ruleContext.Program.SourceFiles() {
						if !isLocalizationFixtureFile(files, sourceFile.FileName().AsString()) {
							continue
						}
						// The checker the probe already holds, never Program.GetSemanticDiagnostics, which waits on
						// the lock the harness holds while a rule runs.
						for _, diagnostic := range ruleContext.TypeChecker.GetDiagnostics(context.Background(),
							sourceFile) {
							ruleContext.ReportNode(node, rule.Message{
								Id: "typeError",
								Description: fmt.Sprintf("%s: TS%d %s", sourceFile.FileName().AsString(),
									diagnostic.Code(), diagnostic.MessageText()),
							})
						}
					}
				},
			}
		},
	}
	for _, diagnostic := range rule_testing.RunTypedFiles(test, probe, files, subjectFileName).Diagnostics {
		test.Errorf("the fixture has a type error: %s", diagnostic.Message.Description)
	}
}

// isLocalizationFixtureFile says whether a program's file is one of the fixture's own, rather than the default
// library.
func isLocalizationFixtureFile(files map[string]string, fileName string) bool {
	for name := range files {
		if strings.HasSuffix(fileName, "/"+name) {
			return true
		}
	}
	return false
}
