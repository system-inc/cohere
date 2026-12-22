package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// emptyObjectMarkerFiles declare AugmentationTargetInterface the way a library does, in Markers.ts, passed on by
// Reexport.ts, and the same name in three shapes that are no marker: with a member, unexported, and generic.
var emptyObjectMarkerFiles = map[string]string{
	"/repository/source/Markers.ts":    "export interface AugmentationTargetInterface {}\n",
	"/repository/source/Reexport.ts":   "export * from './Markers';\n",
	"/repository/source/WithMember.ts": "export interface AugmentationTargetInterface {\n    readonly marked?: true;\n}\n",
	"/repository/source/Unexported.ts": "interface AugmentationTargetInterface {}\nexport type { AugmentationTargetInterface };\n",
	"/repository/source/Generic.ts":    "export interface AugmentationTargetInterface<Value> {}\n",
	"/repository/source/Intermediate.ts": "import type { AugmentationTargetInterface } from './Markers';\n" +
		"export interface LocalTargetInterface extends AugmentationTargetInterface {}\n",
}

// emptyObjectMarkerRun runs the rule typed on subject beside the marker files.
func emptyObjectMarkerRun(test *testing.T, subject string) rule_testing.Result {
	test.Helper()
	files := map[string]string{emptyObjectFile: subject}
	for name, source := range emptyObjectMarkerFiles {
		files[name] = source
	}
	return rule_testing.RunTypedFiles(test, NoEmptyObjectType, files, emptyObjectFile)
}

// An empty interface extending AugmentationTargetInterface stays empty: the supertype resolved through a plain,
// renamed or namespace import and a re-export to the marker's declaration, an exported empty interface of that name. A
// same-named interface with a member, one not exported, a generic one, an interface that itself extends the marker,
// and an alias of the marker are no marker, so the interface extending them reports, as the baseline extending a plain
// empty interface does. The tag beside the marker is reported and lets nothing stay empty (#6bjfem3).
func TestNoEmptyObjectTypeReadsTheAugmentationTargetMarker(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		subject  string
		findings []string
	}{
		{"a plain empty supertype, the baseline",
			"interface BaseInterface {}\nexport interface RegistryInterface extends BaseInterface {}\n",
			[]string{"noEmptyInterface", "noEmptyInterfaceWithSuper"}},
		{"the marker",
			"import type { AugmentationTargetInterface } from './Markers';\n" +
				"export interface RegistryInterface extends AugmentationTargetInterface {}\n",
			nil},
		{"a renamed import",
			"import type { AugmentationTargetInterface as TargetInterface } from './Markers';\n" +
				"export interface RegistryInterface extends TargetInterface {}\n",
			nil},
		{"a namespace import",
			"import type * as Markers from './Markers';\n" +
				"export interface RegistryInterface extends Markers.AugmentationTargetInterface {}\n",
			nil},
		{"a re-export",
			"import type { AugmentationTargetInterface } from './Reexport';\n" +
				"export interface RegistryInterface extends AugmentationTargetInterface {}\n",
			nil},
		{"a same-named interface with a member",
			"import type { AugmentationTargetInterface } from './WithMember';\n" +
				"export interface RegistryInterface extends AugmentationTargetInterface {}\n",
			[]string{"noEmptyInterfaceWithSuper"}},
		{"a same-named interface not exported",
			"import type { AugmentationTargetInterface } from './Unexported';\n" +
				"export interface RegistryInterface extends AugmentationTargetInterface {}\n",
			[]string{"noEmptyInterfaceWithSuper"}},
		{"a same-named generic interface",
			"import type { AugmentationTargetInterface } from './Generic';\n" +
				"export interface RegistryInterface extends AugmentationTargetInterface<string> {}\n",
			[]string{"noEmptyInterfaceWithSuper"}},
		{"an interface that extends the marker in turn",
			"import type { LocalTargetInterface } from './Intermediate';\n" +
				"export interface RegistryInterface extends LocalTargetInterface {}\n",
			[]string{"noEmptyInterfaceWithSuper"}},
		{"an alias of the marker",
			"import type { AugmentationTargetInterface } from './Markers';\n" +
				"type TargetType = AugmentationTargetInterface;\n" +
				"export interface RegistryInterface extends TargetType {}\n",
			[]string{"noEmptyInterfaceWithSuper"}},
		{"the tag beside the marker",
			"import type { AugmentationTargetInterface } from './Markers';\n" +
				"export interface RegistryInterface extends AugmentationTargetInterface {}\n" +
				"/** @augmentationTarget projects merge their members into it */\nexport interface CatalogInterface {}\n",
			[]string{"contractTag", "noEmptyInterface"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := emptyObjectMarkerRun(test, testCase.subject)
			if len(testCase.findings) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.findings...)
		})
	}
}

// The marker's own declaration is the one empty interface it needs, so it is not reported, and is counted under no
// note, since it exempts no interface but itself. A same-named declaration in any other shape reports as any empty
// interface does.
func TestNoEmptyObjectTypeLetsTheAugmentationTargetMarkerStayEmpty(test *testing.T) {
	test.Parallel()

	marker := rule_testing.RunTypedFiles(test, NoEmptyObjectType, emptyObjectMarkerFiles,
		"/repository/source/Markers.ts")
	rule_testing.ExpectClean(test, marker)
	if len(marker.Notes) != 0 {
		test.Errorf("noted %v, want nothing", marker.Notes)
	}
	for _, file := range []string{"/repository/source/Unexported.ts", "/repository/source/Generic.ts"} {
		rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, NoEmptyObjectType, emptyObjectMarkerFiles,
			file), "noEmptyInterface")
	}
}

// An interface extending the marker is counted under a note naming it, so --coverage can say what each marker exempts.
// Without a checker the supertype can't be resolved, so the marker exempts nothing and the interface reports as
// upstream's rule reports it.
func TestNoEmptyObjectTypeCountsTheAugmentationTargetMarker(test *testing.T) {
	test.Parallel()

	subject := "import type { AugmentationTargetInterface } from './Markers';\n" +
		"export interface RegistryInterface extends AugmentationTargetInterface {}\n"
	typed := emptyObjectMarkerRun(test, subject)
	rule_testing.ExpectClean(test, typed)
	if typed.Notes["extends AugmentationTargetInterface RegistryInterface"] != 1 {
		test.Errorf("noted %v, want the interface counted under the marker", typed.Notes)
	}
	rule_testing.ExpectFindings(test, rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, subject),
		"noEmptyInterfaceWithSuper")
}

// TestNoEmptyObjectTypeRefusesAMarkerMergedWithMembers: an interface marker is the marker only while every declaration
// of it is the empty one, so the marker merged with a declaration that adds a member, an interface or a class, by
// declaration merging in its own file or by a module augmentation in another, is no longer one, and an empty interface
// extending it reports. Each is
// written in both orders, the empty declaration first and the one with a member first, so the answer can't hang on
// which declaration the checker lists first (#6bjfem3).
func TestNoEmptyObjectTypeRefusesAMarkerMergedWithMembers(test *testing.T) {
	test.Parallel()

	const empty = "export interface AugmentationTargetInterface {}\n"
	const member = "export interface AugmentationTargetInterface {\n    extra: string;\n}\n"
	const mergedClass = "export class AugmentationTargetInterface {\n    extra = 1;\n}\n"
	const augmentation = "import './Markers';\ndeclare module './Markers' {\n" +
		"    interface AugmentationTargetInterface {\n        extra: string;\n    }\n}\nexport {};\n"
	cases := []struct {
		name  string
		files map[string]string
		from  string
	}{
		{"merged in its file, the empty declaration first",
			map[string]string{"/repository/source/Merged.ts": empty + member}, "./Merged"},
		{"merged in its file, the declaration with a member first",
			map[string]string{"/repository/source/Merged.ts": member + empty}, "./Merged"},
		{"merged with a class, the interface first",
			map[string]string{"/repository/source/Merged.ts": empty + mergedClass}, "./Merged"},
		{"merged with a class, the class first",
			map[string]string{"/repository/source/Merged.ts": mergedClass + empty}, "./Merged"},
		{"augmented from a file read before it",
			map[string]string{"/repository/source/AAugmentation.ts": augmentation}, "./Markers"},
		{"augmented from a file read after it",
			map[string]string{"/repository/source/ZAugmentation.ts": augmentation}, "./Markers"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{emptyObjectFile: "import type { AugmentationTargetInterface } from '" +
				testCase.from + "';\nexport interface RegistryInterface extends AugmentationTargetInterface {}\n"}
			for name, source := range emptyObjectMarkerFiles {
				files[name] = source
			}
			for name, source := range testCase.files {
				files[name] = source
			}
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, NoEmptyObjectType, files,
				emptyObjectFile), "noEmptyInterfaceWithSuper")
		})
	}
}

// TestNoEmptyObjectTypeDecidesTheMarkersOwnDeclarationByIdentity: the marker's own empty declaration stands only while
// it is the marker, every declaration of its symbol the empty one. Merged in its file with a declaration that adds a
// member, in either order, the empty declaration reports as any empty interface does, with a checker and without one,
// where without one nothing is the marker (#6bjfem3).
func TestNoEmptyObjectTypeDecidesTheMarkersOwnDeclarationByIdentity(test *testing.T) {
	test.Parallel()

	const empty = "export interface AugmentationTargetInterface {}\n"
	const member = "export interface AugmentationTargetInterface {\n    extra: string;\n}\n"
	for name, source := range map[string]string{
		"the empty declaration first":         empty + member,
		"the declaration with a member first": member + empty,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			typed := rule_testing.RunTypedFiles(test, NoEmptyObjectType, map[string]string{emptyObjectFile: source},
				emptyObjectFile)
			rule_testing.ExpectFindings(test, typed, "noEmptyInterface")
			rule_testing.ExpectFindings(test, rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, source),
				"noEmptyInterface")
		})
	}
}

// TestNoEmptyObjectTypeLetsTheDeclarationMarkerStayEmpty: Nexus's DeclarationInterface, which a class implements so
// its instances are judged as exported data, is an empty interface by design, so its own declaration is not reported,
// decided by identity as AugmentationTargetInterface's is. Merged with a declaration that adds a member it is no
// marker and reports, with a checker and without one. An empty interface extending it exempts nothing: it reports
// under the default options, and stands only where `with-single-extends` lets any interface extending one type stand
// (#9epwj86).
func TestNoEmptyObjectTypeLetsTheDeclarationMarkerStayEmpty(test *testing.T) {
	test.Parallel()

	const marker = "export interface DeclarationInterface {}\n"
	const member = "export interface DeclarationInterface {\n    extra: string;\n}\n"
	const extending = "import type { DeclarationInterface } from './Declaration';\n" +
		"export interface ApiDeclarationInterface extends DeclarationInterface {}\n"
	declarationFiles := map[string]string{"/repository/source/Declaration.ts": marker, emptyObjectFile: extending}

	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, NoEmptyObjectType, declarationFiles,
		"/repository/source/Declaration.ts"))
	for name, source := range map[string]string{
		"merged, the empty declaration first":         marker + member,
		"merged, the declaration with a member first": member + marker,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, NoEmptyObjectType,
				map[string]string{emptyObjectFile: source}, emptyObjectFile), "noEmptyInterface")
			rule_testing.ExpectFindings(test, rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, source),
				"noEmptyInterface")
		})
	}
	rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, NoEmptyObjectType, declarationFiles,
		emptyObjectFile), "noEmptyInterfaceWithSuper")
	rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithOptions(test, NoEmptyObjectType, declarationFiles,
		emptyObjectFile, NoEmptyObjectTypeOptions{AllowInterfaces: "with-single-extends", AllowObjectTypes: "never"}))
}

// TestNoEmptyObjectTypeLetsTheTransportOutcomeMarkerStayEmpty: Nexus's TransportOutcomeInterface, which the type of
// what a transport's request came back as carries, is an empty interface by design, so its own declaration is not
// reported, decided by identity as the other markers' are. In another shape, not exported or merged with a declaration
// that adds a member, it is no marker and reports, and so does an empty interface extending it (#yj78rfq).
func TestNoEmptyObjectTypeLetsTheTransportOutcomeMarkerStayEmpty(test *testing.T) {
	test.Parallel()

	const marker = "export interface TransportOutcomeInterface {}\n"
	cases := []struct {
		name     string
		source   string
		findings []string
	}{
		{"the marker and the alias that holds a union in it",
			marker + "export type TransportOutcomeType<Value> = Value & TransportOutcomeInterface;\n", nil},
		{"not exported", "interface TransportOutcomeInterface {}\nexport type { TransportOutcomeInterface };\n",
			[]string{"noEmptyInterface"}},
		{"merged with a declaration that adds a member",
			marker + "export interface TransportOutcomeInterface {\n    extra: string;\n}\n",
			[]string{"noEmptyInterface"}},
		{"an empty interface extending the marker",
			marker + "export interface FrameInterface extends TransportOutcomeInterface {}\n",
			[]string{"noEmptyInterfaceWithSuper"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, NoEmptyObjectType,
				map[string]string{emptyObjectFile: testCase.source}, emptyObjectFile)
			if len(testCase.findings) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.findings...)
		})
	}
}
