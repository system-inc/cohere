package nexus

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireTestMaterialInTestsFolderText is the rule's message for a folder, whose wording lives in
// `policy/messages/typescript/consistency-require-test-material-in-tests-folder.json`.
var consistencyRequireTestMaterialInTestsFolderText = policy.MessageOf(
	"nexus/consistency-require-test-material-in-tests-folder",
	"testMaterialOutsideTestsFolder",
)

// consistencyRequireTestSupportInTestsFolderText is the rule's message for a file of test support, in the same
// catalog.
var consistencyRequireTestSupportInTestsFolderText = policy.MessageOf(
	"nexus/consistency-require-test-material-in-tests-folder",
	"testSupportOutsideTestsFolder",
)

// consistencyRequireTestsFolderNameText is the rule's message for a folder of test material holding a test or a
// scenes file, which is renamed `tests` rather than moved into one, in the same catalog.
var consistencyRequireTestsFolderNameText = policy.MessageOf(
	"nexus/consistency-require-test-material-in-tests-folder",
	"testsFolderMisnamed",
)

// consistencyRequireTestInTestsFolderText is the rule's message for a test or a scenes file, in the same catalog.
var consistencyRequireTestInTestsFolderText = policy.MessageOf(
	"nexus/consistency-require-test-material-in-tests-folder",
	"testOutsideTestsFolder",
)

// consistencyRequireFakeInTestsFolderText is the rule's message for a fake, a file named for a fake or a stub, in the
// same catalog.
var consistencyRequireFakeInTestsFolderText = policy.MessageOf(
	"nexus/consistency-require-test-material-in-tests-folder",
	"fakeOutsideTestsFolder",
)

// ConsistencyRequireTestMaterialInTestsFolder reports a folder that holds only what tests read and is not named
// `tests`, a file of test support kept outside one (#8ky1g33), a test or a scenes file
// kept outside one, and a file named for a fake or a stub kept outside one (#2cmdxr0).
// Every test sits in the `tests/` folder beside the code it tests, `source/time/tests/Duration.Test.ts` for
// `source/time/Duration.ts`, and everything else tests need, fixtures, helpers, fakes and what a web browser test
// shows alike, sits there with it, so a folder lists only the product and a mind looking for a test's material never
// has to guess between `fixtures/`, `testdata/`, `data/` and `samples/`. A
// crowded `tests/` takes a subfolder named for its contents in kebab-case, `tests/recorded-streams/`, which this rule
// leaves alone. Go keeps `testdata/`, since its toolchain skips that name, so a `testdata` beside a Go package's files
// is never judged.
//
// A folder is test material by what reads it, never by its name: a product's `data/` is silent, and so is a `test/`
// holding a page the product routes to. A folder F is reported when all of these hold:
//
//   - F is not named `tests` and sits inside no `tests` folder, nor inside node_modules or a folder whose name a
//     tool gives with a dot (`.github`, `.next`), nor inside another repository kept in the project, a folder holding
//     its own `.git` or one the project's `.gitmodules` declares, which is that repository's to move.
//   - A test reaches F. A test is a `.test` name before a script extension (test_material.IsTestFile); it reaches a
//     file by an import, `import()` or
//     `require` the program's module resolution resolves into F, or by a path it writes that resolves into F
//     (testMaterialReachesOf lists the forms). A path that resolves to a folder reads the folder whole, unless the
//     folder holds the reader, or the path sits in a `const` the file only builds longer paths on, which are then
//     the reaches: `const text = join(__dirname, 'text')` read as `join(text, 'a.md')` reads `a.md` alone.
//   - F holds a file, and every file in F, at any depth, is test material: a test or test support reaches it, by
//     name or by reading a folder holding it, or it is a test with no file of its stem where its subject sits, one
//     kept away from its subject or of no single file (an integration test), which moves with its helpers. A test's
//     subject sits beside the `tests` folder holding the test, or beside the test when it is in none
//     (testSubjectDirectory), and a test with its subject there is the module's, so a folder holding one stays
//     silent. A folder holding such tests is a candidate as a folder a test reaches is. A folder a test names that
//     holds nothing is one it writes as it runs. Test support is a file only tests and other test support import,
//     with no test of its own, and never a module root,
//     a file a framework or a tool loads by its name (`app/health/route.ts`, `instrumentation.ts`), which is the
//     product's with the folder holding it. A tool's configuration
//     (`vitest.config.ts`) need not be reached, and its own reaches count for nothing. A name starting with a dot,
//     `.DS_Store` or `.gitkeep`, is the system's or a tool's and need not be reached either.
//   - Nothing else reaches F: no import or path of the product's lands in it, and no product file names it in a
//     path it computes (testMaterialFoldersNamedBy), `join(import.meta.dirname, 'clearance', name)`, which reads the
//     folder at any depth. That reading leans on names, and only ever toward silence: a folder read at runtime is the
//     product's, and the rule cannot see a computed read, so it errs on the side of saying nothing. Its known gap:
//     a product path built through a call whose name holds none of those words is not seen, so the folder can report.
//     A command a dispatcher runs by its path, which only its load test imports, is the product's, and so is all it
//     imports, so a `database/` its session cache imports is the product's though only that test imports the cache.
//   - No file in F is a test's subject: one with a test of its stem in the `tests` folder beside it, or beside it, or
//     one a test of its stem imports. A module whose `Run.ts` is imported by a `Run.Test.ts` elsewhere is a module,
//     whatever else reads it.
//
// Only the outermost such folder is reported. The finding sits on each test's first reach into F, once per test
// per folder, since moving F is what clears them all, and each test names it where it reads it. A test inside F that
// never reaches into it is reported once, at its start.
//
// A folder holding product is never material, so a single helper kept beside product code is judged as a file
// (testMaterialSupportFilesOf). A file is reported, once, at its start, when it is test support with no test of its
// own, no product file names it in a path or imports a file that does, and it sits outside any `tests` folder and
// outside every reported folder, which moves whole and is reported once as a folder. A command a dispatcher runs by
// its path is the product's here as it is for the folders. Files are judged only in
// an application: a project whose own settings declare `"project": "Library"` has its files imported by projects its
// program never holds, so its run judges its folders alone and says it left the files to the cross-repository census.
//
// A test or a scenes file, `Page.WebBrowser.Scenes.tsx` (test_material.IsScenesFile), kept outside a `tests` folder is
// reported once, at its start, by its name alone (testMaterialMisplacedOf), in a library as in an application. One
// in another repository kept in the project is that repository's.
//
// So is a fake (#2cmdxr0): a file whose name holds the whole word Fake or Stub, `FakeClock.ts`, `UserFake.ts`,
// `stub-network.ts` or `Order.Stub.ts`, cut into words as file_name_words cuts a TypeScript name, at capitals, dashes,
// underscores and dots. The words are test_material.FakeWords, the one list in cohere, which Nexus's
// `source/test/TestMaterial.ts` matches for steward's check that no deployed bundle carries a fake. A word holding
// one inside it is a word of its own, so `Stubborn.ts`, `Fakery.ts` and `Stubbed.ts` are product. A single fake in a
// library is judged, as a test is, since its name alone decides. Nexus's Test module ships fakes that build every
// project's tests, `TestFake.ts`, as its product, so a fake in it is never reported: the module is the folder holding
// the file an import of `@nexus/source/test/Test` resolves to, as nexus/testing-require-static-registration knows
// Test, and never a folder named `test`. A fake takes a test's allowances in other rules only once it sits in a
// `tests` folder (test_material.IsTestMaterial).
//
// The same ruling read from the folder's side: a folder holding a `.Test.` file is named `tests`. So which of two
// messages a misplaced test reads turns on whether its folder holds product. A folder holding product keeps it, and
// the test moves into the `tests/` folder beside it, `source/Run.Test.ts` to `source/tests/`. A folder holding
// nothing but test material is one the folder judgment above reports, and when it holds a test or a scenes file at
// any depth, its finding asks to rename it `tests` where it sits rather than nest one inside it:
// `image-processing/test/Thing.Test.ts` is told to rename `image-processing/test/` to `image-processing/tests/`. A
// test inside it reads that finding alone. A folder named `test` holding no test is judged as any folder is, and
// one holding product, Nexus's `source/test/` say, is product. cohere's fixes edit text and never rename a folder,
// so neither message carries a fix.
//
// The verdict is a fact about the whole program, built once per run (test_material_folders.go), and each test's reaches
// are kept from it, so a test's walk only looks them up. A test a fix has rewritten has its reaches found again, in the
// new text. It reads every file's imports and their resolutions, this
// file's among them, and the files of the folders it judges through the program's file system, which is
// ReadsModuleResolution and ReadsOtherFiles; its fingerprint names the reported folders and files relative to the
// run's directory, which is ReadsCompilerOptions. A test's verdict is its own reaches, from its bytes and its own
// resolution, against the reported folders, and any other file's is whether it is a reported file.
//
// The findings cache replays a file while three things hold: its bytes, the fingerprint, and the contents of what it
// imports. The fingerprint holds all that a finding takes from other files, so a file is walked again once a folder or
// a file joins or leaves the reported ones. The third is there for where a test's own imports resolve: one can start
// resolving into a folder already reported while the test's bytes and the fingerprint stay the same. It holds more
// than that, so an edit to an imported file, even to a comment, walks its importers again.
//
// The fingerprint is the verdict, so a run that replays every file still builds it once. The build reads what the
// judgment needs and no more: every file's resolved imports, which tell test support from the product and the
// product's imports from none; every test's paths, by a walk of its tree; and the product's text, once, for the names
// of the folders still standing. On a large project that is about 75 ms of the walk's CPU, against about 300 ms before
// two costs were found: a test's absolute path outside the project was asked about on disk, `/home/someone/...` an
// automount that answered in tens of milliseconds, and every product file was searched once per candidate folder.
var ConsistencyRequireTestMaterialInTestsFolder = rule.Rule[TestMaterialOptions]{
	Name:               "nexus/consistency-require-test-material-in-tests-folder",
	NoListener:         rule.NoListenerAnswersInRun,
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	TypeReach:          rule.TypeReachContents,
	TypeReachReason:    "the guard can't see that what its survey reads of other files is all in the fingerprint",
	ProgramFingerprint: testMaterialInTestsFolderFingerprint,
	Run: func(
		ruleContext rule.Context,
		options rule.Given[TestMaterialOptions],
	) rule.Listeners {
		if ruleContext.SourceFile == nil || ruleContext.Program == nil {
			return nil
		}
		settings, configured := options.Read()
		if !configured {
			// No root was handed in, so a folder of the project cannot be told from one above it.
			return nil
		}
		fileName := ruleContext.SourceFile.FileName().AsString()
		projectRoot := strings.TrimSuffix(settings.ProjectRoot, "/") + "/"
		if !strings.HasPrefix(fileName, projectRoot) {
			return nil
		}
		folders := testMaterialFoldersOf(ruleContext.Program, settings)
		// A file of test support is reported at its start; the verdict holds what makes it one, never a test.
		if folders.fileSet[fileName] {
			start := ruleContext.SourceFile.AsNode().Loc
			ruleContext.ReportRange(start.WithEnd(start.Pos()), rule.Message{
				Id:          consistencyRequireTestSupportInTestsFolderText.Id,
				Description: consistencyRequireTestSupportInTestsFolderText.Render(nil),
			})
		}
		// A test, a scenes file or a fake kept outside a `tests` folder is reported at its start too, a test's message
		// for a file that is a test or a scenes file whatever else its name says.
		if folders.misplacedSet[fileName] {
			text := consistencyRequireFakeInTestsFolderText
			if test_material.IsTestFile(fileName) || test_material.IsScenesFile(fileName) {
				text = consistencyRequireTestInTestsFolderText
			}
			start := ruleContext.SourceFile.AsNode().Loc
			ruleContext.ReportRange(start.WithEnd(start.Pos()), rule.Message{
				Id: text.Id,
				Description: text.Render(map[string]string{
					"folder": strings.TrimPrefix(tspath.GetDirectoryPath(fileName)+"/", projectRoot) +
						source_name.TestsFolder + "/",
				}),
			})
		}
		if !test_material.IsTestFile(fileName) || len(folders.reported) == 0 {
			return nil
		}
		message := func(folder string) rule.Message {
			// A folder holding a test is a `tests` folder by another name, renamed in place rather than nested.
			if folders.renamed[folder] {
				return rule.Message{
					Id: consistencyRequireTestsFolderNameText.Id,
					Description: consistencyRequireTestsFolderNameText.Render(map[string]string{
						"folder": strings.TrimPrefix(folder, projectRoot),
						"replacement": strings.TrimPrefix(tspath.GetDirectoryPath(folder)+"/", projectRoot) +
							source_name.TestsFolder,
					}),
				}
			}
			return rule.Message{
				Id: consistencyRequireTestMaterialInTestsFolderText.Id,
				Description: consistencyRequireTestMaterialInTestsFolderText.Render(map[string]string{
					"folder": strings.TrimPrefix(folder, projectRoot),
				}),
			}
		}
		reaches := folders.reaches[fileName]
		if ruleContext.Program.GetSourceFile(fileName) != ruleContext.SourceFile {
			// A fix has rewritten the file, so the reaches kept from the program sit where its text was before.
			reaches = testMaterialReachesOf(strings.TrimSuffix(projectRoot, "/"), ruleContext.SourceFile,
				testMaterialImportReachesOf(ruleContext.Program, ruleContext.SourceFile))
		}
		reported := map[string]bool{}
		for _, reach := range reaches {
			folder, inside := folders.folderOf(reach.target)
			if !inside || reported[folder] {
				continue
			}
			reported[folder] = true
			ruleContext.ReportNode(reach.node, message(folder))
		}
		// A test inside a reported folder is part of what moves, so one that never reaches into it is reported at
		// its start.
		if folder, inside := folders.folderOf(fileName); inside && !reported[folder] {
			start := ruleContext.SourceFile.AsNode().Loc
			ruleContext.ReportRange(start.WithEnd(start.Pos()), message(folder))
		}
		return nil
	},
}

// testMaterialInTestsFolderFingerprint is the rule's program fingerprint: the reported folders, each marked when it
// holds a test and so takes the rename message, then the reported files of test support, then the reported tests,
// scenes files and fakes, each named relative to the run's directory, in order. A test's verdict reads its own
// reaches, which its bytes and its own resolution key, and whether each lands in a reported folder, which this holds;
// any file's is whether it is a reported file, which this holds too. A file added to a reported folder that no test
// reaches, an import of one from the product, a new test's reach that completes a folder, or a test moved into a
// `tests` folder moves the set, and so this.
func testMaterialInTestsFolderFingerprint(
	program rule.Program,
	options rule.Given[TestMaterialOptions],
) [sha256.Size]byte {
	hash := sha256.New()
	if settings, configured := options.Read(); configured {
		folders := testMaterialFoldersOf(program, settings)
		for _, folder := range folders.reported {
			hash.Write([]byte(rule.FingerprintPath(program, folder)))
			// Whether the folder holds a test, which turns its message from a move into a rename.
			if folders.renamed[folder] {
				hash.Write([]byte{3})
			}
			hash.Write([]byte{0})
		}
		// A separator no path holds, so a folder and a file of one name never hash alike.
		hash.Write([]byte{1})
		for _, fileName := range folders.files {
			hash.Write([]byte(rule.FingerprintPath(program, fileName)))
			hash.Write([]byte{0})
		}
		hash.Write([]byte{2})
		for _, fileName := range folders.misplaced {
			hash.Write([]byte(rule.FingerprintPath(program, fileName)))
			hash.Write([]byte{0})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
