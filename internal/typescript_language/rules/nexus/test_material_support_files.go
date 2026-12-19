package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// testMaterialSupportFilesOf is the test support kept beside the product, each file reported alone: a helper or a
// stand-in whose folder holds product, so no folder of it is ever material. A file is reported when all of these
// hold:
//
//   - It is test support, as the survey reads it to a fixed point: not a test, imported by at least one file, every
//     importer a test or test support, and no test of its own, so an entry point its own test alone imports is the
//     module's. A helper only another helper imports is test material as surely as the helper is, so a test need
//     not import it itself.
//   - No product file names it in a path (testMaterialSupportUnnamedByProduct), and none imports a file that does,
//     so a command a dispatcher runs by its path, `'modules/ai/AiCommandLineInterface.ts'`, is the product's, with
//     everything only it imports. The survey reads it so before the folders are judged, so such a file is never
//     test support here, and the folders its imports land in are the product's.
//   - It is a script the rule reports on, `.ts` or `.js` and their kin, since a finding sits in the file.
//   - It sits in the project, outside any `tests` folder and outside the folders the rule never judges
//     (isTestMaterialName), and outside every reported folder, which moves whole and is reported once as a folder.
//   - It sits in no other repository kept inside the project, a folder below the root holding its own `.git` or one
//     the project's `.gitmodules` declares (inOtherRepository): such a folder is a library other programs read as
//     well, so the importers this program holds are not all its readers. Nexus's `MonetaryDecimalTransformer.ts`,
//     which only its test imports in ahra, is Base's.
func testMaterialSupportFilesOf(survey *testMaterialSurvey, folders *testMaterialFolders) []string {
	var files []string
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		base := tspath.GetBaseFileName(fileName)
		if survey.kinds[fileName] != testMaterialTestSupport ||
			!test_material.IsTestScriptExtension(base[strings.LastIndexByte(base, '.')+1:]) ||
			!strings.HasPrefix(fileName, survey.projectRoot+"/") {
			continue
		}
		// A file at the project's root sits in no folder the rule could refuse to judge.
		if directory := tspath.GetDirectoryPath(fileName); survey.isInsideProject(directory) &&
			!survey.isTestMaterialName(directory) {
			continue
		}
		if _, inside := folders.folderOf(fileName); inside ||
			survey.inOtherRepository(tspath.GetDirectoryPath(fileName)) {
			continue
		}
		files = append(files, fileName)
	}
	slices.Sort(files)
	return files
}

// testMaterialSupportUnnamedByProduct is the test support no product file names in a path, read to a fixed point.
// A product file writing a support file's name as a whole path segment in a string or a template, between two of a
// quote, a backquote and a slash, reads it at runtime as surely as an import would, so the file is the product's, and
// so is every support file it alone imports, whose own text is then read as the product's. A name in a comment is
// prose, never a path. A tool's configuration names a test's setup file for its tool, so its text names nothing here.
//
// The reading leans on names, and only ever toward silence, as the folders' does (testMaterialFoldersNamedBy): a
// helper whose name the product writes for another reason, a log line spelling `Vectors.ts`, is left alone. A name is
// searched with its own extension and with `.js`, the spelling an ECMAScript module gives a TypeScript file's path.
func testMaterialSupportUnnamedByProduct(survey *testMaterialSurvey) map[string]bool {
	support := map[string]bool{}
	sources := map[string]*ast.SourceFile{}
	var toRead []*ast.SourceFile
	for _, sourceFile := range survey.files {
		fileName := sourceFile.FileName().AsString()
		sources[fileName] = sourceFile
		switch survey.kinds[fileName] {
		case testMaterialTestSupport:
			support[fileName] = true
		case testMaterialProduct:
			toRead = append(toRead, sourceFile)
		}
	}
	for len(toRead) > 0 && len(support) > 0 {
		names := testMaterialSupportNamesOf(support)
		var moved []string
		for _, sourceFile := range toRead {
			// The text is searched first, and only a file whose text holds a name has its literals read.
			if len(names.namedIn(sourceFile.Text())) == 0 {
				continue
			}
			for _, fileName := range names.namedInLiterals(sourceFile) {
				if support[fileName] {
					delete(support, fileName)
					moved = append(moved, fileName)
				}
			}
		}
		// A support file one of these imports has a product importer now, and leaves support in turn.
		for changed := len(moved) > 0; changed; {
			changed = false
			for fileName := range support {
				for _, importer := range survey.importers[fileName] {
					if survey.kinds[importer] != testMaterialTest && !support[importer] {
						delete(support, fileName)
						moved = append(moved, fileName)
						changed = true
						break
					}
				}
			}
		}
		toRead = toRead[:0]
		for _, fileName := range moved {
			toRead = append(toRead, sources[fileName])
		}
	}
	return support
}
