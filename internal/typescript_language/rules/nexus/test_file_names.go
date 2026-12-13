package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// isTestFileName reports whether a file is a test by its name.
func isTestFileName(fileName string) bool {
	_, isTest := source_name.TestFileStems(fileName)
	return isTest
}

// isInTestsFolder reports whether a directory is a folder named `tests` or sits inside one, read below the project
// root, where a module keeps what its tests read. A root inside a `tests` folder makes nothing below it one, and a
// folder whose name only holds the word, `contests`, is not one.
func isInTestsFolder(projectRoot string, directory string) bool {
	relative, under := strings.CutPrefix(directory+"/", strings.TrimSuffix(projectRoot, "/")+"/")
	return under && slices.Contains(strings.Split(relative, "/"), testMaterialTestsFolder)
}

// isToolConfigurationFileName reports whether a file configures a tool rather than holding product or test code:
// `vitest.config.ts`, `jest.config.mjs`, `next.config.js`. A tool reads it by name, so what it names is neither a
// test's reach nor a product's.
func isToolConfigurationFileName(fileName string) bool {
	words := strings.Split(tspath.GetBaseFileName(fileName), ".")
	if len(words) < 3 || !source_name.IsTestScriptExtension(words[len(words)-1]) {
		return false
	}
	for _, word := range words[1 : len(words)-1] {
		if word == "config" {
			return true
		}
	}
	return false
}
