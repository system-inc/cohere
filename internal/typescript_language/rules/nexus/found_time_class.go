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
	timeKindTimeOfDay
)

// timeKindsOfClasses are the kinds nexus declares as classes.
const timeKindsOfClasses = timeKindInstant | timeKindDuration | timeKindCalendarDate | timeKindCalendarMonth |
	timeKindCalendarDateTime | timeKindTimeOfDay

// durationModule is the module nexus's Duration lives in, and durationClassName the class it exports.
const (
	durationModule    = "@nexus/source/time/Duration"
	durationClassName = "Duration"
)

// calendarDateModule is the module nexus's CalendarDate lives in, and calendarDateClassName the class it exports.
const (
	calendarDateModule    = "@nexus/source/time/CalendarDate"
	calendarDateClassName = "CalendarDate"
)

// timeClass is one of nexus's time classes: its kind, the name it is exported as, and the module it lives in.
type timeClass struct {
	kind   timeKinds
	name   string
	module string
}

// timeClasses are nexus's six time classes, each one whose values `compare` orders. A class nexus adds joins by an
// entry here and is left alone until it has one: a rule can't find it by its shape, since only a value's own type leads
// to its class, and that would ask the type of every comparison in a program whose nexus has no such class.
// TimeInterval has `equals` and no order, so it is none of these.
//
// TimeOfDay has two entries of one kind, since an older nexus names it CalendarTimeOfDay. A message says the name the
// program has.
var timeClasses = []timeClass{
	{kind: timeKindInstant, name: instantCapabilityName, module: instantCapabilityModule},
	{kind: timeKindDuration, name: durationClassName, module: durationModule},
	{kind: timeKindCalendarDate, name: calendarDateClassName, module: calendarDateModule},
	{kind: timeKindCalendarMonth, name: "CalendarMonth", module: "@nexus/source/time/CalendarMonth"},
	{kind: timeKindCalendarDateTime, name: "CalendarDateTime", module: "@nexus/source/time/CalendarDateTime"},
	{kind: timeKindTimeOfDay, name: "TimeOfDay", module: "@nexus/source/time/TimeOfDay"},
	{kind: timeKindTimeOfDay, name: "CalendarTimeOfDay", module: "@nexus/source/time/CalendarTimeOfDay"},
}

// timeClassFingerprint is the program fingerprint of a rule that judges all six classes: each file their modules'
// names map to, and everything those files import.
func timeClassFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	modules := []string{}
	for _, class := range timeClasses {
		modules = append(modules, class.module)
	}
	return mapped_module.FilesContentFingerprint(program, modules)
}

// isModuleFile says whether a file is one of modules themselves, by where the program's `paths` map each one's whole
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

// foundTimeClass is one of the time classes as the program has it, with the type of a value of it.
type foundTimeClass struct {
	timeClass
	instanceType *checker.Type
}

// member is how code calls a member of the class on values named by operands, `left.isBefore(right)`, and false where
// the class has no such member.
func (class *foundTimeClass) member(typeChecker *checker.Checker, member string, operands ...string) (string, bool) {
	if typeChecker.GetPropertyOfType(class.instanceType, member) == nil {
		return "", false
	}
	return operands[0] + "." + member + "(" + strings.Join(operands[1:], ", ") + ")", true
}
