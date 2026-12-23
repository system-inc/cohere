package global_rename

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
)

// describe reads what source holds. isOurs is whether a path is a workspace package's, or one's that reaches one.
func (renaming *renaming) describe(
	source *unreadSource, fileSet *token.FileSet, isOurs func(path string) bool,
) *outsideFile {
	file := source.file
	described := &outsideFile{
		filename:     source.filename,
		directory:    filepath.Dir(source.filename),
		packageName:  file.Name.Name,
		imports:      source.imports,
		dotImports:   source.dotImports,
		declarations: map[string][]outsideDeclaration{},
		spellings:    map[string]int{},
		wanted:       map[string]bool{},
		methods:      map[string]bool{},
		receivers:    map[string]bool{},
		embedding:    map[string]bool{},
		why:          whyOutside(file, source.isIgnored),
		isBroken:     source.isBroken,
	}
	if described.isBroken {
		described.why = "which does not parse"
	}
	// foreign holds the name of each package the file imports from outside the workspace, and others of those that
	// reach nothing of it.
	foreign, others := map[string]bool{}, map[string]bool{}
	for _, spec := range file.Imports {
		path, unquoteError := strconv.Unquote(spec.Path.Value)
		if unquoteError != nil || renaming.workspacePaths[path] {
			continue
		}
		name := filepath.Base(path)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		// A path's last element is only a guess at the package's name, and one the file's own package declares is that.
		if spec.Name == nil && renaming.declares(described.directory, described.packageName, name) {
			continue
		}
		foreign[name], others[name] = true, !isOurs(path)
	}
	for _, declaration := range file.Decls {
		record := func(identifier *ast.Ident, kind string, doc *ast.CommentGroup) {
			offset := fileSet.PositionFor(identifier.Pos(), false).Offset
			described.declarations[identifier.Name] = append(
				described.declarations[identifier.Name],
				outsideDeclaration{kind: kind, offset: offset, doc: doc},
			)
		}
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			if typed.Recv == nil {
				record(typed.Name, KindFunction, typed.Doc)
			}
		case *ast.GenDecl:
			kind := map[token.Token]string{
				token.VAR:   KindVariable,
				token.CONST: KindConst,
				token.TYPE:  KindType,
			}[typed.Tok]
			for _, spec := range typed.Specs {
				doc := typed.Doc
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if spec.Doc != nil || len(typed.Specs) > 1 {
						doc = spec.Doc
					}
					record(spec.Name, kind, doc)
				case *ast.ValueSpec:
					if spec.Doc != nil || len(typed.Specs) > 1 {
						doc = spec.Doc
					}
					for _, name := range spec.Names {
						record(name, kind, doc)
					}
				}
			}
		}
	}
	mayBeOurs := func(embedded ast.Expr) bool {
		named := embedded
		if pointed, isPointer := named.(*ast.StarExpr); isPointer {
			named = pointed.X
		}
		switch typed := named.(type) {
		case *ast.IndexExpr:
			named = typed.X
		case *ast.IndexListExpr:
			named = typed.X
		}
		selector, isSelector := named.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		qualifier, isIdentifier := selector.X.(*ast.Ident)
		return !isIdentifier || !others[qualifier.Name]
	}
	embedsOurs := func(structure *ast.StructType) (int, bool) {
		embedded, isOne := 0, false
		for _, field := range structure.Fields.List {
			if len(field.Names) == 0 {
				embedded++
				isOne = isOne || mayBeOurs(field.Type)
			}
		}
		return embedded, isOne
	}
	foreignSelections := map[*ast.Ident]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.SelectorExpr:
			if qualifier, isIdentifier := typed.X.(*ast.Ident); isIdentifier && qualifier.Obj == nil &&
				foreign[qualifier.Name] {
				foreignSelections[typed.Sel] = true
			}
		case *ast.TypeSpec:
			if structure, isStruct := typed.Type.(*ast.StructType); isStruct {
				_, described.embedding[typed.Name.Name] = embedsOurs(structure)
			}
		case *ast.StructType:
			embedded, isOne := embedsOurs(typed)
			described.isJoining = described.isJoining || embedded > 1 && isOne
		case *ast.InterfaceType:
			for _, field := range typed.Methods.List {
				for _, name := range field.Names {
					described.wanted[name.Name] = true
				}
			}
		case *ast.FuncDecl:
			if typed.Recv != nil && len(typed.Recv.List) > 0 {
				described.methods[typed.Name.Name] = true
				ast.Inspect(typed.Recv.List[0].Type, func(node ast.Node) bool {
					if identifier, isIdentifier := node.(*ast.Ident); isIdentifier {
						described.receivers[identifier.Name] = true
					}
					return true
				})
			}
		}
		return true
	})
	ast.Inspect(file, func(node ast.Node) bool {
		if identifier, isIdentifier := node.(*ast.Ident); isIdentifier && !foreignSelections[identifier] {
			described.spellings[identifier.Name]++
		}
		return true
	})
	return described
}

// declares is whether the package named packageName that the load holds in directory declares name.
func (renaming *renaming) declares(directory string, packageName string, name string) bool {
	return renaming.packageIn(directory, packageName) != nil &&
		renaming.packageIn(directory, packageName).Scope().Lookup(name) != nil
}

// packageIn is the package named name that the load holds in directory, or nil.
func (renaming *renaming) packageIn(directory string, name string) *types.Package {
	for _, rootsPackage := range renaming.roots {
		if rootsPackage.Name == name && packageFolder(rootsPackage) == directory {
			return rootsPackage.Types
		}
	}
	return nil
}
