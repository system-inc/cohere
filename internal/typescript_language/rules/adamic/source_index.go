package adamic

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// SourceIndexNote is the note no-optional-widening records at a site it leaves alone only because a source's index
// signature typed a key the source lacks (sourceIndexTypesKey): counted per file under --coverage, never a finding, so
// a census can list every site the rule admits this way (#wpgc9jy).
const SourceIndexNote = "missing key typed by the source's index signature"

// sourceIndexTypesKey reports whether source, a source's apparent type, has an index signature that applies to
// property's name and types it as the key does, as Adamic ruled on #wpgc9jy, with V the signature's value type and K
// the key's type:
//
//   - a readonly key is only read, so V assignable to K is enough: whatever the source holds there reads truly.
//   - a writable key is written too, and a write stores a K where the index's readers expect a V, so K must be
//     assignable to V as well, and the signature must be writable: a readonly signature seen through a writable key
//     is the readonly-to-writable widening it always was.
//
// The name is asked as the checker asks it, a symbol-named key as a symbol (getApplicableIndexInfo).
func sourceIndexTypesKey(
	typeChecker *checker.Checker,
	program rule.Program,
	source *checker.Type,
	property *ast.Symbol,
) bool {
	keyType := typeChecker.GetStringLiteralType(property.Name())
	if strings.HasPrefix(property.Name(), ast.InternalSymbolNamePrefix+"@") {
		keyType = typeChecker.GetESSymbolType()
	}
	index := checker.CheckerGetApplicableIndexInfo(typeChecker, source, keyType)
	if index == nil {
		return false
	}
	key := checker.CheckerGetTypeOfSymbol(typeChecker, property)
	// A key that is or holds `any` anywhere (type_checking.HoldsAny) is refused both ways, as ruled on #wpgc9jy: `any`
	// passes K into V vacuously, at the top or nested, so through a writable `x?: any[]` over a `string[]` index,
	// `view.x = [5]` stores numbers its readers read as strings, and a readonly one stays on #1144's line, where a
	// hidden value read as `any` is reported.
	if type_checking.HoldsAny(typeChecker, program, key) {
		return false
	}
	if !checker.CheckerIsTypeAssignableTo(typeChecker, index.ValueType(), key) {
		return false
	}
	if checker.CheckerIsReadonlySymbol(typeChecker, property) {
		return true
	}
	// What a write can store: the key's type without the absence an optional key reads as. Under
	// exactOptionalPropertyTypes that is the declared type alone; otherwise it keeps the `undefined` a write may store.
	written := checker.CheckerGetNonMissingTypeOfSymbol(typeChecker, property)
	return !index.IsReadonly() && checker.CheckerIsTypeAssignableTo(typeChecker, written, index.ValueType())
}
