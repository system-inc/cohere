package global_rename

import (
	"go/ast"
	"go/token"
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
	// members are the names it selects of a value, or keys a literal by, the only ways to a field or a method.
	members map[string]bool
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
	makesReflectValue := false
	ast.Inspect(syntax, func(node ast.Node) bool {
		if identifier, isIdentifier := node.(*ast.Ident); isIdentifier {
			switch identifier.Name {
			case "TypeOf", "ValueOf", "TypeFor":
				makesReflectValue = true
			}
		}
		return !makesReflectValue
	})
	for path := range file.imports {
		switch family := encoderOfPath(path); family {
		case encoderReflect:
			if makesReflectValue {
				file.readers |= encoderReflect | encoderReflectTypeName
			}
		default:
			file.readers |= family
		}
	}
	ast.Inspect(syntax, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.SelectorExpr:
			file.members[typed.Sel.Name] = true
		case *ast.KeyValueExpr:
			if key, isIdentifier := typed.Key.(*ast.Ident); isIdentifier {
				file.members[key.Name] = true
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
