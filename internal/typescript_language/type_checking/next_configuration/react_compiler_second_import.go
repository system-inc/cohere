package next_configuration

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A value the configuration is read from, reached by an import the reader didn't take. The files that hold the
// configuration may import one value twice, or each import it, and a change through one import is a change to all. So
// once the configuration is read, every import of those files is followed to the value it names, whatever its
// specifier or its export is called, and one that names a value the reader followed is asked what becomes of it.

// reactCompilerSecondImport follows the imports the reader didn't take.
type reactCompilerSecondImport struct {
	program rule.Program

	// reading is what the reader read, and comparison follows the other imports beside it, asking nothing of what it
	// meets. The fingerprint holds the answer they lead to, so the files comparison opens aren't in it.
	reading    *reactCompilerReading
	comparison *reactCompilerReading

	// files are the files the configuration was read from.
	files []*ast.SourceFile
}

// secondImportReason is why the configuration can't be read when a file it was read from holds one of its values by
// another import, and could change it there. Empty when none could.
func secondImportReason(program rule.Program, reading *reactCompilerReading) string {
	second := reactCompilerSecondImport{
		program:    program,
		reading:    reading,
		comparison: &reactCompilerReading{comparing: true},
		files:      slices.Clone(reading.files),
	}
	for _, file := range second.files {
		if reason := second.reasonIn(file); reason != "" {
			return reason
		}
	}
	return ""
}

// reasonIn is secondImportReason for one file: its import declarations, then the calls that load a module.
func (second reactCompilerSecondImport) reasonIn(file *ast.SourceFile) string {
	for _, statement := range file.Statements.Nodes {
		if statement.Kind != ast.KindImportDeclaration {
			continue
		}
		specifier := statement.AsImportDeclaration().ModuleSpecifier
		target, targetReason := resolvedFile(second.program, second.comparison, file, specifier)
		if targetReason != "" {
			continue
		}
		bindings := imports.BindingsOf(statement)
		if bindings.Default != nil {
			if reason := second.nameReason(file, target, bindings.Default, "default"); reason != "" {
				return reason
			}
		}
		for _, element := range bindings.Named {
			if reason := second.nameReason(file, target, element, imports.ImportedNameOf(element)); reason != "" {
				return reason
			}
		}
		if bindings.Namespace != nil {
			if reason := second.namespaceReason(file, target, bindings.Namespace.Name()); reason != "" {
				return reason
			}
		}
	}
	if load := second.loadIn(file); load != nil {
		return "a file next.config is read from is loaded again at " + location(second.program, load) +
			", where what it exports could be changed"
	}
	return ""
}

// nameReason is why a name file imports, taken's, of target's exportName is a second name for a value the reader
// followed, and changed or handed on in file.
func (second reactCompilerSecondImport) nameReason(
	file *ast.SourceFile,
	target *ast.SourceFile,
	taken *ast.Node,
	exportName string,
) string {
	if second.reading.taken[taken] {
		return ""
	}
	held := second.followedExport(target, exportName)
	if held == nil {
		return ""
	}
	name := taken
	if taken.Kind == ast.KindImportSpecifier {
		name = taken.Name()
	}
	place := writeOf(file, name.Text())
	if place == nil {
		place = handedOn(name, held, file.AsNode())
	}
	return second.placeReason(name.Text(), held, place)
}

// namespaceReason is nameReason for a namespace import, by the member of the module each read of it names.
func (second reactCompilerSecondImport) namespaceReason(
	file *ast.SourceFile,
	target *ast.SourceFile,
	namespace *ast.Node,
) string {
	reason := ""
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node.Text() == namespace.Text() && readsBinding(node) {
			reason = second.namespaceReadReason(target, node)
		}
		return reason != "" || node.ForEachChild(visit)
	}
	file.AsNode().ForEachChild(visit)
	return reason
}

// namespaceReadReason is namespaceReason for one read. One that names no member holds everything the module exports.
func (second reactCompilerSecondImport) namespaceReadReason(target *ast.SourceFile, read *ast.Node) string {
	_, keys := memberReached(read)
	if len(keys) == 0 || keys[0] == "" {
		if !slices.Contains(second.files, target) || keepsNothing(read, read) {
			return ""
		}
		return second.placeReason(read.Text(), read, read)
	}
	held := second.followedExport(target, keys[0])
	if held == nil {
		return ""
	}
	if member := firstMember(read); writesThrough(member) || !keepsNothing(member, held) {
		return second.placeReason(read.Text()+"."+keys[0], held, read)
	}
	return ""
}

// placeReason is why a second name for held can't be passed over, given the place it is changed or handed on, or empty
// when there is no place. A function's use is noted, as handedOnReason notes one, since only what it returns matters.
func (second reactCompilerSecondImport) placeReason(name string, held *ast.Node, place *ast.Node) string {
	if place == nil {
		return ""
	}
	if isFunction(held) {
		second.reading.noteUse(held, place)
		return ""
	}
	return name + " is a second import of what next.config is read from, and is changed or handed on at " +
		location(second.program, place)
}

// followedExport is the value target exports under exportName, followed through the names that hold it, when it is one
// the reader followed, and nil otherwise.
func (second reactCompilerSecondImport) followedExport(target *ast.SourceFile, exportName string) *ast.Node {
	held, reason := exportedValue(second.program, second.comparison, target, exportName, 0)
	for followed := 0; reason == "" && followed <= maximumDepth; followed++ {
		held = ast.SkipOuterExpressions(held, ast.OEKAll)
		if second.reading.followed[held] {
			return held
		}
		if held.Kind != ast.KindIdentifier {
			return nil
		}
		held, reason = bindingValue(second.program, second.comparison, held, followed)
	}
	return nil
}

// loadIn is the first `import()`, `require()` or `import ... = require()` in file of a file the configuration was read
// from, or nil. What becomes of the module there isn't followed.
func (second reactCompilerSecondImport) loadIn(file *ast.SourceFile) *ast.Node {
	var load *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if specifier := loadedSpecifier(node); specifier != nil && second.loadsRead(file, specifier) {
			load = node
			return true
		}
		return node.ForEachChild(visit)
	}
	file.AsNode().ForEachChild(visit)
	return load
}

// loadedSpecifier is the module a node loads as its file runs, by a string: an `import()`, a `require()`, or the
// `require()` of an `import ... = require()`. Nil for anything else.
func loadedSpecifier(node *ast.Node) *ast.Node {
	var specifier *ast.Node
	switch {
	case node.Kind == ast.KindExternalModuleReference:
		specifier = node.Expression()
	case node.Kind == ast.KindCallExpression && len(node.Arguments()) > 0:
		callee := node.Expression()
		if callee.Kind == ast.KindImportKeyword || (callee.Kind == ast.KindIdentifier && callee.Text() == "require") {
			specifier = node.Arguments()[0]
		}
	}
	if specifier == nil || !ast.IsStringLiteralLike(specifier) {
		return nil
	}
	return specifier
}

// loadsRead says whether a specifier file loads is a file the configuration was read from. The compiler resolves no
// `require()` of a TypeScript file, so a path is also compared with those files' own, by what it says before an
// extension, or as the folder of an index file.
func (second reactCompilerSecondImport) loadsRead(file *ast.SourceFile, specifier *ast.Node) bool {
	target, _ := resolvedFile(second.program, second.comparison, file, specifier)
	path := tspath.ResolvePath(tspath.GetDirectoryPath(file.FileName().AsString()), specifier.Text())
	return slices.ContainsFunc(second.files, func(read *ast.SourceFile) bool {
		named := extensionless(read.FileName().AsString())
		return read == target || named == path || named == extensionless(path) || named == path+"/index"
	})
}

// extensionless is a file's path with no extension.
func extensionless(path string) string {
	return strings.TrimSuffix(path, tspath.GetAnyExtensionFromPath(path, nil, tspath.CaseSensitive))
}
