package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// classesReturned are the classes a builder returns, read off each of its signatures.
func classesReturned(typeChecker *checker.Checker, builder *ast.Symbol) []*ast.Symbol {
	builderType := checker.CheckerGetTypeOfSymbol(typeChecker, builder)
	if builderType == nil {
		return nil
	}
	var classes []*ast.Symbol
	for _, signature := range typeChecker.GetSignaturesOfType(builderType, checker.SignatureKindCall) {
		returned := typeChecker.GetReturnTypeOfSignature(signature)
		if returned == nil {
			continue
		}
		if class := schemaClassSymbol(returned); class != nil && class.Flags()&ast.SymbolFlagsClass != 0 {
			classes = append(classes, class)
		}
	}
	return classes
}
