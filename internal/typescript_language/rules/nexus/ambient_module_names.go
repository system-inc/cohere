package nexus

import (
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ambientModuleNamesCache holds the last program's ambientModuleNames, since every import a rule asks about asks for
// the same names.
var ambientModuleNamesCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	names   map[string]bool
}

// ambientModuleNames is every module the program's files declare by name, as @types/node writes
// `declare module 'node:fs'`. TypeScript answers an import with one before any file, and module resolution never finds
// one, so a rule that asks where a name leads asks both. A pattern such as `*.css` is among them as written, and equals
// no name an import could have.
//
// The parser lists the names, so asking reads no file's text. It is ReadsOtherFiles, and nothing keys it, so a rule
// asking holds what it decided from it in its ProgramFingerprint.
func ambientModuleNames(program rule.Program) map[string]bool {
	ambientModuleNamesCache.Lock()
	defer ambientModuleNamesCache.Unlock()
	if ambientModuleNamesCache.names != nil && ambientModuleNamesCache.program == program.Identity() {
		return ambientModuleNamesCache.names
	}
	names := map[string]bool{}
	for _, file := range program.SourceFiles() {
		for _, name := range file.AmbientModuleNames {
			names[name] = true
		}
	}
	ambientModuleNamesCache.program = program.Identity()
	ambientModuleNamesCache.names = names
	return names
}
