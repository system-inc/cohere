package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireTestBesideSubjectText is the rule's message, whose wording lives in
// `policy/messages/consistency-require-test-beside-subject.json`.
var consistencyRequireTestBesideSubjectText = policy.MessageOf(
	"nexus/consistency-require-test-beside-subject",
	"testApartFromSubject",
)

// ConsistencyRequireTestBesideSubject reports a test kept apart from the file it tests (#8ky1g33, Kirk's ruling of
// Dec 5): `Run.ts`, then `Run.test.ts` beside it, never a `test/Run.test.ts` in a tree that mirrors the source. A
// reader of one finds the other without a search, and a move of one carries the other.
//
// A test names its subject by its stem: `Run.test.ts`, `Run.node.test.ts` and `Run.test.tsx` test `Run`, and
// `Run.node.test.ts` tests a `Run.node.ts` first (source_name.TestFileStems). The test is reported on an import that
// the program's module resolution resolves to a file of its stem in another folder, unless another of its imports
// resolves to a file of its stem beside it. The verdict is the import's target, never a match of names across the
// tree: `page.test.tsx` importing `../page` is reported however many `page.tsx` files the app holds, and a
// `Run.test.ts` that imports no `Run` is silent whatever `Run.ts` sits elsewhere. An import that resolves into
// node_modules is a package's, never a subject.
//
// It reads only where this file's own imports resolve, ReadsModuleResolution, so the findings cache replays its
// verdict on the file's bytes and type fingerprint alone. A file of the test's stem beside it that the test does not
// import is not read: the test tests what it imports, so it belongs beside that.
var ConsistencyRequireTestBesideSubject = rule.Rule[ProjectRootOptions]{
	Name:         "nexus/consistency-require-test-beside-subject",
	NoListener:   rule.NoListenerAnswersInRun,
	ProgramReads: rule.ReadsModuleResolution,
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
		stems, isTest := source_name.TestFileStems(fileName)
		projectRoot := strings.TrimSuffix(settings.ProjectRoot, "/") + "/"
		if !isTest || !strings.HasPrefix(fileName, projectRoot) {
			return nil
		}
		directory := tspath.GetDirectoryPath(fileName)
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
			if !resolved.IsResolved() || resolved.IsExternalLibraryImport ||
				strings.Contains(resolved.ResolvedFileName, "/node_modules/") {
				continue
			}
			target := tspath.NormalizePath(resolved.ResolvedFileName)
			if target == fileName || !slices.Contains(stems, source_name.SubjectFileStem(target)) {
				continue
			}
			if tspath.GetDirectoryPath(target) == directory {
				// Its subject sits beside it, whatever else of its name it reads.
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
				}),
			})
		}
		return nil
	},
}
