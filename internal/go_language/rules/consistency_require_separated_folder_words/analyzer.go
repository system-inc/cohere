// Package consistency_require_separated_folder_words is the Go engine's rule that the words in a package's folder
// name are separated by underscores, never run together: go_engine, not goengine.
//
// A mind reading cold reads format_options at a glance and has to stop and parse formatoptions, and a folder's name
// is read before anything in it, on every import line and every path. The rule reads the package's folder, the last
// element of its import path below the module root, and its package clause where the clause differs from the folder
// and is not main. A name is judged one underscore-separated part at a time by internal/text_rules/folder_words, the
// judgment TypeScript's nexus/consistency-require-separated-folder-words reads too: a part that is a word passes, and a
// part that splits into two or more words is the finding, with the split as the spelling it asks for. The words are
// policy's, so a word the lists lack is a reviewed change to policy, never a carve-out here.
//
// A folder is judged once, not once per package in it (#zmryat5): a folder holding package x and its external test
// package x_test reports from x, and from x_test only where the build compiles no file of x, which the checker hands
// the x_test pass under rule.FolderPackage. The defect is the folder's name, and one rename fixes it.
//
// testdata and vendor folders are never judged, since the engine never loads a package inside either. A package at
// its module's root is not judged by its folder, whose name is the module's (typescript-go's tsoptions shim is one).
// A finding in a file that declares itself `cohere:copied` is withheld by the engine, not the rule, as each of our own
// rules' findings is there, so a copied package such as x/tools' analysistest needs nothing. A project's own name the
// lists lack, such as staticcheck's or the micromark library's, is a word: it joins policy/AddedWords.txt with its
// reason, and every engine reads it. Any other folder that keeps another project's name that is no word, such as the
// external tests beside x/tools' driverutil, keeps it through our suppression, a file-ignore in the file the finding is
// at. The finding sits at that file's start, about the file's place rather than any line of it, and a line directive
// covers only the line after it, so none can sit above the first:
//
//	//cohere:file-ignore consistency-require-separated-folder-words x/tools' driverutil, the package this one copies
//
// The rule knows no mirror itself, so the reason lives beside the name it excuses, and one that withholds nothing is
// a cohere-go/consistency-no-unused-ignore finding.
package consistency_require_separated_folder_words

import (
	"go/ast"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/cgo_translation"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/text_rules/folder_words"
	"github.com/system-inc/cohere/policy"
)

// Name is what a finding of this rule prints.
const Name = "cohere-go/consistency-require-separated-folder-words"

// Analyzer runs the rule over one package.
var Analyzer = &analysis.Analyzer{
	Name: "consistency_require_separated_folder_words",
	Doc: "Flags a package whose folder, the last element of its import path below its module root, runs two or more " +
		"words together, or whose package clause does where it differs from the folder and is not main, once per " +
		"package in its first file by name that is neither a test nor generated: a folder at the file's start, and " +
		"a clause on the clause. A folder is reported once: an external test package leaves it to the package it " +
		"tests wherever the build compiles a file of that package.",
	Run: run,
}

// Rule is this rule's entry in the Go engine's registry. It reads the import path, the file names and the package
// clause, all of which a load has before any type is checked, so it reads no type information.
var Rule = rule.Rule{Name: Name, Origin: rule.OriginOwn, TypeAware: false, Analyzer: Analyzer}

var runTogetherFolderMessage = policy.MessageOf(Name, "runTogetherFolder")

var runTogetherPackageNameMessage = policy.MessageOf(Name, "runTogetherPackageName")

// externalTestSuffix ends the import path and the package clause of an external test package.
const externalTestSuffix = "_test"

// testFileSuffix ends the name of every file go test builds and go build leaves out.
const testFileSuffix = "_test.go"

// mainPackageName is the clause of a command, which names no folder and is never renamed.
const mainPackageName = "main"

// goSpelling separates a name's words with the underscore alone, the one separator a package clause may hold, so a
// folder and its clause are cut into the same parts and a split of either is spelled as the other would be.
var goSpelling = folder_words.Spelling{Separators: "_", Joiner: "_"}

func run(pass *analysis.Pass) (any, error) {
	file := reportedFile(pass)
	if file == nil {
		return nil, nil
	}
	folder, folderJudged := packageFolder(pass)
	// Renaming the folder is the moment to rename a clause that runs together too, so a package whose folder is a
	// finding is reported once, for the folder, as consistency-no-utils-folder does.
	if folderJudged {
		if replacement, runTogether := folder_words.Separated(folder, goSpelling); runTogether {
			if !folderReportedByItsPackage(pass) {
				reportFolder(pass, file, map[string]string{"folder": folder, "replacement": replacement})
			}
			return nil, nil
		}
	}
	clause := file.Name.Name
	if strings.TrimSuffix(clause, externalTestSuffix) == folder || clause == mainPackageName {
		return nil, nil
	}
	if replacement, runTogether := folder_words.Separated(clause, goSpelling); runTogether {
		reportPackageName(pass, file, map[string]string{"package": clause, "replacement": replacement})
	}
	return nil, nil
}

// packageFolder is the package's folder, the last element of its import path, read from the import path rather than
// from a file's path, which for a cgo package is a translation in the build cache. An external test package's path is
// its folder's with _test after it, so the suffix is trimmed and the folder judged as the package it tests is. The
// folder is not judged when the package is its module's root, whose name is the module's and nobody's to rename from
// inside it; the folder is still returned, so the clause is compared with it. Where the pass has no module, as in
// analysistest's `GOPATH` layout, the import path is already relative to its root.
func packageFolder(pass *analysis.Pass) (string, bool) {
	importPath := pass.Pkg.Path()
	if strings.HasSuffix(pass.Pkg.Name(), externalTestSuffix) {
		importPath = strings.TrimSuffix(importPath, externalTestSuffix)
	}
	isModuleRoot := pass.Module != nil && pass.Module.Path != "" && importPath == pass.Module.Path
	return path.Base(importPath), !isModuleRoot
}

// folderReportedByItsPackage is whether an external test package's folder is reported by the package it tests, which
// is so when this build compiles a file of that package (rule.FolderPackage): a folder is one folder, and its one
// finding sits with the package a reader opens it for. A pass that is no external test package reports its own folder,
// and so does one whose host hands it no bit, so a folder is never left unjudged.
func folderReportedByItsPackage(pass *analysis.Pass) bool {
	if !strings.HasSuffix(pass.Pkg.Name(), externalTestSuffix) {
		return false
	}
	holds, known := rule.FolderHoldsPackage(pass)
	return known && holds
}

// reportedFile is the file the package's one finding is at: the first by base name that is neither a test nor
// generated, so the finding sits in the source a reader opens first and a directive excusing it has one home, or the
// first of all when every file is one or the other, as in an external test package. The name is the file's own, read
// at its start, which no //line directive reaches, so the order is by the name the finding prints, and it is compared
// whole, so the order is the same on every run and machine.
func reportedFile(pass *analysis.Pass) *ast.File {
	if len(pass.Files) == 0 {
		return nil
	}
	files := slices.Clone(pass.Files)
	slices.SortStableFunc(files, func(left *ast.File, right *ast.File) int {
		return strings.Compare(baseName(pass, left), baseName(pass, right))
	})
	for _, file := range files {
		if !strings.HasSuffix(baseName(pass, file), testFileSuffix) && !ast.IsGenerated(file) {
			return file
		}
	}
	return files[0]
}

// baseName is the name of file without its folder, read at its start, where the folder finding prints.
func baseName(pass *analysis.Pass, file *ast.File) string {
	return filepath.Base(cgo_translation.WrittenName(pass.Fset.File(file.FileStart)))
}

// reportFolder flags file at its start, a point rather than a range, since the finding is about the folder the
// file sits in and no text inside the file is to blame, as every engine's folder finding and
// consistency-no-utils-folder's are.
func reportFolder(pass *analysis.Pass, file *ast.File, values map[string]string) {
	pass.Report(analysis.Diagnostic{
		Pos:      file.FileStart,
		End:      file.FileStart,
		Category: runTogetherFolderMessage.Id,
		Message:  runTogetherFolderMessage.Render(values),
	})
}

// reportPackageName flags the package clause from its `package` keyword to the end of its name, since the finding is
// about the name the clause gives the package, which is text in the file a reader renames.
func reportPackageName(pass *analysis.Pass, file *ast.File, values map[string]string) {
	pass.Report(analysis.Diagnostic{
		Pos:      file.Package,
		End:      file.Name.End(),
		Category: runTogetherPackageNameMessage.Id,
		Message:  runTogetherPackageNameMessage.Render(values),
	})
}
