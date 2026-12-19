package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// isInTestsFolder reports whether a directory is a folder named `tests` or sits inside one, read below the project
// root, where a module keeps what its tests read. A root inside a `tests` folder makes nothing below it one, and a
// folder whose name only holds the word, `contests`, is not one. A `tests` folder Next serves as a route is none
// (routes).
func isInTestsFolder(projectRoot string, directory string, routes source_name.TestsRoutes) bool {
	return source_name.IsInTestsFolder(rule.PathFromRoot(projectRoot, directory)+"/", routes)
}

// testSubjectDirectory is the absolute folder holding the file a test is named for, the parent of the `tests` folder
// holding the test (source_name.TestSubjectFolder), read from the project root so a root under a folder named `tests`
// is never taken for one. A test outside the root has no path from it, and is asked about its own folder.
func testSubjectDirectory(projectRoot string, testFile string) string {
	root := strings.TrimSuffix(projectRoot, "/")
	folder := source_name.TestSubjectFolder(rule.PathFromRoot(root, testFile))
	switch folder {
	case "":
		return tspath.GetDirectoryPath(testFile)
	case "/":
		return root
	}
	return root + folder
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
