package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// shimScope is every name a package's shim declares at package scope, each with what declares it, and every name
// declared twice. Two declarations of one name are a shim that does not compile, and a naming scheme for links and
// readers that meets a re-export is the likeliest way to get one, so a second declaration is a collision the generator
// refuses, naming both, rather than one it resolves by picking either.
type shimScope struct {
	origins    map[string]string
	collisions []string
}

// declare records that the shim declares name, by origin, the declaration in words, or a collision with the
// declaration that took name first.
func (declaredNames *shimScope) declare(name string, origin string) {
	if earlier, declared := declaredNames.origins[name]; declared {
		declaredNames.collisions = append(declaredNames.collisions,
			fmt.Sprintf("`%v`, %v, is also %v", name, earlier, origin))
		return
	}
	declaredNames.origins[name] = origin
}

// declareExtraDeclarations records each name declarations, extra-shim.json's ExtraDeclarations, declares at package
// scope. They are source text, so they are parsed for their names; a block that does not parse names nothing here,
// and is refused when the shim it lands in fails to parse.
func (declaredNames *shimScope) declareExtraDeclarations(declarations []string) {
	parsed, parseError := parser.ParseFile(token.NewFileSet(), "",
		"package extradeclarations\n"+strings.Join(declarations, "\n"), parser.SkipObjectResolution)
	if parseError != nil {
		return
	}
	origin := "declared in extra-shim.json's ExtraDeclarations"
	for _, declaration := range parsed.Decls {
		switch typedDeclaration := declaration.(type) {
		case *ast.FuncDecl:
			if typedDeclaration.Recv == nil {
				declaredNames.declare(typedDeclaration.Name.Name, origin)
			}
		case *ast.GenDecl:
			for _, specification := range typedDeclaration.Specs {
				switch typedSpecification := specification.(type) {
				case *ast.ValueSpec:
					for _, identifier := range typedSpecification.Names {
						declaredNames.declare(identifier.Name, origin)
					}
				case *ast.TypeSpec:
					declaredNames.declare(typedSpecification.Name.Name, origin)
				}
			}
		}
	}
}
