package adamic

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * declarationNames names the declarations of one program for adamic/no-prototype-member-copy's index, in names that
 * hold between runs: two runs over the same text give the same names, in any folder, on any number of checkers and
 * whatever order the files load in. So a name holds no node's or symbol's id, no absolute path of a file under the
 * program's directory (rule.FingerprintPath), and no place in a file.
 *
 *     source/Lazy.ts#264:Lazy                        class Lazy
 *     source/Lazy.ts#263:lazily/264:Lazy             a class Lazy inside function lazily
 *     source/Lazy.ts#261:styled/211:~2               the second object literal const styled holds
 *
 * A name is the file's path, then each named declaration around the declaration, then its own part: its syntax kind and
 * the name it is written with. One written with no name, an object literal or a type literal, is numbered among its
 * kind below the nearest named declaration around it, so a declaration added above that one renames nothing under it.
 * Two of one kind and name below the same one, a class in each of two blocks, are different declarations, so the
 * second and later are numbered too.
 *
 * Every checker of the program asks, so the names are made once and shared.
 */
type declarationNames struct {
	// names is each declaration's name, a *ast.Node to a string.
	names sync.Map
	// parts is each declaration's own part, a declarationsBelow to a map[*ast.Node]string.
	parts sync.Map
}

// declarationsBelow is the declarations of one kind below holder that no other named declaration inside it holds.
type declarationsBelow struct {
	holder *ast.Node
	kind   ast.Kind
}

// declarationNameIndexes holds the names for one program.
var declarationNameIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	names   *declarationNames
}

// declarationNamesOf is the program's names, none made yet when it is the first to ask.
func declarationNamesOf(program rule.Program) *declarationNames {
	cache := &declarationNameIndexes
	cache.Lock()
	defer cache.Unlock()
	if cache.names == nil || cache.program != program.Identity() {
		cache.program, cache.names = program.Identity(), &declarationNames{}
	}
	return cache.names
}

// of names a declaration of program, or one of its files, which is named by its path.
func (names *declarationNames) of(program rule.Program, declaration *ast.Node) string {
	if name, known := names.names.Load(declaration); known {
		return name.(string)
	}
	var name string
	if declaration.Kind == ast.KindSourceFile {
		name = rule.FingerprintPath(program, declaration.AsSourceFile().FileName().AsString())
	} else {
		holder := declaration.Parent
		for holder.Kind != ast.KindSourceFile && writtenDeclarationName(holder) == "" {
			holder = holder.Parent
		}
		separator := "/"
		if holder.Kind == ast.KindSourceFile {
			separator = "#"
		}
		name = names.of(program, holder) + separator + names.partOf(holder, declaration)
	}
	names.names.Store(declaration, name)
	return name
}

// ofSymbol names a symbol that has a declaration by the one in the file whose path comes first, since a symbol several
// files declare holds its declarations in the order the files loaded in.
func (names *declarationNames) ofSymbol(program rule.Program, symbol *ast.Symbol) string {
	declarations := symbol.Declarations()
	if len(declarations) == 1 {
		return names.of(program, declarations[0])
	}
	return names.of(program, slices.MinFunc(declarations, func(one *ast.Node, other *ast.Node) int {
		return strings.Compare(
			names.of(program, ast.GetSourceFileOfNode(one).AsNode()),
			names.of(program, ast.GetSourceFileOfNode(other).AsNode()))
	}))
}

// partOf is a declaration's own part of its name, below holder, the nearest named declaration around it or its file.
func (names *declarationNames) partOf(holder *ast.Node, declaration *ast.Node) string {
	below := declarationsBelow{holder: holder, kind: declaration.Kind}
	parts, known := names.parts.Load(below)
	if !known {
		parts, _ = names.parts.LoadOrStore(below, below.parts())
	}
	return parts.(map[*ast.Node]string)[declaration]
}

// parts is each of the declarations' own part, in the order they are written.
func (below declarationsBelow) parts() map[*ast.Node]string {
	parts, written := map[*ast.Node]string{}, map[string]int{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		name := writtenDeclarationName(node)
		if node.Kind == below.kind {
			part := strconv.Itoa(int(node.Kind)) + ":" + name
			written[part]++
			if count := written[part]; name == "" || count > 1 {
				parts[node] = part + "~" + strconv.Itoa(count)
			} else {
				parts[node] = part
			}
		}
		if name == "" {
			node.ForEachChild(visit)
		}
		return false
	}
	below.holder.ForEachChild(visit)
	return parts
}

// writtenDeclarationName is the name a declaration is written with, quoted when it is no identifier, and "" for any
// other node, a binding pattern's or a computed name's declaration among them. A file has one `export default` or
// `export =`, so that names what it exports.
func writtenDeclarationName(node *ast.Node) string {
	if node.Kind == ast.KindExportAssignment {
		return "default"
	}
	if !ast.IsDeclaration(node) {
		return ""
	}
	name := node.Name()
	if name == nil {
		return ""
	}
	switch name.Kind {
	case ast.KindIdentifier:
		return name.Text()
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindNumericLiteral,
		ast.KindPrivateIdentifier:
		return strconv.Quote(name.Text())
	}
	return ""
}
