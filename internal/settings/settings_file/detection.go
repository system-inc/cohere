package settings_file

import (
	"bytes"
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
 * `extends`, or a project with no settings file, is given a recognized library's sets: a written `extends` is taken
 * whole, so an explicit choice always wins and the two are never merged. A stranger's alias of the same name reaches
 * no module of ours, so the stranger keeps the house stack and is never judged as one of ours.
 */

// Recognition is one row of the table: a module only one library has, the name it exports, and the sets a project
// whose `paths` reach that module gets.
type Recognition struct {
	// Library is the library's name, for the account a run gives.
	Library string

	// Specifier is the import that reaches the module, `@structure/source/services/network/NetworkService`, resolved
	// through the project's tsconfig `paths` and its first segment the alias the account names.
	Specifier string

	// Export is the name the module exports at its top level, a class, function, variable or named export.
	Export string

	// Extends is the sets the project gets, each a `cohere:` name, applied in order as a written `extends` list is.
	Extends []string
}

// Recognitions are tried in order, and the first whose module the project's `paths` reach, exporting its name, gives
// the project its sets. Structure before nexus, since Structure vendors nexus, so a project on Structure reaches both
// and Structure's row is the one that describes it. Each module is one its library has kept longest and a stranger's
// code of the same alias has no reason to hold.
var Recognitions = []Recognition{
	{
		Library:   "Structure",
		Specifier: "@structure/source/services/network/NetworkService",
		Export:    "NetworkService",
		Extends:   []string{"cohere:react", "cohere:next", "cohere:tailwind", "cohere:system-inc/structure"},
	},
	{
		Library:   "nexus",
		Specifier: "@nexus/source/capabilities/Capability",
		Export:    "defineCapability",
		Extends:   []string{"cohere:system-inc/base"},
	},
}

// moduleExtensions are the files a specifier's mapped path is tried as, in module resolution's order for a
// TypeScript import.
var moduleExtensions = []string{".ts", ".tsx", ".d.ts"}

// TsconfigFileName is the tsconfig a library is looked for through: the one beside the project's settings file, or at
// its root when it has none. Under --tsconfig naming another tsconfig, or --lint-config a settings file elsewhere, it
// is still this one, beside the settings file, since every reader of the settings knows the settings file's path and
// nothing else.
const TsconfigFileName = "tsconfig.json"

// Detection is what a project's own settings file that names no `extends` was looked up as: the tsconfig read, each
// module path a specifier led to that held no file, and the library recognized, if any.
type Detection struct {
	// SettingsFile is the project's settings file, absolute, whether or not it exists.
	SettingsFile string

	// TsconfigFiles are the tsconfig beside SettingsFile and every file it extends, empty when there is none. They
	// decide where each specifier leads, so they are sources of the chain.
	TsconfigFiles []string

	// Missed is each path a specifier's module was looked for at and not found, in the order tried: a module written at
	// one later changes what the project gets, so a run that replays keys on each by its absence.
	Missed []string

	// Found is the library recognized, nil when none was.
	Found *Recognized
}

// Recognized is the row that recognized a project's library, and how its module was reached.
type Recognized struct {
	Recognition Recognition

	// Pattern and Target are the tsconfig `paths` entry that led to the module, as written: `@structure/*` and its
	// first target.
	Pattern string
	Target  string

	// Module is the file that exports the row's name, absolute.
	Module string
}

// inputs are the files the detection read that decide which row matches: the tsconfig chain. The recognized module's
// bytes are not among them, since a library's code changes far more often than what it is, and keying on it would
// judge every file again on each edit; which row matched is keyed by the sets it gives, which are layers of the chain.
func (detection *Detection) inputs() []string {
	if detection == nil {
		return nil
	}
	return slices.Clone(detection.TsconfigFiles)
}

// Account is the sentence that says where the project's sets came from, for --verbose, --print-config and --explain:
// `extends cohere:react, ..., since Cohere.jsonc names none and @structure resolves NetworkService
// (libraries/structure/source/services/network/NetworkService.ts, through tsconfig.json's "@structure/*")`. Empty when
// no library was recognized.
func (detection *Detection) Account() string {
	if detection == nil || detection.Found == nil {
		return ""
	}
	root := filepath.Dir(detection.SettingsFile)
	settingsName := filepath.Base(detection.SettingsFile)
	why := settingsName + " names none"
	if _, statError := os.Stat(detection.SettingsFile); statError != nil {
		why = "there is no " + settingsName
	}
	alias, _, _ := strings.Cut(detection.Found.Recognition.Specifier, "/")
	return fmt.Sprintf("extends %s, since %s and %s resolves %s (%s, through %s's %q)",
		strings.Join(detection.Found.Recognition.Extends, ", "), why, alias, detection.Found.Recognition.Export,
		relativeTo(root, detection.Found.Module), TsconfigFileName, detection.Found.Pattern)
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
// the settings holds it, stands on, whether or not that file exists and whatever it says. A caller that has read the
// file asks only when it names no `extends`; ReadLayers is the one that decides.
func DetectionFor(settingsFile string) (*Detection, error) {
	detection := &Detection{SettingsFile: filepath.Clean(settingsFile)}
	tsconfig := filepath.Join(filepath.Dir(detection.SettingsFile), TsconfigFileName)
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
			detection.Missed = append(detection.Missed, candidate)
		}
		if module == "" {
			continue
		}
		exports, exportsNameError := exportsName(module, recognition.Export)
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
		return detection, nil
	}
	return detection, nil
}

// RunInputsOf is what a run that replays keys on beyond the chain's sources, for the settings file at path: the module
// that recognized the project's library, present, and each path a module was looked for at and not found, absent. A
// replay is answered only while the library is still what it was, and a module written where one was missed is
// noticed. Nil for both when the file names its own `extends`, or when its chain can't be read, which the run then
// fails on.
func RunInputsOf(path string) ([]string, []string) {
	var detection *Detection
	if _, statError := os.Stat(path); errors.Is(statError, fs.ErrNotExist) {
		// Ignored: a tsconfig that can't be read leaves nothing to key on, and the run's own read of the settings
		// reports it.
		detection, _ = DetectionFor(path)
	} else if layers, readLayersError := ReadLayers(path, nil); readLayersError == nil && len(layers) > 0 {
		detection = layers[len(layers)-1].Detection
	}
	if detection == nil {
		return nil, nil
	}
	var present []string
	if detection.Found != nil {
		present = []string{detection.Found.Module}
	}
	return present, detection.Missed
}

// exportAnswers are the answers exportsName has given this process, by module and name, each kept with the bytes it
// was read from: every reader of a project's settings asks, several times a run, so a module is parsed again only when
// it changes.
var exportAnswers = struct {
	mutex      sync.Mutex
	byQuestion map[exportQuestion]exportAnswer
}{byQuestion: map[exportQuestion]exportAnswer{}}

// exportQuestion is a module, absolute, and the name asked of it.
type exportQuestion struct {
	path string
	name string
}

// exportAnswer is whether the module exported the name, and the bytes it was read from.
type exportAnswer struct {
	contents []byte
	exports  bool
}

// exportsName reports whether the module at path exports name at its top level: `export class`, `export function`,
// an exported variable, interface, type, enum or namespace, or `export { name }` and `export { other as name }`. The
// file is parsed alone, with no program and no type information.
func exportsName(path string, name string) (bool, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return false, fmt.Errorf("reading %s to see whether it exports %s: %w", path, name, readError)
	}
	question := exportQuestion{path: path, name: name}
	exportAnswers.mutex.Lock()
	answer, answered := exportAnswers.byQuestion[question]
	exportAnswers.mutex.Unlock()
	if answered && bytes.Equal(answer.contents, contents) {
		return answer.exports, nil
	}
	exports := exportsNameIn(path, contents, name)
	exportAnswers.mutex.Lock()
	exportAnswers.byQuestion[question] = exportAnswer{contents: contents, exports: exports}
	exportAnswers.mutex.Unlock()
	return exports, nil
}

// exportsNameIn is exportsName on contents already read.
func exportsNameIn(path string, contents []byte, name string) bool {
	fileName := tspath.NormalizePath(path)
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName),
		PathKey:  tspath.PathKey(fileName),
	}, string(contents), core.GetScriptKindFromFileName(tspath.RootedFilePath(source_name.TreatedAs(fileName))))
	if sourceFile == nil || sourceFile.Statements == nil {
		return false
	}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindExportDeclaration {
			declaration := statement.AsExportDeclaration()
			if declaration.ExportClause == nil || declaration.ExportClause.Kind != ast.KindNamedExports {
				continue
			}
			elements := declaration.ExportClause.AsNamedExports().Elements
			if elements == nil {
				continue
			}
			for _, specifier := range elements.Nodes {
				if exported := specifier.Name(); exported != nil && exported.Text() == name {
					return true
				}
			}
			continue
		}
		if statement.ModifierFlags()&ast.ModifierFlagsExport == 0 {
			continue
		}
		if statement.Kind == ast.KindVariableStatement {
			list := statement.AsVariableStatement().DeclarationList
			if list == nil || list.AsVariableDeclarationList().Declarations == nil {
				continue
			}
			for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
				if declared := declaration.Name(); declared != nil && declared.Kind == ast.KindIdentifier &&
					declared.Text() == name {
					return true
				}
			}
			continue
		}
		if declared := statement.Name(); declared != nil && declared.Kind == ast.KindIdentifier &&
			declared.Text() == name {
			return true
		}
	}
	return false
}
