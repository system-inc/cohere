package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireTestBesideSubjectText is the rule's message, whose wording lives in
// `policy/messages/typescript/consistency-require-test-beside-subject.json`.
var consistencyRequireTestBesideSubjectText = policy.MessageOf(
	"nexus/consistency-require-test-beside-subject",
	"testApartFromSubject",
)

// ConsistencyRequireTestBesideSubject reports a test kept apart from the file it tests (#8ky1g33, Kirk's rulings of
// Dec 5 and Dec 18): `source/time/Duration.ts`, then `source/time/tests/Duration.Test.ts` in the `tests/` folder
// beside it, never a `test/Duration.Test.ts` in a tree that mirrors the source. A reader of one finds the other
// without a search, and a move of one carries the other.
//
// A test names its subject by its stem: `Run.Test.ts`, `Run.Node.Test.ts` and `Run.Test.tsx` test `Run`, and
// `Run.Node.Test.ts` tests a `Run.node.ts` first (test_material.TestFileStems). Its subject sits in the parent of the
// nearest `tests` folder holding the test, read from the project root (test_material.TestSubjectFolder), so
// `source/tests/Run.Test.ts` is beside `source/Run.ts`; a test in no `tests` folder, which
// nexus/consistency-require-test-material-in-tests-folder reports, is asked about its own folder. The test is reported
// on an import that the program's module resolution resolves to a file of its stem in another folder, unless another
// of its imports resolves to a file of its stem where its subject sits. The verdict is the import's target, never a
// match of names across the tree: `page.Test.tsx` importing `../page` is reported however many `page.tsx` files the
// app holds, and a `Run.Test.ts` that imports no `Run`, a flow or an integration test, is silent in any `tests`
// folder whatever `Run.ts` sits elsewhere. An import that resolves into node_modules is a package's, never a subject.
// An import that resolves into a `tests` folder, the test's own or any other, is test material, a fixture named like
// the test (`tests/Run.ts` beside `tests/Run.Test.ts`), and never a subject either.
//
// It reads only where this file's own imports resolve, ReadsModuleResolution, and the project root the run hands it,
// so the findings cache replays its verdict on the file's bytes and shape fingerprint alone. A file of the test's stem
// beside its subject's folder that the test does not import is not read: the test tests what it imports, so it
// belongs beside that.
var ConsistencyRequireTestBesideSubject = rule.Rule[ProjectRootOptions]{
	Name:         "nexus/consistency-require-test-beside-subject",
	NoListener:   rule.NoListenerAnswersInRun,
	ProgramReads: rule.ReadsModuleResolution,
	TypeReach:    rule.TypeReachShapes,
	Run: func(
		ruleContext rule.Context,
		options rule.Given[ProjectRootOptions],
	) rule.Listeners {
		if ruleContext.SourceFile == nil || ruleContext.Program == nil {
			return nil
		}
		settings, configured := options.Read()
		if !configured {
			// No root was handed in, so the subject's path has nothing to be named from.
			return nil
		}
		fileName := ruleContext.SourceFile.FileName().AsString()
		stems, isTest := test_material.TestFileStems(fileName)
		projectRoot := strings.TrimSuffix(settings.ProjectRoot, "/") + "/"
		if !isTest || !strings.HasPrefix(fileName, projectRoot) {
			return nil
		}
		// Where the test's subject sits, read from the root: the parent of the `tests` folder holding the test.
		subjectFolder := test_material.TestSubjectFolder(rule.PathFromRoot(projectRoot, fileName))
		type apart struct {
			specifier *ast.Node
			subject   string
		}
		var aparts []apart
		for _, specifier := range ruleContext.SourceFile.Imports() {
			if specifier == nil || !ast.IsStringLiteralLike(specifier) {
				continue
			}
			resolved := ruleContext.Program.ResolveModule(ruleContext.SourceFile, specifier)
			if !resolved.IsResolved() || resolved.IsExternalLibraryImport {
				continue
			}
			target := tspath.NormalizePath(resolved.ResolvedFileName)
			if target == fileName || !slices.Contains(stems, test_material.SubjectFileStem(target)) {
				continue
			}
			// A file in a `tests` folder, the test's own or any other, is test material, a fixture named like the
			// test, and never its subject. The rule reads only module resolution, so it does not ask which `tests`
			// folders Next serves as routes: a test importing a file of its stem from a route named `tests` is left
			// alone, the one way this can err, toward silence.
			if test_material.IsInTestsFolder(rule.PathFromRoot(projectRoot, target), nil) {
				continue
			}
			if tspath.GetDirectoryPath(rule.PathFromRoot(projectRoot, target)) == subjectFolder {
				// Its subject sits beside its `tests` folder, whatever else of its name it reads.
				return nil
			}
			aparts = append(aparts, apart{specifier: specifier, subject: target})
		}
		for _, found := range aparts {
			ruleContext.ReportNode(found.specifier, rule.Message{
				Id: consistencyRequireTestBesideSubjectText.Id,
				Description: consistencyRequireTestBesideSubjectText.Render(map[string]string{
					"test":    tspath.GetBaseFileName(fileName),
					"subject": strings.TrimPrefix(found.subject, projectRoot),
					"folder": strings.TrimPrefix(tspath.GetDirectoryPath(found.subject)+"/", projectRoot) +
						source_name.TestsFolder + "/",
				}),
			})
		}
		return nil
	},
}
