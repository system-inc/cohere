// Package source_name says what a source file's name means to cohere's TypeScript decisions.
//
// Adamic's `.a` files are TypeScript source under their own names (#6mhafvb): a program whose tsconfig
// lists ".a" in its top-level "sourceExtensions" holds X.a as X.a, never as an X.a.ts alias, so every
// finding, write and cache names the real file. Every decision cohere makes on a name's `.ts` ending
// (a rule's extension check, the printer's `<T,>` comma, the fix guard's parser) asks TreatedAs, so an
// `.a` file is decided exactly as the same file named `.ts` would be. The test beside this file holds
// every `.ts` decision in the module to it.
//
// The mapping is a name's, not a program's: TreatedAs says how to treat a file once it is TypeScript
// source. Whether a `.a` file is source at all is the program's to say, since `.a` is also the
// static-library extension; a phase that meets files the program has not claimed, the format walk,
// asks the program first.
package source_name

import (
	"strings"
)

// AdamicExtension is Adamic's own source extension.
const AdamicExtension = ".a"

// TreatedAs is the name a file's TypeScript decisions read: an Adamic `.a` name with `.ts` in place of
// its extension, so `Dog.test.a` reads as `Dog.test.ts`, and any other name as it is.
func TreatedAs(fileName string) string {
	if stem, isAdamic := strings.CutSuffix(
		fileName,
		AdamicExtension,
	); isAdamic && stem != "" && !strings.HasSuffix(stem, "/") {
		return stem + ".ts"
	}
	return fileName
}

// testFileExtensions are the script extensions a test file's `.test` suffix stands before: every
// TypeScript and JavaScript one (Kirk, 2026-11-06, #4b337jk). Adamic's `.a` is not listed because
// TreatedAs reads `Dog.test.a` as `Dog.test.ts` (#kwt1htp). `cohere:system-inc/base`'s test-file
// override names the same extensions, so the configuration and this predicate agree on what a test is.
var testFileExtensions = []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"}

// IsTestFile reports whether a name is a test file by the house's notion: a `.test` suffix before a
// script extension, `Dog.test.ts`, `Dog.test.tsx`, `Dog.test.js` and their kin. One notion for every rule
// that exempts a test, so the rules cannot drift apart on what a test is.
func IsTestFile(fileName string) bool {
	treated := TreatedAs(fileName)
	for _, extension := range testFileExtensions {
		if strings.HasSuffix(treated, ".test"+extension) {
			return true
		}
	}
	return false
}

// testScriptExtensions are the extensions a test or its subject is written in, read without the dot: TypeScript's,
// JavaScript's, and Adamic's `.a`, which is TypeScript source under its own name.
var testScriptExtensions = map[string]bool{
	"ts": true, "tsx": true, "mts": true, "cts": true,
	"js": true, "jsx": true, "mjs": true, "cjs": true,
	"a": true,
}

// IsTestScriptExtension reports whether an extension, read without its dot, is one a test or its subject is written
// in (TestFileStems).
func IsTestScriptExtension(extension string) bool {
	return testScriptExtensions[extension]
}

// baseFileName is a name's last segment, after its last slash or backslash.
func baseFileName(fileName string) string {
	return fileName[strings.LastIndexAny(fileName, "/\\")+1:]
}

// TestFileStems are the stems a test file is named for, most specific first, and false when the file is not a test.
// A test is named `<stem>.test.<extension>` or `<stem>.spec.<extension>`, with any words between the stem and the
// marker: `Run.node.test.ts` is named for `Run.node`, then for `Run`, so it sits beside `Run.ts` and beside a
// `Run.node.ts` alike. The marker is the last `test` or `spec` word before the extension, and a name that is only a
// marker and an extension, `test.ts`, is a file named test, never a test of nothing. It is how a test is paired with
// its subject: nexus/consistency-require-test-beside-subject and the test-material rules read it, and so does
// adapter_interface for an adapter's own test. Which file a rule exempts as a test is IsTestFile's.
func TestFileStems(fileName string) ([]string, bool) {
	words := strings.Split(baseFileName(fileName), ".")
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

// SubjectFileStem is the stem a test names when it tests this file: the file's name without its last extension, so
// `Run.ts` is `Run` and `Run.node.ts` is `Run.node`.
func SubjectFileStem(fileName string) string {
	base := baseFileName(fileName)
	if dot := strings.LastIndexByte(base, '.'); dot > 0 {
		return base[:dot]
	}
	return base
}

// nexusFolder is the folder every project that carries nexus keeps it under, whether at its own root or vendored
// inside another library, so its own source is told by this folder in the name.
const nexusFolder = "/libraries/nexus/"

// IsNexusFile reports whether a name is nexus's own source, under a folder named `libraries/nexus`. The rules that
// hold nexus apart from the rest read a file this way: nexus/boundary-no-nexus-outside-import judges only nexus's
// files, nexus/import-no-node-builtin never judges them, and adapter_interface looks for a nexus adapter, and for
// nexus's own adapter interfaces, only among them.
func IsNexusFile(fileName string) bool {
	return strings.Contains(strings.ReplaceAll(fileName, "\\", "/"), nexusFolder)
}

// IsAdamic reports whether a name is an Adamic `.a` source name.
func IsAdamic(fileName string) bool {
	return TreatedAs(fileName) != fileName
}
