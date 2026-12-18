// Package fixture is the absolute file name scan's control (TestTheAbsoluteFileNameScanNamesTheFixturesTests): every
// line marked `want` tests a source file's absolute name for text, and the scan must name the function the mark
// names; every other test here reads a path from the project root, a base name, or two absolute paths against each
// other, and the scan must say nothing of it.
package fixture

import (
	"crypto/sha256"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/next_configuration"
)

var testFolder = regexp.MustCompile(`/tests?/`)

// absoluteTests is each shape of the reviewer's bug: the file's absolute name tested for text, directly, through a
// local, through a field, through a helper's parameter and through its segments.
func absoluteTests(ruleContext rule.Context, other *ast.SourceFile, resolved rule.ResolvedModule) bool {
	fileName := ruleContext.SourceFile.FileName().AsString()
	directory := tspath.GetDirectoryPath(fileName)
	held := holder{name: string(other.FileName())}
	return strings.Contains(ruleContext.SourceFile.FileName().AsString(), "/tests/") || // want: strings.Contains
		strings.Contains(fileName, "/testing/") || // want: strings.Contains
		strings.HasPrefix(directory, "/source/router/") || // want: strings.HasPrefix
		strings.HasSuffix(fileName, "/pages/index.ts") || // want: strings.HasSuffix
		strings.Index(string(other.PathKey()), "/node_modules/") >= 0 || // want: strings.Index
		testFolder.MatchString(fileName) || // want: regexp.Regexp.MatchString
		testFolder.FindString(other.FileName().AsString()) != "" || // want: regexp.Regexp.FindString
		matched(path.Match("/app/*", fileName)) || // want: path.Match
		matched(filepath.Match("/app/*", held.name)) || // want: filepath.Match
		strings.Contains(resolved.ResolvedFileName, "/node_modules/") || // want: strings.Contains
		hasFolder(fileName, "/tests/") ||
		slices.Contains(strings.Split(fileName, "/"), "tests") || // want: slices.Contains
		segmentNamed(fileName) ||
		splitByHand(fileName) ||
		hasSegment(fileName, "tests")
}

// hasSegment compares each folder with the folder its caller asks after, as module_roots' hasPathSegment does.
func hasSegment(name string, wanted string) bool {
	for _, part := range strings.Split(name, "/") {
		if part == wanted { // want: ==
			return true
		}
	}
	return false
}

// splitByHand cuts the name's folders out between separators, as next_js's splitSegments does, and compares each.
func splitByHand(name string) bool {
	start := 0
	for index := 0; index <= len(name); index++ {
		if index == len(name) || name[index] == '/' {
			if name[start:index] == "app" { // want: ==
				return true
			}
			start = index + 1
		}
	}
	return false
}

// holder keeps a file name in a field, as a rule's walker does.
type holder struct {
	name string
}

// hasFolder is a helper handed the file's name by its caller.
func hasFolder(name string, folder string) bool {
	return strings.Contains(name, folder) // want: strings.Contains
}

// segmentNamed compares the name's segments one at a time.
func segmentNamed(name string) bool {
	for _, segment := range strings.Split(name, "/") {
		if segment == "tests" { // want: ==
			return true
		}
	}
	return false
}

func matched(match bool, _ error) bool { return match }

// rootedTests are the same tests on the path from the project root, and the tests every location reads alike: a
// base name, an extension, and a file name measured against the root.
func rootedTests(ruleContext rule.Context, other *ast.SourceFile) bool {
	fromRoot := ruleContext.FilePathFromRoot()
	root := rule.ProjectRoot(ruleContext.Program)
	otherFromRoot := rule.PathFromRoot(root, other.FileName().AsString())
	fileName := ruleContext.SourceFile.FileName().AsString()
	below, under := strings.CutPrefix(fileName, root+"/")
	return strings.Contains(ruleContext.FilePathFromRoot(), "/tests/") ||
		strings.Contains(fromRoot, "/testing/") ||
		strings.HasPrefix(fromRoot, "/source/router/") ||
		strings.HasSuffix(fromRoot, "/index.ts") ||
		strings.Index(otherFromRoot, "/node_modules/") >= 0 ||
		testFolder.MatchString(fromRoot) ||
		matched(path.Match("/app/*", fromRoot)) ||
		hasFolder(fromRoot, "/tests/") ||
		slices.Contains(strings.Split(otherFromRoot, "/"), "tests") ||
		strings.HasSuffix(fileName, ".test.ts") ||
		strings.HasSuffix(fileName, "/index.ts") ||
		hasExtension(fileName) ||
		tspath.GetBaseFileName(fileName) == "index.ts" ||
		path.Ext(fileName) == ".tsx" ||
		strings.HasPrefix(fileName, root) ||
		fileName[strings.LastIndex(fileName, "/")+1:] == "page.tsx" ||
		fileName == other.FileName().AsString() ||
		fileName != "" ||
		(under && strings.HasPrefix(below, "source/")) ||
		hasSegment(rule.PathFromRoot(root, fileName), "tests")
}

var extensions = []string{".tsx", ".mts"}

// hasExtension tests a suffix drawn from a list of constants, each within the base name.
func hasExtension(fileName string) bool {
	for _, extension := range extensions {
		if strings.HasSuffix(fileName, extension) {
			return true
		}
	}
	return false
}

// declaringRule matches its file's absolute name on purpose and declares ReadsFileLocation, so the findings cache keys
// it on where the project sits, and neither its own test nor its helper's is named.
var declaringRule = rule.Rule[rule.NoOptions]{
	Name:         "fixture/declaring",
	ProgramReads: rule.ReadsFileLocation,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fileName := ruleContext.SourceFile.FileName().AsString()
		_ = strings.HasPrefix(fileName, "/srv/") || locationTest(fileName)
		return nil
	},
}

// undeclaringRule is the same code without the flag, so both tests are named.
var undeclaringRule = rule.Rule[rule.NoOptions]{
	Name: "fixture/undeclaring",
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fileName := ruleContext.SourceFile.FileName().AsString()
		_ = strings.HasPrefix(fileName, "/srv/") || undeclaredLocationTest(fileName) // want: strings.HasPrefix
		return nil
	},
}

// keyingRule keys where the project sits in its program fingerprint, through next_configuration.ReactCompilerLocation,
// in place of ReadsFileLocation. The key models only next_configuration.ReactCompilerFor's matches, so a test of the
// file's absolute name anywhere else the rule reaches is named (#5esed6j).
var keyingRule = rule.Rule[rule.NoOptions]{
	Name:               "fixture/keying",
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: keyingFingerprint,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		_ = next_configuration.ReactCompilerFor(ruleContext.Program, ruleContext.SourceFile)
		_ = strings.Contains(ruleContext.SourceFile.FileName().AsString(), "/srv/") // want: strings.Contains
		return nil
	},
}

// keyingFingerprint is keyingRule's program fingerprint: the root, when ReactCompilerFor's answers turn on it.
func keyingFingerprint(program rule.Program, options rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return sha256.Sum256([]byte(next_configuration.ReactCompilerLocation(program)))
}

// locationTest is reached only from a rule declaring ReadsFileLocation.
func locationTest(name string) bool {
	return strings.Contains(name, "/sources/")
}

// undeclaredLocationTest is reached from a rule that does not declare it.
func undeclaredLocationTest(name string) bool {
	return strings.Contains(name, "/sources/") // want: strings.Contains
}

// installedPackageName reads the package below the last node_modules folder only once the program has said the
// compiler found the file by searching node_modules, so neither cut is named.
func installedPackageName(program rule.Program, file *ast.SourceFile) string {
	if program == nil || !program.IsSourceFileFromExternalLibrary(file) {
		return ""
	}
	fileName := file.FileName().AsString()
	return fileName[strings.LastIndex(fileName, "/node_modules/")+len("/node_modules/"):]
}

// guessedPackageName is the same cut with no answer from the program, and one taken before it asks, both named.
func guessedPackageName(program rule.Program, file *ast.SourceFile) string {
	fileName := file.FileName().AsString()
	if !strings.Contains(fileName, "/node_modules/") { // want: strings.Contains
		return ""
	}
	if program.IsSourceFileFromExternalLibrary(file) {
		return ""
	}
	return fileName[strings.LastIndex(fileName, "/node_modules/")+len("/node_modules/"):] // want: strings.LastIndex
}
