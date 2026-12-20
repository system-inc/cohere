package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// How a rule knows an instant by its type, for the rules that send what code does with one through nexus's Instant:
// nexus/correctness-no-unitless-instant-number, for a number read off one, and nexus/correctness-no-instant-operator,
// for two compared or subtracted by an operator. An instant is a value whose type is nexus's `InstantType`, where the
// program's Instant module exports one, or the global `Date`, each known by what the checker resolves, never by a
// name.

// instantTypeName is the type nexus's Instant module exports for the instant code holds.
const instantTypeName = "InstantType"

// instantTypeKinds are the declarations `InstantType` may be: a type alias, the brand it is planned as, or an interface
// or class, so a reshaped brand is still known.
const instantTypeKinds = ast.SymbolFlagsTypeAlias | ast.SymbolFlagsInterface | ast.SymbolFlagsClass

// instantBaseDepth bounds the walk up a class's or an interface's bases, which a cycle the checker reports as an
// error could otherwise make endless.
const instantBaseDepth = 16

// Whether the global `Date` counts as an instant, for the two questions the judgment answers.
const (
	instantDateCounts = true
	instantDateAside  = false
)

// isInstantHome says whether the rule's file is nexus's Instant module itself, the one place an instant's number is
// read and its order decided. The file is known by the name the program's `paths` give it, never by a folder's name,
// and the name must be the module's whole: NameOf answers every name beginning with the one it is asked about, so the
// equality is what keeps a sibling such as `@nexus/source/time/InstantFormat` judged.
func isInstantHome(program rule.Program, fileName string) bool {
	name, mapped := mapped_module.NameOf(program.Options(), program.GetCurrentDirectory(),
		program.UseCaseSensitiveFileNames(), instantCapabilityModule, fileName)
	return mapped && name == instantCapabilityModule
}

// instantValueJudgment is one file's state for telling an instant: whether the program's Instant module exports
// `Instant`, the capability read on the first shape the rule reports, and the two types that are instants, each
// resolved once for the file on the first type asked about.
type instantValueJudgment struct {
	capability *capabilityJudgment
	// program is the rule's own, handed in by name so each rule declares what this reads of it: the files the
	// Instant module's name maps to, and the default library.
	program rule.Program
	// typesRead is whether the two types were resolved yet; instantType is the declared type of the program's
	// `InstantType`, nil where its Instant module exports none, and dateSymbol is the global `Date`, nil where the
	// default library declares none.
	typesRead   bool
	instantType *checker.Type
	dateSymbol  *ast.Symbol
}

// newInstantValueJudgment is a file's judgment, judged only where the program's Instant module exports the value
// `Instant` and the type `InstantType` (programJudged).
func newInstantValueJudgment(ruleContext rule.Context, program rule.Program) *instantValueJudgment {
	return &instantValueJudgment{
		program: program,
		// No members: the program is judged on the two exports alone, whatever Instant's members are named, and a
		// message asks after a member where it names one (instantHasMember).
		capability: newCapabilityJudgment(
			ruleContext,
			program,
			instantCapabilityModule,
			instantCapabilityName,
			nil,
		),
	}
}

// programJudged says whether the program is judged: its `paths` map Instant's module to files that export `Instant`
// as a value, and `InstantType` as a type, each read through the checker by name, whatever Instant's members are.
func (judgment *instantValueJudgment) programJudged() bool {
	if !judgment.capability.programHasCapability() {
		return false
	}
	judgment.readTypes()
	return judgment.instantType != nil
}

// isInstant says whether an expression is an instant by its type: `InstantType` or the global `Date`, judged only in a
// program programJudged takes. The program is read first, so a program it refuses asks the checker about no
// expression's type.
func (judgment *instantValueJudgment) isInstant(expression *ast.Node) bool {
	return judgment.isInstantOf(expression, instantDateCounts)
}

// isInstantTypeValue says whether an expression is nexus's `InstantType` by its type, a Date aside: the instant held as
// the number only Instant reads, which an operator can take as a raw number where it would refuse a Date. Judged only
// in a program programJudged takes, read first.
func (judgment *instantValueJudgment) isInstantTypeValue(expression *ast.Node) bool {
	return judgment.isInstantOf(expression, instantDateAside)
}

// isInstantOf says whether an expression is an instant by its type, a Date counting where dateCounts says so.
func (judgment *instantValueJudgment) isInstantOf(expression *ast.Node, dateCounts bool) bool {
	if !judgment.programJudged() {
		return false
	}
	typeChecker := judgment.capability.ruleContext.TypeChecker
	return judgment.isInstantType(typeChecker.GetTypeAtLocation(expression), dateCounts, 0)
}

// isInstantType says whether a type is an instant. `null` and `undefined` are taken off first, so `date?.getTime()`
// is judged by the Date it reads. A union is one when every member is, a type parameter when its constraint is, an
// intersection when one of its parts is, and a class or an interface when it is `Date` or extends it, so a subclass
// of Date read by its own name is still a Date. A Date is one only where dateCounts says so.
func (judgment *instantValueJudgment) isInstantType(given *checker.Type, dateCounts bool, depth int) bool {
	if given == nil || depth > instantBaseDepth {
		return false
	}
	typeChecker := judgment.capability.ruleContext.TypeChecker
	subjectType := typeChecker.GetNonNullableType(given)
	judgment.readTypes()
	if judgment.instantType != nil && subjectType == judgment.instantType {
		return true
	}
	switch {
	case type_checking.IsUnionType(subjectType):
		for _, part := range type_checking.UnionTypeParts(subjectType) {
			if !judgment.isInstantType(part, dateCounts, depth+1) {
				return false
			}
		}
		return true
	case type_checking.IsIntersectionType(subjectType):
		for _, part := range type_checking.IntersectionTypeParts(subjectType) {
			if judgment.isInstantType(part, dateCounts, depth+1) {
				return true
			}
		}
		return false
	case type_checking.IsTypeParameter(subjectType):
		return judgment.isInstantType(checker.CheckerGetBaseConstraintOfType(typeChecker, subjectType), dateCounts,
			depth+1)
	}
	symbol := checker.SymbolOfType(subjectType)
	if symbol == nil {
		return false
	}
	if judgment.dateSymbol != nil && symbol == judgment.dateSymbol {
		return dateCounts
	}
	if symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) == 0 {
		return false
	}
	declaredType := typeChecker.GetDeclaredTypeOfSymbol(symbol)
	if declaredType == nil {
		return false
	}
	for _, baseType := range checker.CheckerGetBaseTypes(typeChecker, declaredType) {
		if judgment.isInstantType(baseType, dateCounts, depth+1) {
			return true
		}
	}
	return false
}

// readTypes resolves the two instant types once for the file: the declared type of the `InstantType` the program's
// Instant module exports, and the global `Date`, resolved with no scope around it and kept only when the default
// library declares it, so a project's own `declare global` that adds to Date keeps it Date.
func (judgment *instantValueJudgment) readTypes() {
	if judgment.typesRead {
		return
	}
	judgment.typesRead = true
	typeChecker := judgment.capability.ruleContext.TypeChecker
	if declared := mapped_module.Export(judgment.program, typeChecker, instantCapabilityModule, instantTypeName,
		instantTypeKinds); declared != nil {
		judgment.instantType = typeChecker.GetDeclaredTypeOfSymbol(declared)
	}
	dateSymbol := typeChecker.ResolveName("Date", nil, ast.SymbolFlagsType, false)
	if rule.IsSymbolFromDefaultLibrary(judgment.program, dateSymbol) {
		judgment.dateSymbol = dateSymbol
	}
}

// instantHasMember says whether the program's Instant has member, read through the checker by name, so a message
// names a member only where the program's nexus has it.
func (judgment *instantValueJudgment) instantHasMember(member string) bool {
	capability := judgment.capability
	instantType := moduleFilesExportType(capability.ruleContext.TypeChecker, capability.moduleFiles, capability.name,
		nil)
	return instantType != nil && capability.ruleContext.TypeChecker.GetPropertyOfType(instantType, member) != nil
}
