package program

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
)

// ImportedFiles is the files the type check reports on beside ProjectFiles, as TypeScript does: ones the tsconfig
// doesn't name, in the program because a file it does name imports them or refers to them (#g5ktq4v). No rule judges or
// fixes one, since the tsconfig leaves it out of the project. The formatter goes by folder, whatever a tsconfig names.
//
// It is OutsideFiles less an installed file, the declarations the caller laid over the program, a file another project
// of the run holds, whose own run reports it, and a file the check says nothing of: a declaration under skipLibCheck
// or a JSON module. One of those that doesn't parse is kept, since the check stops there and says nothing of any
// file's types.
func (graph *Graph) ImportedFiles() []*ast.SourceFile {
	return graph.importedFiles
}

// CheckedFiles is every file the type check reports on: ProjectFiles, and then ImportedFiles.
func (graph *Graph) CheckedFiles() []*ast.SourceFile {
	return slices.Concat(graph.projectFiles, graph.importedFiles)
}

// findImportedFiles is what ImportedFiles returns, for a graph built with options.
func (graph *Graph) findImportedFiles(options Options) []*ast.SourceFile {
	laidOver := make(map[tspath.PathKey]bool, len(options.ExtraRoots))
	for _, root := range options.ExtraRoots {
		laidOver[graph.pathFor(tspath.NormalizePath(root.Name))] = true
	}
	var imported []*ast.SourceFile
	for _, sourceFile := range graph.OutsideFiles() {
		name := sourceFile.FileName().AsString()
		_, isYielded := options.Yielded[filepath.Clean(filepath.FromSlash(name))]
		if !isYielded && !laidOver[sourceFile.PathKey()] && !graph.isInNodeModules(sourceFile) &&
			graph.isReportedOn(sourceFile) {
			imported = append(imported, sourceFile)
		}
	}
	return graph.heldByNone(imported, options)
}

// isReportedOn is whether the type check can say anything of sourceFile: it checks its types, or it doesn't parse.
func (graph *Graph) isReportedOn(sourceFile *ast.SourceFile) bool {
	return !graph.Program.SkipTypeChecking(sourceFile, false) ||
		len(graph.Program.GetSyntacticDiagnostics(context.Background(), sourceFile)) > 0
}

// isInNodeModules is whether sourceFile's own path, below the root when it is, runs through a node_modules directory. A
// package linked there from elsewhere, as a workspace links its own, has a path that doesn't.
func (graph *Graph) isInNodeModules(sourceFile *ast.SourceFile) bool {
	name := sourceFile.FileName().AsString()
	if below, isBelow := strings.CutPrefix(name, strings.TrimSuffix(graph.Anchor.Root(), "/")+"/"); isBelow {
		name = "/" + below
	}
	return strings.Contains(name, "/node_modules/")
}

// heldByNone is those of imported that none of options' OtherProjects holds, as its tsconfig names them. One whose
// tsconfig can't be read holds what is under its folder, as discovery gives files to projects: its own run fails and
// says why. What is read here is the build's input, so an edit to another project's tsconfig is seen.
//
// A tsconfig is read with a listing of the folders it includes, and a workspace holds many. So the projects a file
// sits in the folder of are asked first, one of which nearly always holds it, and the rest only while some file is held
// by nobody: a tsconfig may include a folder that isn't its own.
func (graph *Graph) heldByNone(imported []*ast.SourceFile, options Options) []*ast.SourceFile {
	var disk vfs.FS = osvfs.FS()
	if options.FileSystem != nil {
		disk = options.FileSystem
	}
	if options.Inputs != nil {
		disk = &recordingFileSystem{FS: disk, recorder: options.Inputs}
	}
	folderOf := func(configurationFileName string) string {
		directory := tspath.GetDirectoryPath(tspath.NormalizePath(configurationFileName))
		return strings.TrimSuffix(string(graph.pathFor(directory)), "/") + "/"
	}
	isUnder := func(folder string) func(sourceFile *ast.SourceFile) bool {
		return func(sourceFile *ast.SourceFile) bool { return strings.HasPrefix(string(sourceFile.PathKey()), folder) }
	}
	var near []string
	var far []string
	for _, configurationFileName := range options.OtherProjects {
		if slices.ContainsFunc(imported, isUnder(folderOf(configurationFileName))) {
			near = append(near, configurationFileName)
		} else {
			far = append(far, configurationFileName)
		}
	}
	unheld := imported
	for _, configurationFileName := range slices.Concat(near, far) {
		if len(unheld) == 0 {
			break
		}
		isHeld := isUnder(folderOf(configurationFileName))
		if configuration, readError := readProjectConfiguration(disk, configurationFileName); readError == nil {
			names := make(map[tspath.PathKey]bool, len(configuration.FileNames))
			for _, fileName := range configuration.FileNames {
				names[graph.pathFor(tspath.NormalizePath(fileName))] = true
			}
			isHeld = func(sourceFile *ast.SourceFile) bool { return names[sourceFile.PathKey()] }
		}
		unheld = slices.DeleteFunc(slices.Clone(unheld), isHeld)
	}
	return unheld
}
