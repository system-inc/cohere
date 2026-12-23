// Package typescript_timing_project is the TypeScript project a landing times cohere on (#tsspeed). It is generated
// rather than kept, so no repository is copied to a landing's Mac, and it is the same bytes on every machine: nothing
// here reads a clock, a random source or a map's order, and Digest names those bytes, so two landings compare their
// times only over the same project.
//
// The project is modules alike in kind and unlike in detail (module). Each has a record, a store, a service, a summary,
// a schema, a report, a hook, two components and a page, whose fields, statuses, parents and functions its index
// chooses, and most of them import one hub, HubPath. Every module's name is as long as every other's, so a line that
// fits its width in one fits it in all, and the project is formatted as cohere formats it, no formatter run over it.
//
// A run over it finds no type error and the same few findings each time (plantedCount), and works in cohere's own
// process: the project is one tsconfig.json, and no file or folder name in it is a finding of the project root's own,
// either of which would move the work to a child that /usr/bin/time counts no instructions of.
package typescript_timing_project

import (
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
)

// HubPath is the file most of the project's others import, the one a measured edit is made to: a blank line and a
// comment at its end. Without the blank line the fifth edit makes five comment lines together, which is a finding.
const HubPath = "source/foundation/Foundation.ts"

// PinnedDigest is the project's digest, which every landing's record of its TypeScript times names. A change to the
// project starts those times over, since two landings compare only over the same project, so it is always on purpose:
// whoever makes one writes the new digest here.
const PinnedDigest = "67e28cbd4b0e78c2709139843511114135823167"

// templateFiles are the project's sources as templates. They end in .template so that nothing reads them as TypeScript
// of this repository's own.
//
//go:embed templates/*.template
var templateFiles embed.FS

// File is one file of the project, its path from the project's root with forward slashes.
type File struct {
	Path     string
	Contents []byte
}

// sharedFiles are the files the project has one of, each in its folder under the name of the template it is written
// from. A module is one the others import by the names it exports.
var sharedFiles = []struct {
	folder   string
	template string
	isModule bool
}{
	{"", "tsconfig.json", false},
	{"", "Cohere.ts", false},
	{"source/types", "React.d.ts", false},
	{"source/foundation", "Foundation.ts", true},
	{"source/foundation", "CollectionStore.ts", true},
	{"source/foundation", "ClassNames.ts", true},
	{"source/foundation", "Schema.ts", true},
	{"source/foundation", "Table.ts", true},
	{"source/localization", "Labels.ts", true},
}

// moduleFiles are the files each module has: the folder of its kind, what comes before and after the module's name in
// its file name, and the template it is written from, whose extension it takes.
var moduleFiles = []struct{ folder, before, after, template string }{
	{"records", "", "", "Record.ts"},
	{"stores", "", "Store", "Store.ts"},
	{"services", "", "Service", "Service.ts"},
	{"summaries", "", "Summary", "Summary.ts"},
	{"schemas", "", "Schema", "RecordSchema.ts"},
	{"reports", "", "Report", "Report.ts"},
	{"hooks", "use", "s", "Hook.ts"},
	{"components", "", "Card", "Card.tsx"},
	{"components", "", "Form", "Form.tsx"},
	{"pages", "", "Page", "Page.tsx"},
}

// sharedValues are what the templates of the shared files read.
type sharedValues struct {
	// Fields are the name of every field a module's record can have.
	Fields []string
}

// Files are the project's files, sorted by path, the same on every call.
func Files() ([]File, error) {
	templates, parseError := template.New("").Delims("<%", "%>").ParseFS(templateFiles, "templates/*.template")
	if parseError != nil {
		return nil, fmt.Errorf("reading the templates: %w", parseError)
	}
	var sources []sourceFile
	for _, file := range sharedFiles {
		filePath := path.Join(file.folder, file.template)
		source, sourceError := sourceOf(templates, filePath, file.template, sharedValues{Fields: fieldNames()})
		if sourceError != nil {
			return nil, sourceError
		}
		source.isModule = file.isModule
		sources = append(sources, source)
	}
	for _, each := range modules() {
		for _, file := range moduleFiles {
			fileName := file.before + each.Name + file.after + path.Ext(file.template)
			filePath := path.Join("source", file.folder, each.Area, fileName)
			source, sourceError := sourceOf(templates, filePath, file.template, each)
			if sourceError != nil {
				return nil, sourceError
			}
			source.isModule = true
			sources = append(sources, source)
		}
	}
	exports := exportsOf(sources)
	files := make([]File, 0, len(sources))
	for _, source := range sources {
		files = append(files, File{Path: source.path, Contents: []byte(source.withImports(exports))})
	}
	slices.SortFunc(files, func(left File, right File) int { return cmp.Compare(left.Path, right.Path) })
	return files, nil
}

// sourceOf is the file at filePath, its body the named template filled with the values.
func sourceOf[Values sharedValues | module](
	templates *template.Template,
	filePath string,
	name string,
	values Values,
) (sourceFile, error) {
	var body strings.Builder
	if executeError := templates.ExecuteTemplate(&body, name+".template", values); executeError != nil {
		return sourceFile{}, fmt.Errorf("writing %s: %w", filePath, executeError)
	}
	return sourceFile{path: filePath, body: body.String()}, nil
}

// Digest is 40 hexadecimal digits naming the files: their paths and contents in the order given, each length first, so
// no two different projects write the same bytes to it.
func Digest(files []File) string {
	hash := sha256.New()
	for _, file := range files {
		fmt.Fprintf(hash, "%d %d\n%s%s", len(file.Path), len(file.Contents), file.Path, file.Contents)
	}
	return hex.EncodeToString(hash.Sum(nil)[:20])
}

// Write writes the project into the directory, which it makes when there is none and which must hold nothing, and
// returns the project's digest.
func Write(directory string) (string, error) {
	entries, readError := os.ReadDir(directory)
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		return "", fmt.Errorf("reading the directory to write the project into: %w", readError)
	}
	if len(entries) > 0 {
		return "", fmt.Errorf("%s holds %s already, and the project is written into an empty directory alone",
			directory, entries[0].Name())
	}
	files, filesError := Files()
	if filesError != nil {
		return "", filesError
	}
	for _, file := range files {
		written := filepath.Join(directory, filepath.FromSlash(file.Path))
		if makeError := os.MkdirAll(filepath.Dir(written), 0o755); makeError != nil {
			return "", fmt.Errorf("making the folder of %s: %w", file.Path, makeError)
		}
		if writeError := os.WriteFile(written, file.Contents, 0o644); writeError != nil {
			return "", fmt.Errorf("writing %s: %w", file.Path, writeError)
		}
	}
	return Digest(files), nil
}
