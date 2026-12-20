package test_material_test

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// A test file is a `.Test` name before each TypeScript or JavaScript script extension, or Adamic's
// `.Test.a` (#jgqqgmw), and nothing that only resembles one: a lowercase `.test` name, a `.spec` name,
// a name that holds the marker in its middle, a `test` directory, a declaration file, a `.Test` name
// before a non-script extension, and any other spelling of the marker are not. Each extension in the
// table has a row each way.
func TestATestFileIsADotTestScriptName(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"/repo/Dog.test.ts":                false,
		"/repo/Dog.test.tsx":               false,
		"/repo/Dog.test.js":                false,
		"/repo/Dog.test.jsx":               false,
		"/repo/Dog.test.mts":               false,
		"/repo/Dog.test.cts":               false,
		"/repo/Dog.test.a":                 false,
		"Tests/announce.test.ts":           false,
		"/repo/Dog.Test.ts":                true,
		"/repo/Dog.Test.tsx":               true,
		"/repo/Dog.Test.js":                true,
		"/repo/Dog.Test.jsx":               true,
		"/repo/Dog.Test.mts":               true,
		"/repo/Dog.Test.cts":               true,
		"/repo/Dog.Test.a":                 true,
		"/repo/Order.Integration.Test.ts":  true,
		"/repo/Dialog.WebBrowser.Test.tsx": true,
		"/repo/Order.TestHelpers.ts":       false,
		"/repo/Order.Test.Helpers.ts":      false,
		"/repo/Order.Test.d.ts":            false,
		"/repo/Order.Test.json":            false,
		"/repo/Order.TEST.ts":              false,
		"/repo/Order.tEst.ts":              false,
		"/repo/Order.Spec.ts":              false,
		"/repo/Dog.ts":                     false,
		"/repo/Dog.tsx":                    false,
		"/repo/Dog.js":                     false,
		"/repo/Dog.jsx":                    false,
		"/repo/Dog.mts":                    false,
		"/repo/Dog.cts":                    false,
		"/repo/Dog.a":                      false,
		"/repo/Dog.spec.ts":                false,
		"/repo/Dog.spec.tsx":               false,
		"/repo/Dog.test.helpers.ts":        false,
		"/repo/Dog.test.helpers.tsx":       false,
		"/repo/test/Dog.ts":                false,
		"/repo/Dog.test.d.ts":              false,
		"/repo/DogTest.ts":                 false,
		"/repo/Dog.test.ts.snapshot":       false,
		"/repo/Dog.test.json":              false,
		"/repo/Dog.test.css":               false,
		"/repo/Dog.test.mjs.snapshot":      false,
	} {
		if got := test_material.IsTestFile(name); got != want {
			test.Errorf("IsTestFile(%q) = %t, want %t", name, got, want)
		}
	}
}

// A scenes file is a `.Scene` or `.Scenes` name before a script extension, either spelling (Kirk, Dec 18), and
// nothing that only resembles one: a lowercase marker, one in the name's middle, a word of its own, a declaration file
// and a non-script extension are not.
func TestAScenesFileIsADotScenesScriptName(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"/repo/source/tests/ChatPage.WebBrowser.Scenes.tsx": true,
		"/repo/source/Page.WebBrowser.Scenes.tsx":           true,
		"/repo/Page.Scene.tsx":                              true,
		"/repo/Page.Scenes.ts":                              true,
		"/repo/Page.Scenes.js":                              true,
		"/repo/Page.Scenes.a":                               true,
		"/repo/Page.scenes.tsx":                             false,
		"/repo/Page.scene.tsx":                              false,
		"/repo/Page.SCENES.tsx":                             false,
		"/repo/Page.Scenes.Helpers.ts":                      false,
		"/repo/Page.SceneGraph.ts":                          false,
		"/repo/PageScenes.tsx":                              false,
		"/repo/Page.Scenes.d.ts":                            false,
		"/repo/Page.Scenes.json":                            false,
		"/repo/Page.Test.tsx":                               false,
		"/repo/scenes/Page.tsx":                             false,
	} {
		if got := test_material.IsScenesFile(name); got != want {
			test.Errorf("IsScenesFile(%q) = %t, want %t", name, got, want)
		}
	}
}

// A file is in a tests folder when a folder of its path from the root is named exactly `tests`, and only then: the
// file's own name, a folder only holding the word, and the other spellings of a test folder are not one. A path from
// the root names no folder above the root, so a project whose root sits under `tests` holds product.
func TestAFileIsInATestsFolderByItsPathFromTheRoot(test *testing.T) {
	test.Parallel()
	for pathFromRoot, want := range map[string]bool{
		"/source/tests/Run.Test.ts":                  true,
		"/tests/Helper.ts":                           true,
		"/source/tests/recorded-streams/Stream.json": true,
		"/source/tests/":                             true,
		"\\source\\tests\\Run.ts":                    true,
		"/source/Run.ts":                             false,
		"/source/tests":                              false,
		"/source/tests.ts":                           false,
		"/source/contests/Entry.ts":                  false,
		"/source/test/Run.ts":                        false,
		"/source/__tests__/Run.ts":                   false,
		"/source/Tests/Run.ts":                       false,
		"/source/testing/Run.ts":                     false,
		"":                                           false,
		"/":                                          false,
	} {
		if got := test_material.IsInTestsFolder(pathFromRoot, nil); got != want {
			test.Errorf("IsInTestsFolder(%q) = %t, want %t", pathFromRoot, got, want)
		}
	}
}

// A `tests` folder Next serves as a route is no tests folder: its page and every other file in it are product, a
// `tests` folder below it is a tests folder again, and a `tests` folder the set does not name is one as ever.
func TestATestsFolderNextServesIsNoTestsFolder(test *testing.T) {
	test.Parallel()
	routes := source_name.TestsRoutes{"/app/(main-layout)/tests": true}
	for pathFromRoot, want := range map[string]bool{
		"/app/(main-layout)/tests/page.tsx":                   false,
		"/app/(main-layout)/tests/TestsPage.tsx":              false,
		"/app/(main-layout)/tests/tests/Fixture.ts":           true,
		"/app/(main-layout)/checkout/tests/Checkout.Test.tsx": true,
		"/app/(app-layout)/chat/tests/ChatPage.Test.tsx":      true,
		"/source/tests/Fixture.ts":                            true,
	} {
		if got := test_material.IsInTestsFolder(pathFromRoot, routes); got != want {
			test.Errorf("IsInTestsFolder(%q) = %t, want %t", pathFromRoot, got, want)
		}
	}
	if test_material.IsTestMaterial("/repo/app/(main-layout)/tests/TestsPage.tsx",
		"/app/(main-layout)/tests/TestsPage.tsx", routes) {
		test.Error("a route's page component is test material, want product")
	}
}

// Test material is a test, a scenes file, or any file in a tests folder, and nothing else: a helper, a fixture or a
// recording in a tests folder is material, the same file beside the product is not, and a project whose root sits
// under a folder named `tests` judges its files by their path from the root, so they are product. A test outside the
// root, whose path from the root is empty, is still a test by its name.
func TestTestMaterialIsATestAScenesFileOrAFileInATestsFolder(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		fileName     string
		pathFromRoot string
		want         bool
	}{
		{"/repo/source/Run.Test.ts", "/source/Run.Test.ts", true},
		{"/repo/source/tests/Run.Test.ts", "/source/tests/Run.Test.ts", true},
		{"/repo/source/tests/Page.WebBrowser.Scenes.tsx", "/source/tests/Page.WebBrowser.Scenes.tsx", true},
		{"/repo/source/Page.Scene.tsx", "/source/Page.Scene.tsx", true},
		{"/repo/source/tests/Fixture.ts", "/source/tests/Fixture.ts", true},
		{"/repo/source/tests/helpers/Seed.ts", "/source/tests/helpers/Seed.ts", true},
		{"/repo/source/tests/Stream.json", "/source/tests/Stream.json", true},
		{"/outside/Run.Test.ts", "", true},
		{"/repo/source/Fixture.ts", "/source/Fixture.ts", false},
		{"/repo/source/contests/Fixture.ts", "/source/contests/Fixture.ts", false},
		{"/repo/source/Run.spec.ts", "/source/Run.spec.ts", false},
		{"/work/tests/project/source/Fixture.ts", "/source/Fixture.ts", false},
		{"/work/tests/project/source/Run.ts", "/source/Run.ts", false},
		{"/outside/tests/Fixture.ts", "", false},
		// A file named for a fake is placed by nexus/consistency-require-test-material-in-tests-folder, which knows
		// Nexus's Test module by its identity, so it takes no test's allowances until it sits in a tests folder.
		{"/repo/source/tests/FakeClock.ts", "/source/tests/FakeClock.ts", true},
		{"/repo/source/FakeClock.ts", "/source/FakeClock.ts", false},
	} {
		if got := test_material.IsTestMaterial(row.fileName, row.pathFromRoot, nil); got != row.want {
			test.Errorf("IsTestMaterial(%q, %q) = %t, want %t", row.fileName, row.pathFromRoot, got, row.want)
		}
	}
}

// The words that name a fake are exactly Fake and Stub, the words Nexus's `source/test/TestMaterial.ts` holds for
// steward, so the two read a fake alike.
func TestTheFakeWordsAreFakeAndStub(test *testing.T) {
	test.Parallel()
	if want := []string{"Fake", "Stub"}; !slices.Equal(test_material.FakeWords, want) {
		test.Errorf("FakeWords = %q, want %q", test_material.FakeWords, want)
	}
}

// A name names a fake when one of its words, as file_name_words cuts a TypeScript name at capitals, dashes,
// underscores and dots, is Fake or Stub whole, in any case. A word holding one inside it is a word of its own.
func TestANameNamesAFakeByAWholeWord(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"UserFake.ts":                 true,
		"FakeClock.ts":                true,
		"stub-network.ts":             true,
		"Order.Stub.ts":               true,
		"fake_clock.ts":               true,
		"STUB.ts":                     true,
		"StubbornFake.ts":             true,
		"FakeClock.Test.ts":           true,
		"DurableObjectStorageFake.ts": true,
		"Stubborn.ts":                 false,
		"Fakery.ts":                   false,
		"Stubbed.ts":                  false,
		"Unfaked.ts":                  false,
		"Clock.ts":                    false,
		"Faker.ts":                    false,
	} {
		words, judged := file_name_words.Words(name, file_name_words.LanguageTypeScript)
		if !judged {
			test.Fatalf("file_name_words.Words(%q) judged nothing", name)
		}
		if got := test_material.NamesFake(words); got != want {
			test.Errorf("NamesFake(%q, words %q) = %t, want %t", name, words, got, want)
		}
	}
}

// A test's subject sits in the parent of the nearest tests folder holding it, and a test in no tests folder is asked
// about its own folder. The root reads as "/", and a path outside the root as empty.
func TestATestsSubjectFolderIsTheParentOfItsTestsFolder(test *testing.T) {
	test.Parallel()
	for pathFromRoot, want := range map[string]string{
		"/source/time/tests/Duration.Test.ts":      "/source/time",
		"/source/tests/Run.Test.ts":                "/source",
		"/source/tests/recorded/Run.Test.ts":       "/source",
		"/source/tests/a/tests/Run.Test.ts":        "/source/tests/a",
		"/tests/Run.Test.ts":                       "/",
		"/Run.Test.ts":                             "/",
		"/source/Run.Test.ts":                      "/source",
		"/test/Run.Test.ts":                        "/test",
		"/source/__tests__/Run.Test.ts":            "/source/__tests__",
		"":                                         "",
		"\\source\\tests\\Run.Test.ts":             "/source",
		"/source/contests/Run.Test.ts":             "/source/contests",
		"/source/tests/WebBrowser/Page.Scenes.tsx": "/source",
	} {
		if got := test_material.TestSubjectFolder(pathFromRoot); got != want {
			test.Errorf("TestSubjectFolder(%q) = %q, want %q", pathFromRoot, got, want)
		}
	}
}

// A test names its subject by the words before its marker, most specific first, and a file is a test only as
// IsTestFile reads one: a `.spec` name, a name holding `.test.` in its middle, and a `.test` name before an extension
// IsTestFile does not take are no tests, so they name no subject.
func TestTestFileStemsReadTheNameBeforeTheMarker(test *testing.T) {
	test.Parallel()

	cases := map[string][]string{
		"/p/Run.test.ts":                nil,
		"/p/Run.Test.ts":                {"Run"},
		"/p/Run.node.test.ts":           nil,
		"/p/Run.Node.Test.ts":           {"Run.Node", "Run"},
		"/p/page.test.tsx":              nil,
		"/p/page.Test.tsx":              {"page"},
		"/p/a.b.Integration.Test.js":    {"a.b.Integration", "a.b", "a"},
		"/p/Dog.test.a":                 nil,
		"/p/Order.Test.ts":              {"Order"},
		"/p/Dialog.WebBrowser.Test.tsx": {"Dialog.WebBrowser", "Dialog"},
		"/p/Dog.Test.a":                 {"Dog"},
		"/p/Order.TestHelpers.ts":       nil,
		"/p/.Test.ts":                   nil,
		"/p/Run.spec.tsx":               nil,
		"/p/Run.spec.ts":                nil,
		"/p/Run.test.helpers.ts":        nil,
		"/p/Run.test.mjs":               nil,
		"/p/test.ts":                    nil,
		"/p/Run.ts":                     nil,
		"/p/Run.test.json":              nil,
		"/p/.test.ts":                   nil,
		"/p/Run.test-d.ts":              nil,
	}
	for fileName, want := range cases {
		got, isTest := test_material.TestFileStems(fileName)
		if isTest != (want != nil) || len(got) != len(want) {
			test.Errorf("TestFileStems(%s) = %v, %v, want %v", fileName, got, isTest, want)
			continue
		}
		for index := range want {
			if got[index] != want[index] {
				test.Errorf("TestFileStems(%s) = %v, want %v", fileName, got, want)
			}
		}
	}
}

// A subject's stem is its name without its last extension, the stem its test names.
func TestSubjectFileStemDropsTheLastExtension(test *testing.T) {
	test.Parallel()
	for fileName, want := range map[string]string{
		"/p/Run.ts":                    "Run",
		"/p/Run.node.ts":               "Run.node",
		"C:\\p\\ClockNativeAdapter.ts": "ClockNativeAdapter",
		"/p/Makefile":                  "Makefile",
		"/p/.hidden":                   ".hidden",
	} {
		if got := test_material.SubjectFileStem(fileName); got != want {
			test.Errorf("SubjectFileStem(%q) = %q, want %q", fileName, got, want)
		}
	}
}
