// Package declared_ownership is the reading of whose a name the package declares is, which cohere-go's word rules
// share: consistency-no-uppercase-initialism, which asks how an initialism in it is spelled, and
// consistency-no-replaced-word, which asks whether it says a word we replaced. Each rule asks its own question
// of the name's letters, and both skip the same names, so a name one leaves as someone else's the other leaves too.
//
// No scope is asked here. Each rule hands in its own question, a Lookup in its own package (Lookup), so the guard that
// files every scope question under the rule asking it (rules' scope_questions_test.go) files each under its rule, as
// link_names leaves the lookup of a //go:linkname's name to the rule that reads it.
//
// A name is someone else's where a directive fixes it for something outside Go's own naming (DirectedObjects), where
// an interface of another package names a method (ForeignInterfaces), and where it names an example, whose name is go
// doc's (IsExampleName). The rest of the reading is small enough to sit in each rule: an import's name is the imported
// package's, and an embedded field is named for its type.
package declared_ownership

import (
	"go/ast"
	"go/types"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/link_names"
)

// Lookup is a rule's own question of a package's scope, the object it declares by name or nil, which the rule writes
// in its own package and hands to DirectedObjects and NewForeignInterfaces.
type Lookup func(declaring *types.Package, name string) types.Object

// DirectedObjects are the package-level declarations whose names a directive fixes for something outside Go's own
// naming: the local name of a //go:linkname, which the linker matches by name, and a function a cgo //export comment
// hands to C under its Go name.
func DirectedObjects(context *rule.Context, lookup Lookup) map[types.Object]bool {
	directed := map[types.Object]bool{}
	// A //go:linkname may sit anywhere in any file of the package, and names its local declaration by name, which
	// link_names reads for these rules and consistency-no-abbreviated-identifier alike. The scope is asked through
	// lookup, the rule's own question.
	for _, name := range link_names.LocalNames(context) {
		if object := lookup(context.Package, name); object != nil {
			directed[object] = true
		}
	}
	for _, file := range context.Files {
		// cgo reads //export from the function's own doc comment, and only when it names that function.
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Recv != nil || function.Doc == nil {
				continue
			}
			for _, comment := range function.Doc.List {
				named, isExport := strings.CutPrefix(comment.Text, "//export ")
				if isExport && named == function.Name.Name {
					if object := context.TypeInformation.Defs[function.Name]; object != nil {
						directed[object] = true
					}
				}
			}
		}
	}
	return directed
}

// IsExampleName is go test's reading of an example's name: Example, or Example followed by anything but a lower-case
// letter, so Examples and Exampled are helpers like any other function. An example's name is go doc's grammar for
// what it documents, ExampleRecord_MarshalJSON, so it spells whatever that is spelled, judged where that is declared.
func IsExampleName(name string) bool {
	rest, found := strings.CutPrefix(name, "Example")
	if !found {
		return false
	}
	if rest == "" {
		return true
	}
	first, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLower(first)
}
