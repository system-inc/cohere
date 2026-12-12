package driver

import (
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/schema"
)

// cohereFallbackModules are the modules a TypeScript program cohere builds answers when the project does not: the
// settings type a project's Cohere.ts imports, from the declaration this binary carries, so a project that runs
// cohere without installing its package (Loom's cut binary, adamic's submodule) type-checks its own settings file
// against the rules of the binary that reads it, and an installed package still wins (#znqn563). It is no input the
// run cache needs to record: the declaration is part of the binary, which the cache's key already holds, and the
// build's own resolution, which decides whether it is used, reads the disk through the input recorder.
func cohereFallbackModules() []program.FallbackModule {
	return []program.FallbackModule{
		{Specifier: schema.ConfigurationModule, Declaration: schema.ConfigurationDeclaration},
	}
}
