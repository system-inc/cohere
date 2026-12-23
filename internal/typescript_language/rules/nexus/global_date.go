package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// globalDate is the global Date as one file reaches it, its symbol read on the first name or type asked about.
type globalDate struct {
	ruleContext rule.Context
	globals     *globalSymbols
	// read, declared and constructor are whether Date was read yet, its symbol, and the symbol of the interface its
	// value is typed with.
	read        bool
	declared    *ast.Symbol
	constructor *ast.Symbol
}

// newGlobalDate is a file's global Date, nothing of it read yet.
func newGlobalDate(ruleContext rule.Context) *globalDate {
	return &globalDate{ruleContext: ruleContext, globals: newGlobalSymbols()}
}

// symbol is the global Date's symbol, nil where the program has none of the machine's, read once for the file with the
// symbol of the interface its value is typed with.
func (date *globalDate) symbol() *ast.Symbol {
	if date.read {
		return date.declared
	}
	date.read = true
	date.declared = date.globals.symbolOf(date.ruleContext, "Date")
	if date.declared != nil {
		if constructorType := date.ruleContext.TypeChecker.GetTypeOfSymbol(date.declared); constructorType != nil {
			date.constructor = constructorType.Symbol()
		}
	}
	return date.declared
}

// isName says whether a name is the global Date, by the symbol it resolves to. The name is compared first, so the
// checker is asked only about one spelled Date.
func (date *globalDate) isName(name *ast.Node) bool {
	if name.Kind != ast.KindIdentifier || name.Text() != "Date" {
		return false
	}
	declared := date.symbol()
	if declared == nil {
		return false
	}
	symbol := date.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if isShorthandName(name) {
		symbol = date.ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(name.Parent)
	}
	return symbol == declared
}

// isType says whether a type is the global Date's, a union or intersection with it, or a class or interface that
// extends it. Each type is read once, which ends a chain of bases the checker can't break.
func (date *globalDate) isType(candidate *checker.Type) bool {
	declared := date.symbol()
	if declared == nil {
		return false
	}
	visited := map[*checker.Type]bool{}
	var isDate func(each *checker.Type) bool
	isDate = func(each *checker.Type) bool {
		if each == nil || visited[each] {
			return false
		}
		visited[each] = true
		if each.Flags()&(checker.TypeFlagsUnion|checker.TypeFlagsIntersection) != 0 {
			for _, member := range each.Types() {
				if isDate(member) {
					return true
				}
			}
			return false
		}
		if each.Flags()&checker.TypeFlagsObject == 0 {
			return false
		}
		if each.Symbol() == declared {
			return true
		}
		if checker.ObjectFlagsOfType(each)&checker.ObjectFlagsClassOrInterface == 0 {
			return false
		}
		for _, base := range date.ruleContext.TypeChecker.GetBaseTypes(each) {
			if isDate(base) {
				return true
			}
		}
		return false
	}
	return isDate(candidate)
}
