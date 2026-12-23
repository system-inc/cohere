package global_rename

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// doorRow is one way a value of the type the row declares, `T` in its code, is used. The row's type and its one field,
// `field` in its code, are both proposed for a rename.
type doorRow struct {
	name string
	code string
	// kept is the row whose value goes through no door, so both are renamed.
	kept bool
}

// doorRows hold one row for each place the language converts a value to an interface, spelled or implied, each other
// way a value's names can be read, and each use beside them that is neither.
var doorRows = []doorRow{
	{name: "Assigned", code: "func use() { var held any; held = T{}; _ = held }"},
	{name: "Declared", code: "func use() { var held any = T{}; _ = held }"},
	{name: "AtPackageLevel", code: "var use any = T{}"},
	{name: "InAPackageLevelLiteral", code: "var use = func() any { return T{} }"},
	{name: "ManyAssigned", code: "func make2() (T, error) { return T{}, nil }\n" +
		"func use() { var held any; var failed error; held, failed = make2(); _, _ = held, failed }"},
	{name: "ManyDeclared", code: "func make2() (T, error) { return T{}, nil }\n" +
		"func use() { var held, failed any = make2(); _, _ = held, failed }"},
	{name: "ManyAtPackageLevel", code: "func make2() (T, error) { return T{}, nil }\nvar use, failed any = make2()"},
	{name: "ManyReturned", code: "func make2() (T, error) { return T{}, nil }\n" +
		"func use() (any, error) { return make2() }"},
	{name: "ManyPassed", code: "func make2() (T, error) { return T{}, nil }\nfunc take(any, error) {}\n" +
		"func use() { take(make2()) }"},
	{name: "Passed", code: "func take(any) {}\nfunc use() { take(T{}) }"},
	{name: "PassedVariadic", code: "func take(...any) {}\nfunc use() { take(1, T{}) }"},
	{name: "PassedToAValue", code: "func use(take func(any)) { take(T{}) }"},
	{name: "PassedToAMethod", code: "func use(taker interface{ Take(any) }) { taker.Take(T{}) }"},
	{name: "Returned", code: "func use() any { return T{} }"},
	{name: "ReturnedNamed", code: "func use() (held any) { held = T{}; return }"},
	{name: "Sent", code: "func use(events chan any) { events <- T{} }"},
	{name: "SentInSelect", code: "func use(events chan any) { select { case events <- T{}: default: } }"},
	{name: "InASlice", code: "func use() { _ = []any{T{}} }"},
	{name: "InAnArray", code: "func use() { _ = [2]any{1: T{}} }"},
	{name: "InAMapsValue", code: "func use() { _ = map[string]any{\"\": T{}} }"},
	{name: "InAMapsKey", code: "func use() { _ = map[any]string{T{}: \"\"} }"},
	{name: "InAStruct", code: "func use() { _ = struct{ held any }{T{}} }"},
	{name: "InAKeyedStruct", code: "func use() { _ = struct{ held any }{held: T{}} }"},
	{name: "StoredInAField", code: "func use(into *struct{ held any }) { into.held = T{} }"},
	{name: "StoredInAMap", code: "func use(into map[string]any) { into[\"\"] = T{} }"},
	{name: "AsAMapsIndex", code: "func use(from map[any]string) string { return from[T{}] }"},
	{name: "DeletedFromAMap", code: "func use(from map[any]string) { delete(from, T{}) }"},
	{name: "Appended", code: "func use(into []any) []any { return append(into, T{}) }"},
	{name: "RangedOver", code: "func use(from []T) { var held any; for _, held = range from { _ = held } }"},
	{name: "RangedKey", code: "func use(from map[T]int) { var held any; for held = range from { _ = held } }"},
	{name: "Received", code: "func use(from chan T) { var held any; held = <-from; _ = held }"},
	{name: "Compared", code: "func use(held any) bool { return held == T{} }"},
	{name: "ComparedFirst", code: "func use(held any) bool { return T{} != held }"},
	{name: "Switched", code: "func use(held any) int { switch held { case T{}: return 1 }; return 0 }"},
	{name: "Panicked", code: "func use() { panic(T{}) }"},
	{name: "Deferred", code: "func take(any) {}\nfunc use() { defer take(T{}) }"},
	{name: "Started", code: "func take(any) {}\nfunc use() { go take(T{}) }"},
	{name: "Converted", code: "func use() { _ = any(T{}) }"},
	{name: "AsAnotherInterface", code: "func (T) Close() {}\n" +
		"func use() { var held interface{ Close() } = T{}; _ = held }"},
	{name: "AsAnError", code: "func (T) Error() string { return \"\" }\nfunc use() error { return T{} }"},
	{name: "AMethodsValue", code: "func (T) get() T { return T{} }\nfunc use() any { return T{}.get }"},
	{name: "AMethodsExpression", code: "func (T) get() T { return T{} }\nfunc use() any { return T.get }"},
	{name: "AFunctionsResult", code: "func find() T { return T{} }\nfunc use() any { return find }"},
	{name: "AFunctionsParameter", code: "func handle(T) {}\nfunc use() any { return handle }"},
	{name: "APointer", code: "func use() any { return &T{} }"},
	{name: "AnElement", code: "func use() any { return []*T{} }"},
	{name: "AnArraysElement", code: "func use() any { return [1]T{} }"},
	{name: "AMapsKey", code: "func use() any { return map[T]int{} }"},
	{name: "AMapsElement", code: "func use() any { return map[int]T{} }"},
	{name: "AChannelOfIt", code: "func use() any { return make(chan T) }"},
	{name: "AFieldOfAnother", code: "func use() any { return struct{ held T }{} }"},
	{name: "AnExportedMethodsResult", code: "type outer struct{ other int }\nfunc (outer) Owner() T { return T{} }\n" +
		"func use() any { return outer{} }"},
	{name: "AnExportedMethodsParameter", code: "type outer struct{ other int }\nfunc (*outer) Serve(T) {}\n" +
		"func use() any { return &outer{} }"},
	{name: "AnInterfacesMethod", code: "func use() any { return []interface{ At(T) }{} }"},
	{name: "AnAliasOfIt", code: "type other = T\nfunc use() any { return other{} }"},
	{name: "AsATypeArgument", code: "func take[Element any](Element) {}\nfunc use() { take(T{}) }"},
	{name: "InATypeArgument", code: "type list[Element any] struct{ held []Element }\nvar use list[map[string]T]"},
	{name: "InAGenericsOwnConversion", code: "type box[Element any] struct{ T; more Element }\n" +
		"func use() any { return box[int]{} }"},
	{name: "Unsafely", code: "func use(held *T) unsafe.Pointer { return unsafe.Pointer(held) }"},
	{name: "Asserted", code: "func use(from any) { _ = from.(T) }"},
	{name: "AssertedWithOk", code: "func use(from any) bool { _, is := from.(T); return is }"},
	{name: "ACaseOfATypeSwitch", code: "func use(from any) bool { switch from.(type) { case int, *T: return true }; " +
		"return false }"},
	{name: "InACallback", code: "func use(do func(func())) { do(func() { var held any = T{}; _ = held }) }"},
	{name: "InAnIterator", code: "func use(each func(func(T) bool)) { " +
		"var held any; for held = range each { _ = held } }"},

	{name: "InAGeneric", code: "func use[Element any](Element) any { return T{} }"},
	{name: "InAGenericsMethod", code: "type box[Element any] struct{ held Element }\n" +
		"func (box[Element]) use() any { return T{} }"},
	{name: "InABlankVariable", code: "func take(any) int { return 0 }\nvar _ = take(T{})"},
	{name: "InASecondInit", code: "func take(any) {}\nfunc init() {}\nfunc init() { take(T{}) }"},
	{name: "StoredUnderAKey", code: "func use(into map[any]int) { into[T{}] = 1 }"},
	{name: "LookedUp", code: "func use(from map[any]int) bool { _, found := from[T{}]; return found }"},
	{name: "LookedUpInto", code: "func use(from map[int]T) { var held any; held, _ = from[0]; _ = held }"},
	{name: "ReceivedInto", code: "func use(from chan T) { var held any; held, _ = <-from; _ = held }"},
	{name: "ReceivedInSelect", code: "func use(from chan T) { " +
		"var held any; select { case held = <-from: }; _ = held }"},
	{name: "AssertedInto", code: "func use(from any) { var held any; held, _ = from.(T); _ = held }"},
	{name: "SwitchedFrom", code: "func use(held any) int { switch (T{}) { case held: return 1 }; return 0 }"},

	{name: "OnlyUsed", code: "func use() int { return T{}.field }", kept: true},
	{name: "SentAsItself", code: "func use(events chan T) { events <- T{}; _ = <-events }", kept: true},
	{name: "CalledAsItself", code: "func (T) get() T { return T{} }\nfunc use() T { return T{}.get() }", kept: true},
	{name: "HeldAsItself", code: "func use() map[string][]T { return map[string][]T{\"\": {T{}}} }", kept: true},
	{name: "BesideADoor", code: "type outer struct{ other int }\nfunc (outer) owner() T { return T{} }\n" +
		"func use() any { return outer{} }", kept: true},
	{name: "NilOfIt", code: "func use(held *T) bool { return held == nil }", kept: true},
	{name: "AFieldsOwnValue", code: "func use() any { return T{}.field }", kept: true},
}

// wholeT is the word T, a row's type where its code says it.
var wholeT = regexp.MustCompile(`\bT\b`)

// doorFixture is one package per row, its type named src<row> and its field src<row>Field, so no two rows' structs
// spell alike, and the proposals to rename both.
func doorFixture(rows []doorRow) (map[string]string, []target) {
	files := map[string]string{}
	var targets []target
	for _, row := range rows {
		typeName, fieldName := "src"+row.name, "src"+row.name+"Field"
		header := ""
		if strings.Contains(row.code, "unsafe.") {
			header = "import \"unsafe\"\n\n"
		}
		code := wholeT.ReplaceAllString(strings.ReplaceAll(row.code, ".field", "."+fieldName), typeName) + "\n"
		directory := strings.ToLower(row.name)
		files["internal/"+directory+"/row.go"] = fmt.Sprintf("package %s\n\n%stype %s struct{ %s int }\n\n%s",
			directory, header, typeName, fieldName, code)
		targets = append(targets,
			target{
				PackageSuffix: "internal/" + directory, Name: typeName, Kind: KindType, NewName: "source" + row.name,
			},
			target{
				PackageSuffix: "internal/" + directory, Name: fieldName, Kind: KindField,
				NewName: "source" + row.name + "Field",
			})
	}
	return files, targets
}

// Every place the language makes an interface of a value refuses the rename of its type and its field, and so does each
// other way its names can be read; a value that goes through no door leaves both renamed. No encoder is imported, so
// the refusal is the doors' alone.
func TestEveryWayAValueBecomesAnInterfaceRefusesItsNames(test *testing.T) {
	test.Parallel()
	files, targets := doorFixture(doorRows)
	loaded := newFixture(test, files).load(test)
	result := Plan(loaded, propose(test, loaded, targets...), Options{})
	reasons := map[string]string{}
	for _, rejection := range result.Rejections {
		reasons[rejection.OldName] = rejection.Class + ": " + rejection.Reason
	}
	for _, row := range doorRows {
		for _, name := range []string{"src" + row.name, "src" + row.name + "Field"} {
			reason, refused := reasons[name]
			place := "internal/" + strings.ToLower(row.name) + "/row.go:"
			named := strings.HasPrefix(reason, "encoding guard: a value ") && strings.Contains(reason, place)
			switch {
			case refused == row.kept:
				test.Errorf("%s: refused %t, %q", name, refused, reason)
			case refused && !named:
				test.Errorf("%s was refused as %q, want the door at %s", name, reason, place)
			}
		}
	}
}

// A function with no Go body does what no load can read, so what it takes keeps its names.
func TestWhatAFunctionWithNoBodyTakesKeepsItsNames(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype srcTaken struct{ srcField int }\n\nfunc take(srcTaken)\n\n" +
			"type srcMade struct{}\n\nfunc (srcMade) make()\n",
		// Its presence is what lets the compiler accept a function with no body.
		"internal/a/a.s": "// take is written here.\n",
	}).load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "srcTaken", Kind: KindType, NewName: "sourceTaken"},
		target{PackageSuffix: "internal/a", Name: "srcField", Kind: KindField, NewName: "sourceField"},
		target{PackageSuffix: "internal/a", Name: "srcMade", Kind: KindType, NewName: "sourceMade"}), Options{})
	requireRefused(test, result, "srcTaken", "encoding guard")
	requireRefused(test, result, "srcMade", "encoding guard")
	requireRefused(test, result, "srcField", "encoding guard")
	for _, rejection := range result.Rejections {
		if !strings.Contains(rejection.Reason, "is taken by a function with no Go body at internal/a/a.go:") {
			test.Errorf("%s was refused as %q", rejection.OldName, rejection.Reason)
		}
	}
}

// An unnamed struct an assertion or a type switch spells matches only a value whose struct spells its fields alike, and
// the two meet as the program runs, where no type check sees them part. The text of their fields' types may differ, by
// an alias or a type parameter, so neither is renamed.
func TestAStructAssertedOfAnInterfaceIsNotRenamedApart(test *testing.T) {
	test.Parallel()
	for name, code := range map[string]string{
		"asserted through an alias": "type text = string\n\n" +
			"func give() any { return struct{ srcField text }{} }\n\n" +
			"func take() bool { _, same := give().(struct{ srcField string }); return same }\n",
		"switched on through an alias": "type text = string\n\n" +
			"func give() any { return struct{ srcField text }{} }\n\n" +
			"func take() bool {\n\tswitch give().(type) {\n\tcase struct{ srcField string }:\n\t\treturn true\n\t}\n" +
			"\treturn false\n}\n",
		"asserted through a type parameter": "func give[Element any](given Element) any {\n" +
			"\treturn struct{ srcField Element }{given}\n}\n\n" +
			"func take() bool { _, same := give(1).(struct{ srcField int }); return same }\n",
	} {
		loaded := newFixture(test, map[string]string{"internal/a/a.go": "package a\n\n" + code}).load(test)
		var proposals []Proposal
		for _, analyzed := range loaded.Analyzed {
			for identifier, object := range analyzed.TypesInfo.Defs {
				if identifier.Name == "srcField" {
					proposals = append(proposals, Proposal{Package: analyzed, Object: object, NewName: "sourceField"})
				}
			}
		}
		if len(proposals) != 2 {
			test.Fatalf("%s: %d fields to propose, want 2", name, len(proposals))
		}
		if result := Plan(loaded, proposals, Options{}); len(result.Accepted) != 0 {
			test.Errorf("%s: renamed %+v", name, result.Accepted)
		}
	}
}

// A file no load holds that imports a package may print whatever it gives, without spelling a name of it, so what an
// internal package exports to one keeps its names: here a module of its own, which Go lets import the internal
// packages beside it, in the tree and in the TypeScript submodule, whose files are read for their imports alone. What
// only the package itself holds is still renamed.
func TestWhatAFileNoLoadHoldsImportsKeepsItsNames(test *testing.T) {
	test.Parallel()
	for _, directory := range []string{"tools", typescript_submodule.Path} {
		loaded := newFixture(test, map[string]string{
			"internal/a/a.go": "package a\n\nimport \"fixture/internal/b\"\n\n" +
				"type apart struct{ srcApart int }\n\nfunc Find() b.Held { return b.Held{} }\n",
			"internal/b/b.go":     "package b\n\ntype Held struct{ srcField int }\n",
			directory + "/go.mod": "module fixture/tools\n\ngo 1.27\n",
			directory + "/main.go": "package main\n\nimport (\n\t\"fmt\"\n\n\t\"fixture/internal/a\"\n)\n\n" +
				"func main() { fmt.Printf(\"%+v\", a.Find()) }\n",
		}).load(test)
		result := Plan(loaded, propose(test, loaded,
			target{PackageSuffix: "internal/b", Name: "srcField", Kind: KindField, NewName: "sourceField"},
			target{PackageSuffix: "internal/a", Name: "srcApart", Kind: KindField, NewName: "sourceApart"}), Options{})
		requireAccepted(test, result, 1)
		requireRefused(test, result, "srcField", "encoding guard")
		want := "/main.go, which no load holds, through Find at internal/a/a.go:"
		if !strings.Contains(result.Rejections[0].Reason, want) {
			test.Errorf("refused as %q, want %q", result.Rejections[0].Reason, want)
		}
	}
}

// A module whose own path holds an internal element is imported by its neighbors, so its library's exports leave it.
func TestAModuleWhosePathIsInternalStillExports(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"go.mod":     "module example.com/internal/library\n\ngo 1.27\n",
		"library.go": "package library\n\ntype record struct{ srcField int }\n\nfunc Find() record { return record{} }\n",
	}).load(test)
	requireRefused(test, Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/library", Name: "srcField", Kind: KindField, NewName: "sourceField"},
	), Options{}), "srcField", "encoding guard")
}

// An alias a struct embeds names a field of it, so where the struct goes through a door the alias keeps its name, and
// where it is only the type of a field it doesn't.
func TestAnAliasAStructBehindADoorEmbedsIsRefused(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype srcText = string\n\ntype srcPointed = struct{}\n\n" +
			"type srcOnly = string\n\nfunc use() any {\n\treturn struct {\n\t\tsrcText\n\t\t*srcPointed\n" +
			"\t\tother srcOnly\n\t}{}\n}\n",
	}).load(test)
	alias := func(name string, newName string) target {
		return target{PackageSuffix: "internal/a", Name: name, Kind: KindType, NewName: newName}
	}
	result := Plan(loaded, propose(test, loaded, alias("srcText", "sourceText"), alias("srcPointed", "sourcePointed"),
		alias("srcOnly", "sourceOnly")), Options{})
	requireRefused(test, result, "srcText", "encoding guard")
	requireRefused(test, result, "srcPointed", "encoding guard")
	requireAccepted(test, result, 1)
}

// Two structs one is converted to, or assigned to where one has no name, must spell their fields alike, so a door the
// one goes through keeps the other's name too.
func TestAFieldTiedToOneBehindADoorIsRefusedWithIt(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype first struct{ srcField int }\n\ntype second struct{ srcField int }\n\n" +
			"func use() any { return second(first{}) }\n",
		"internal/b/b.go": "package b\n\ntype first struct{ srcOther int }\n\n" +
			"func use() any {\n\tvar held struct{ srcOther int } = first{}\n\treturn held\n}\n",
	}).load(test)
	field := func(packageName string, owner string, name string, newName string) target {
		return target{
			PackageSuffix: "internal/" + packageName, Name: name, Kind: KindField, Owner: owner, NewName: newName,
		}
	}
	first := field("a", "first", "srcField", "sourceField")
	for name, wanted := range map[string][]target{
		"both of two converted":      {first, field("a", "second", "srcField", "sourceField")},
		"the one that is converted":  {first},
		"the one assigned to a bare": {field("b", "first", "srcOther", "sourceOther")},
	} {
		if result := Plan(loaded, propose(test, loaded, wanted...), Options{}); len(result.Accepted) != 0 {
			test.Errorf("%s: %d renamed", name, len(result.Accepted))
		}
	}
}

// A library outside internal/ hands what it exports to code no load holds, so what an exported function returns keeps
// its names, and a package under internal/ or a workspace that says it is the whole world does not.
func TestWhatALibraryExportsKeepsItsNames(test *testing.T) {
	test.Parallel()
	source := "\n\ntype record struct{ srcField int }\n\nfunc Find() record { return record{} }\n"
	loaded := newFixture(test, map[string]string{
		"library/library.go": "package library" + source, "internal/a/a.go": "package a" + source,
	}).load(test)
	inLibrary := target{PackageSuffix: "library", Name: "srcField", Kind: KindField, NewName: "sourceField"}
	inside := target{PackageSuffix: "internal/a", Name: "srcField", Kind: KindField, NewName: "sourceField"}
	// Each alone, since both structs spell their field alike and are renamed together or not at all.
	refused := Plan(loaded, propose(test, loaded, inLibrary), Options{})
	requireRefused(test, refused, "srcField", "encoding guard")
	if !strings.Contains(refused.Rejections[0].Reason, "leaves the workspace through Find at library/library.go:") {
		test.Errorf("refused as %q", refused.Rejections[0].Reason)
	}
	requireAccepted(test, Plan(loaded, propose(test, loaded, inLibrary, inside),
		Options{PinnedLibraries: map[string]string{"fixture/library": "the whole world"}}), 2)
}

// A package whose representation can't be built is one nobody read, so every name it can reach is refused, saying so,
// and a name it can't reach is not.
func TestAPackageThatCannotBeReadRefusesWhatItCanReach(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype Held struct{ srcField int }\n\nfunc (Held) RunHTTP() {}\n",
		"internal/b/b.go": "package b\n\nimport \"fixture/internal/a\"\n\nvar held a.Held\n",
		"internal/c/c.go": "package c\n\ntype apart struct{ srcOther int }\n",
	}).load(test)
	doors := readInterfaceDoors(&renaming{workspace: loaded, keyer: newKeyer(loaded.Roots[0].Fset)}, nil)
	doors.unbuilt["fixture/internal/b"] = "planted"
	of := func(wanted target) *candidate {
		proposal := propose(test, loaded, wanted)[0]
		return &candidate{
			Rename: Rename{Key: doors.renaming.keyer.key(proposal.Object), Kind: wanted.Kind}, object: proposal.Object,
		}
	}
	reached := doors.refusal(of(target{PackageSuffix: "internal/a", Name: "srcField", Kind: KindField}))
	if !strings.Contains(reached, "fixture/internal/b") || !strings.Contains(reached, "planted") {
		test.Errorf("a name the package can reach reads %q", reached)
	}
	method := of(target{PackageSuffix: "internal/a", Name: "RunHTTP", Kind: KindMethod})
	if called := doors.methodRefusal(method, "net/rpc"); !strings.Contains(called, "planted") {
		test.Errorf("a method the package can reach reads %q", called)
	}
	if apart := doors.refusal(of(target{PackageSuffix: "internal/c", Name: "srcOther", Kind: KindField})); apart != "" {
		test.Errorf("a name the package can't reach is refused: %q", apart)
	}
	// One that came without its syntax is as unread.
	for _, analyzed := range loaded.Analyzed {
		if analyzed.PkgPath == "fixture/internal/c" {
			analyzed.Syntax = nil
		}
	}
	doors = readInterfaceDoors(doors.renaming, nil)
	if reason := doors.unbuilt["fixture/internal/c"]; !strings.Contains(reason, "without its syntax") {
		test.Errorf("a package with no syntax reads as %q", reason)
	}
}
