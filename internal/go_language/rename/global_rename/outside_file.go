package global_rename

import (
	"go/ast"
	"go/token"
	"path"
	"strconv"
	"strings"
	"unicode"
)

// outsideFile is what one file outside the load holds, enough to tell whether it can see a package-level name
// and whether its only spellings of that name are declarations of its own, and what in it could read a name while the
// program runs.
type outsideFile struct {
	filename    string
	relative    string
	directory   string
	packageName string
	// packagePath is the import path of its folder's package, by the go.mod above it, or "" when none is.
	packagePath string
	// module is the folder of the module it is in, relative to the root, when the workspace does not use that module.
	module string
	// unpackaged is a file no `./...` pattern reaches: under testdata, or a folder or name a dot or underscore opens.
	unpackaged bool
	imports    map[string]bool
	// declarations maps a name to the identifiers of the file's top-level declarations of it, by kind.
	declarations map[string][]outsideDeclaration
	// spellings counts each name's identifiers in the file, declarations included.
	spellings map[string]int
	// selected are the names it selects of a value, and keyed those it keys a literal by: the ways to a field, and
	// the first the only way to a method. A name selected of a package it imports is in neither.
	selected map[string]bool
	keyed    map[string]bool
	// names are every identifier it spells, those an imported package's selector names among them.
	names map[string]bool
	// literals are the words its string literals hold, and linknames the names its directives fix: a local name as
	// spelled, a target as "path/of/it.Name".
	literals  map[string]bool
	linknames map[string]bool
	// readers is what it can hand a value to that reads a name: the encoders it imports, reflect where it makes a
	// reflect value, and fmt where a literal holds %T or %#v.
	readers encoder
}

// isTest reports whether the file is a test, whose package nothing imports.
func (file *outsideFile) isTest() bool { return strings.HasSuffix(file.filename, "_test.go") }

// readText records what the file's imports, literals and directives say of the names it could read.
func (file *outsideFile) readText(syntax *ast.File) {
	// makesReflectValue is asked of every identifier: spellings leaves out what another package's selector names.
	ast.Inspect(syntax, func(node ast.Node) bool {
		if identifier, isIdentifier := node.(*ast.Ident); isIdentifier {
			file.names[identifier.Name] = true
		}
		return true
	})
	makesReflectValue := file.names["TypeOf"] || file.names["ValueOf"] || file.names["TypeFor"]
	for imported := range file.imports {
		switch family := encoderOfPath(imported); family {
		case encoderReflect:
			if makesReflectValue {
				file.readers |= encoderReflect | encoderReflectTypeName
			}
		default:
			file.readers |= family
		}
	}
	packageNames := map[string]bool{}
	for _, spec := range syntax.Imports {
		if importPath, unquoteError := strconv.Unquote(spec.Path.Value); spec.Name != nil {
			packageNames[spec.Name.Name] = true
		} else if unquoteError == nil {
			packageNames[path.Base(importPath)] = true
		}
	}
	ast.Inspect(syntax, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.SelectorExpr:
			// The parser resolves a local of an import's name and leaves the import's own unresolved.
			if qualifier, isIdentifier := typed.X.(*ast.Ident); !isIdentifier || qualifier.Obj != nil ||
				!packageNames[qualifier.Name] {
				file.selected[typed.Sel.Name] = true
			}
		case *ast.KeyValueExpr:
			if key, isIdentifier := typed.Key.(*ast.Ident); isIdentifier {
				file.keyed[key.Name] = true
			}
		}
		if _, isImport := node.(*ast.ImportSpec); isImport {
			return false
		}
		literal, isLiteral := node.(*ast.BasicLit)
		if !isLiteral || literal.Kind != token.STRING {
			return true
		}
		value, unquoteError := strconv.Unquote(literal.Value)
		if unquoteError != nil {
			return true
		}
		if strings.Contains(value, "%T") {
			file.readers |= encoderFormatType
		}
		if strings.Contains(value, "%#v") {
			file.readers |= encoderFormatGoSyntax
		}
		for _, word := range strings.FieldsFunc(value, func(character rune) bool {
			return character != '_' && !unicode.IsLetter(character) && !unicode.IsDigit(character)
		}) {
			file.literals[word] = true
		}
		return true
	})
	for _, group := range syntax.Comments {
		for _, comment := range group.List {
			fields := strings.Fields(comment.Text)
			if len(fields) >= 2 && (fields[0] == "//go:linkname" || fields[0] == "//export") {
				for _, name := range fields[1:] {
					file.linknames[name] = true
				}
			}
		}
	}
}
