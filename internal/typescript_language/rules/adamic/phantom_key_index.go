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
 * A mapped type whose value is written so, `{ readonly [Key in Validation]: undefined }`, declares every key its
 * constraint admits (Adamic on #x4mtxmv), which only the checker can list, so the walk keeps the node and the seal
 * reads its keys when a mint asks (mappedPhantomAdmits). Every such node counts, an alias's or not, and one whose
 * keys can't be listed, over `string` say, declares every key.
 */
type phantomKeyIndex struct {
	// written is every phantom key written as a member, each with the sorted names of the files that write it.
	written map[string][]string
	// mapped is every mapped type node whose value is written phantom, in the order the walk met them.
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
			if node.Kind == ast.KindMappedType && phantomTypeNode(node.AsMappedTypeNode().Type) {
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
// files that write it, named relative to the current directory, and every module holding a mapped phantom type with
// its import closure, each file's name and text. A mint's verdict reads, beyond its own file and its imports, which
// files declare its keys, so a second declaration anywhere, in a file the mint never imports, moves it, and an edit
// that declares no key leaves it. The keys a mapped type admits are read from its constraint, which any file its
// module imports may declare, so an edit there moves it too. The options choose no data, so none reach it.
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
	closure := mappedPhantomClosure(program, index)
	names := make([]string, 0, len(closure))
	texts := make(map[string]string, len(closure))
	for _, file := range closure {
		name := rule.FingerprintPath(program, file.FileName().AsString())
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

// mappedPhantomClosure is every module holding a mapped phantom type and every file it imports, transitively: the
// files a mapped type's admitted keys can be read from. An import written for types alone counts, since
// a key constraint is a type.
func mappedPhantomClosure(program rule.Program, index phantomKeyIndex) []*ast.SourceFile {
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
