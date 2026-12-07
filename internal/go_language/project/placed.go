package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/settings"
)

// Placed is one placed package (settings.PlacedPackage) resolved at a settings file's directory (#hkd0np1): its files
// on the disk, and the name each takes in the directory the package is placed at, which no disk holds.
type Placed struct {
	// Entry is the settings entry it was resolved from.
	Entry settings.PlacedPackage

	// ModuleDirectory is the module's directory, absolute, which the package's load runs in.
	ModuleDirectory string

	// Directory is the package's directory, ModuleDirectory and the entry's As, absolute.
	Directory string

	// Files are the package's files, sorted by their path on the disk.
	Files []PlacedFile

	// Missing is why the package's module can't be loaded, empty when it can: a module that isn't there, as a
	// submodule not checked out. Its files are then a gap the run names, never skipped in silence (NotCheckedPlaced).
	Missing string
}

// PlacedFile is one file of a placed package: its path on the disk, and the path go reads it at through the overlay.
type PlacedFile struct {
	Real    string
	Virtual string
}

// Label is how a record names the package: its module's directory and its own name, slash separated from the
// settings file's directory, as `cohere/adamic_lint_oracle`.
func (placed Placed) Label() string {
	return placed.Entry.Module + "/" + placed.Entry.As
}

// CheckedByPlaced is the project record's reason for a file a placed package holds, which the driver reads as a
// file checked, as it reads every reason opening with CheckedByBuildPrefix. The build type-checks and lints it, and
// nothing formats it, which the reason says, and the fix record names as formatting not checked (#wb98e07).
func CheckedByPlaced(placed Placed) string {
	return CheckedByBuildPrefix + "placed package " + placed.Label() + " build for types and lint, and not for " +
		"formatting"
}

// NotCheckedPlaced is the project record's reason for a file of a placed package that no build checks, why saying
// what kept it out (its module missing, a run that lints nothing, its own constraints), a gap the driver names.
func NotCheckedPlaced(placed Placed, why string) string {
	return "not checked: its placed package " + placed.Label() + " " + why
}

// Overlay is go's `-overlay` file for the package: each virtual name replaced by the file on the disk.
func (placed Placed) Overlay() ([]byte, error) {
	return json.Marshal(map[string]map[string]string{"Replace": RealNames(placed.Files)})
}

// RealNames is the one path map of files, a placed package's or a go flags overlay's (FlagsOverlay): each file's path
// on the disk by its virtual name, which a load of them is handed (load.Caching.FileNames), so every name it gives a
// file, a record's and a rule's, is the file's own.
func RealNames(files []PlacedFile) map[string]string {
	names := make(map[string]string, len(files))
	for _, file := range files {
		names[file.Virtual] = file.Real
	}
	return names
}

// ResolvePlaced resolves each of entries at directory, the settings file's directory: every pattern of its files must
// match some Go file, two entries may not place the same file, and the package's directory must not be on the disk,
// since cohere-go places the files there through an overlay alone and never writes the module's tree. Each file's
// virtual name opens with `placed` and its place in the sorted list, so two files with one name, every oracle.go,
// stay apart, and ends with `_placed`, so its name means nothing to go/build: its constraints are its build lines
// alone, judged alike by the description and by go list. A module with no go.mod is no refusal: the package says why
// it is Missing.
func ResolvePlaced(directory string, entries []settings.PlacedPackage) ([]Placed, error) {
	resolved := make([]Placed, 0, len(entries))
	owner := map[string]string{}
	for _, entry := range entries {
		placed := Placed{
			Entry:           entry,
			ModuleDirectory: filepath.Join(directory, filepath.FromSlash(entry.Module)),
		}
		placed.Directory = filepath.Join(placed.ModuleDirectory, entry.As)
		// A module that isn't there, a submodule not checked out among them, leaves the files a named gap rather than
		// refusing the run, so the rest of the project is still checked.
		if _, statError := os.Stat(filepath.Join(placed.ModuleDirectory, "go.mod")); statError != nil {
			placed.Missing = "compiles in " + entry.Module + ", which holds no go.mod"
		}
		if _, statError := os.Lstat(placed.Directory); !errors.Is(statError, fs.ErrNotExist) {
			return nil, fmt.Errorf("the placed package %s would be placed at %s, which is on the disk: cohere-go "+
				"places it through an overlay alone, so name another directory", placed.Label(), placed.Directory)
		}
		var reals []string
		for _, pattern := range entry.Files {
			matches, globError := filepath.Glob(filepath.Join(directory, filepath.FromSlash(pattern)))
			if globError != nil {
				return nil, fmt.Errorf("the placed package %s's pattern %q: %w", placed.Label(), pattern, globError)
			}
			matched := 0
			for _, match := range matches {
				information, statError := os.Lstat(match)
				if statError != nil || !information.Mode().IsRegular() || !strings.HasSuffix(match, ".go") {
					continue
				}
				matched++
				if !slices.Contains(reals, match) {
					reals = append(reals, match)
				}
			}
			if matched == 0 {
				return nil, fmt.Errorf("the placed package %s's pattern %q matches no Go file", placed.Label(),
					pattern)
			}
		}
		slices.Sort(reals)
		width := len(fmt.Sprint(len(reals)))
		for index, real := range reals {
			if other, taken := owner[real]; taken {
				return nil, fmt.Errorf("%s is placed twice, in %s and in %s", real, other, placed.Label())
			}
			owner[real] = placed.Label()
			// Opening with a word and ending with `_placed`, the name carries no meaning to go/build: none of
			// go's suffixes (a platform, an architecture, `_test`) and no `_` or `.` go ignores a file by, so a placed
			// linux.go or test.go is compiled as any file is, and the description judges the same name go list does.
			stem := strings.TrimSuffix(filepath.Base(real), ".go")
			virtual := filepath.Join(placed.Directory, fmt.Sprintf("placed%0*d_%s_placed.go", width, index, stem))
			placed.Files = append(placed.Files, PlacedFile{Real: real, Virtual: virtual})
		}
		resolved = append(resolved, placed)
	}
	return resolved, nil
}
