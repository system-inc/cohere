package nexus

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module_roots"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// testMaterialFileKind is what a file of the program is to the rule: a test, a file only tests import, a tool's
// configuration, or anything else, which is the product's.
type testMaterialFileKind uint8

const (
	testMaterialProduct testMaterialFileKind = iota
	testMaterialTest
	testMaterialTestSupport
	testMaterialConfiguration
)

// testMaterialFolders is the run's verdict: the folders holding only what tests read, outermost first, absolute, the
// files of test support kept outside them and outside any `tests` folder, and the tests, scenes files and fakes kept
// outside one.
type testMaterialFolders struct {
	reported []string
	set      map[string]bool
	// files are the test support files reported alone, absolute, in order (testMaterialSupportFilesOf).
	files   []string
	fileSet map[string]bool
	// misplaced are the tests, scenes files and fakes kept outside a `tests` folder, absolute, in order
	// (testMaterialMisplacedOf).
	misplaced    []string
	misplacedSet map[string]bool
	// renamed are the reported folders holding a test or a scenes file, at any depth, which take the rename message.
	renamed map[string]bool
	// reaches are each test's reaches, kept from the build so a test's walk reads them rather than finding them
	// again: the build read every test's whole tree for them.
	reaches map[string][]testMaterialReach
}

// folderOf is the reported folder a path sits in or is, and false when it is in none.
func (folders *testMaterialFolders) folderOf(target string) (string, bool) {
	for directory := target; ; {
		if folders.set[directory] {
			return directory, true
		}
		parent := tspath.GetDirectoryPath(directory)
		if parent == directory || parent == "" {
			return "", false
		}
		directory = parent
	}
}

// testMaterialFoldersCache holds one verdict per program and project root and kind, for the reason
// `boundary_no_project_theme_value.go` gives: the file cache is per file, the program does not exist at
// registration, and the verdict is a fact about the whole run.
var testMaterialFoldersCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	options TestMaterialOptions
	folders *testMaterialFolders
}

// testMaterialFoldersOf returns the run's verdict, built on the first ask.
func testMaterialFoldersOf(program rule.Program, options TestMaterialOptions) *testMaterialFolders {
	testMaterialFoldersCache.Lock()
	defer testMaterialFoldersCache.Unlock()
	if testMaterialFoldersCache.folders != nil && testMaterialFoldersCache.program == program.Identity() &&
		testMaterialFoldersCache.options == options {
		return testMaterialFoldersCache.folders
	}
	folders := buildTestMaterialFolders(program, options)
	testMaterialFoldersCache.program = program.Identity()
	testMaterialFoldersCache.options = options
	testMaterialFoldersCache.folders = folders
	return folders
}

// buildTestMaterialFolders decides which folders hold only what tests read. See
// ConsistencyRequireTestMaterialInTestsFolder for the judgment; this is its order, cheapest first, so the file
// system is listed only for the few folders every other test has left standing.
func buildTestMaterialFolders(program rule.Program, options TestMaterialOptions) *testMaterialFolders {
	survey := &testMaterialSurvey{
		projectRoot:       strings.TrimSuffix(options.ProjectRoot, "/"),
		fileSystem:        program.FileSystem(),
		kinds:             map[string]testMaterialFileKind{},
		imports:           map[string][]string{},
		importers:         map[string][]string{},
		reachedByName:     map[string]bool{},
		directoriesRead:   map[string]bool{},
		ownTested:         map[string]bool{},
		materialTests:     map[string]bool{},
		stemsByFolder:     map[string]map[string]bool{},
		otherRepositories: map[string]bool{},
		routes:            program.TestsRoutes(),
		testModules:       map[string]bool{},
	}
	survey.submodules = testMaterialSubmodulesOf(survey.fileSystem, survey.projectRoot)
	for _, sourceFile := range program.SourceFiles() {
		if sourceFile == nil || sourceFile.IsDeclarationFile || program.IsSourceFileFromExternalLibrary(sourceFile) {
			continue
		}
		fileName := sourceFile.FileName().AsString()
		survey.files = append(survey.files, sourceFile)
		switch {
		case test_material.IsTestFile(fileName):
			survey.kinds[fileName] = testMaterialTest
		case isToolConfigurationFileName(fileName):
			survey.kinds[fileName] = testMaterialConfiguration
		}
	}

	// A module root is a file a framework or a tool loads by its name, a route or `instrumentation.ts`, so it is the
	// product's whatever imports it, and so is the folder holding it.
	roots := module_roots.Build(survey.projectRoot, survey.files)
	moduleRoots := map[string]bool{}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		if isRoot, _ := roots.IsRoot(fileName); isRoot && survey.kinds[fileName] == testMaterialProduct {
			moduleRoots[fileName] = true
		}
	}

	importers := survey.importers
	importReaches := map[string][]testMaterialReach{}
	besideStems := map[string]bool{}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		importReaches[fileName] = testMaterialImportReachesOf(program, sourceFile)
		for _, reach := range importReaches[fileName] {
			survey.imports[fileName] = append(survey.imports[fileName], reach.target)
			importers[reach.target] = append(importers[reach.target], fileName)
			if slices.Contains(testingRequireStaticRegistrationModules, reach.node.Text()) {
				survey.testModules[tspath.GetDirectoryPath(reach.target)] = true
			}
		}
		if stems, isTest := test_material.TestFileStems(fileName); isTest {
			// A test's subject sits where its `tests` folder does, `Run.ts` beside the `tests/` holding `Run.Test.ts`.
			for _, stem := range stems {
				besideStems[tspath.CombinePaths(testSubjectDirectory(survey.projectRoot, fileName), stem)] = true
			}
			for _, target := range survey.imports[fileName] {
				if slices.Contains(stems, test_material.SubjectFileStem(target)) {
					survey.ownTested[target] = true
				}
			}
		}
	}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		if besideStems[tspath.CombinePaths(
			tspath.GetDirectoryPath(fileName),
			test_material.SubjectFileStem(fileName),
		)] {
			survey.ownTested[fileName] = true
		}
	}

	// Test support, to a fixed point: a file whose every importer is a test or test support, with no test of its
	// own, since an entry point (a command, a route) is often imported by its own test alone, and never a module
	// root, which its loader runs whoever imports it, nor a file the product names in a path.
	for changed := true; changed; {
		changed = false
		for _, sourceFile := range survey.files {
			fileName := sourceFile.FileName().AsString()
			if survey.kinds[fileName] != testMaterialProduct || survey.ownTested[fileName] ||
				moduleRoots[fileName] || len(importers[fileName]) == 0 {
				continue
			}
			onlyTests := true
			for _, importer := range importers[fileName] {
				if kind := survey.kinds[importer]; kind != testMaterialTest && kind != testMaterialTestSupport {
					onlyTests = false
					break
				}
			}
			if onlyTests {
				survey.kinds[fileName] = testMaterialTestSupport
				changed = true
			}
		}
	}
	// A support file a product file names in a path is run by the product, a command its dispatcher loads by its
	// path, and so is everything only it imports (testMaterialSupportUnnamedByProduct). They are the product's, so
	// their imports hold the folders they land in as any product file's do, and their reaches are no test's.
	unnamed := testMaterialSupportUnnamedByProduct(survey)
	for fileName, kind := range survey.kinds {
		if kind == testMaterialTestSupport && !unnamed[fileName] {
			survey.kinds[fileName] = testMaterialProduct
		}
	}

	// What tests and their support reach, and the folders a test reaches, each a candidate. A test with no file of
	// its stem beside it is material itself, so the folders holding it are candidates too.
	candidates := map[string]bool{}
	testReaches := map[string][]testMaterialReach{}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		stems, isTest := test_material.TestFileStems(fileName)
		if !isTest || survey.hasSubjectBeside(fileName, stems) {
			continue
		}
		survey.materialTests[fileName] = true
		for directory := tspath.GetDirectoryPath(fileName); survey.isInsideProject(directory) &&
			!candidates[directory]; directory = tspath.GetDirectoryPath(directory) {
			candidates[directory] = true
		}
	}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		kind := survey.kinds[fileName]
		if kind != testMaterialTest && kind != testMaterialTestSupport {
			continue
		}
		reaches := testMaterialReachesOf(survey.projectRoot, sourceFile, importReaches[fileName])
		if kind == testMaterialTest {
			testReaches[fileName] = reaches
		}
		for _, reach := range reaches {
			if !survey.isInsideProject(reach.target) {
				// Only the project's folders are judged, and a path outside it, `/home/ahra/runs` in a test of a
				// runner, can name a mount that costs tens of milliseconds to ask about.
				continue
			}
			start := tspath.GetDirectoryPath(reach.target)
			if !reach.resolvedImport && survey.fileSystem.DirectoryExists(tspath.RootedDirectoryPath(reach.target)) {
				if reach.baseOnly || survey.contains(reach.target, fileName) {
					// A folder holding the reader is where it lives, read for its own neighbours or its module's,
					// never a folder of material, and a folder only built on is read through the longer paths.
					continue
				}
				survey.directoriesRead[reach.target] = true
				start = reach.target
			} else {
				survey.reachedByName[reach.target] = true
			}
			if kind != testMaterialTest {
				continue
			}
			// A folder is marked with every folder above it, so the climb stops at the first one marked.
			for directory := start; survey.isInsideProject(directory) && !candidates[directory]; directory =
				tspath.GetDirectoryPath(directory) {
				candidates[directory] = true
			}
		}
	}

	// A folder holding a file no test reaches, a test beside its subject among them, or a module root holds
	// something else. A folder is blocked with every folder above it, so the climb stops at the first one blocked.
	blocked := map[string]bool{}
	block := func(target string) {
		for directory := target; survey.isInsideProject(directory) && !blocked[directory]; directory =
			tspath.GetDirectoryPath(directory) {
			blocked[directory] = true
			delete(candidates, directory)
		}
	}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		if !moduleRoots[fileName] &&
			(survey.kinds[fileName] == testMaterialConfiguration || survey.reached(fileName)) {
			continue
		}
		block(tspath.GetDirectoryPath(fileName))
	}
	// A folder in another repository kept inside the project is that repository's to move.
	for candidate := range candidates {
		if !survey.isTestMaterialName(candidate) || survey.inOtherRepository(candidate) {
			delete(candidates, candidate)
		}
	}

	// A folder holding a test's subject is a module's; a folder whose every file is test material is material. Both
	// are asked before the product is read, since they leave a handful of folders where the program holds thousands
	// of files, and the product's reads are then looked for only by those folders' names.
	subjectFolders := survey.subjectFolders()
	for candidate := range candidates {
		if subjectFolders[candidate] || !survey.everyFileReached(candidate) {
			delete(candidates, candidate)
		}
	}

	// A folder the product reaches holds the product's, and so does every folder inside one it reads whole.
	productReadsFolder := func(folder string) {
		block(folder)
		for candidate := range candidates {
			if strings.HasPrefix(candidate, folder+"/") {
				delete(candidates, candidate)
			}
		}
	}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		if survey.kinds[fileName] != testMaterialProduct {
			continue
		}
		for _, target := range survey.imports[fileName] {
			block(target)
		}
	}
	readsOf := func(sourceFile *ast.SourceFile, names testMaterialCandidateNames) {
		fileName := sourceFile.FileName().AsString()
		if !names.mayName(sourceFile, candidates) {
			return
		}
		for _, reach := range testMaterialPathReachesOf(survey.projectRoot, sourceFile, nil) {
			if !survey.isInsideProject(reach.target) {
				continue
			}
			// A folder read whole is read at any depth, unless it holds the reader, the folder a file names to
			// find its neighbours, or is only built on, as for a test.
			if !reach.baseOnly && !survey.contains(reach.target, fileName) &&
				survey.fileSystem.DirectoryExists(tspath.RootedDirectoryPath(reach.target)) {
				productReadsFolder(reach.target)
			} else {
				block(reach.target)
			}
		}
		for _, folder := range testMaterialFoldersNamedBy(sourceFile, candidates, survey.projectRoot) {
			productReadsFolder(folder)
		}
	}
	// The product files near a candidate are read first, those in its parent's tree or above it, since a folder the
	// product reads is nearly always read from beside it; the rest of the product is then read only for the
	// candidates still standing, most often none. Each file silences a candidate by itself alone, so the order
	// changes nothing but the cost.
	if len(candidates) > 0 {
		near := testMaterialNearCandidates(candidates)
		names := testMaterialCandidateNamesOf(candidates)
		for _, sourceFile := range survey.files {
			if survey.kinds[sourceFile.FileName().AsString()] == testMaterialProduct && near.holds(sourceFile) {
				readsOf(sourceFile, names)
			}
		}
		if len(candidates) > 0 {
			names = testMaterialCandidateNamesOf(candidates)
			for _, sourceFile := range survey.files {
				if survey.kinds[sourceFile.FileName().AsString()] == testMaterialProduct && !near.holds(sourceFile) {
					readsOf(sourceFile, names)
				}
			}
		}
	}

	folders := &testMaterialFolders{
		set:          map[string]bool{},
		fileSet:      map[string]bool{},
		misplacedSet: map[string]bool{},
		renamed:      map[string]bool{},
		reaches:      testReaches,
	}
	for _, candidate := range slices.Sorted(maps.Keys(candidates)) {
		if _, inside := folders.folderOf(candidate); inside {
			continue
		}
		folders.reported = append(folders.reported, candidate)
		folders.set[candidate] = true
	}
	// A reported folder holding a test or a scenes file is a `tests` folder by another name, so it is renamed `tests`
	// where it sits rather than moved into one, `image-processing/test/` to `image-processing/tests/`. A test already
	// in a `tests` folder inside it is where it belongs, so it names no rename: the folder holding it moves as material
	// does.
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		if !test_material.IsTestFile(fileName) && !test_material.IsScenesFile(fileName) ||
			test_material.IsInTestsFolder(rule.PathFromRoot(survey.projectRoot, fileName), survey.routes) {
			continue
		}
		if folder, inside := folders.folderOf(fileName); inside {
			folders.renamed[folder] = true
		}
	}
	folders.misplaced = testMaterialMisplacedOf(survey, folders)
	for _, fileName := range folders.misplaced {
		folders.misplacedSet[fileName] = true
	}
	// A library's files are imported by other projects too, so its own program holds only some of their importers,
	// and a file only its tests import here may be another project's: the file half is an application's alone. A
	// scenes file or a fake only tests import is test support too, and is reported once, as the file it is.
	if options.ProjectKind != project_kind.Library {
		folders.files = slices.DeleteFunc(testMaterialSupportFilesOf(survey, folders), func(fileName string) bool {
			return folders.misplacedSet[fileName]
		})
	}
	for _, fileName := range folders.files {
		folders.fileSet[fileName] = true
	}
	return folders
}

// testMaterialMisplacedOf is the tests, scenes files and fakes kept outside a `tests` folder (Kirk's ruling of Dec 18,
// #2cmdxr0), each reported alone, at its start. A file is reported when all of these hold:
//
//   - It is a test (test_material.IsTestFile), a scenes file (test_material.IsScenesFile), or a fake, a file whose
//     name holds Fake or Stub as a whole word (isNamedFake), by its name alone: unlike test support, nothing about
//     who imports it decides, so a library's are judged as an application's are, a single fake among them.
//   - A fake sits outside Nexus's Test module (inTestModule), which builds tests for every project and ships its fakes,
//     `TestFake.ts`, as its product. The module is known by what its name resolves to, never by a folder's name.
//   - It sits in the project, in no `tests` folder, and outside the folders the rule never judges
//     (isTestMaterialName): node_modules, a folder a tool names with a dot, and Go's `testdata`.
//   - It sits outside every reported folder, which moves whole and is reported once as a folder.
//   - It sits in no other repository kept inside the project (inOtherRepository), whose tests are that repository's
//     to move.
func testMaterialMisplacedOf(survey *testMaterialSurvey, folders *testMaterialFolders) []string {
	var misplaced []string
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		if !strings.HasPrefix(fileName, survey.projectRoot+"/") {
			continue
		}
		if !test_material.IsTestFile(fileName) && !test_material.IsScenesFile(fileName) &&
			(!isNamedFake(fileName) || survey.inTestModule(fileName)) {
			continue
		}
		directory := tspath.GetDirectoryPath(fileName)
		// isTestMaterialName says no to a `tests` folder and everything inside one. A file at the project's root sits
		// in no folder, so in no `tests` folder either.
		if survey.isInsideProject(directory) && !survey.isTestMaterialName(directory) {
			continue
		}
		if _, inside := folders.folderOf(fileName); inside || survey.inOtherRepository(directory) {
			continue
		}
		misplaced = append(misplaced, fileName)
	}
	slices.Sort(misplaced)
	return misplaced
}

// testMaterialPathCallWords are the words a call's name holds when it takes a path: `join`, `projectPath`,
// `readFile`, `loadDirectory`.
var testMaterialPathCallWords = []string{
	"path", "join", "resolve", "dir", "file", "read", "open", "load", "glob", "url",
}

// testMaterialFoldersNamedBy is the candidate folders a product file names in a path it computes, so the rule cannot
// resolve it: `join(import.meta.dirname, 'clearance', name)`, `projectPath('modules', 'parity', 'repositories', name)`.
// A path is what the product reads at runtime, and a folder it reads is the product's, so only silence rides on this
// reading, never a finding. A literal names a folder when its segments hold the folder's name:
//
//   - alone, as an argument of a call whose name says it takes a path (testMaterialPathCallWords), from a file whose
//     folder holds the named folder's parent or sits inside it, so `.on('data', ...)` names nothing;
//   - after segments that end the folder's parent's path, `'parity/repositories'`, from a file near the folder as
//     above, or from anywhere when they spell the parent's whole path from the project root.
func testMaterialFoldersNamedBy(
	sourceFile *ast.SourceFile,
	candidates map[string]bool,
	projectRoot string,
) []string {
	directory := tspath.GetDirectoryPath(sourceFile.FileName().AsString())
	byName := map[string][]string{}
	for candidate := range candidates {
		byName[tspath.GetBaseFileName(candidate)] = append(byName[tspath.GetBaseFileName(candidate)], candidate)
	}
	near := func(folder string) bool {
		parent := tspath.GetDirectoryPath(folder)
		return directory == parent || strings.HasPrefix(directory, parent+"/") ||
			strings.HasPrefix(parent, directory+"/")
	}
	var named []string
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind != ast.KindStringLiteral && node.Kind != ast.KindNoSubstitutionTemplateLiteral {
			node.ForEachChild(visit)
			return false
		}
		segments := strings.Split(node.Text(), "/")
		for index, segment := range segments {
			for _, folder := range byName[segment] {
				var before []string
				for _, earlier := range segments[:index] {
					if earlier != "" && earlier != "." && earlier != ".." && !strings.ContainsAny(earlier, "*$") {
						before = append(before, earlier)
					}
				}
				parentSegments := strings.Split(
					strings.TrimPrefix(tspath.GetDirectoryPath(folder), projectRoot+"/"),
					"/",
				)
				switch {
				case len(segments) == 1:
					if testMaterialIsPathCallArgument(node) && near(folder) {
						named = append(named, folder)
					}
				case len(before) == 0:
					if near(folder) {
						named = append(named, folder)
					}
				case len(before) <= len(parentSegments) &&
					slices.Equal(before, parentSegments[len(parentSegments)-len(before):]):
					if len(before) == len(parentSegments) || near(folder) {
						named = append(named, folder)
					}
				}
			}
		}
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return named
}

// testMaterialIsPathCallArgument reports whether a literal is an argument of a call whose name says it takes a path.
func testMaterialIsPathCallArgument(literal *ast.Node) bool {
	parent := literal.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
		parent = parent.Parent
	}
	if parent == nil || parent.Kind != ast.KindCallExpression || parent.Expression() == literal {
		return false
	}
	name := strings.ToLower(testMaterialCalleeName(parent))
	for _, word := range testMaterialPathCallWords {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}
