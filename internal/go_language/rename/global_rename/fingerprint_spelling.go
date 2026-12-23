package global_rename

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"hash/maphash"
	"path/filepath"
	"strconv"
	"sync"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/rename/local_rename"
	"github.com/system-inc/cohere/internal/go_language/rename/workspace"
)

// declaringFile is a root file as a fingerprint keys the declarations in it.
type declaringFile struct {
	// key is the file's local_rename.FileKey, and leftOut whether it has none.
	key     string
	leftOut bool
	// ordinals are each identifier's place among the file's, by its line and column as read.
	ordinals map[[2]int]int
}

// declarationsOf is every root file of loaded once, by the name it was read under. Several packages hold one file, as a
// package and its test variant do, and it is keyed as the first of them has it.
func declarationsOf(loaded *workspace.Workspace) map[string]*declaringFile {
	type rootFile struct {
		rootsPackage *packages.Package
		syntax       *ast.File
	}
	var files []rootFile
	var described []*declaringFile
	declarations := map[string]*declaringFile{}
	for _, rootsPackage := range loaded.Roots {
		for _, file := range rootsPackage.Syntax {
			read := rootsPackage.Fset.PositionFor(file.Pos(), false).Filename
			if declarations[read] != nil {
				continue
			}
			declarations[read] = &declaringFile{}
			described = append(described, declarations[read])
			files = append(files, rootFile{rootsPackage: rootsPackage, syntax: file})
		}
	}
	bounded.ForEach(len(files), false, func(index int) {
		file, declaring := files[index], described[index]
		fileSet := file.rootsPackage.Fset
		key, kept := local_rename.FileKey(fileSet, file.syntax, loaded.Root, file.rootsPackage.GoFiles)
		if !kept {
			declaring.leftOut = true
			return
		}
		declaring.key = key
		declaring.ordinals = map[[2]int]int{}
		inFile := fileSet.File(file.syntax.Pos())
		ordinal := 0
		ast.Inspect(file.syntax, func(node ast.Node) bool {
			if identifier, isIdentifier := node.(*ast.Ident); isIdentifier {
				where := inFile.PositionFor(identifier.Pos(), false)
				declaring.ordinals[[2]int{where.Line, where.Column}] = ordinal
				ordinal++
			}
			return true
		})
	})
	return declarations
}

// fingerprintSpelling spells what each identifier of a load resolves to, for every package's records.
type fingerprintSpelling struct {
	fileSet      *token.FileSet
	declarations map[string]*declaringFile

	// shared holds each spelling once, so every record of one key shares its string, whichever package it is in, in the
	// part its hash under seed names: behind one lock, every core waited on it.
	seed   maphash.Seed
	shared [256]sharedSpellings
}

// sharedSpellings is one part of the spellings a fingerprint shares.
type sharedSpellings struct {
	lock     sync.Mutex
	spelling map[string]string
}

// share is the one string kept for spelled.
func (spelling *fingerprintSpelling) share(spelled string) string {
	part := &spelling.shared[maphash.String(spelling.seed, spelled)%uint64(len(spelling.shared))]
	part.lock.Lock()
	defer part.lock.Unlock()
	if held, found := part.spelling[spelled]; found {
		return held
	}
	if part.spelling == nil {
		part.spelling = map[string]string{}
	}
	part.spelling[spelled] = spelled
	return spelled
}

// declared spells the declaration object is, as Fingerprint says, or "-" for none.
func (spelling *fingerprintSpelling) declared(object types.Object) string {
	if object == nil {
		return "-"
	}
	declaration := origin(object)
	if declaration.Pkg() == nil {
		return "universe:" + declaration.Name()
	}
	described := declaration.Pkg().Path() + ":" + kindOf(declaration) + ":" + ownerOf(declaration) + declaration.Name()
	if !declaration.Pos().IsValid() {
		return "other:" + described
	}
	where := spelling.fileSet.PositionFor(declaration.Pos(), false)
	if file := spelling.declarations[where.Filename]; file != nil {
		if file.leftOut {
			return "generated:" + described
		}
		if ordinal, found := file.ordinals[[2]int{where.Line, where.Column}]; found {
			return "declared:" + file.key + "#" + strconv.Itoa(ordinal)
		}
	}
	// Outside the root files, a declaration is named by kind, owner, name and its file's base name, never
	// by line, column or full path: export data spells them one way (module-relative, column 1) and a
	// source load, which an overlay reload can turn to, another, for the same declaration. No rename here
	// moves a declaration outside the root files. The base name is the one the file's //line directives
	// give: a cgo package such as runtime/cgo is read from cgo's translation in the build cache by one load
	// and from its source by another, and the translation names its source file in those directives.
	return "other:" + described + "@" +
		filepath.Base(spelling.fileSet.PositionFor(declaration.Pos(), true).Filename)
}

// recordsOf are rootsPackage's records and their offsets, by each file's key.
func (spelling *fingerprintSpelling) recordsOf(
	rootsPackage *packages.Package, root string,
) (map[string][]local_rename.IdentifierRecord, map[string][]int) {
	selections := make(map[*ast.Ident]*types.Selection, len(rootsPackage.TypesInfo.Selections))
	for selector, selection := range rootsPackage.TypesInfo.Selections {
		selections[selector.Sel] = selection
	}
	// Each declaration is spelled once for the package, and so is each pair of what an identifier defines and uses.
	spelled := map[types.Object]string{}
	declared := func(object types.Object) string {
		held, found := spelled[object]
		if !found {
			held = spelling.declared(object)
			spelled[object] = held
		}
		return held
	}
	plain := map[[2]types.Object]string{}
	keyOf := func(identifier *ast.Ident) string {
		defined, used := rootsPackage.TypesInfo.Defs[identifier], rootsPackage.TypesInfo.Uses[identifier]
		implicit := rootsPackage.TypesInfo.Implicits[identifier]
		selection, selected := selections[identifier]
		if implicit == nil && !selected {
			pair := [2]types.Object{defined, used}
			held, found := plain[pair]
			if !found {
				held = spelling.share(declared(defined) + "|" + declared(used))
				plain[pair] = held
			}
			return held
		}
		key := declared(defined) + "|" + declared(used)
		if implicit != nil {
			key += "|implicit " + declared(implicit)
		}
		if selected {
			// The path through embedded fields is kept whole. A method's own index, the last, is its place
			// in its type's method list, which export data and a source load order differently for one
			// type, and the key already names the method.
			path := selection.Index()
			if selection.Kind() != types.FieldVal {
				path = path[:len(path)-1]
			}
			key += fmt.Sprintf("|selection %d %v %t", selection.Kind(), path, selection.Indirect())
		}
		return spelling.share(key)
	}
	records := map[string][]local_rename.IdentifierRecord{}
	offsets := map[string][]int{}
	for _, file := range rootsPackage.Syntax {
		filename, kept := local_rename.FileKey(rootsPackage.Fset, file, root, rootsPackage.GoFiles)
		if !kept {
			continue
		}
		inFile := rootsPackage.Fset.File(file.Pos())
		ast.Inspect(file, func(node ast.Node) bool {
			if identifier, isIdentifier := node.(*ast.Ident); isIdentifier {
				records[filename] = append(records[filename], local_rename.IdentifierRecord{
					Name: identifier.Name,
					Key:  keyOf(identifier),
				})
				offsets[filename] = append(offsets[filename], inFile.Offset(identifier.Pos()))
			}
			return true
		})
	}
	return records, offsets
}

// ownerOf is a method's receiver type without its package, and a dot, so two methods of one name in one file
// stay apart; empty for anything else.
func ownerOf(object types.Object) string {
	function, isFunction := object.(*types.Func)
	if !isFunction || function.Signature().Recv() == nil {
		return ""
	}
	return types.TypeString(function.Signature().Recv().Type(), func(*types.Package) string { return "" }) + "."
}
