package nexus

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// testMaterialTestsFolder is the one name a folder of test material takes.
const testMaterialTestsFolder = "tests"

// testMaterialFileKind is what a file of the program is to the rule: a test, a file only tests import, a tool's
// configuration, or anything else, which is the product's.
type testMaterialFileKind uint8

const (
	testMaterialProduct testMaterialFileKind = iota
	testMaterialTest
	testMaterialTestSupport
	testMaterialConfiguration
)

// testMaterialFolders is the run's verdict: the folders holding only what tests read, outermost first, absolute.
type testMaterialFolders struct {
	reported []string
	set      map[string]bool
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

// testMaterialFoldersCache holds one verdict per program and project root, for the reason
// `boundary_no_project_theme_value.go` gives: the file cache is per file, the program does not exist at
// registration, and the verdict is a fact about the whole run.
var testMaterialFoldersCache struct {
	sync.Mutex
	program     rule.ProgramIdentity
	projectRoot string
	folders     *testMaterialFolders
}

// testMaterialFoldersOf returns the run's verdict, built on the first ask.
func testMaterialFoldersOf(program rule.Program, projectRoot string) *testMaterialFolders {
	testMaterialFoldersCache.Lock()
	defer testMaterialFoldersCache.Unlock()
	if testMaterialFoldersCache.folders != nil && testMaterialFoldersCache.program == program.Identity() &&
		testMaterialFoldersCache.projectRoot == projectRoot {
		return testMaterialFoldersCache.folders
	}
	folders := buildTestMaterialFolders(program, projectRoot)
	testMaterialFoldersCache.program = program.Identity()
	testMaterialFoldersCache.projectRoot = projectRoot
	testMaterialFoldersCache.folders = folders
	return folders
}

// buildTestMaterialFolders decides which folders hold only what tests read. See
// ConsistencyRequireTestMaterialInTestsFolder for the judgment; this is its order, cheapest first, so the file
// system is listed only for the few folders every other test has left standing.
func buildTestMaterialFolders(program rule.Program, projectRoot string) *testMaterialFolders {
	survey := &testMaterialSurvey{
		projectRoot:     strings.TrimSuffix(projectRoot, "/"),
		fileSystem:      program.FileSystem(),
		kinds:           map[string]testMaterialFileKind{},
		imports:         map[string][]string{},
		reachedByName:   map[string]bool{},
		directoriesRead: map[string]bool{},
		ownTested:       map[string]bool{},
		materialTests:   map[string]bool{},
	}
	for _, sourceFile := range program.SourceFiles() {
		if sourceFile == nil || sourceFile.IsDeclarationFile ||
			strings.Contains(sourceFile.FileName().AsString(), "/node_modules/") {
			continue
		}
		fileName := sourceFile.FileName().AsString()
		survey.files = append(survey.files, sourceFile)
		switch {
		case isTestFileName(fileName):
			survey.kinds[fileName] = testMaterialTest
		case isToolConfigurationFileName(fileName):
			survey.kinds[fileName] = testMaterialConfiguration
		}
	}

	importers := map[string][]string{}
	besideStems := map[string]bool{}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		for _, specifier := range sourceFile.Imports() {
			if specifier == nil || !ast.IsStringLiteralLike(specifier) {
				continue
			}
			resolved := program.ResolveModule(sourceFile, specifier)
			if !resolved.IsResolved() || resolved.IsExternalLibraryImport ||
				strings.Contains(resolved.ResolvedFileName, "/node_modules/") {
				continue
			}
			target := tspath.NormalizePath(resolved.ResolvedFileName)
			survey.imports[fileName] = append(survey.imports[fileName], target)
			importers[target] = append(importers[target], fileName)
		}
		if stems, isTest := testFileStems(fileName); isTest {
			for _, stem := range stems {
				besideStems[tspath.CombinePaths(tspath.GetDirectoryPath(fileName), stem)] = true
			}
			for _, target := range survey.imports[fileName] {
				if slices.Contains(stems, subjectFileStem(target)) {
					survey.ownTested[target] = true
				}
			}
		}
	}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		if besideStems[tspath.CombinePaths(tspath.GetDirectoryPath(fileName), subjectFileStem(fileName))] {
			survey.ownTested[fileName] = true
		}
	}

	// Test support, to a fixed point: a file whose every importer is a test or test support, with no test of its
	// own, since an entry point (a command, a route) is often imported by its own test alone.
	for changed := true; changed; {
		changed = false
		for _, sourceFile := range survey.files {
			fileName := sourceFile.FileName().AsString()
			if survey.kinds[fileName] != testMaterialProduct || survey.ownTested[fileName] ||
				len(importers[fileName]) == 0 {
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

	// What tests and their support reach, and the folders a test reaches, each a candidate. A test with no file of
	// its stem beside it is material itself, so the folders holding it are candidates too.
	candidates := map[string]bool{}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		stems, isTest := testFileStems(fileName)
		if !isTest || survey.hasSubjectBeside(fileName, stems) {
			continue
		}
		survey.materialTests[fileName] = true
		for directory := tspath.GetDirectoryPath(fileName); survey.isInsideProject(directory); directory =
			tspath.GetDirectoryPath(directory) {
			candidates[directory] = true
		}
	}
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		kind := survey.kinds[fileName]
		if kind != testMaterialTest && kind != testMaterialTestSupport {
			continue
		}
		for _, reach := range testMaterialReachesOf(program, sourceFile) {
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
			for directory := start; survey.isInsideProject(directory); directory = tspath.GetDirectoryPath(directory) {
				candidates[directory] = true
			}
		}
	}

	// A folder holding a file no test reaches, a test beside its subject among them, holds something else.
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		if survey.kinds[fileName] == testMaterialConfiguration || survey.reached(fileName) {
			continue
		}
		for directory := tspath.GetDirectoryPath(fileName); survey.isInsideProject(directory); directory =
			tspath.GetDirectoryPath(directory) {
			delete(candidates, directory)
		}
	}
	for candidate := range candidates {
		if !survey.isTestMaterialName(candidate) {
			delete(candidates, candidate)
		}
	}

	// A folder the product reaches holds the product's, and so does every folder inside one it reads whole.
	productReach := func(target string) {
		for directory := target; survey.isInsideProject(directory); directory = tspath.GetDirectoryPath(directory) {
			delete(candidates, directory)
		}
	}
	productReadsFolder := func(folder string) {
		productReach(folder)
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
			productReach(target)
		}
	}
	if len(candidates) > 0 {
		for _, sourceFile := range survey.files {
			fileName := sourceFile.FileName().AsString()
			if survey.kinds[fileName] != testMaterialProduct || !testMaterialMayName(sourceFile, candidates) {
				continue
			}
			for _, reach := range testMaterialPathReachesOf(sourceFile, nil) {
				// A folder read whole is read at any depth, unless it holds the reader, the folder a file names
				// to find its neighbours, or is only built on, as for a test.
				if !reach.baseOnly && !survey.contains(reach.target, fileName) &&
					survey.fileSystem.DirectoryExists(tspath.RootedDirectoryPath(reach.target)) {
					productReadsFolder(reach.target)
				} else {
					productReach(reach.target)
				}
			}
			for _, folder := range testMaterialFoldersNamedBy(sourceFile, candidates, survey.projectRoot) {
				productReadsFolder(folder)
			}
		}
	}

	// A folder holding a test's subject is a module's; a folder whose every file a test reaches is material.
	for candidate := range candidates {
		if survey.holdsASubject(candidate) || !survey.everyFileReached(candidate) {
			delete(candidates, candidate)
		}
	}

	folders := &testMaterialFolders{set: map[string]bool{}}
	for _, candidate := range slices.Sorted(maps.Keys(candidates)) {
		if _, inside := folders.folderOf(candidate); inside {
			continue
		}
		folders.reported = append(folders.reported, candidate)
		folders.set[candidate] = true
	}
	return folders
}

// testMaterialMayName reports whether a product file could name a path into a candidate folder: it sits inside one,
// or its text holds one's name, since a path from outside a folder passes through its name. Reading every
// product file's every literal would cost the rule a walk of the whole program to learn nothing for most.
func testMaterialMayName(sourceFile *ast.SourceFile, candidates map[string]bool) bool {
	fileName := sourceFile.FileName().AsString()
	text := sourceFile.Text()
	for candidate := range candidates {
		if strings.HasPrefix(fileName, candidate+"/") || strings.Contains(text, tspath.GetBaseFileName(candidate)) {
			return true
		}
	}
	return false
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
