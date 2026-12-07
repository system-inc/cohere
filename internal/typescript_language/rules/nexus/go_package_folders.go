package nexus

import (
	"crypto/sha256"
	"path"
	"slices"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/go_language/go_directories"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// goModuleFile marks a Go module's root.
const goModuleFile = "go.mod"

// goPackageFolders is what one program's file system says of the directories the folder rules ask about,
// nexus/consistency-require-separated-folder-words and nexus/consistency-require-kebab-case-folder-name: whether each
// is a Go package's folder, decided once for the run however many files, rules and workers ask, and each module's
// `ignore` directives, read once for the module.
type goPackageFolders struct {
	fileSystem vfs.FS

	mutex      sync.Mutex
	packages   map[string]bool
	directives map[string][]string
}

// goPackageFoldersByProgram holds the folders decided for one program, keyed on the program's identity, so the next
// run's program starts a fresh set rather than reading this one's, as no-html-link-for-pages' route models do. Both
// folder rules read the one set, since a folder is a Go package or not whichever rule asks.
var goPackageFoldersByProgram struct {
	sync.Mutex
	program rule.ProgramIdentity
	folders *goPackageFolders
}

// goPackageFoldersOf is program's goPackageFolders, made on the first ask in this program.
func goPackageFoldersOf(program rule.Program) *goPackageFolders {
	goPackageFoldersByProgram.Lock()
	defer goPackageFoldersByProgram.Unlock()
	if goPackageFoldersByProgram.folders == nil || goPackageFoldersByProgram.program != program.Identity() {
		goPackageFoldersByProgram.program = program.Identity()
		goPackageFoldersByProgram.folders = &goPackageFolders{
			fileSystem: program.FileSystem(),
			packages:   map[string]bool{},
			directives: map[string][]string{},
		}
	}
	return goPackageFoldersByProgram.folders
}

// isPackage reports whether directory, absolute and slash-separated, is a Go package's folder, as the Go side's census
// finds one: it holds a file go reads as source (go_directories.ReadsSource), and it is in the module of the nearest
// go.mod at or above it, through no directory that module's walk leaves out (go_directories.RoleOf). The nearest
// go.mod is the module's, as go decides which module a directory is in, so a module nested inside another owns its own
// folders. A folder whose Go files sit in no module is no package of any.
func (folders *goPackageFolders) isPackage(directory string) bool {
	folders.mutex.Lock()
	decided, known := folders.packages[directory]
	folders.mutex.Unlock()
	if known {
		return decided
	}
	decided = folders.decide(directory)
	folders.mutex.Lock()
	folders.packages[directory] = decided
	folders.mutex.Unlock()
	return decided
}

// decide is isPackage's reading of the tree, unremembered.
func (folders *goPackageFolders) decide(directory string) bool {
	entries := folders.fileSystem.GetAccessibleEntries(tspath.RootedDirectoryPath(directory))
	if !slices.ContainsFunc(entries.Files, go_directories.ReadsSource) {
		return false
	}
	moduleRoot, inModule := folders.moduleRoot(directory)
	if !inModule {
		return false
	}
	if moduleRoot == directory {
		return true
	}
	directives := folders.ignoreDirectives(moduleRoot)
	moduleRelative := strings.TrimPrefix(directory, strings.TrimSuffix(moduleRoot, "/")+"/")
	// Each directory from the module's root down to this one, as the census's walk enters them: one the walk never
	// enters holds no package of the module, nor does anything below it.
	for end := 0; end >= 0; {
		next := strings.IndexByte(moduleRelative[end:], '/')
		entered := moduleRelative
		if next >= 0 {
			entered = moduleRelative[:end+next]
			end += next + 1
		} else {
			end = -1
		}
		role := go_directories.RoleOf(entered, directives, func(name string) bool {
			held := path.Join(moduleRoot, entered, name)
			return folders.fileSystem.FileExists(tspath.RootedFilePath(held)) ||
				folders.fileSystem.DirectoryExists(tspath.RootedDirectoryPath(held))
		})
		if role == go_directories.NotPartOfModule {
			return false
		}
	}
	return true
}

// moduleRoot is the nearest directory at or above directory that holds a go.mod, and false when none does.
func (folders *goPackageFolders) moduleRoot(directory string) (string, bool) {
	for current := directory; ; {
		if folders.fileSystem.FileExists(tspath.RootedFilePath(path.Join(current, goModuleFile))) {
			return current, true
		}
		// The file system's root is its own parent, and a drive's letter alone has a parent of ".".
		parent := path.Dir(current)
		if parent == current || parent == "." {
			return "", false
		}
		current = parent
	}
}

// ignoreDirectives is the paths the go.mod at moduleRoot names in `ignore` directives, read leniently as go reads a
// go.mod's other directives for the module's path, as the census reads them. A go.mod that does not parse names none
// here: the Go side's run reads the same file, and fails on it by name.
func (folders *goPackageFolders) ignoreDirectives(moduleRoot string) []string {
	folders.mutex.Lock()
	directives, read := folders.directives[moduleRoot]
	folders.mutex.Unlock()
	if read {
		return directives
	}
	goModPath := path.Join(moduleRoot, goModuleFile)
	if contents, readable := folders.fileSystem.ReadFile(tspath.RootedFilePath(goModPath)); readable {
		if goMod, parseError := modfile.ParseLax(goModPath, []byte(contents), nil); parseError == nil {
			for _, ignore := range goMod.Ignore {
				directives = append(directives, ignore.Path)
			}
		}
	}
	folders.mutex.Lock()
	folders.directives[moduleRoot] = directives
	folders.mutex.Unlock()
	return directives
}

// outermostFolderFinding is how a folder rule names the folder it reports in a file's path: the folders between the
// project root and the file, outermost first, the index of the outermost one it reports, and false when it reports
// none. Whether that folder or one above it is a Go package is asked after (inGoPackage), since only a file that would
// be reported needs the tree read.
type outermostFolderFinding func(projectRoot string, fileName string) ([]string, int, bool)

// inGoPackage reports whether any of folders, each a folder between projectRoot and a file, outermost first, is a Go
// package's folder, which makes every folder from it down Go's to name. A harness that parses a file alone hands no
// program, and so no tree a Go module could stand in, and nothing is a package then.
func inGoPackage(program rule.Program, projectRoot string, folders []string) bool {
	if program == nil {
		return false
	}
	goPackages := goPackageFoldersOf(program)
	for _, directory := range enclosingDirectories(projectRoot, folders) {
		if goPackages.isPackage(directory) {
			return true
		}
	}
	return false
}

// enclosingDirectories are the absolute directories of folders, each a folder between projectRoot and a file,
// outermost first.
func enclosingDirectories(projectRoot string, folders []string) []string {
	directories := make([]string, len(folders))
	directory := strings.TrimSuffix(projectRoot, "/")
	for index, folder := range folders {
		directory += "/" + folder
		directories[index] = directory
	}
	return directories
}

// goPackageFingerprint is a folder rule's program fingerprint: the Go packages among the directories a verdict can
// read, each named relative to the run's directory (rule.FingerprintPath), sorted. A file's verdict reads its own path
// and whether each folder down to the one the rule would report (outermost) is a Go package, so the fingerprint holds
// every such folder that is one, over every file of the program. A folder becoming a package or ceasing to be one, as a
// go.mod or a Go file comes or goes, moves it, and an edit that changes no such folder leaves it, so the findings cache
// replays across it. Each directory holding program files is judged once, since its files share their folders.
//
// Each rule hands it the program from a named fingerprint of its own, which the guard on program reads follows.
func goPackageFingerprint(
	program rule.Program,
	options rule.Given[ProjectRootOptions],
	outermost outermostFolderFinding,
) [sha256.Size]byte {
	hash := sha256.New()
	if settings, configured := options.Read(); configured {
		goPackages := goPackageFoldersOf(program)
		judged := map[string]bool{}
		var packages []string
		for _, sourceFile := range program.SourceFiles() {
			fileName := sourceFile.FileName().AsString()
			if judged[path.Dir(fileName)] {
				continue
			}
			judged[path.Dir(fileName)] = true
			folders, index, reported := outermost(settings.ProjectRoot, fileName)
			if !reported {
				continue
			}
			for _, directory := range enclosingDirectories(settings.ProjectRoot, folders[:index+1]) {
				if goPackages.isPackage(directory) {
					packages = append(packages, rule.FingerprintPath(program, directory))
				}
			}
		}
		slices.Sort(packages)
		for _, directory := range slices.Compact(packages) {
			hash.Write([]byte(directory))
			hash.Write([]byte{0})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
