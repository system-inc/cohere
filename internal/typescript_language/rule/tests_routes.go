package rule

import (
	"slices"
	"strings"
	"sync"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// testsRoutesByProgram holds the last program's set, so every rule and worker asking in one run reads the one set
// built from its file list, and the next run's program builds its own.
var testsRoutesByProgram struct {
	sync.Mutex
	program weak.Pointer[compiler.Program]
	routes  source_name.TestsRoutes
}

// TestsRoutesOf are the `tests` folders Next serves as routes in program, each by its path from the project root
// (next_js.TestsRoutes over the program's own file list, from ProjectRoot), built once per program. Every rule asking
// whether a file is test material reads it through Context.TestsRoutes, and the driver writes it into the findings
// cache's key (source_name.TestsRoutes.KeyFact) from this same function, so the key and the rules never disagree: a
// verdict that turns on the set is replayed only while the set holds. A nil program has none.
func TestsRoutesOf(program *compiler.Program) source_name.TestsRoutes {
	if program == nil {
		return nil
	}
	testsRoutesByProgram.Lock()
	defer testsRoutesByProgram.Unlock()
	if testsRoutesByProgram.program == weak.Make(program) {
		return testsRoutesByProgram.routes
	}
	sourceFiles := program.SourceFiles()
	fileNames := make([]string, 0, len(sourceFiles))
	for _, sourceFile := range sourceFiles {
		fileNames = append(fileNames, sourceFile.FileName().AsString())
	}
	root := ProjectRoot(&programView{program: program, ruleName: "TestsRoutesOf", reads: ReadsCompilerOptions})
	testsRoutesByProgram.program = weak.Make(program)
	testsRoutesByProgram.routes = next_js.TestsRoutes(root, fileNames, func(directory string) bool {
		return slices.ContainsFunc(fileNames, func(fileName string) bool {
			return strings.HasPrefix(fileName, directory)
		})
	})
	return testsRoutesByProgram.routes
}
