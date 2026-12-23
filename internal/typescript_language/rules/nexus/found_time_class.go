package nexus

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// timeKinds are the kinds of time value a type may hold, one bit each, so a union holds several.
type timeKinds uint8

// The kinds: the global Date, the marked bigint a nexus without the class holds an instant as, and nexus's six
// classes.
const (
	timeKindDate timeKinds = 1 << iota
	timeKindInstantNumber
	timeKindInstant
	timeKindDuration
	timeKindCalendarDate
	timeKindCalendarMonth
	timeKindCalendarDateTime
	timeKindCalendarTimeOfDay
)

// timeKindsOfClasses are the kinds nexus declares as classes.
const timeKindsOfClasses = timeKindInstant | timeKindDuration | timeKindCalendarDate | timeKindCalendarMonth |
	timeKindCalendarDateTime | timeKindCalendarTimeOfDay

// instantClassModule is the module nexus declares the Instant class in while `@nexus/source/time/Instant` still holds
// the functions callers reached an instant through before it.
const instantClassModule = "@nexus/source/time/value/Instant"

// instantModules are the modules nexus's Instant may live in, the class's own first, so where both export `Instant` the
// class is the one a rule reads, names and imports.
var instantModules = []string{instantClassModule, instantCapabilityModule}

// durationModule is the module nexus's Duration lives in, and durationClassName the class it exports.
const (
	durationModule    = "@nexus/source/time/Duration"
	durationClassName = "Duration"
)

// timeClass is one of nexus's time classes: its kind, the name it is exported as, and the modules it may live in, the
// first that exports the class being its home.
type timeClass struct {
	kind    timeKinds
	name    string
	modules []string
}

// timeClasses are nexus's six time classes, each one whose values `compare` orders. A class nexus adds joins by an
// entry here and is left alone until it has one: a rule can't find it by its shape, since only a value's own type leads
// to its class, and that would ask the type of every comparison in a program whose nexus has no such class.
// TimeInterval has `equals` and no order, so it is none of these.
var timeClasses = []timeClass{
	{kind: timeKindInstant, name: instantCapabilityName, modules: instantModules},
	{kind: timeKindDuration, name: durationClassName, modules: []string{durationModule}},
	{kind: timeKindCalendarDate, name: "CalendarDate", modules: []string{"@nexus/source/time/CalendarDate"}},
	{kind: timeKindCalendarMonth, name: "CalendarMonth", modules: []string{"@nexus/source/time/CalendarMonth"}},
	{kind: timeKindCalendarDateTime, name: "CalendarDateTime",
		modules: []string{"@nexus/source/time/CalendarDateTime"}},
	{kind: timeKindCalendarTimeOfDay, name: "CalendarTimeOfDay",
		modules: []string{"@nexus/source/time/CalendarTimeOfDay"}},
}

// timeClassFingerprint is the program fingerprint of a rule that judges all six classes: each file their modules'
// names map to, and everything those files import.
func timeClassFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	modules := []string{}
	for _, class := range timeClasses {
		modules = append(modules, class.modules...)
	}
	return mapped_module.FilesContentFingerprint(program, modules)
}

// isModuleFile says whether a file is one of modules themselves, by where the program's `paths` map each module's whole
// name, never by a folder's name, so a sibling such as `@nexus/source/time/InstantFormat` is none.
func isModuleFile(program rule.Program, modules []string, fileName string) bool {
	for _, module := range modules {
		modulePaths := mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), module)
		if mapped_module.IsFile(modulePaths, program.UseCaseSensitiveFileNames(), fileName) {
			return true
		}
	}
	return false
}

// foundTimeClass is one of the time classes as the program has it: the type of a value of it, and its home.
type foundTimeClass struct {
	timeClass
	instanceType *checker.Type
	module       string
}

// member is how code calls a member of the class on values named by operands, `left.isBefore(right)`, and false where
// the class has no such member.
func (class *foundTimeClass) member(typeChecker *checker.Checker, member string, operands ...string) (string, bool) {
	if typeChecker.GetPropertyOfType(class.instanceType, member) == nil {
		return "", false
	}
	return operands[0] + "." + member + "(" + strings.Join(operands[1:], ", ") + ")", true
}
