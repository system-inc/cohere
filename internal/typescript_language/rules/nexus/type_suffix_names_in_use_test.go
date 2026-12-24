package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// typeSuffixInUseFindings is what the suffix rule says of source, in a program with a package installed, whose default
// library is ES2022 and the libraries named.
func typeSuffixInUseFindings(test *testing.T, source string, libraries string) rule_testing.Result {
	test.Helper()
	return runSuffixRule(test, interfacePrefixFilesWithLibraries(source, libraries))
}

// interfacePrefixFilesWithLibraries is interfacePrefixFiles whose default library is ES2022 and the libraries named.
func interfacePrefixFilesWithLibraries(source string, libraries string) map[string]string {
	files := interfacePrefixFiles(source)
	files["tsconfig.json"] = strings.Replace(files["tsconfig.json"], `"lib": ["ES2022"]`,
		`"lib": ["ES2022"`+libraries+`]`, 1)
	return files
}

// textCovered is the text each finding of result is at, in order.
func textCovered(result rule_testing.Result) []string {
	covered := make([]string, 0, len(result.Diagnostics))
	for _, found := range result.Diagnostics {
		covered = append(covered, result.SourceFile.Text()[found.Range.Pos():found.Range.End()])
	}
	return covered
}

// platformLibrary is the browser's, whose globals are `Event`, `ResponseType` and `NotificationOptions` among others.
const platformLibrary = `, "DOM"`

// No name the rule suggests for a class, a type alias or an interface is a global's or one the file keeps, and the
// message says what to do instead. The last finding of each case is the one read.
func TestTheTypeSuffixRuleSuggestsNoNameInUse(test *testing.T) {
	test.Parallel()

	const classGlobal = `should not end in "Implementation", and "%" is already the name of a global, which a class ` +
		`of that name would hide. Give it a name that says which "%" it is.`
	const classTaken = `should not end in "Implementation", and this file already has a "%". Give it a name that ` +
		`says how the two differ.`
	const classFree = `Rename it to "%": its interface carries`
	const typeEndings = `should end in "Type", "Properties", "Interface", or "Options"`
	const othersInUse = `, or give it another of those endings where that says better what it is. Already in use, ` +
		`so not one to take: `
	const orderFunction = "export function Order() { return 1; }\n"

	named := func(text string, name string) string { return strings.ReplaceAll(text, "%", name) }
	for _, testCase := range []struct {
		name   string
		source string
		id     string
		says   string
	}{
		{"a class named as the language's", "export class MapImplementation {}\n",
			"noImplementationSuffixGlobal", named(classGlobal, "Map")},
		{"a class named as the platform's", "export class EventImplementation {}\n",
			"noImplementationSuffixGlobal", named(classGlobal, "Event")},
		{"a class expression, whose own body would lose it", "export const store = class MapImplementation {};\n",
			"noImplementationSuffixGlobal", named(classGlobal, "Map")},
		{"a class with the interface prefix on too", "export class IMapImplementation {}\n",
			"noImplementationSuffixGlobal", named(classGlobal, "Map")},
		{"a class named as an installed package's global",
			"import 'editor';\nexport class EditorToolImplementation {}\n",
			"noImplementationSuffixGlobal", named(classGlobal, "EditorTool")},
		{"a class whose plain name nothing has", "export class OrderImplementation {}\n",
			"noImplementationSuffix", named(classFree, "Order")},

		{"a class beside a function", orderFunction + "export class OrderImplementation {}\n",
			"noImplementationSuffixTaken", named(classTaken, "Order")},
		{"a class beside a constant", "export const Order = 1;\nexport class OrderImplementation {}\n",
			"noImplementationSuffixTaken", named(classTaken, "Order")},
		{"a class beside another class", "export class Order {}\nexport class OrderImplementation {}\n",
			"noImplementationSuffixTaken", named(classTaken, "Order")},
		{"a class beside an import", "import type { Position } from 'editor';\n" +
			"export class PositionImplementation implements Position { line = 1; }\n",
			"noImplementationSuffixTaken", named(classTaken, "Position")},
		{"a class beside a file's own type of the global's name",
			"export function Map() { return 1; }\nexport class MapImplementation {}\n",
			"noImplementationSuffixTaken", named(classTaken, "Map")},

		{"a type alias named as the platform's", "export type Response = { status: number };\n",
			"noTypeAliasSuffixGlobal", `Type alias "Response" ` + typeEndings + `, and "ResponseType" is already ` +
				`the name of a global, which a type of that name would hide. Give it a name that says which ` +
				`"Response" it is, with one of those endings.`},
		{"another type alias named as the platform's", "export type Document = { title: string };\n",
			"noTypeAliasSuffixGlobal", `Give it a name that says which "Document" it is`},
		{"a type alias one of whose names is the platform's", "export type Notification = { text: string };\n",
			"noTypeAliasSuffixOthersInUse", typeEndings + `. Rename to "NotificationType"` + othersInUse +
				`"NotificationOptions".`},
		{"an interface one of whose names is the platform's", "export interface Notification { text: string }\n",
			"noInterfaceSuffixOthersInUse", `Rename to "NotificationInterface"` + othersInUse +
				`"NotificationOptions".`},
		{"an interface named as the platform's", "export interface CanvasUser { id: string }\n",
			"noInterfaceSuffixGlobal", `"CanvasUserInterface" is already the name of a global`},
		{"a type alias whose names nothing has", "export type Order = { id: string };\n",
			"noTypeAliasSuffix", `"OrderOptions" if it is an options or config bag`},

		{"a type alias beside its name", "export type OrderType = 1;\nexport type Order = 2;\n",
			"noTypeAliasSuffixTaken", typeEndings + `, and this file already has a "OrderType". Give it a name ` +
				`that says how the two differ, with one of those endings.`},
		{"an interface beside its name",
			"export interface OrderInterface { id: string }\nexport interface Order extends OrderInterface { at: number }\n",
			"noInterfaceSuffixTaken", `this file already has a "OrderInterface"`},
		{"an interface beside two of its other names",
			"export interface ButtonProperties { id: string }\nexport type ButtonOptions = 1;\n" +
				"export interface Button { id: string }\n",
			"noInterfaceSuffixOthersInUse", `Rename to "ButtonInterface"` + othersInUse +
				`"ButtonProperties", "ButtonOptions".`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := typeSuffixInUseFindings(test, testCase.source, platformLibrary)
			rule_testing.ExpectFindings(test, result, testCase.id)
			if said := result.Diagnostics[0].Message.Description; !strings.Contains(said, testCase.says) {
				test.Errorf("it says %q, want %q in it", said, testCase.says)
			}
		})
	}
}

// A type this rule tells to take another name gives its own up, so following both findings leaves the class its plain
// name. A type whose name someone else gave keeps it.
func TestTheTypeSuffixRuleSuggestsANameAnotherTypeGivesUp(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		source string
		says   []string
	}{
		{"an interface the class implements",
			"export interface Order { id: string }\nexport class OrderImplementation implements Order { id = ''; }\n",
			[]string{`Rename to "OrderInterface"`, `Rename it to "Order"`}},
		{"a type alias", "export type Order = { id: string };\nexport class OrderImplementation {}\n",
			[]string{`Rename to "OrderType"`, `Rename it to "Order"`}},
		{"an interface with another form's suffix",
			"export interface OrderType { id: string }\nexport type Order = OrderType;\n",
			[]string{`Rename to "OrderTypeInterface"`, `Rename to "OrderType"`}},
		{"an interface with a class of its name merged in",
			"export interface Order { id: string }\nexport class Order {}\nexport class OrderImplementation {}\n",
			[]string{`Rename to "OrderInterface"`, `this file already has a "Order"`}},
		{"a class whose plain name is told to change too, so it could not stay there",
			"export class OrderImplementation {}\nexport class OrderImplementationImplementation {}\n",
			[]string{`Rename it to "Order"`, `this file already has a "OrderImplementation"`}},
		{"a type a library's module exports, beside a helper it doesn't",
			"import 'editor';\ndeclare module 'editor' {\n    export interface Place { at: string }\n" +
				"    class PlaceImplementation {}\n    export {};\n}\n",
			[]string{`this file already has a "Place"`}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := typeSuffixInUseFindings(test, testCase.source, platformLibrary)
			if len(result.Diagnostics) != len(testCase.says) {
				test.Fatalf("it reports %v, want %d findings", textCovered(result), len(testCase.says))
			}
			for index, says := range testCase.says {
				if said := result.Diagnostics[index].Message.Description; !strings.Contains(said, says) {
					test.Errorf("finding %d says %q, want %q in it", index, said, says)
				}
			}
		})
	}
}

// Whether a name is in use is read for the message alone. Each source is reported in the same places when nothing has
// the names the rule would suggest and when a global or the file has them, and the message is what differs.
func TestANameInUseChangesOnlyWhatTheTypeSuffixRuleSays(test *testing.T) {
	test.Parallel()

	const subject = "export type Response = { status: number };\nexport type Notification = { text: string };\n" +
		"export interface Notice { text: string }\nexport class EventImplementation {}\n" +
		"export const held = class RequestImplementation {};\nexport class Order {}\nexport type OrderType = 1;\n" +
		"export const Operator = { Add: 'Add' } as const;\nexport type ThingTypeExternal = 1;\n"
	reported := []string{"Response", "Notification", "Notice", "EventImplementation", "RequestImplementation",
		"Operator", "ThingTypeExternal"}
	free := typeSuffixInUseFindings(test, subject, "")
	if covered := textCovered(free); !slices.Equal(covered, reported) {
		test.Fatalf("with every name free it reports %v, want %v", covered, reported)
	}
	for _, testCase := range []struct {
		name      string
		libraries string
		beside    string
		// differing are the names whose message is another one than with every name free.
		differing []string
	}{
		{"globals", platformLibrary, "",
			[]string{"Response", "Notification", "EventImplementation", "RequestImplementation"}},
		{"the file's own", "",
			"function Event() { return 1; }\nconst ResponseType = 1;\ntype NoticeOptions = 1;\n",
			[]string{"Response", "Notice", "EventImplementation"}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := typeSuffixInUseFindings(test, subject+testCase.beside, testCase.libraries)
			if len(result.Diagnostics) != len(free.Diagnostics) {
				test.Fatalf("it reports %v, want %v", textCovered(result), reported)
			}
			differing := []string{}
			for index, found := range result.Diagnostics {
				if found.Range != free.Diagnostics[index].Range {
					test.Errorf("finding %d is at %v, want %v", index, found.Range, free.Diagnostics[index].Range)
				}
				if found.Message.Description != free.Diagnostics[index].Message.Description {
					differing = append(differing, reported[index])
				}
			}
			if !slices.Equal(differing, testCase.differing) {
				test.Errorf("the message differs for %v, want %v", differing, testCase.differing)
			}
		})
	}
}

// The prefix rule and the suffix rule both report a class with the prefix and `Implementation` on, and say the same of
// its plain name: to take it, or that the file or a global has it. Where a type gives the name up, the suffix rule
// tells that type so in a finding of its own, and the prefix rule, which may be on alone, says it here.
func TestThePrefixAndSuffixRulesAgreeOnANameInUse(test *testing.T) {
	test.Parallel()

	const class = "export class IOrderImplementation {}\n"
	for _, testCase := range []struct {
		name   string
		source string
		// prefixSays and suffixSays are in the two rules' messages for the class.
		prefixSays string
		suffixSays string
	}{
		{"nothing has the name", class, `Name it "Order".`, `Rename it to "Order"`},
		{"an interface that gives it up", "export interface Order { id: string }\n" + class,
			`Rename that to "OrderInterface" first, then name this one "Order".`, `Rename it to "Order"`},
		{"a type alias that gives it up", "export type Order = { id: string };\n" + class,
			`Rename that to "OrderType" first, then name this one "Order".`, `Rename it to "Order"`},
		{"an interface whose new name is in use too",
			"export class OrderInterface {}\nexport interface Order { id: string }\n" + class,
			`this file already has a "Order"`, `this file already has a "Order"`},
		{"a function", "export function Order() { return 1; }\n" + class,
			`this file already has a "Order"`, `this file already has a "Order"`},
		{"a class", "export class Order {}\n" + class,
			`this file already has a "Order"`, `this file already has a "Order"`},
		{"an import", "import { Position as Order } from 'editor';\n" + class,
			`this file already has a "Order"`, `this file already has a "Order"`},
		{"a global", "export class IEventImplementation {}\n",
			`"Event" is already the name of a global`, `"Event" is already the name of a global`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			for _, side := range []struct {
				run  runInterfacePrefixFiles
				says string
			}{{runPrefixRule, testCase.prefixSays}, {runSuffixRule, testCase.suffixSays}} {
				result := side.run(test, interfacePrefixFilesWithLibraries(testCase.source, platformLibrary))
				if len(result.Diagnostics) == 0 {
					test.Fatal("a rule reports nothing, want the class")
				}
				// The class is last in every source.
				said := result.Diagnostics[len(result.Diagnostics)-1].Message
				if !strings.Contains(said.Description, side.says) {
					test.Errorf("%s says %q, want %q in it", said.Id, said.Description, side.says)
				}
			}
		})
	}
}

// A type is judged by its declarations in the file being judged. What another file merges into it, here a namespace
// that would keep the name, changes nothing.
func TestANameInUseIsReadFromTheFileAlone(test *testing.T) {
	test.Parallel()

	files := interfacePrefixFiles("export interface Order { id: string }\nexport class IOrderImplementation {}\n")
	files["source/Augments.ts"] = "import './Subject';\ndeclare module './Subject' {\n" +
		"    namespace Order {\n        const size: number;\n    }\n}\n"
	for name, side := range map[string]struct {
		run  runInterfacePrefixFiles
		says string
	}{
		"the prefix rule": {runPrefixRule, `Rename that to "OrderInterface" first, then name this one "Order".`},
		"the suffix rule": {runSuffixRule, `Rename it to "Order"`},
	} {
		result := side.run(test, files)
		if len(result.Diagnostics) == 0 {
			test.Fatalf("%s reports nothing, want the class", name)
		}
		said := result.Diagnostics[len(result.Diagnostics)-1].Message.Description
		if !strings.Contains(said, side.says) {
			test.Errorf("%s says %q, want %q in it", name, said, side.says)
		}
	}
}
