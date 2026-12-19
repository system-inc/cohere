package rule

import "github.com/system-inc/cohere/internal/typescript_language/source_name"

// TestsRoutes are the `tests` folders Next serves as routes in the run's program (TestsRoutesOf), and nil when the
// rule was handed no program, a syntax-only harness's. The rule declares ReadsCompilerOptions.
func (ruleContext Context) TestsRoutes() source_name.TestsRoutes {
	if ruleContext.Program == nil {
		return nil
	}
	return ruleContext.Program.TestsRoutes()
}

// IsTestMaterial reports whether the rule's file is test material and so takes a test's allowances
// (source_name.IsTestMaterial): a test, a scenes file, or a file in a `tests` folder Next does not serve as a route,
// read on the file's path from the project root. The rule declares ReadsCompilerOptions.
func (ruleContext Context) IsTestMaterial() bool {
	return source_name.IsTestMaterial(
		ruleContext.SourceFile.FileName().AsString(),
		ruleContext.FilePathFromRoot(),
		ruleContext.TestsRoutes(),
	)
}
