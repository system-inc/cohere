package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// testMaterialSurvey is what the build reads of the program, gathered once.
type testMaterialSurvey struct {
	projectRoot string
	fileSystem  vfs.FS
	files       []*ast.SourceFile
	kinds       map[string]testMaterialFileKind
	imports     map[string][]string
	// importers are the files importing each file, the imports turned around.
	importers map[string][]string
	// reachedByName are the paths a test or test support names; directoriesRead are the folders one reads whole.
	reachedByName   map[string]bool
	directoriesRead map[string]bool
	// ownTested are the files a test is named for: one beside it of its stem, or one importing it by its stem.
	ownTested map[string]bool
	// materialTests are the tests with no file of their stem beside them: a test kept away from its subject, or one
	// of no single file, which is test material as a helper is.
	materialTests map[string]bool
	// stemsByFolder are the stems of the files in each folder hasSubjectBeside has read.
	stemsByFolder map[string]map[string]bool
	// otherRepositories are inOtherRepository's answers, by folder.
	otherRepositories map[string]bool
	// submodules are the folders the project's `.gitmodules` declares, absolute (testMaterialSubmodulesOf).
	submodules map[string]bool
	// routes are the `tests` folders Next serves as routes (rule.TestsRoutesOf), which are product, not tests folders.
	routes source_name.TestsRoutes
	// testModules are the folders holding Nexus's Test, absolute: each folder of a file an import of Test's modules
	// (testingRequireStaticRegistrationModules) resolves to, as nexus/testing-require-static-registration knows Test.
	testModules map[string]bool
}

// inTestModule reports whether a file sits in Nexus's Test module, a folder holding the Test an import of its module
// resolves to, or below one (testModules). The module is known by what the program resolves its name to, never by a
// folder named `test`, so a project's own `test/` is judged as any folder is, and Nexus's module keeps its place if its
// folder moves.
func (survey *testMaterialSurvey) inTestModule(fileName string) bool {
	for directory := tspath.GetDirectoryPath(fileName); survey.isInsideProject(directory); directory =
		tspath.GetDirectoryPath(directory) {
		if survey.testModules[directory] {
			return true
		}
	}
	return false
}

// isNamedFake reports whether a file's name holds Fake or Stub as a whole word (test_material.NamesFake), cut into
// words as file_name_words cuts a TypeScript name: `FakeClock.ts`, `stub-network.ts`, `Order.Stub.ts`. A generated
// file's name is its generator's, and file_name_words reads no words of it.
func isNamedFake(fileName string) bool {
	words, judged := file_name_words.Words(tspath.GetBaseFileName(fileName), file_name_words.LanguageTypeScript)
	return judged && test_material.NamesFake(words)
}

// isInsideProject reports whether a directory is strictly below the project root.
func (survey *testMaterialSurvey) isInsideProject(directory string) bool {
	return strings.HasPrefix(directory, survey.projectRoot+"/")
}

// contains reports whether path is folder or inside it.
func (survey *testMaterialSurvey) contains(folder string, path string) bool {
	return path == folder || strings.HasPrefix(path, folder+"/")
}

// hasSubjectBeside reports whether a file of one of a test's stems sits where the test's subject does
// (testSubjectDirectory): `Run.ts` beside the `tests/` holding `tests/Run.Test.ts`, whatever its extension, a program
// file or not. A test's stems end before its marker, so another test is never one: `Run.Node.Test.ts` has the stem
// `Run.node.test`. Each folder's stems are read once, since a folder of tests is asked once for each of them.
func (survey *testMaterialSurvey) hasSubjectBeside(testFile string, stems []string) bool {
	directory := testSubjectDirectory(survey.projectRoot, testFile)
	besideStems, read := survey.stemsByFolder[directory]
	if !read {
		besideStems = map[string]bool{}
		for _, name := range survey.fileSystem.GetAccessibleEntries(tspath.RootedDirectoryPath(directory)).Files {
			if !strings.HasPrefix(name, ".") {
				besideStems[test_material.SubjectFileStem(name)] = true
			}
		}
		survey.stemsByFolder[directory] = besideStems
	}
	for _, stem := range stems {
		if besideStems[stem] {
			return true
		}
	}
	return false
}

// inOtherRepository reports whether a directory is, or sits in, a folder below the project root holding a `.git`,
// a submodule's or a clone's, or one the project's `.gitmodules` declares, since a copied tree, a runner's job, can
// hold a submodule's files with no `.git` beside them. Each folder's answer is kept, so a folder is asked about once.
func (survey *testMaterialSurvey) inOtherRepository(directory string) bool {
	if !survey.isInsideProject(directory) {
		return false
	}
	if answer, asked := survey.otherRepositories[directory]; asked {
		return answer
	}
	marker := tspath.CombinePaths(directory, ".git")
	answer := survey.submodules[directory] ||
		survey.fileSystem.FileExists(tspath.RootedFilePath(marker)) ||
		survey.fileSystem.DirectoryExists(tspath.RootedDirectoryPath(marker)) ||
		survey.inOtherRepository(tspath.GetDirectoryPath(directory))
	survey.otherRepositories[directory] = answer
	return answer
}

// testMaterialSubmodulesOf is the folders the `.gitmodules` at the project root declares, each `path = ...` line's
// folder, absolute. A project with no `.gitmodules` declares none.
func testMaterialSubmodulesOf(fileSystem vfs.FS, projectRoot string) map[string]bool {
	submodules := map[string]bool{}
	contents, readable := fileSystem.ReadFile(tspath.RootedFilePath(tspath.CombinePaths(projectRoot, ".gitmodules")))
	if !readable {
		return submodules
	}
	for _, line := range strings.Split(contents, "\n") {
		key, value, assigned := strings.Cut(line, "=")
		if !assigned || text.TrimWhitespace(key) != "path" {
			continue
		}
		if folder := strings.Trim(text.TrimWhitespace(value), "/"); folder != "" {
			submodules[tspath.CombinePaths(projectRoot, folder)] = true
		}
	}
	return submodules
}

// reached reports whether a test or test support reaches a file, by its name or by reading a folder it sits in, or
// whether the file is itself a test kept away from its subject, which is test material without being reached.
func (survey *testMaterialSurvey) reached(fileName string) bool {
	if survey.reachedByName[fileName] || survey.materialTests[fileName] {
		return true
	}
	for directory := tspath.GetDirectoryPath(fileName); survey.isInsideProject(directory); directory =
		tspath.GetDirectoryPath(directory) {
		if survey.directoriesRead[directory] {
			return true
		}
	}
	return false
}

// isTestMaterialName reports whether a folder is one the rule judges: not `tests`, not inside a `tests` (a
// subfolder there is named for its contents), not inside node_modules or a folder whose name starts with a dot,
// which a tool names (`.github`, `.next`), and not Go's: a `testdata` beside a Go package's files, and everything
// below one, is the go tool's fixture folder, which Go keeps.
func (survey *testMaterialSurvey) isTestMaterialName(folder string) bool {
	if isInTestsFolder(survey.projectRoot, folder, survey.routes) {
		return false
	}
	relative := strings.TrimPrefix(folder, survey.projectRoot+"/")
	segments := strings.Split(relative, "/")
	for index, segment := range segments {
		if strings.HasPrefix(segment, ".") {
			return false
		}
		switch segment {
		case "node_modules":
			return false
		case "testdata":
			parent := survey.projectRoot
			if index > 0 {
				parent += "/" + strings.Join(segments[:index], "/")
			}
			entries := survey.fileSystem.GetAccessibleEntries(tspath.RootedDirectoryPath(parent))
			if slices.ContainsFunc(entries.Files, func(name string) bool { return strings.HasSuffix(name, ".go") }) {
				return false
			}
		}
	}
	return true
}

// subjectFolders are the folders holding a test's subject at any depth, indexed once, so a candidate is asked in one
// lookup rather than against every subject.
func (survey *testMaterialSurvey) subjectFolders() map[string]bool {
	folders := map[string]bool{}
	for fileName := range survey.ownTested {
		for directory := tspath.GetDirectoryPath(fileName); survey.isInsideProject(directory) &&
			!folders[directory]; directory = tspath.GetDirectoryPath(directory) {
			folders[directory] = true
		}
	}
	return folders
}

// everyFileReached reports whether folder holds a file and a test or test support reaches every file in it, at any
// depth. A folder a test names that holds nothing, one it creates as it runs or never touches, holds no material. A
// tool's configuration is read by its tool and need not be reached. A name starting with a dot is the system's or a
// tool's, a `.DS_Store` or a `.gitkeep`, never a fixture a test reads, and node_modules is never material.
func (survey *testMaterialSurvey) everyFileReached(folder string) bool {
	files, allReached := survey.filesReached(folder)
	return files > 0 && allReached
}

// filesReached counts the files in folder at any depth, and reports whether a test or test support reaches each, by
// everyFileReached's reading.
func (survey *testMaterialSurvey) filesReached(folder string) (int, bool) {
	entries := survey.fileSystem.GetAccessibleEntries(tspath.RootedDirectoryPath(folder))
	files := 0
	for _, name := range entries.Files {
		if strings.HasPrefix(name, ".") {
			continue
		}
		files++
		if !isToolConfigurationFileName(name) && !survey.reached(tspath.CombinePaths(folder, name)) {
			return files, false
		}
	}
	for _, name := range entries.Directories {
		if strings.HasPrefix(name, ".") {
			continue
		}
		if name == "node_modules" {
			return files, false
		}
		inside, allReached := survey.filesReached(tspath.CombinePaths(folder, name))
		files += inside
		if !allReached {
			return files, false
		}
	}
	return files, true
}
