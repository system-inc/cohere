package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// How a rule knows a time value by its type, for the rules about what code does with one:
// nexus/correctness-no-instant-operator, for two compared or joined by an operator,
// nexus/correctness-no-unitless-instant-number, for one read as a number, and nexus/correctness-no-date, for which
// programs hold instants. A time value is one of nexus's six classes, Instant, Duration, CalendarDate, CalendarMonth,
// CalendarDateTime and CalendarTimeOfDay, each found through the program's `paths` at the module nexus keeps it in and
// by the class that module exports, so a class of the same name declared anywhere else is none, and an alias of the
// class is the class.
//
// A nexus whose Instant is no class holds an instant as the `InstantType` its Instant module exports, a marked bigint
// read through Instant's functions, and that type is its instant. The global `Date` is an instant too, wherever the
// program has either.

// instantTypeName is the type a nexus whose Instant is no class exports for the instant code holds.
const instantTypeName = "InstantType"

// instantTypeKinds are the declarations `InstantType` may be: a type alias, the marked bigint's, or an interface or a
// class, so a reshaped mark is still known.
const instantTypeKinds = ast.SymbolFlagsTypeAlias | ast.SymbolFlagsInterface | ast.SymbolFlagsClass

// timeBaseDepth bounds the walk up a class's or an interface's bases, which a cycle the checker reports as an error
// could otherwise make endless.
const timeBaseDepth = 16

// timeValueJudgment is one file's state for telling a time value by its type: the program's Instant, read on the first
// question, and each kind the rule asks about, resolved once for the file on the first type asked about.
type timeValueJudgment struct {
	capability *capabilityJudgment
	// program is the rule's own, handed in by name so each rule declares what this reads of it: the files the
	// modules' names map to, and the default library.
	program rule.Program
	// asked are the kinds of class the rule judges, whose modules its program fingerprint holds.
	asked timeKinds
	// askedAtHome are the kinds among asked the rule judges in the class's own module too. A rule about what is done
	// with two values leaves the others out there, where a member compares them as its own work: `equals` can't call
	// itself. A rule about what a value is named sets them, since a class names its own values as any file does.
	askedAtHome timeKinds
	// typesRead is whether the kinds were resolved yet; classes are the asked classes the program has, instantType the
	// declared type of its `InstantType` where its Instant is no class, and dateSymbol the global `Date`, nil in a
	// program with no instant.
	typesRead   bool
	classes     []foundTimeClass
	instantType *checker.Type
	dateSymbol  *ast.Symbol
}

// newTimeValueJudgment is a file's judgment of the kinds of class asked names.
func newTimeValueJudgment(ruleContext rule.Context, program rule.Program, asked timeKinds) *timeValueJudgment {
	return &timeValueJudgment{
		program:    program,
		capability: newInstantCapability(ruleContext, program),
		asked:      asked,
	}
}

// newInstantCapability is a file's judgment for nexus's Instant. It asks for no members: the program is judged on the
// export alone, whatever Instant's members are named, and a fix or a message asks after a member where it writes one.
func newInstantCapability(ruleContext rule.Context, program rule.Program) *capabilityJudgment {
	return newCapabilityJudgment(ruleContext, program, instantCapabilityModule, instantCapabilityName)
}

// readTypes resolves the kinds once for the file: each asked class its module exports, but one this file is itself the
// module of, unless askedAtHome names it, the `InstantType` of a nexus whose Instant is no class, and, in a program
// that has an instant, the global `Date`, resolved with no scope around it and kept only when the default library
// declares it, so a project's own `declare global` that adds to Date keeps it Date.
func (judgment *timeValueJudgment) readTypes() {
	if judgment.typesRead {
		return
	}
	judgment.typesRead = true
	typeChecker := judgment.capability.ruleContext.TypeChecker
	fileName := judgment.capability.ruleContext.SourceFile.FileName().AsString()
	hasInstant := false
	for _, class := range timeClasses {
		if judgment.asked&class.kind == 0 {
			continue
		}
		if judgment.askedAtHome&class.kind == 0 &&
			isModuleFile(judgment.program, []string{class.module}, fileName) {
			continue
		}
		declared := mapped_module.Export(judgment.program, typeChecker, class.module, class.name, ast.SymbolFlagsClass)
		if declared == nil {
			continue
		}
		judgment.classes = append(judgment.classes, foundTimeClass{
			timeClass:    class,
			instanceType: typeChecker.GetDeclaredTypeOfSymbol(declared),
		})
		hasInstant = hasInstant || class.kind == timeKindInstant
	}
	if !hasInstant && judgment.capability.programHasCapability() {
		if declared := mapped_module.Export(judgment.program, typeChecker, instantCapabilityModule, instantTypeName,
			instantTypeKinds); declared != nil {
			judgment.instantType = typeChecker.GetDeclaredTypeOfSymbol(declared)
			hasInstant = true
		}
	}
	if !hasInstant {
		return
	}
	dateSymbol := typeChecker.ResolveName("Date", nil, ast.SymbolFlagsType, false)
	if rule.IsSymbolFromDefaultLibrary(judgment.program, dateSymbol) {
		judgment.dateSymbol = dateSymbol
	}
}

// judgesProgram says whether the program has any time value the rule judges, asked once before it listens. A nexus
// whose Instant module exports nothing the rule can read, a shape it doesn't know, is no program without instants:
// where that leaves nothing to judge, the file is counted as skipped with why, so the run's 0 is never read as a clean
// one, and where another class is left, a note says Instant isn't judged.
func (judgment *timeValueJudgment) judgesProgram() bool {
	hasInstant := judgment.hasInstant()
	if !hasInstant && judgment.capability.programHasModule() {
		if len(judgment.classes) == 0 {
			judgment.capability.ruleContext.Skip(
				"nexus's Instant module exports neither the class Instant nor an Instant with InstantType")
			return false
		}
		judgment.capability.ruleContext.Note(
			"Instant not judged: its module exports neither the class nor an Instant with InstantType")
	}
	return hasInstant || len(judgment.classes) > 0
}

// hasInstant says whether the program holds instants: its nexus has the Instant class, or an Instant with the
// `InstantType` its functions take.
func (judgment *timeValueJudgment) hasInstant() bool {
	return judgment.classOf(timeKindInstant) != nil || judgment.holdsInstantNumbers()
}

// holdsInstantNumbers says whether the program holds an instant as the marked bigint of a nexus whose Instant is no
// class.
func (judgment *timeValueJudgment) holdsInstantNumbers() bool {
	judgment.readTypes()
	return judgment.instantType != nil
}

// classOf is the class of a kind as the program has it, nil where it has none.
func (judgment *timeValueJudgment) classOf(kind timeKinds) *foundTimeClass {
	judgment.readTypes()
	for index := range judgment.classes {
		if judgment.classes[index].kind == kind {
			return &judgment.classes[index]
		}
	}
	return nil
}

// kindsOf is the kinds of time value an expression is by its type, and none where its type may be something else. A
// program with no time value at all is asked about no expression's type.
func (judgment *timeValueJudgment) kindsOf(expression *ast.Node) timeKinds {
	if !judgment.hasTimeValues() {
		return 0
	}
	return judgment.kindsOfType(judgment.capability.ruleContext.TypeChecker.GetTypeAtLocation(expression), 0)
}

// kindsOfName is the kinds of time value the declaration a name is of holds, a key's in brackets as any other's.
func (judgment *timeValueJudgment) kindsOfName(name *ast.Node) timeKinds {
	if !judgment.hasTimeValues() {
		return 0
	}
	return judgment.kindsOfType(declaredNameType(judgment.capability.ruleContext, name), 0)
}

// kindsOfTypes is the kinds of time value any of several types is, as a union of them would be, and none where one may
// be something else.
func (judgment *timeValueJudgment) kindsOfTypes(given []*checker.Type) timeKinds {
	kinds := timeKinds(0)
	for _, each := range given {
		eachKinds := judgment.kindsOfType(each, 0)
		if eachKinds == 0 {
			return 0
		}
		kinds |= eachKinds
	}
	return kinds
}

// hasTimeValues reports whether the program has a type for any of the kinds the judgment was asked about.
func (judgment *timeValueJudgment) hasTimeValues() bool {
	judgment.readTypes()
	return len(judgment.classes) != 0 || judgment.instantType != nil
}

// kindsOfType is the kinds of time value a type is, none where it may be something else. `null` and `undefined` are
// taken off first, so `date?.getTime()` is judged by the Date it reads. A union is every kind its members are when each
// is one, a type parameter what its constraint is, an intersection the first kind a part of it is, and a class or an
// interface what it extends, so a subclass of Date read by its own name is still a Date.
func (judgment *timeValueJudgment) kindsOfType(given *checker.Type, depth int) timeKinds {
	if given == nil || depth > timeBaseDepth {
		return 0
	}
	typeChecker := judgment.capability.ruleContext.TypeChecker
	subjectType := typeChecker.GetNonNullableType(given)
	for _, class := range judgment.classes {
		if subjectType == class.instanceType {
			return class.kind
		}
	}
	if judgment.instantType != nil && subjectType == judgment.instantType {
		return timeKindInstantNumber
	}
	switch {
	case type_checking.IsUnionType(subjectType):
		kinds := timeKinds(0)
		for _, part := range type_checking.UnionTypeParts(subjectType) {
			partKinds := judgment.kindsOfType(part, depth+1)
			if partKinds == 0 {
				return 0
			}
			kinds |= partKinds
		}
		return kinds
	case type_checking.IsIntersectionType(subjectType):
		for _, part := range type_checking.IntersectionTypeParts(subjectType) {
			if partKinds := judgment.kindsOfType(part, depth+1); partKinds != 0 {
				return partKinds
			}
		}
		return 0
	case type_checking.IsTypeParameter(subjectType):
		return judgment.kindsOfType(checker.CheckerGetBaseConstraintOfType(typeChecker, subjectType), depth+1)
	}
	symbol := checker.SymbolOfType(subjectType)
	if symbol == nil {
		return 0
	}
	if judgment.dateSymbol != nil && symbol == judgment.dateSymbol {
		return timeKindDate
	}
	if symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) == 0 ||
		checker.ObjectFlagsOfType(subjectType)&(checker.ObjectFlagsClassOrInterface|checker.ObjectFlagsReference) == 0 {
		// A class's constructor carries the class's own symbol, and is no value of it.
		return 0
	}
	declaredType := typeChecker.GetDeclaredTypeOfSymbol(symbol)
	if declaredType == nil {
		return 0
	}
	for _, baseType := range checker.CheckerGetBaseTypes(typeChecker, declaredType) {
		if baseKinds := judgment.kindsOfType(baseType, depth+1); baseKinds != 0 {
			return baseKinds
		}
	}
	return 0
}

// instantMember is how code calls a member of the program's Instant on instants named by operands, a receiver and the
// arguments after it: `left.isBefore(right)` where the Instant class has the member, `Instant.isBefore(left, right)`
// where Instant is an object of functions that has it, and false where the program's Instant has no such member.
func (judgment *timeValueJudgment) instantMember(member string, operands ...string) (string, bool) {
	typeChecker := judgment.capability.ruleContext.TypeChecker
	if class := judgment.classOf(timeKindInstant); class != nil {
		return class.member(typeChecker, member, operands...)
	}
	if !judgment.capability.programHasCapability() ||
		typeChecker.GetPropertyOfType(judgment.capability.capabilityType, member) == nil {
		return "", false
	}
	return instantCapabilityName + "." + member + "(" + strings.Join(operands, ", ") + ")", true
}

// instantHas says whether what the program's Instant module exports as `Instant`, the class or an object of functions,
// has a member of its own, as `Instant.fromDate` is.
func (judgment *timeValueJudgment) instantHas(member string) bool {
	return judgment.capability.programHasCapability() &&
		judgment.capability.ruleContext.TypeChecker.GetPropertyOfType(judgment.capability.capabilityType, member) != nil
}

// memberOfEvery is how code calls a member that a value of every one of kinds has, on values named by operands, and
// false where one of them has no such member. A Date and a marked bigint are asked of Instant, which takes both in.
func (judgment *timeValueJudgment) memberOfEvery(
	kinds timeKinds,
	member string,
	operands ...string,
) (string, bool) {
	way := ""
	if kinds&(timeKindDate|timeKindInstantNumber|timeKindInstant) != 0 {
		instantWay, has := judgment.instantMember(member, operands...)
		if !has {
			return "", false
		}
		way = instantWay
	}
	for index := range judgment.classes {
		class := &judgment.classes[index]
		if class.kind == timeKindInstant || kinds&class.kind == 0 {
			continue
		}
		classWay, has := class.member(judgment.capability.ruleContext.TypeChecker, member, operands...)
		if !has {
			return "", false
		}
		way = classWay
	}
	return way, way != ""
}

// namesOf is the names of the classes a message about values of kinds sends its reader to, and the module of the first,
// a Date and a marked bigint being sent to Instant.
func (judgment *timeValueJudgment) namesOf(kinds timeKinds) ([]string, string) {
	names := []string{}
	module := ""
	if kinds&(timeKindDate|timeKindInstantNumber|timeKindInstant) != 0 {
		names, module = append(names, instantCapabilityName), instantCapabilityModule
	}
	for _, class := range judgment.classes {
		if class.kind == timeKindInstant || kinds&class.kind == 0 {
			continue
		}
		names = append(names, class.name)
		if module == "" {
			module = class.module
		}
	}
	return names, module
}

// eitherOf joins ways to say one thing as a sentence does, each a literal term: "`a`", "`a` or `b`", "`a`, `b` or `c`".
func eitherOf(ways []string) string {
	terms := make([]string, len(ways))
	for index, way := range ways {
		terms[index] = "`" + way + "`"
	}
	if len(terms) < 2 {
		return strings.Join(terms, "")
	}
	return strings.Join(terms[:len(terms)-1], ", ") + " or " + terms[len(terms)-1]
}
