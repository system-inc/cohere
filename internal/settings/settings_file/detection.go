package settings_file

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"

	"github.com/system-inc/cohere/internal/settings/tsconfig_paths"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

/*
 * A project of ours names no sets (#v0bpjbt).
 *
 * cohere recognizes the library a project stands on by the library's own code, found through the project's tsconfig
 * `paths` as module resolution would find an import of it, the way the capability rules recognize what nexus exports.
 * A library carries none of its linter's configuration, so the table of what recognizes each library, and the sets
 * its projects get, is cohere's, beside the sets it ships. Only a project's own settings file that names no
 * `extends`, or names only files in it, or a project with no settings file, is given a recognized library's sets. The
 * files a project's `extends` names follow the sets, as if it had written the sets before them, since a file is the
 * project's own settings shared out of it, not a choice of sets. An `extends` that names any set, or none at all, is
 * taken whole, so an explicit choice of sets always wins and the two are never merged. A stranger's alias of the same
 * name reaches no module of ours, so the stranger keeps the house stack and is never judged as one of ours.
 *
 * A row may give a set beside its own that only some of its library's projects want, and then the project's
 * package.json, in its own directory, decides: the set applies when a dependency names its package. The code
 * would say so too, but the settings are read before any program is, by readers that never build one.
 */

// moduleExtensions are the files a specifier's mapped path is tried as, in module resolution's order for a
// TypeScript import written with no extension.
var moduleExtensions = []string{".ts", ".tsx"}

// TsconfigFileName is the tsconfig a library is looked for through: the one in the project's own directory, which is
// beside its settings file unless the project sits below its repository's root, whose Cohere.ts governs it
// (#r1wsj43). Under --tsconfig naming another tsconfig, or --lint-configuration a settings file elsewhere, it is still
// this one, in that directory, since every reader of the settings knows that directory and nothing more.
const TsconfigFileName = "tsconfig.json"

// packageJsonFileName is the manifest a row's beside sets are decided by, looked for in the project's own directory as
// the tsconfig is.
const packageJsonFileName = "package.json"

// Detection is what a project's own settings file that names no `extends`, or only files in it, was looked up as: the
// tsconfig read and the library recognized, if any.
type Detection struct {
	// SettingsFile is the project's settings file, absolute, whether or not it exists.
	SettingsFile string

	// ProjectDirectory is the project's own directory, absolute, the tsconfig and package.json a library is recognized
	// through are read in: SettingsFile's directory, or the project's below it when the project sits below its
	// repository's root (#r1wsj43).
	ProjectDirectory string

	// TsconfigFiles are the tsconfig in ProjectDirectory and every file it extends, empty when there is none. They
	// decide where each specifier leads, so they are sources of the chain.
	TsconfigFiles []string

	// PackageJsonFile is the package.json in ProjectDirectory, absolute, when the recognized row gives sets beside its
	// own and the file exists. It decides which of them apply, so it is a source of the chain. Empty otherwise.
	PackageJsonFile string

	// WrittenFiles are the files the project's settings file names in `extends`, as written, when it names only files:
	// they follow the recognized sets. Empty when it leaves `extends` out, or there is no settings file.
	WrittenFiles []string

	// Found is the library recognized, nil when none was.
	Found *Recognized
}

// inputs are the files the detection read that decide the sets: the tsconfig chain, which decides where each
// specifier leads, and the package.json that decides a row's beside sets, when one was read. The recognized module's
// bytes are not among them, since a library's code changes far more often than what it is, and keying on them would
// judge every file again on each edit to it. The caches key on the outcome instead, which row matched, the module it
// resolved and the beside sets that applied (Outcome), detected afresh every run.
func (detection *Detection) inputs() []string {
	if detection == nil {
		return nil
	}
	inputs := slices.Clone(detection.TsconfigFiles)
	if detection.PackageJsonFile != "" {
		inputs = append(inputs, detection.PackageJsonFile)
	}
	return inputs
}

// Outcome is what the detection concluded, for a cache's key: the library recognized, the module that recognized it,
// as a relative name whose form the caller decides, and each beside set that applied, or "none".
func (detection *Detection) Outcome(relative func(path string) string) string {
	if detection == nil || detection.Found == nil {
		return "none"
	}
	outcome := detection.Found.Recognition.Library + " " + relative(detection.Found.Module)
	for _, beside := range detection.Found.Beside {
		outcome += " " + beside.Set
	}
	return outcome
}

// Account is the sentence that says where the project's sets came from, for --verbose, --print-configuration and
// --explain: `extends cohere:react, ..., since @structure resolves NetworkService
// (libraries/structure/source/services/network/NetworkService.ts) and Cohere.ts names none`, with the package.json
// dependencies that gave a beside set named after the module, and the files the settings file names, when it names
// only files, listed after the sets they apply over. Empty when no library was recognized.
func (detection *Detection) Account() string {
	if detection == nil || detection.Found == nil {
		return ""
	}
	root := filepath.Dir(detection.SettingsFile)
	settingsName := filepath.Base(detection.SettingsFile)
	why := settingsName + " names none"
	if len(detection.WrittenFiles) > 0 {
		why = settingsName + " names only files"
	} else if _, statError := os.Stat(detection.SettingsFile); statError != nil {
		why = "there is no " + settingsName
	}
	alias, _, _ := strings.Cut(detection.Found.Recognition.Specifier, "/")
	dependencies := make([]string, 0, len(detection.Found.Beside))
	for _, beside := range detection.Found.Beside {
		dependencies = append(dependencies, beside.Dependency)
	}
	because := ""
	if len(dependencies) > 0 {
		because = " and " + packageJsonFileName + " depends on " + strings.Join(dependencies, " and ") + ","
	}
	return fmt.Sprintf("extends %s, since %s resolves %s (%s)%s and %s",
		strings.Join(append(detection.Found.Extends(), detection.WrittenFiles...), ", "), alias,
		detection.Found.Recognition.Export, relativeTo(root, detection.Found.Module), because, why)
}

// relativeTo is path from root, slash-separated, or path itself when it lies outside root.
func relativeTo(root string, path string) string {
	relative, relativePathError := filepath.Rel(root, path)
	if relativePathError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}

// DetectionFor looks up the library a project whose settings file is settingsFile, an absolute path as every reader of
// the settings holds it, stands on, whether or not that file exists and whatever it says. projectDirectory is the
// project's own directory, whose tsconfig and package.json it reads; empty means the settings file's own, for a reader
// that has no project of its own to name, as the format walk and the Go census have none. A caller that has read the
// file asks only when it names no `extends`, or only files in it; settings_chain.ReadLayers is the one that decides.
func DetectionFor(settingsFile string, projectDirectory string) (*Detection, error) {
	detection := &Detection{
		SettingsFile:     filepath.Clean(settingsFile),
		ProjectDirectory: filepath.Clean(projectDirectory),
	}
	if projectDirectory == "" {
		detection.ProjectDirectory = filepath.Dir(detection.SettingsFile)
	}
	tsconfig := filepath.Join(detection.ProjectDirectory, TsconfigFileName)
	mapping, readError := tsconfig_paths.Read(tsconfig)
	if readError != nil {
		return nil, fmt.Errorf("reading %s to find the library %s stands on: %w", tsconfig, detection.SettingsFile,
			readError)
	}
	if mapping == nil {
		return detection, nil
	}
	detection.TsconfigFiles = mapping.Files
	for _, recognition := range Recognitions {
		resolution, matched := mapping.Resolve(recognition.Specifier)
		if !matched {
			continue
		}
		module := ""
		for _, extension := range moduleExtensions {
			candidate := resolution.Path + extension
			if information, statError := os.Stat(candidate); statError == nil && information.Mode().IsRegular() {
				module = candidate
				break
			}
		}
		if module == "" {
			continue
		}
		exports, exportsNameError := exportsName(module, recognition.Export, recognition.Kind)
		if exportsNameError != nil {
			return nil, exportsNameError
		}
		if !exports {
			continue
		}
		detection.Found = &Recognized{
			Recognition: recognition,
			Pattern:     resolution.Pattern,
			Target:      resolution.Target,
			Module:      module,
		}
		if len(recognition.Beside) == 0 {
			return detection, nil
		}
		packageJson := filepath.Join(detection.ProjectDirectory, packageJsonFileName)
		dependencies, packageDependenciesError := packageDependencies(packageJson)
		if packageDependenciesError != nil {
			return nil, fmt.Errorf("reading %s to find the sets %s takes beside %s's: %w", packageJson,
				detection.SettingsFile, recognition.Library, packageDependenciesError)
		}
		if dependencies == nil {
			return detection, nil
		}
		detection.PackageJsonFile = packageJson
		for _, beside := range recognition.Beside {
			if dependencies[beside.Dependency] {
				detection.Found.Beside = append(detection.Found.Beside, beside)
			}
		}
		return detection, nil
	}
	return detection, nil
}

// packageDependencies is every package the package.json at path lists in `dependencies`, `devDependencies` or
// `peerDependencies`, by name, or nil when there is no file there. A file that can't be read or parsed is an error,
// never an empty list, so a broken package.json never reads as one that depends on nothing.
func packageDependencies(path string) (map[string]bool, error) {
	contents, readError := os.ReadFile(path)
	if errors.Is(readError, fs.ErrNotExist) {
		return nil, nil
	}
	if readError != nil {
		return nil, readError
	}
	var manifest struct {
		Dependencies            map[string]json.RawMessage `json:"dependencies"`
		DevelopmentDependencies map[string]json.RawMessage `json:"devDependencies"`
		PeerDependencies        map[string]json.RawMessage `json:"peerDependencies"`
	}
	if decodeError := json.Unmarshal(contents, &manifest); decodeError != nil {
		return nil, decodeError
	}
	dependencies := map[string]bool{}
	for _, listed := range []map[string]json.RawMessage{
		manifest.Dependencies,
		manifest.DevelopmentDependencies,
		manifest.PeerDependencies,
	} {
		for name := range listed {
			dependencies[name] = true
		}
	}
	return dependencies, nil
}

// exportAnswers are the answers exportsName has given this process, by module and name, each kept with the bytes it
// was read from: every reader of a project's settings asks, several times a run, so a module is parsed again only when
// it changes.
var exportAnswers = struct {
	mutex      sync.Mutex
	byQuestion map[exportQuestion]exportAnswer
}{byQuestion: map[exportQuestion]exportAnswer{}}

// exportQuestion is a module, absolute, and the name and kind asked of it.
type exportQuestion struct {
	path string
	name string
	kind ExportKind
}

// exportAnswer is whether the module exported the name, and the bytes it was read from.
type exportAnswer struct {
	contents []byte
	exports  bool
}

// exportsName reports whether the module at path exports a class or function, as kind says, named name at its top
// level: `export class name`, `export function name`, or a top-level declaration of that kind exported by
// `export { name }` or `export { local as name }`. The file is parsed alone, with no program and no checker, so a name
// re-exported from another module is not followed, and a variable holding a class is not one.
func exportsName(path string, name string, kind ExportKind) (bool, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return false, fmt.Errorf("reading %s to see whether it exports %s: %w", path, name, readError)
	}
	question := exportQuestion{path: path, name: name, kind: kind}
	exportAnswers.mutex.Lock()
	answer, answered := exportAnswers.byQuestion[question]
	exportAnswers.mutex.Unlock()
	if answered && bytes.Equal(answer.contents, contents) {
		return answer.exports, nil
	}
	exports := exportsNameIn(path, contents, name, kind)
	exportAnswers.mutex.Lock()
	exportAnswers.byQuestion[question] = exportAnswer{contents: contents, exports: exports}
	exportAnswers.mutex.Unlock()
	return exports, nil
}

// exportsNameIn is exportsName on contents already read.
func exportsNameIn(path string, contents []byte, name string, kind ExportKind) bool {
	fileName := tspath.NormalizePath(path)
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName),
		PathKey:  tspath.PathKey(fileName),
	}, string(contents), core.GetScriptKindFromFileName(tspath.RootedFilePath(source_name.TreatedAs(fileName))))
	if sourceFile == nil || sourceFile.Statements == nil {
		return false
	}
	declarationKind := ast.KindClassDeclaration
	if kind == ExportFunction {
		declarationKind = ast.KindFunctionDeclaration
	}
	// The top-level declarations of the kind, by name, and whether each is exported where it is declared.
	declared := map[string]bool{}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != declarationKind {
			continue
		}
		identifier := statement.Name()
		if identifier == nil || identifier.Kind != ast.KindIdentifier {
			continue
		}
		exported := statement.ModifierFlags()&ast.ModifierFlagsExport != 0 &&
			statement.ModifierFlags()&ast.ModifierFlagsDefault == 0
		if exported && identifier.Text() == name {
			return true
		}
		declared[identifier.Text()] = true
	}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindExportDeclaration {
			continue
		}
		declaration := statement.AsExportDeclaration()
		// `export { name } from './elsewhere'` names another module's binding, whose kind this parse can't see.
		if declaration.ModuleSpecifier != nil || declaration.ExportClause == nil ||
			declaration.ExportClause.Kind != ast.KindNamedExports {
			continue
		}
		elements := declaration.ExportClause.AsNamedExports().Elements
		if elements == nil {
			continue
		}
		for _, specifier := range elements.Nodes {
			exported := specifier.Name()
			if exported == nil || exported.Text() != name {
				continue
			}
			local := exported
			if propertyName := specifier.AsExportSpecifier().PropertyName; propertyName != nil {
				local = propertyName
			}
			if declared[local.Text()] {
				return true
			}
		}
	}
	return false
}
