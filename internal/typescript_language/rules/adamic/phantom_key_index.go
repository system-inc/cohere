package adamic

import (
	"crypto/sha256"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * A brand is structural, so its name seals nothing: any file can write its own
 * `string & { readonly __emailAddress: undefined }`, mint that in itself, and the result is assignable to the brand
 * the real module mints. So the seal is on the phantom key, the member's name (Adamic on #gvecn08, amending the
 * module rule of #c9cnbv3): a phantom key may be declared as a brand member in only one module of the program, and a
 * mint is admitted only when each of its keys is declared in its own module and in no other, in a named alias and an
 * inline type literal alike. A key two modules declare refuses every mint of any type carrying it, failing closed,
 * so a program holding two copies of the module that declares a key mints that brand nowhere until one goes.
 *
 * "Declared as a brand member" is read from what is written, so one walk of every file can answer it with no checker:
 * a property signature whose name is written out and whose type is written `undefined` or `void`, or a union of
 * them. A recognized mint's own members must be written that way too (writtenPhantomKey), so every declaration that
 * could make a mint is in the index, and a forgery can't hide its key behind an alias the walk doesn't read. Any
 * other property signature written so, a `{ error: undefined }` arm say, counts as a declaration of its key too:
 * written that way it is a brand member the moment a primitive is intersected with it, so counting it fails closed.
 *
 * A phantom-shaped mapped alias, `type ValidatedType<Base, Validation> = Base & { readonly [Key in Validation]:
 * undefined }` (mappedPhantomAlias), declares every key its constraint admits (Adamic on #x4mtxmv), which only the
 * checker can list, so the walk keeps the node and the seal reads its keys when a mint asks (mappedPhantomAdmits).
 * One whose keys can't be listed, over `string` or `keyof T`, declares every key. A mapped type of any other shape,
 * an optional or writable helper valued undefined say, is no phantom alias and declares none.
 */
type phantomKeyIndex struct {
	// written is every phantom key written as a member, each with the sorted names of the files that write it.
	written map[string][]string
	// mapped is every phantom-shaped mapped alias's mapped type node, in the order the walk met them.
	mapped []*ast.Node
}

// declaringFiles is the sorted files that declare key as a brand member: each writing it as a phantom member, and each
// holding a mapped phantom type that admits it, read through typeChecker, beside whether any mapped one admits it.
func (index phantomKeyIndex) declaringFiles(typeChecker *checker.Checker, key string) ([]string, bool) {
	files := slices.Clone(index.written[key])
	admitted := false
	for _, node := range index.mapped {
		if mappedPhantomAdmits(typeChecker, node, key) {
			admitted = true
			if file := ast.GetSourceFileOfNode(node).FileName().AsString(); !slices.Contains(files, file) {
				files = append(files, file)
			}
		}
	}
	slices.Sort(files)
	return files, admitted
}

// phantomKeyIndexes holds the index for one program. Every file's walk asks for it and the fingerprint reads it, and
// it walks every file the program holds, so it is made once per program.
var phantomKeyIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	index   phantomKeyIndex
	made    bool
}

// phantomKeysOf is every phantom key declared in program, each with the sorted names of the files that declare it.
// Every file is walked, declaration files and installed packages included, since a key a .d.ts declares is as much a
// second declaration as one a source file does, and two copies of one package are two modules.
func phantomKeysOf(program rule.Program) phantomKeyIndex {
	cache := &phantomKeyIndexes
	cache.Lock()
	defer cache.Unlock()
	if cache.made && cache.program == program.Identity() {
		return cache.index
	}
	index := phantomKeyIndex{written: map[string][]string{}}
	for _, sourceFile := range program.SourceFiles() {
		fileName := sourceFile.FileName().AsString()
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if node.Kind == ast.KindPropertySignature && node.Name() != nil {
				if key, written := ast.TryGetTextOfPropertyName(node.Name()); written && phantomTypeNode(node.Type()) &&
					!slices.Contains(index.written[key], fileName) {
					index.written[key] = append(index.written[key], fileName)
				}
			}
			if node.Kind == ast.KindMappedType && mappedPhantomAlias(node) != nil {
				index.mapped = append(index.mapped, node)
			}
			node.ForEachChild(visit)
			return false
		}
		sourceFile.AsNode().ForEachChild(visit)
	}
	for key := range index.written {
		slices.Sort(index.written[key])
	}
	cache.program, cache.index, cache.made = program.Identity(), index, true
	return index
}

// writtenPhantomKey is a declaration the index reads as declaring key: a property signature with key written as its
// name, not computed from a constant, and its type written as phantomTypeNode reads one.
func writtenPhantomKey(declaration *ast.Node, key string) bool {
	if declaration.Kind != ast.KindPropertySignature || declaration.Name() == nil ||
		declaration.Name().Kind == ast.KindComputedPropertyName {
		return false
	}
	written, named := ast.TryGetTextOfPropertyName(declaration.Name())
	return named && written == key && phantomTypeNode(declaration.Type())
}

// phantomTypeNode is a type written `undefined` or `void`, parenthesized or in a union of them, what a read of an
// absent member honestly gives.
func phantomTypeNode(typeNode *ast.Node) bool {
	if typeNode == nil {
		return false
	}
	switch typeNode.Kind {
	case ast.KindUndefinedKeyword, ast.KindVoidKeyword:
		return true
	case ast.KindParenthesizedType:
		return phantomTypeNode(typeNode.Type())
	case ast.KindUnionType:
		for _, part := range typeNode.AsUnionTypeNode().Types.Nodes {
			if !phantomTypeNode(part) {
				return false
			}
		}
		return true
	}
	return false
}

// noUncheckedCastFingerprint is the rule's program fingerprint: every phantom key the program writes, each with the
// files that write it, named relative to the current directory, and every file holding a phantom-shaped mapped alias
// with its import closure, each file's name and text. A mint's verdict reads, beyond its own file and its imports,
// which files declare its keys, so a second declaration anywhere, in a file the mint never imports, a global
// declaration file among them, moves it, and an edit that declares no key leaves it. The keys a mapped alias admits
// are read from its constraint, which any file its module imports may declare, or any file declaring global types, a
// script or a module's `declare global` block, with no import imported, so every such file's name and text is in it
// too (globalDeclarationFiles), and an edit to either moves it. The options choose no data, so none reach it.
func noUncheckedCastFingerprint(program rule.Program, _ rule.Given[NoUncheckedCastOptions]) [sha256.Size]byte {
	index := phantomKeysOf(program)
	keys := make([]string, 0, len(index.written))
	for key := range index.written {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	hash := sha256.New()
	for _, key := range keys {
		hash.Write([]byte(key))
		hash.Write([]byte{0})
		files := make([]string, 0, len(index.written[key]))
		for _, file := range index.written[key] {
			files = append(files, rule.FingerprintPath(program, file))
		}
		slices.Sort(files)
		hash.Write([]byte(strings.Join(files, "\x00")))
		hash.Write([]byte{1})
	}
	hash.Write([]byte{2})
	closure := mappedPhantomFiles(program, index)
	closure = append(closure, globalDeclarationFiles(program)...)
	names := make([]string, 0, len(closure))
	texts := make(map[string]string, len(closure))
	for _, file := range closure {
		name := rule.FingerprintPath(program, file.FileName().AsString())
		if _, seen := texts[name]; seen {
			continue
		}
		names = append(names, name)
		texts[name] = file.Text()
	}
	slices.Sort(names)
	for _, name := range names {
		hash.Write([]byte(name))
		hash.Write([]byte{0})
		hash.Write([]byte(texts[name]))
		hash.Write([]byte{1})
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// mappedPhantomFiles is every file holding a phantom-shaped mapped alias, whether or not any file imports it, so a
// global declaration file's alias counts, and every file those import, transitively: the files a mapped alias's
// admitted keys can be read from. An import written for types alone counts, since a key constraint is a type.
func mappedPhantomFiles(program rule.Program, index phantomKeyIndex) []*ast.SourceFile {
	reached := map[string]*ast.SourceFile{}
	var queue []*ast.SourceFile
	for _, node := range index.mapped {
		file := ast.GetSourceFileOfNode(node)
		if _, seen := reached[file.FileName().AsString()]; !seen {
			reached[file.FileName().AsString()] = file
			queue = append(queue, file)
		}
	}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		for _, specifier := range file.Imports() {
			resolved := program.ResolveModule(file, specifier)
			if !resolved.IsResolved() {
				continue
			}
			target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
			if target == nil {
				continue
			}
			if _, seen := reached[target.FileName().AsString()]; !seen {
				reached[target.FileName().AsString()] = target
				queue = append(queue, target)
			}
		}
	}
	files := make([]*ast.SourceFile, 0, len(reached))
	for _, file := range reached {
		files = append(files, file)
	}
	return files
}

// globalDeclarationFiles is every file of the program that declares global types, but the default library's: a script,
// a global declaration file or a source file with no import or export, and a module holding a `declare global` block.
// What such a file declares a mapped alias's constraint can name with no import, so no import closure reaches it. The
// default library is in every findings key already.
func globalDeclarationFiles(program rule.Program) []*ast.SourceFile {
	var files []*ast.SourceFile
	for _, file := range program.SourceFiles() {
		if rule.IsSourceFileDefaultLibrary(program, file) {
			continue
		}
		if !ast.IsExternalModule(file) || declaresGlobal(file.Statements.Nodes) {
			files = append(files, file)
		}
	}
	return files
}

// declaresGlobal is whether statements hold a `declare global` block, at their top or inside an ambient module
// declaration's body, the two places TypeScript lets one sit.
func declaresGlobal(statements []*ast.Node) bool {
	for _, statement := range statements {
		if ast.IsGlobalScopeAugmentation(statement) {
			return true
		}
		if ast.IsModuleDeclaration(statement) && statement.Body() != nil &&
			statement.Body().Kind == ast.KindModuleBlock && declaresGlobal(statement.Body().Statements()) {
			return true
		}
	}
	return false
}
