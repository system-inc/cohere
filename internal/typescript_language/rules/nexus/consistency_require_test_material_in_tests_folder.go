package nexus

import (
	"crypto/sha256"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireTestMaterialInTestsFolderText is the rule's message, whose wording lives in
// `policy/messages/consistency-require-test-material-in-tests-folder.json`.
var consistencyRequireTestMaterialInTestsFolderText = policy.MessageOf(
	"nexus/consistency-require-test-material-in-tests-folder",
	"testMaterialOutsideTestsFolder",
)

// ConsistencyRequireTestMaterialInTestsFolder reports a folder that holds only what tests read and is not named
// `tests` (#8ky1g33, Kirk's ruling of Dec 5). A test sits beside the file it tests, and everything else tests need,
// fixtures and helpers alike, sits in a `tests/` folder beside the module, so a mind looking for a test's material
// never has to guess between `fixtures/`, `testdata/`, `data/` and `samples/`. A crowded `tests/` takes a subfolder
// named for its contents in kebab-case, `tests/recorded-streams/`, which this rule leaves alone. Go keeps
// `testdata/`, since its toolchain skips that name, so a `testdata` beside a Go package's files is never judged.
//
// A folder is test material by what reads it, never by its name: a product's `data/` is silent, and so is a `test/`
// holding a page the product routes to. A folder F is reported when all of these hold:
//
//   - F is not named `tests` and sits inside no `tests` folder, nor inside node_modules or a folder whose name a
//     tool gives with a dot (`.github`, `.next`).
//   - A test reaches F. A test is a `*.test.*` or `*.spec.*` file; it reaches a file by an import, `import()` or
//     `require` the program's module resolution resolves into F, or by a path it writes that resolves into F
//     (testMaterialReachesOf lists the forms). A path that resolves to a folder reads the folder whole, unless the
//     folder holds the reader, or the path sits in a `const` the file only builds longer paths on, which are then
//     the reaches: `const text = join(__dirname, 'text')` read as `join(text, 'a.md')` reads `a.md` alone.
//   - F holds a file, and every file in F, at any depth, is test material: a test or test support reaches it, by
//     name or by reading a folder holding it, or it is a test with no file of its stem beside it, one kept away from
//     its subject or of no single file (an integration test), which moves with its helpers. A test beside its
//     subject is the module's, so a folder holding one stays silent. A folder holding such tests is a candidate
//     as a folder a test reaches is. A folder a test names that holds nothing is one it writes as it runs. Test
//     support is a file only tests and other test support import, with no test of its own. A tool's configuration
//     (`vitest.config.ts`) need not be reached, and its own reaches count for nothing. A name starting with a dot,
//     `.DS_Store` or `.gitkeep`, is the system's or a tool's and need not be reached either.
//   - Nothing else reaches F: no import or path of the product's lands in it, and no product file names it in a
//     path it computes (testMaterialFoldersNamedBy), `join(import.meta.dirname, 'clearance', name)`, which reads the
//     folder at any depth. That reading leans on names, and only ever toward silence: a folder read at runtime is the
//     product's, and the rule cannot see a computed read, so it errs on the side of saying nothing. Its known gap:
//     a product path built through a call whose name holds none of those words is not seen, so the folder can report.
//   - No file in F is a test's subject: one with a test of its stem beside it, or one a test of its stem imports. A
//     module whose `Run.ts` is imported by a `Run.test.ts` elsewhere is a module, whatever else reads it.
//
// Only the outermost such folder is reported. The finding sits on each test's first reach into F, once per test
// per folder, since moving F is what clears them all, and each test names it where it reads it. A test inside F that
// never reaches into it is reported once, at its start.
//
// The verdict is a fact about the whole program, built once per run (test_material_folders.go), and each test's reaches
// are kept from it, so a test's walk only looks them up. It reads every file's imports and their resolutions, this
// file's among them, and the files of the folders it judges through the program's file system, which is
// ReadsModuleResolution and ReadsOtherFiles; its fingerprint names the reported folders relative to the run's
// directory, which is ReadsCompilerOptions. A file's verdict is its own reaches, from its bytes and its own
// resolution, against the reported folders, so the findings cache replays it while its bytes and that set hold, and
// walks it again once a folder joins or leaves the set.
//
// The fingerprint is the verdict, so a run that replays every file still builds it once. The build reads what the
// judgment needs and no more: every file's resolved imports, which tell test support from the product and the
// product's imports from none; every test's paths, by a walk of its tree; and the product's text, once, for the names
// of the folders still standing. On ahra that is about 75 ms of the walk's CPU, against about 300 ms before two
// costs were found: a test's absolute path outside the project was asked about on disk, `/home/ahra/...` an automount
// that answered in tens of milliseconds, and every product file was searched once per candidate folder.
var ConsistencyRequireTestMaterialInTestsFolder = rule.Rule[ProjectRootOptions]{
	Name:               "nexus/consistency-require-test-material-in-tests-folder",
	NoListener:         rule.NoListenerAnswersInRun,
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: testMaterialInTestsFolderFingerprint,
	Run: func(
		ruleContext rule.Context,
		options rule.Given[ProjectRootOptions],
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
		if !isTestFileName(fileName) || !strings.HasPrefix(fileName, projectRoot) {
			return nil
		}
		folders := testMaterialFoldersOf(ruleContext.Program, settings.ProjectRoot)
		if len(folders.reported) == 0 {
			return nil
		}
		message := func(folder string) rule.Message {
			return rule.Message{
				Id: consistencyRequireTestMaterialInTestsFolderText.Id,
				Description: consistencyRequireTestMaterialInTestsFolderText.Render(map[string]string{
					"folder": strings.TrimPrefix(folder, projectRoot),
				}),
			}
		}
		reported := map[string]bool{}
		for _, reach := range folders.reaches[fileName] {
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

// testMaterialInTestsFolderFingerprint is the rule's program fingerprint: the reported folders, each named relative
// to the run's directory, in order. A test's verdict reads its own reaches, which its bytes and its own resolution
// key, and whether each lands in a reported folder, which this holds. A file added to a reported folder that no test
// reaches, an import of one from the product, or a new test's reach that completes a folder moves the set, and so
// this.
func testMaterialInTestsFolderFingerprint(
	program rule.Program,
	options rule.Given[ProjectRootOptions],
) [sha256.Size]byte {
	hash := sha256.New()
	if settings, configured := options.Read(); configured {
		for _, folder := range testMaterialFoldersOf(program, settings.ProjectRoot).reported {
			hash.Write([]byte(rule.FingerprintPath(program, folder)))
			hash.Write([]byte{0})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
