package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// testScriptExtensions are the extensions a test or its subject is written in: TypeScript's, JavaScript's, and
// Adamic's `.a`, which is TypeScript source under its own name.
var testScriptExtensions = map[string]bool{
	"ts": true, "tsx": true, "mts": true, "cts": true,
	"js": true, "jsx": true, "mjs": true, "cjs": true,
	"a": true,
}

// testFileStems are the stems a test file is named for, most specific first, and false when the file is not a test.
// A test is named `<stem>.test.<extension>` or `<stem>.spec.<extension>`, with any words between the stem and the
// marker: `Run.node.test.ts` is named for `Run.node`, then for `Run`, so it sits beside `Run.ts` and beside a
// `Run.node.ts` alike. The marker is the last `test` or `spec` word before the extension, and a name that is only a
// marker and an extension, `test.ts`, is a file named test, never a test of nothing.
func testFileStems(fileName string) ([]string, bool) {
	words := strings.Split(tspath.GetBaseFileName(fileName), ".")
	if len(words) < 3 || !testScriptExtensions[words[len(words)-1]] {
		return nil, false
	}
	marker := -1
	for index := len(words) - 2; index >= 1; index-- {
		if words[index] == "test" || words[index] == "spec" {
			marker = index
			break
		}
	}
	if marker < 1 || words[0] == "" {
		return nil, false
	}
	stems := make([]string, 0, marker)
	for end := marker; end >= 1; end-- {
		stems = append(stems, strings.Join(words[:end], "."))
	}
	return stems, true
}

// isTestFileName reports whether a file is a test by its name.
func isTestFileName(fileName string) bool {
	_, isTest := testFileStems(fileName)
	return isTest
}

// isInTestsFolder reports whether a directory is a folder named `tests` or sits inside one, read below the project
// root, where a module keeps what its tests read. A root inside a `tests` folder makes nothing below it one, and a
// folder whose name only holds the word, `contests`, is not one.
func isInTestsFolder(projectRoot string, directory string) bool {
	relative, under := strings.CutPrefix(directory+"/", strings.TrimSuffix(projectRoot, "/")+"/")
	return under && slices.Contains(strings.Split(relative, "/"), testMaterialTestsFolder)
}

// subjectFileStem is the stem a test names when it tests this file: the file's name without its last extension, so
// `Run.ts` is `Run` and `Run.node.ts` is `Run.node`.
func subjectFileStem(fileName string) string {
	base := tspath.GetBaseFileName(fileName)
	if dot := strings.LastIndexByte(base, '.'); dot > 0 {
		return base[:dot]
	}
	return base
}

// isToolConfigurationFileName reports whether a file configures a tool rather than holding product or test code:
// `vitest.config.ts`, `jest.config.mjs`, `next.config.js`. A tool reads it by name, so what it names is neither a
// test's reach nor a product's.
func isToolConfigurationFileName(fileName string) bool {
	words := strings.Split(tspath.GetBaseFileName(fileName), ".")
	if len(words) < 3 || !testScriptExtensions[words[len(words)-1]] {
		return false
	}
	for _, word := range words[1 : len(words)-1] {
		if word == "config" {
			return true
		}
	}
	return false
}
