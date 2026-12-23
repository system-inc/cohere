package generated_project

import (
	"fmt"
	"strings"
)

// The shape of the installed packages Extras.PackageClasses adds (methodPackageFiles): how many there are, however many
// classes they share, and how many classes one of their declaration files holds.
const (
	methodPackages = 20
	classesInFile  = 25
)

// methodsInClass is how many methods each of their classes declares.
const methodsInClass = 8

// methodNames are what those methods are called. Real packages share such names, so each is held by a fifth of the
// classes, and a copy of an interface with one asks about them all.
var methodNames = []string{
	"open", "close", "read", "write", "get", "set", "has", "remove", "clear", "send",
	"start", "stop", "pause", "resume", "connect", "release", "load", "save", "parse", "format",
	"bind", "call", "apply", "find", "filter", "map", "reduce", "push", "pop", "peek",
	"on", "off", "once", "emit", "next", "reset", "clone", "merge", "split", "join",
}

// methodSignature is the parameters and the result of a method.
type methodSignature struct {
	parameters string
	result     string
}

// methodSignatures are the signatures a method may have. Its name decides which, so a class that extends another and
// declares a method of the same name declares the same one.
var methodSignatures = []methodSignature{
	{parameters: "", result: "void"},
	{parameters: "input: string", result: "number"},
	{parameters: "input: number, note?: string", result: "readonly string[]"},
}

// methodClass is one of the packages' classes, by its number among them all.
type methodClass int

// methodPackageName is the name of one of the packages, by its number.
func methodPackageName(number int) string {
	return fmt.Sprintf("example-methods-%02d", number)
}

// packageName is the package that declares the class.
func (class methodClass) packageName() string {
	return methodPackageName(int(class) / classesInFile % methodPackages)
}

// name is the class's own.
func (class methodClass) name() string {
	return fmt.Sprintf("Worker%05d", int(class))
}

// method is the name and the signature of the class's method at place, no two of its places the same.
func (class methodClass) method(place int) (string, methodSignature) {
	number := (int(class)*7 + place*(len(methodNames)/methodsInClass)) % len(methodNames)
	return methodNames[number], methodSignatures[number%len(methodSignatures)]
}

// text is the class's declaration. One in five extends the class before it, and one in five is generic.
func (class methodClass) text() string {
	heading := "export declare class " + class.name()
	held := "    readonly held: string;\n"
	switch int(class) % 5 {
	case 1:
		heading += " extends " + (class - 1).name()
	case 2:
		heading += "<Value = string>"
		held = "    readonly held: Value;\n"
	}
	var written strings.Builder
	written.WriteString(heading + " {\n" + held)
	for place := range methodsInClass {
		name, signature := class.method(place)
		written.WriteString("    " + name + "(" + signature.parameters + "): " + signature.result + ";\n")
	}
	written.WriteString("}\n")
	return written.String()
}

// callableMembers is the lines of an interface that declares the class's first two methods as members that hold
// functions, which the class's instances fit.
func (class methodClass) callableMembers() string {
	members := ""
	for place := range 2 {
		name, signature := class.method(place)
		members += "    readonly " + name + ": (" + signature.parameters + ") => " + signature.result + ";\n"
	}
	return members
}
