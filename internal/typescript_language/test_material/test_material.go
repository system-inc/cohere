// Package test_material says which files are tests and their material, and what a test is named for: a `.Test` file,
// a scenes file, a file in a `tests` folder, and the stems that pair a test with its subject.
//
// It is its own package so a change to what a test is rebuilds and retests only the packages that ask: the rules that
// exempt or place test material, module_roots, adapter_interface and the driver's folder check. source_name, which it
// reads for how a name is treated, is linked by nearly every test binary through the settings readers, and none of
// those asks what a test is (#9hrmtjk).
package test_material

import (
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// testFileExtensions are the script extensions a test file's `.Test` suffix stands before: every
// TypeScript and JavaScript one (Kirk, 2026-11-06, #4b337jk). Adamic's `.a` is not listed because
// source_name.TreatedAs reads `Dog.Test.a` as `Dog.Test.ts` (#kwt1htp). `cohere:system-inc/base`'s test-file
// override names the same extensions, so the configuration and this predicate agree on what a test is.
var testFileExtensions = []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"}

// testMarker is a test file's role segment, spelled as its kind (#jgqqgmw, #m0o) and matched exactly, so `test`,
// `TEST` and `tESt` are not it: nexus/consistency-require-pascal-case-file-name asks a lowercase `.test` for `.Test`.
const testMarker = ".Test"

// IsTestFile reports whether a name is a test file by the house's notion: a `.Test` segment right before a script
// extension, `Dog.Test.ts`, `Dog.Test.tsx`, `Dog.Test.js` and their kin. A `.spec` name, a lowercase `.test` one and a
// name holding the marker in its middle, `Dog.Test.Helpers.ts`, are not tests, and neither is `Dog.TestHelpers.ts`,
// whose last segment is a word of its own. It is the one notion every reader of a test asks, IsTestMaterial, which the
// rules exempting a test ask, TestFileStems, and module_roots's runner-loaded roots, so they cannot drift apart on
// what a test is.
func IsTestFile(fileName string) bool {
	treated := source_name.TreatedAs(source_name.BaseFileName(fileName))
	for _, extension := range testFileExtensions {
		if strings.HasSuffix(treated, testMarker+extension) {
			return true
		}
	}
	return false
}

// scenesMarkers are a scenes file's role segments, either spelling of the kind (Kirk, Dec 18): a scenes file holds no
// running tests, only what a web browser test shows, `ChatPage.WebBrowser.Scenes.tsx`. Matched exactly, as the test
// marker is, so `scenes` and `.SCENES` are not it.
var scenesMarkers = []string{".Scene", ".Scenes"}

// IsScenesFile reports whether a name is a scenes file: a `.Scene` or `.Scenes` segment right before a script
// extension IsTestFile takes, `Page.WebBrowser.Scenes.tsx`, `Page.Scene.tsx` and Adamic's `Page.Scenes.a`. A name
// holding the marker in its middle, `Page.Scenes.Helpers.ts`, and `Page.SceneGraph.ts`, whose last segment is a word
// of its own, are not.
func IsScenesFile(fileName string) bool {
	treated := source_name.TreatedAs(source_name.BaseFileName(fileName))
	for _, marker := range scenesMarkers {
		for _, extension := range testFileExtensions {
			if strings.HasSuffix(treated, marker+extension) {
				return true
			}
		}
	}
	return false
}

// FakeWords are the words of a file's name that say it stands in for something real, a fake or a stub, so the file is
// test material wherever it sits (#2cmdxr0): `FakeClock.ts`, `UserFake.ts`, `stub-network.ts` and `Order.Stub.ts`.
// They are the one list in cohere, and Nexus's `source/test/TestMaterial.ts` holds the same words for steward's
// deployed-material check, so the two read a fake alike. A row pins exactly these two.
var FakeWords = []string{"Fake", "Stub"}

// NamesFake reports whether a file name's words, as file_name_words.Words cuts them (capitals, dashes, underscores
// and dotted parts), hold one of FakeWords whole, in any case. A word holding one inside it is a word of its own, so
// `Stubborn`, `Fakery` and `Stubbed` are not. It takes the words rather than the name so this package links nothing
// of the vocabulary file_name_words reads (#9hrmtjk); nexus/consistency-require-test-material-in-tests-folder cuts
// them. It is not part of IsTestMaterial: Nexus's Test module ships modules named for a fake, `TestFake.ts`, which
// are its product, and only that rule knows the module by its identity.
func NamesFake(words []string) bool {
	for _, word := range words {
		for _, fakeWord := range FakeWords {
			if strings.EqualFold(word, fakeWord) {
				return true
			}
		}
	}
	return false
}

// IsInTestsFolder reports whether a path from the project root (rule.Context.FilePathFromRoot, rule.PathFromRoot)
// holds a folder named exactly `tests` (source_name.TestsFolder) above its last segment:
// `/source/tests/Run.Test.ts` and `/source/tests/recorded-streams/Stream.json` do, and `/source/contests/Entry.ts`,
// `/source/test/Run.ts`, `/source/__tests__/Run.ts`, `/source/Tests/Run.ts` and a file named `/source/tests` do not.
// A folder's own path is asked with a trailing slash, `/source/tests/`. It reads the path from the root and never an
// absolute name, so a project whose root sits under a folder named `tests` holds product like any other, and the
// findings cache replays the verdict wherever the checkout sits (#cqzwpnc).
//
// A `tests` folder Next serves as a route is no tests folder (routes, source_name.TestsRoutes):
// `/app/(main-layout)/tests/` holding a `page.tsx` is a page of the product, so
// `/app/(main-layout)/tests/TestsPage.tsx` is not in a tests folder, while a `tests` folder below it is one again.
func IsInTestsFolder(pathFromRoot string, routes source_name.TestsRoutes) bool {
	folders := strings.Split(strings.ReplaceAll(pathFromRoot, "\\", "/"), "/")
	for index := range folders[:len(folders)-1] {
		if IsTestsFolder(strings.Join(folders[:index+1], "/"), routes) {
			return true
		}
	}
	return false
}

// IsTestsFolder reports whether a folder, by its path from the project root, is a tests folder: named exactly `tests`,
// and no route Next serves (routes). It is the one notion IsInTestsFolder asks of each folder of a path, and the
// driver's folder check asks of the folder whose files it judges.
func IsTestsFolder(folderFromRoot string, routes source_name.TestsRoutes) bool {
	return folderFromRoot[strings.LastIndexByte(folderFromRoot, '/')+1:] == source_name.TestsFolder &&
		!routes[folderFromRoot]
}

// IsTestMaterial reports whether a file is test material, and so takes a test's allowances (Kirk, Dec 18): a test
// (IsTestFile), a scenes file (IsScenesFile), or any file in a `tests` folder (IsInTestsFolder), fixtures and helpers
// alike. fileName is the file's name, read for its last segment alone, so a test outside the project root, whose
// pathFromRoot is empty, is still a test; pathFromRoot is its path from the project root, read for its folders. A
// rule exempting a test asks this, with its context's file name, rule.Context.FilePathFromRoot and
// rule.Context.TestsRoutes, unless its allowance is one only a running test file has, a root the test runner loads by
// its name, or a file Node runs unbundled, which ask IsTestFile. routes are the `tests` folders Next serves as routes
// (source_name.TestsRoutes), whose files are product.
func IsTestMaterial(fileName string, pathFromRoot string, routes source_name.TestsRoutes) bool {
	return IsTestFile(fileName) || IsScenesFile(fileName) || IsInTestsFolder(pathFromRoot, routes)
}

// TestSubjectFolder is the folder, read from the project root, holding the file a test at pathFromRoot is named for:
// the parent of the nearest `tests` folder holding the test, so `/source/time/tests/Duration.Test.ts` tests a file in
// `/source/time` and `/source/tests/recorded/Run.Test.ts` one in `/source`. A test in no `tests` folder, which
// nexus/consistency-require-test-material-in-tests-folder reports, is asked about its own folder, where its `tests/`
// would sit. The root itself reads as "/", as a path from the root names it, and a path outside the root, which reads
// as empty, has no folder and reads as empty too.
func TestSubjectFolder(pathFromRoot string) string {
	if pathFromRoot == "" {
		return ""
	}
	folders := strings.Split(strings.ReplaceAll(pathFromRoot, "\\", "/"), "/")
	folders = folders[:len(folders)-1]
	for index := len(folders) - 1; index >= 0; index-- {
		if folders[index] == source_name.TestsFolder {
			folders = folders[:index]
			break
		}
	}
	if folder := strings.Join(folders, "/"); folder != "" {
		return folder
	}
	return "/"
}

// testScriptExtensions are the extensions a test or its subject is written in, read without the dot: TypeScript's,
// JavaScript's, and Adamic's `.a`, which is TypeScript source under its own name.
var testScriptExtensions = map[string]bool{
	"ts": true, "tsx": true, "mts": true, "cts": true,
	"js": true, "jsx": true, "mjs": true, "cjs": true,
	"a": true,
}

// IsTestScriptExtension reports whether an extension, read without its dot, is one a test or its subject is written
// in: nexus's test-material rules read a file of test support or a tool's configuration by it.
func IsTestScriptExtension(extension string) bool {
	return testScriptExtensions[extension]
}

// TestFileStems are the stems a test file is named for, most specific first, and false when the file is not a test or
// is named for nothing. A file is a test by IsTestFile alone, so a test is named `<stem>.Test.<extension>`, with any
// words between the stem and the marker: `Run.Node.Test.ts` is named for `Run.Node`, then for `Run`, so it sits beside
// `Run.ts` and beside a `Run.Node.ts` alike. The marker is the `Test` word right before the extension, and a test
// holding nothing before its marker, `.Test.ts`, is named for nothing. It is how a test is paired with its subject:
// nexus/consistency-require-test-beside-subject and the test-material rules read it, and so does adapter_interface for
// an adapter's own test.
func TestFileStems(fileName string) ([]string, bool) {
	if !IsTestFile(fileName) {
		return nil, false
	}
	// IsTestFile holds the last two words as `Test` and a script extension, read through source_name.TreatedAs, so
	// `Dog.Test.a` has the stem `Dog` as `Dog.Test.ts` does.
	words := strings.Split(source_name.TreatedAs(source_name.BaseFileName(fileName)), ".")
	marker := len(words) - 2
	if words[0] == "" {
		return nil, false
	}
	stems := make([]string, 0, marker)
	for end := marker; end >= 1; end-- {
		stems = append(stems, strings.Join(words[:end], "."))
	}
	return stems, true
}

// SubjectFileStem is the stem a test names when it tests this file: the file's name without its last extension, so
// `Run.ts` is `Run` and `Run.Node.ts` is `Run.Node`.
func SubjectFileStem(fileName string) string {
	base := source_name.BaseFileName(fileName)
	if dot := strings.LastIndexByte(base, '.'); dot > 0 {
		return base[:dot]
	}
	return base
}
