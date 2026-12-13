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
	"path"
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

// nexusFolder is the folder every project that carries nexus keeps it under, whether at its own root or vendored
// inside another library, so its own source is told by this folder in the name.
const nexusFolder = "/libraries/nexus/"

// nexusAdapterSuffix closes the stem of a nexus adapter, the way nexus names every one `<Capability><Variant>Adapter`:
// ClockNativeAdapter.ts, FileSystemMemoryAdapter.ts, StandardOutputConsoleAdapter.ts.
const nexusAdapterSuffix = "Adapter"

// IsNexusFile reports whether a name is nexus's own source, under a folder named `libraries/nexus`. The rules that
// hold nexus apart from the rest read a file this way: nexus/boundary-no-nexus-outside-import judges only nexus's
// files, and nexus/import-no-node-builtin never judges them.
func IsNexusFile(fileName string) bool {
	return strings.Contains(strings.ReplaceAll(fileName, "\\", "/"), nexusFolder)
}

// IsNexusAdapterFile reports whether a name is one of nexus's adapters, a nexus file whose stem, its name up to the
// first dot, ends in `Adapter` after a capability. An adapter is the one place a platform primitive is called on
// purpose, since wrapping it is the adapter's whole job, so the rules that send a primitive to nexus leave it alone:
// nexus's capability rules, and base/consistency-no-console for the Log and standard-stream adapters that write to
// the console. A file named `Adapter` alone names no capability, so it is not one.
func IsNexusAdapterFile(fileName string) bool {
	if !IsNexusFile(fileName) {
		return false
	}
	stem, _, _ := strings.Cut(path.Base(strings.ReplaceAll(fileName, "\\", "/")), ".")
	return len(stem) > len(nexusAdapterSuffix) && strings.HasSuffix(stem, nexusAdapterSuffix)
}

// IsAdamic reports whether a name is an Adamic `.a` source name.
func IsAdamic(fileName string) bool {
	return TreatedAs(fileName) != fileName
}
