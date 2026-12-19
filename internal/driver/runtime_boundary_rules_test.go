//go:build cohere_rules

package driver

import (
	"testing"
)

// A route handler reaches Widget only through a data module, so Worker does not answer for it: no type error naming
// Worker, and the project's own program, which has the DOM, finds none and lints it, its `debugger` named by no
// runtime.
func TestARouteHandlersClientFileIsTheProjectsProgramsToJudge(test *testing.T) {
	test.Parallel()
	root := boundaryProject(test, `["app/**/route.ts"]`, nil)
	if found := widgetTypeErrors(test, root); len(found) != 0 {
		test.Errorf("the type errors at Widget.tsx are %+v, want none", found)
	}
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--lint", "--json")
	found := ruleFindingsIn(test, root, output, "no-debugger")
	if len(found) != 1 || found[0].Path != "components/Widget.tsx" || len(found[0].Runtimes) != 0 {
		test.Errorf("the no-debugger findings are %+v, want one at Widget.tsx naming no runtime\n%s", found, output)
	}
}
