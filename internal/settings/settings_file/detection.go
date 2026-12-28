package settings_file

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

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
 * name reaches no module of ours, so the stranger keeps the detected sets and is never judged as one of ours.
 *
 * A library's own repository keeps no tsconfig that reaches itself, and is checked out inside the projects that
 * stand on it, where each nested repository is judged as a project of its own with its root as the project's
 * directory (#r1wsj43). So a row may recognize the project as the library itself (#c8hbhd2): by a marker, a module
 * only the library's tree holds at its root, exporting the row's name, with the directories the row names beside it,
 * or by an alias the enclosing project's tsconfig, the run's own, maps onto the nested repository's root. These rows
 * are tried first, under the same condition as the rest: only a settings file that leaves `extends` out, or names only
 * files in it, or none.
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

	// EnclosingDirectory is the run's own project, absolute, when this project is a repository nested in it that the
	// run loads, and empty for the run's own project and for a reader with no run. Its tsconfig is the one an
	// AliasRoot row asks, so with it empty no AliasRoot row matches.
	EnclosingDirectory string

	// TsconfigFiles are the tsconfig in ProjectDirectory and every file it extends, empty when there is none. They
	// decide where each specifier leads, so they are sources of the chain.
	TsconfigFiles []string

	// PackageJsonFile is the package.json in ProjectDirectory, absolute, when the recognized row gives sets beside its
	// own and the file exists. It decides which of them apply, so it is a source of the chain. Empty otherwise.
	PackageJsonFile string

	// digests is of the text read of each of inputs, by path.
	digests map[string][sha256.Size]byte

	// absent are those of inputs that weren't there to read.
	absent map[string]bool

	// treeInputs are the paths the tsconfig's parse looked for and didn't find, the markers and directories the Marker
	// rows looked for, and the enclosing tsconfig chain an AliasRoot row read (TreeInputs).
	treeInputs []string

	// lookedAt is whether each of treeInputs was there, for those a row looked at (WasThere).
	lookedAt map[string]bool

	// WrittenFiles are the files the project's settings file names in `extends`, as written, when it names only files:
	// they follow the recognized sets. Empty when it leaves `extends` out, or there is no settings file.
	WrittenFiles []string

	// Found is the library recognized, nil when none was.
	Found *Recognized
}

// inputs are the files the detection read that decide the sets: the tsconfig chain, which decides where each
// specifier leads, and the package.json that decides a row's beside sets, when one was read. The enclosing project's
// tsconfig chain, which decides what an alias maps onto, is not among them: it is another project's, and the run's
// program may be built from another tsconfig altogether (--tsconfig), so it is a TreeInput of the nested repository.
// The recognized module's bytes are not among them, a marker's included, since a library's code changes far more often
// than what it is, and keying on them would judge every file again on each edit to it. The caches key on the outcome
// instead, which row matched, the module it resolved and the beside sets that applied (Outcome), detected afresh every
// run. The markers and directories the Marker rows looked for are TreeInputs too, for the run cache of a nested
// repository, whose key holds no outcome.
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

// TreeInputs are the paths the tsconfig's parse looked for and didn't find (tsconfig_paths.Mapping.Missing), then the
// markers and directories the Marker rows looked for, and the enclosing project's tsconfig, every file it extends and
// every path its parse didn't find, that an AliasRoot row read, absolute, present or absent, in the table's order, up
// to the row that matched, and nil for no detection. Whether each is there, what a marker exports and where the
// enclosing tsconfig maps the alias decide those rows, so a cache whose key holds no outcome keys on these: a run under
// --tsconfig builds its program from another file, so nothing else declares the enclosing tsconfig for the nested
// repository. They are not among inputs: every reader of those reads them as settings files are read, and a marker is
// TypeScript, a directory has no bytes, and any of them may be absent.
func (detection *Detection) TreeInputs() []string {
	if detection == nil {
		return nil
	}
	return detection.treeInputs
}

// WasThere is whether path, one of TreeInputs, was there when a row looked at it, and whether any did: a row whose
// marker isn't there never looks at its directories. A record of the run says this rather than what is on disk by then,
// since the library was recognized by it.
func (detection *Detection) WasThere(path string) (isThere bool, isLookedAt bool) {
	isThere, isLookedAt = detection.lookedAt[path]
	return isThere, isLookedAt
}

// lookAt is statOrAbsent for one of the project's TreeInputs, its answer kept for WasThere.
func (detection *Detection) lookAt(path string, purpose string) (fs.FileInfo, error) {
	information, statError := statOrAbsent(path, purpose)
	if statError == nil {
		detection.keepLook(path, information != nil)
	}
	return information, statError
}

// addMissing adds the paths mapping's parse looked for and didn't find to TreeInputs.
func (detection *Detection) addMissing(mapping *tsconfig_paths.Mapping) {
	for _, path := range mapping.Missing {
		detection.treeInputs = append(detection.treeInputs, path)
		detection.keepLook(path, false)
	}
}

// keepLook keeps whether path was there, for WasThere.
func (detection *Detection) keepLook(path string, isThere bool) {
	if detection.lookedAt == nil {
		detection.lookedAt = map[string]bool{}
	}
	detection.lookedAt[path] = isThere
}

// Outcome is what the detection concluded, for a cache's key: the library recognized, how the row reached it, the
// module that recognized it, as a relative name whose form the caller decides, and each beside set that applied, or
// "none". A Marker row says `marker` before its module, and an AliasRoot row `alias`, the pattern and the directory
// it resolved to, so no two rows read alike even where they name one library and one file, and an edit to the
// enclosing project's `paths` that moves the alias moves the outcome of the repository it reached.
func (detection *Detection) Outcome(relative func(path string) string) string {
	if detection == nil || detection.Found == nil {
		return "none"
	}
	outcome := detection.Found.Recognition.Library + " "
	switch {
	case detection.Found.Recognition.Marker != "":
		outcome += "marker "
	case detection.Found.Recognition.AliasRoot != "":
		outcome += "alias " + detection.Found.Pattern + " "
	}
	outcome += relative(detection.Found.Module)
	for _, beside := range detection.Found.Beside {
		outcome += " " + beside.Set
	}
	return outcome
}

// Account is the sentence that says where the project's sets came from, for --verbose, --print-configuration and
// --explain: `extends cohere:react, ..., since @structure resolves NetworkService
// (libraries/structure/source/services/network/NetworkService.ts) and Cohere.ts names none`, with the package.json
// dependencies that gave a beside set named after the module, and the files the settings file names, when it names
// only files, listed after the sets they apply over. A Marker row says `since source/capabilities/Capability.ts
// exports defineCapability, and ...`, naming its directories after the export, and an AliasRoot row `since the
// enclosing project's tsconfig maps @nexus-project/* here, and ...`. Empty when no library was recognized.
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
	recognition := detection.Found.Recognition
	since := ""
	switch {
	case recognition.Marker != "":
		since = relativeTo(root, detection.Found.Module) + " exports " + recognition.Export
		if len(recognition.Directories) > 0 {
			areDirectories := " are directories"
			if len(recognition.Directories) == 1 {
				areDirectories = " is a directory"
			}
			since += " and " + strings.Join(recognition.Directories, " and ") + areDirectories
		}
		since += ","
	case recognition.AliasRoot != "":
		since = "the enclosing project's tsconfig maps " + detection.Found.Pattern + " here,"
	default:
		alias, _, _ := strings.Cut(recognition.Specifier, "/")
		since = alias + " resolves " + recognition.Export + " (" + relativeTo(root, detection.Found.Module) + ")"
	}
	dependencies := make([]string, 0, len(detection.Found.Beside))
	for _, beside := range detection.Found.Beside {
		dependencies = append(dependencies, beside.Dependency)
	}
	if len(dependencies) > 0 {
		since = strings.TrimSuffix(since, ",") + " and " + packageJsonFileName + " depends on " +
			strings.Join(dependencies, " and ") + ","
	}
	return fmt.Sprintf("extends %s, since %s and %s",
		strings.Join(append(detection.Found.Extends(), detection.WrittenFiles...), ", "), since, why)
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
// that has no project of its own to name, as the format walk and the Go census have none. enclosingDirectory is the
// run's own project when this one is a repository nested in it (Detection.EnclosingDirectory), and empty otherwise. A
// caller that has read the file asks only when it names no `extends`, or only files in it; settings_chain.ReadLayers is
// the one that decides.
func DetectionFor(settingsFile string, projectDirectory string, enclosingDirectory string) (*Detection, error) {
	detection := &Detection{
		SettingsFile:     filepath.Clean(settingsFile),
		ProjectDirectory: filepath.Clean(projectDirectory),
	}
	if projectDirectory == "" {
		detection.ProjectDirectory = filepath.Dir(detection.SettingsFile)
	}
	if enclosingDirectory != "" {
		detection.EnclosingDirectory = filepath.Clean(enclosingDirectory)
	}
	tsconfig := filepath.Join(detection.ProjectDirectory, TsconfigFileName)
	mapping, readError := tsconfig_paths.Read(tsconfig)
	if readError != nil {
		return nil, fmt.Errorf("reading %s to find the library %s stands on: %w", tsconfig, detection.SettingsFile,
			readError)
	}
	// A project with no tsconfig has no `paths`, and a nil mapping resolves nothing, so only a Marker row can match it.
	if mapping != nil {
		detection.TsconfigFiles = mapping.Files
		detection.digests = maps.Clone(mapping.Digests)
		detection.absent = mapping.Absent
		detection.addMissing(mapping)
	}
	for _, recognition := range Recognitions {
		var found *Recognized
		switch {
		case recognition.Marker != "":
			markerFound, markerError := detection.byMarker(recognition)
			if markerError != nil {
				return nil, markerError
			}
			found = markerFound
		case recognition.AliasRoot != "":
			aliasFound, aliasError := detection.byAliasRoot(recognition)
			if aliasError != nil {
				return nil, aliasError
			}
			found = aliasFound
		default:
			specifierFound, specifierError := bySpecifier(recognition, mapping)
			if specifierError != nil {
				return nil, specifierError
			}
			found = specifierFound
		}
		if found == nil {
			continue
		}
		detection.Found = found
		if len(recognition.Beside) == 0 {
			return detection, nil
		}
		packageJson := filepath.Join(detection.ProjectDirectory, packageJsonFileName)
		dependencies, digest, packageDependenciesError := packageDependencies(packageJson)
		if packageDependenciesError != nil {
			return nil, fmt.Errorf("reading %s to find the sets %s takes beside %s's: %w", packageJson,
				detection.SettingsFile, recognition.Library, packageDependenciesError)
		}
		if dependencies == nil {
			return detection, nil
		}
		detection.PackageJsonFile = packageJson
		if detection.digests == nil {
			detection.digests = map[string][sha256.Size]byte{}
		}
		detection.digests[packageJson] = digest
		for _, beside := range recognition.Beside {
			if dependencies[beside.Dependency] {
				detection.Found.Beside = append(detection.Found.Beside, beside)
			}
		}
		return detection, nil
	}
	return detection, nil
}

// bySpecifier is what a Specifier row recognizes through mapping, nil when its module is not reached or does not
// export the row's name as its kind. A module file that can't be looked at is refused rather than read as absent
// (statOrAbsent), as a tree row's marker is.
func bySpecifier(recognition Recognition, mapping *tsconfig_paths.Mapping) (*Recognized, error) {
	resolution, matched := mapping.Resolve(recognition.Specifier)
	if !matched {
		return nil, nil
	}
	module := ""
	for _, extension := range moduleExtensions {
		candidate := resolution.Path + extension
		information, statError := statOrAbsent(candidate,
			"to find whether the project's `paths` reach "+recognition.Library)
		if statError != nil {
			return nil, statError
		}
		if information != nil && information.Mode().IsRegular() {
			module = candidate
			break
		}
	}
	if module == "" {
		return nil, nil
	}
	exports, exportsNameError := exportsName(module, recognition.Export, recognition.Kind)
	if exportsNameError != nil || !exports {
		return nil, exportsNameError
	}
	return &Recognized{
		Recognition: recognition,
		Pattern:     resolution.Pattern,
		Target:      resolution.Target,
		Module:      module,
	}, nil
}

// byMarker is what a Marker row recognizes in the project's own directory, nil unless its marker is a file there
// that exports the row's name as its kind and every directory it names is one. Each path it looks at is added to the
// detection's TreeInputs first, whether or not it is there. A path that can't be looked at is refused rather than read
// as absent (statOrAbsent).
func (detection *Detection) byMarker(recognition Recognition) (*Recognized, error) {
	marker := filepath.Join(detection.ProjectDirectory, filepath.FromSlash(recognition.Marker))
	directories := make([]string, 0, len(recognition.Directories))
	for _, directory := range recognition.Directories {
		directories = append(directories, filepath.Join(detection.ProjectDirectory, filepath.FromSlash(directory)))
	}
	for _, path := range append([]string{marker}, directories...) {
		// Two rows of one library look at one directory, and it's one input.
		if !slices.Contains(detection.treeInputs, path) {
			detection.treeInputs = append(detection.treeInputs, path)
		}
	}
	information, statError := detection.lookAt(marker, ownRepositoryPurpose(recognition))
	if statError != nil || information == nil || !information.Mode().IsRegular() {
		return nil, statError
	}
	exports, exportsNameError := exportsName(marker, recognition.Export, recognition.Kind)
	if exportsNameError != nil || !exports {
		return nil, exportsNameError
	}
	for _, directory := range directories {
		directoryInformation, directoryStatError := detection.lookAt(directory, ownRepositoryPurpose(recognition))
		if directoryStatError != nil || directoryInformation == nil || !directoryInformation.IsDir() {
			return nil, directoryStatError
		}
	}
	return &Recognized{Recognition: recognition, Module: marker}, nil
}

// ownRepositoryPurpose is why a tree row looks at a path, which its refusal says.
func ownRepositoryPurpose(recognition Recognition) string {
	return "to find whether this is " + recognition.Library + "'s own repository"
}

// statOrAbsent is what is at path, nil when nothing is: the path is missing, or a directory above it is a file. Any
// other failure, a permission refused among them, is an error naming the path and purpose, why the row looked, never
// an absence, since reading a library's marker or module as absent would drop the project to the next row or the
// detected sets, which hold fewer of the library's rules, and the run would pass on what the library's set refuses.
func statOrAbsent(path string, purpose string) (fs.FileInfo, error) {
	information, statError := os.Stat(path)
	if errors.Is(statError, fs.ErrNotExist) || errors.Is(statError, syscall.ENOTDIR) {
		return nil, nil
	}
	if statError != nil {
		return nil, fmt.Errorf("looking at %s %s: %w", path, purpose, statError)
	}
	return information, nil
}

// byAliasRoot is what an AliasRoot row recognizes through the enclosing project's tsconfig, nil when there is no
// enclosing project or no tsconfig in it, or unless the pattern `<AliasRoot>/*` is the one module resolution picks for
// the alias and its first target resolves to this project's own directory. Only the run's own project is asked, never
// a repository between it and this one: the alias is how the run's program reaches the code, and the shared code
// mounted below another library is that library's to name.
func (detection *Detection) byAliasRoot(recognition Recognition) (*Recognized, error) {
	if detection.EnclosingDirectory == "" {
		return nil, nil
	}
	tsconfig := filepath.Join(detection.EnclosingDirectory, TsconfigFileName)
	mapping, readError := tsconfig_paths.Read(tsconfig)
	if readError != nil {
		return nil, fmt.Errorf("reading %s to find whether %s maps %s onto %s: %w", tsconfig,
			detection.EnclosingDirectory, recognition.AliasRoot, detection.ProjectDirectory, readError)
	}
	// The tsconfig whether or not it is there, since writing one can map the alias, and every file it extends.
	detection.treeInputs = append(detection.treeInputs, tsconfig)
	if mapping == nil {
		detection.keepLook(tsconfig, false)
	} else {
		detection.addMissing(mapping)
		for _, file := range mapping.Files {
			// One with neither answer changed under the parse, or was read by another spelling, and is left unsaid.
			if _, isRead := mapping.Digests[file]; isRead || mapping.Absent[file] {
				detection.keepLook(file, isRead)
			}
			if !slices.Contains(detection.treeInputs, file) {
				detection.treeInputs = append(detection.treeInputs, file)
			}
		}
	}
	// The alias with nothing after it: its `/*` pattern matches with the star empty, so the target names the directory
	// the alias maps onto rather than a file in it. A nil mapping resolves nothing.
	resolution, matched := mapping.Resolve(recognition.AliasRoot + "/")
	if !matched || resolution.Pattern != recognition.AliasRoot+"/*" ||
		!sameDirectory(resolution.Path, detection.ProjectDirectory) {
		return nil, nil
	}
	return &Recognized{
		Recognition: recognition,
		Pattern:     resolution.Pattern,
		Target:      resolution.Target,
		Module:      resolution.Path,
	}, nil
}

// sameDirectory reports whether two absolute paths name one directory, spelled alike or through symbolic links, as
// a tsconfig extended from node_modules writes its `paths` against the real path.
func sameDirectory(first string, second string) bool {
	if filepath.Clean(first) == filepath.Clean(second) {
		return true
	}
	firstReal, firstError := filepath.EvalSymlinks(first)
	secondReal, secondError := filepath.EvalSymlinks(second)
	return firstError == nil && secondError == nil && firstReal == secondReal
}

// packageDependencies is every package the package.json at path lists in `dependencies`, `devDependencies` or
// `peerDependencies`, by name, or nil when there is no file there. A file that can't be read or parsed is an error,
// never an empty list, so a broken package.json never reads as one that depends on nothing.
func packageDependencies(path string) (map[string]bool, [sha256.Size]byte, error) {
	contents, readError := os.ReadFile(path)
	if errors.Is(readError, fs.ErrNotExist) {
		return nil, [sha256.Size]byte{}, nil
	}
	if readError != nil {
		return nil, [sha256.Size]byte{}, readError
	}
	var manifest struct {
		Dependencies            map[string]json.RawMessage `json:"dependencies"`
		DevelopmentDependencies map[string]json.RawMessage `json:"devDependencies"`
		PeerDependencies        map[string]json.RawMessage `json:"peerDependencies"`
	}
	if decodeError := json.Unmarshal(contents, &manifest); decodeError != nil {
		return nil, [sha256.Size]byte{}, decodeError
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
	return dependencies, sha256.Sum256(contents), nil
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
