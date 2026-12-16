package adamic

import (
	"crypto/sha256"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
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
 */
type phantomKeyIndex map[string][]string

// declaredOnlyIn is whether every key is declared in module's file and in no other, and when it is not, the first key
// that isn't and the files that declare it, which the refusal names.
func (index phantomKeyIndex) declaredOnlyIn(keys []string, module string) (bool, string, []string) {
	for _, key := range keys {
		if files := index[key]; len(files) != 1 || files[0] != module {
			return false, key, files
		}
	}
	return true, "", nil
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
	index := phantomKeyIndex{}
	for _, sourceFile := range program.SourceFiles() {
		fileName := sourceFile.FileName().AsString()
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if node.Kind == ast.KindPropertySignature && node.Name() != nil {
				if key, written := ast.TryGetTextOfPropertyName(node.Name()); written && phantomTypeNode(node.Type()) &&
					!slices.Contains(index[key], fileName) {
					index[key] = append(index[key], fileName)
				}
			}
			node.ForEachChild(visit)
			return false
		}
		sourceFile.AsNode().ForEachChild(visit)
	}
	for key := range index {
		slices.Sort(index[key])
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

// noUncheckedCastFingerprint is the rule's program fingerprint: every phantom key the program declares, each with the
// files that declare it, named relative to the current directory. A mint's verdict reads, beyond its own file and its
// imports, which files declare its keys, so a second declaration anywhere, in a file the mint never imports, moves
// it, and an edit that declares no key leaves it. The options choose no data, so none reach it.
func noUncheckedCastFingerprint(program rule.Program, _ rule.Given[NoUncheckedCastOptions]) [sha256.Size]byte {
	index := phantomKeysOf(program)
	keys := make([]string, 0, len(index))
	for key := range index {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	hash := sha256.New()
	for _, key := range keys {
		hash.Write([]byte(key))
		hash.Write([]byte{0})
		files := make([]string, 0, len(index[key]))
		for _, file := range index[key] {
			files = append(files, rule.FingerprintPath(program, file))
		}
		slices.Sort(files)
		hash.Write([]byte(strings.Join(files, "\x00")))
		hash.Write([]byte{1})
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
