package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
)

// cgoFolderRefusals names each moved folder whose package holds a cgo file, one that imports "C", with what to do
// instead. cgo runs with the package's folder as its working directory, and clang reads the folder's C headers from
// disk, so a package in a folder the moves have not made yet cannot load in memory: the proof would fail on cgo's
// chdir, not on anything the moves did, and proving it on disk alone would write before proving. Such a package is
// moved by hand and judged by build and vet (#twktfvk). A folder under testdata holds no package a load reads, so its
// files are left out.
func cgoFolderRefusals(root string, mapping *mapping) ([]string, error) {
	files, filesError := filesUnder(root, mapping)
	if filesError != nil {
		return nil, filesError
	}
	cgoFileByFolder := map[string]string{}
	for _, filename := range files {
		folder, inside := relativeFolderOf(root, filename)
		if filepath.Ext(filename) != ".go" || !inside || slices.Contains(strings.Split(folder, "/"), "testdata") {
			continue
		}
		if _, found := cgoFileByFolder[folder]; found {
			continue
		}
		file, parseError := parser.ParseFile(token.NewFileSet(), filename, nil, parser.ImportsOnly)
		if parseError != nil {
			return nil, parseError
		}
		for _, spec := range file.Imports {
			if spec.Path.Value == `"C"` {
				cgoFileByFolder[folder] = filepath.Base(filename)
			}
		}
	}
	refusals := []string{}
	for _, folder := range sortedKeys(cgoFileByFolder) {
		refusals = append(refusals, fmt.Sprintf(
			"%s holds cgo (%s imports \"C\"), and cgo runs in a package's own folder, which the proof in memory "+
				"cannot give a package before it moves: move it by hand and let build and vet judge it",
			folder,
			cgoFileByFolder[folder],
		))
	}
	return refusals, nil
}
