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
// its extension, so `Dog.Test.a` reads as `Dog.Test.ts`, and any other name as it is.
func TreatedAs(fileName string) string {
	if stem, isAdamic := strings.CutSuffix(
		fileName,
		AdamicExtension,
	); isAdamic && stem != "" && !strings.HasSuffix(stem, "/") {
		return stem + ".ts"
	}
	return fileName
}

// TestsFolder is the one name a folder of test material takes (Kirk, Dec 18): every test, fixture, helper and scenes
// file of a module sits in the `tests/` folder beside the code it tests, `source/time/tests/Duration.Test.ts` for
// `source/time/Duration.ts`.
const TestsFolder = "tests"

// BaseFileName is a name's last segment, after its last slash or backslash.
func BaseFileName(fileName string) string {
	return fileName[strings.LastIndexAny(fileName, "/\\")+1:]
}

// nexusFolder is the folder every project that carries nexus keeps it under, whether at its own root or vendored
// inside another library, so its own source is told by this folder in the name.
const nexusFolder = "/libraries/nexus/"

// IsNexusFile reports whether a rule's own file, by its path from the project root (rule.Context.FilePathFromRoot), is
// nexus's own source, under a folder named `libraries/nexus`. The rules that hold nexus apart from the rest read their
// file this way: nexus/boundary-no-nexus-outside-import judges only nexus's files, nexus/import-no-node-builtin never
// judges them, and adapter_interface looks for a nexus adapter only among them. Another file the program holds is
// nexus's by the program's `paths`, which adapter_interface reads for nexus's own adapter interfaces.
func IsNexusFile(fromRoot string) bool {
	return strings.Contains(strings.ReplaceAll(fromRoot, "\\", "/"), nexusFolder)
}

// IsAdamic reports whether a name is an Adamic `.a` source name.
func IsAdamic(fileName string) bool {
	return TreatedAs(BaseFileName(fileName)) != BaseFileName(fileName)
}
