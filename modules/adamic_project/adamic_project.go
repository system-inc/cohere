// Package adamic_project is the one definition of an Adamic project file, Adamic.jsonc: which files a
// project compiles, which host its program runs on, and the compiler options the language fixes. The Adamic
// compiler and cohere both read a project through it, so the two never disagree on what one says.
//
// A project file is JSON with comments and trailing commas. It may set include, exclude, files, host and
// compilerOptions, and nothing else: no extends, no references, since a project is one file the language
// reads whole. Its compilerOptions are fixed by the language (FixedCompilerOptions), so a project may only
// repeat one at its fixed value. TsconfigJson writes the tsconfig.json cohere's TypeScript fork reads in its
// place.
//
// It is a module of its own, in cohere's modules/, with nothing beyond the standard library and the jsonc
// module beside it, so Adamic can require it by tag without requiring cohere's root module.
package adamic_project

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/system-inc/cohere/modules/jsonc"
)

// FileName is the name of a project's file, in the project's root directory.
const FileName = "Adamic.jsonc"

// SourceExtension is the extension of an Adamic source file. A .ts file is always a source too, read by
// TypeScript as its own, so a tsconfig.json names only this one in sourceExtensions.
const SourceExtension = ".a"

// A Host is what a project's program runs on, which sets the ambient types it compiles against. Its values
// are the file's own spelling of them.
type Host string

// Every host a project may name.
const (
	// HostStandalone is a program that runs on the language alone, with no ambient types. A project that
	// names no host has this one.
	HostStandalone Host = "standalone"
	// HostNode is a program that runs on Node, compiled against Node's types.
	HostNode Host = "node"
)

// defaultInclude is what a project that names neither include nor files compiles: every Adamic source file
// under its directory.
var defaultInclude = []string{"**/*" + SourceExtension}

// keys are the keys a project file may set.
var keys = []string{"include", "exclude", "files", "host", "compilerOptions"}

// Read reads the project file in a directory.
func Read(directory string) (Project, error) {
	contents, readError := os.ReadFile(filepath.Join(directory, FileName))
	if readError != nil {
		return Project{}, fmt.Errorf("reading the Adamic project: %w", readError)
	}
	return Parse(contents)
}

// Parse reads a project file's contents. A key it may not set, a host that isn't one, or a compiler option
// at anything but its fixed value is refused by name; when several are wrong, the first in sorted order is
// the one named, so the message is the same every time.
func Parse(contents []byte) (Project, error) {
	standardized, standardizeError := jsonc.Standardize(contents)
	if standardizeError != nil {
		return Project{}, fmt.Errorf("%s: %w", FileName, standardizeError)
	}
	members, membersError := jsonc.ObjectMembers(standardized, "the project")
	if membersError != nil {
		return Project{}, fmt.Errorf("%s: %w", FileName, membersError)
	}
	for _, key := range slices.Sorted(maps.Keys(members)) {
		if !slices.Contains(keys, key) {
			return Project{}, fmt.Errorf(
				"%s: %s is not a key of an Adamic project; it may set include, exclude, files, host and compilerOptions",
				FileName,
				key,
			)
		}
	}
	project := Project{Host: HostStandalone}
	if listError := decodeMember(members, "exclude", &project.Exclude); listError != nil {
		return Project{}, listError
	}
	if listError := decodeMember(members, "files", &project.Files); listError != nil {
		return Project{}, listError
	}
	if listError := decodeMember(members, "include", &project.Include); listError != nil {
		return Project{}, listError
	}
	_, setsInclude := members["include"]
	_, setsFiles := members["files"]
	if !setsInclude && !setsFiles {
		project.Include = slices.Clone(defaultInclude)
	}
	if hostError := decodeMember(members, "host", &project.Host); hostError != nil {
		return Project{}, hostError
	}
	if project.Host != HostStandalone && project.Host != HostNode {
		return Project{}, fmt.Errorf(
			"%s: host %q is not a host; it may be %q or %q",
			FileName,
			project.Host,
			HostStandalone,
			HostNode,
		)
	}
	if options, setsOptions := members["compilerOptions"]; setsOptions {
		if optionsError := checkCompilerOptions(options, project.Host); optionsError != nil {
			return Project{}, optionsError
		}
	}
	return project, nil
}

// decodeMember decodes a member of the project into a value, leaving the value as it is when the project
// doesn't set the member.
func decodeMember[Value any](members map[string]json.RawMessage, key string, value *Value) error {
	contents, isSet := members[key]
	if !isSet {
		return nil
	}
	if unmarshalError := json.Unmarshal(contents, value); unmarshalError != nil {
		return fmt.Errorf("%s: %s: %w", FileName, key, unmarshalError)
	}
	return nil
}
