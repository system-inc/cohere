package nexus

import (
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// testMaterialVerdicts holds one program's verdicts, one for each project root and kind it is asked under: a nested
// repository may be a library inside an application, and the two's files are judged in turn.
type testMaterialVerdicts struct {
	mutex     sync.Mutex
	program   rule.ProgramIdentity
	byOptions map[TestMaterialOptions]*testMaterialFolders
}

// testMaterialFoldersIn returns the program's verdict under options from verdicts, built on the first ask. A function
// and not a method, so the guard that holds a rule to the reads it declares follows the program into it.
//
// Mutates: verdicts keeps what is built, and drops another program's
func testMaterialFoldersIn(
	verdicts *testMaterialVerdicts,
	program rule.Program,
	options TestMaterialOptions,
) *testMaterialFolders {
	verdicts.mutex.Lock()
	defer verdicts.mutex.Unlock()
	if verdicts.byOptions == nil || verdicts.program != program.Identity() {
		verdicts.program = program.Identity()
		verdicts.byOptions = map[TestMaterialOptions]*testMaterialFolders{}
	}
	folders, isBuilt := verdicts.byOptions[options]
	if !isBuilt {
		folders = buildTestMaterialFolders(program, options)
		verdicts.byOptions[options] = folders
	}
	return folders
}
