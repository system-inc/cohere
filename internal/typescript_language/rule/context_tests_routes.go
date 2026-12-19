package rule

import "github.com/system-inc/cohere/internal/typescript_language/source_name"

// TestsRoutes are the `tests` folders Next serves as routes in the run's program (TestsRoutesOf), and nil when the
// rule was handed no program, a syntax-only harness's. A rule exempting test material hands it to
// test_material.IsTestMaterial with its file's name and FilePathFromRoot. The rule declares ReadsCompilerOptions.
func (ruleContext Context) TestsRoutes() source_name.TestsRoutes {
	if ruleContext.Program == nil {
		return nil
	}
	return ruleContext.Program.TestsRoutes()
}
