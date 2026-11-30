package build_dependence

import (
	"go/types"
	"strings"
	"testing"
)

// A type defined from another type's name, `type Extra platformExtra`, has that type's shape: its fields and the
// methods its embedded fields promote are the named type's, so they move with it though the declaration reads alike
// in every build. In the definedfrom fixture platformExtra has no field on the host and a Name, a string, on linux,
// and platformPart embeds nothing on the host and Gadget, with its Spin, on linux. Inner embeds Wrap and a pointer to
// Extra, so its Name is Wrap's Base's, an int two levels down, on the host and Extra's own string on linux; Holder
// embeds a pointer to Part, so it has Spin, and implements Spinner, on linux alone.
//
// The bit that must be set on Extra, Part, Inner and Holder is the name bit: it carries a type's method set and what
// its embedded fields promote, a pointer or a conversion to an interface reads a type by that bit alone, as Boxed
// reads Holder, and a field selection reads every type on its path by it, as Label reads Inner. So Label and Boxed are
// dependent, and Label's records really differ between the builds (checkUnits). Steady, defined from Base, which no
// build changes, keeps both bits unset, and so do Kept, which embeds a pointer to it, and Named, which reads its Name.
//
// An alias on either side is the same: FromAlias, defined from Target, an alias of platformExtra, has platformExtra's
// shape through the alias, so its name bit is set, and AliasInner's and AliasLabel's with it; and Embeds, which embeds
// a pointer to ExtraAlias, an alias of Extra, promotes Extra's fields through the alias, so its name bit is set, where
// its underlying bit alone would be set by the pointer it holds. The graph read back from its records resolves and
// judges alike.
func TestATypeDefinedFromAPlatformTypeReadsItsShape(test *testing.T) {
	test.Parallel()

	judged := judge(test, "definedfrom", linuxBuild)
	expectVerdicts(test, verdicts(test, judged.host, judged.dependence), map[string]bool{
		"type platformExtra": true,
		"type platformPart":  true,
		"type Base":          false,
		"type Wrap":          false,
		"type Extra":         true,
		"type Inner":         true,
		"func Label":         true,
		"type Gadget":        false,
		"method Gadget.Spin": false,
		"type Part":          true,
		"type Holder":        true,
		"type Spinner":       false,
		"func Boxed":         true,
		"type Steady":        false,
		"type Kept":          false,
		"func Named":         false,
		"type Target":        true,
		"type FromAlias":     true,
		"type AliasInner":    true,
		"func AliasLabel":    true,
		"type ExtraAlias":    true,
		"type Embeds":        true,
		"func EmbedsLabel":   true,
	})

	checked := checkUnits(judged.host, judged.build, judged.dependence)
	for _, miss := range checked.misses {
		test.Errorf("independent and records differently: %s", miss)
	}
	if len(checked.unexportedUntouched) > 0 {
		test.Errorf("want no unit differing only in unexported fields it never selects, got %q",
			checked.unexportedUntouched)
	}
	if checked.dependentDiffer == 0 {
		test.Error("no dependent unit records differently, so the comparison does not see Label's Name move")
	}

	live := graphOf(judged.host, nil)
	expectNoUnnameable(test, "definedfrom", live)
	recorded := recordedGraphOf(test, live)
	expectAlike(test, "definedfrom resolved", resolvedLines(live), resolvedLines(recorded))
	recordedDependence := recorded.Against(judged.difference)
	expectAlike(test, "definedfrom under linux", unitVerdicts(judged.dependence), unitVerdicts(recordedDependence))
	for _, graph := range []struct {
		name       string
		dependence *Dependence
	}{
		{"the live graph", judged.dependence},
		{"the graph read back from its records", recordedDependence},
	} {
		for _, name := range []struct {
			local string
			named bool
		}{
			{"Extra", true},
			{"Part", true},
			{"Inner", true},
			{"Holder", true},
			{"FromAlias", true},
			{"AliasInner", true},
			{"ExtraAlias", true},
			{"Embeds", true},
			{"Steady", false},
			{"Kept", false},
		} {
			bits, isDeclared := graph.dependence.NameBits("example.com/definedfrom", name.local)
			if !isDeclared {
				test.Errorf("%s: no unit of the definedfrom fixture declares it in %s", name.local, graph.name)
				continue
			}
			switch {
			case name.named && !bits.Name:
				test.Errorf("%s: want its name bit set on linux in %s, got %+v", name.local, graph.name, bits)
			case !name.named && bits != (Bits{}):
				test.Errorf("%s: want neither bit set on linux in %s, as no build changes it, got %+v", name.local,
					graph.name, bits)
			}
		}
	}
}

// A member's bit reads what its own line observes (#mtfdb1m). The line of a var, a function, a field or an interface's
// method writes every unexported field that is not embedded of each unnamed struct its type reaches before a named
// type by the field's properties in the build, its size first, and such a struct has no name whose underlying bit
// could carry them. In the observed fixture Pad is 4 bytes on the host and 8 on linux and Guard's word an int32 and a
// func(), while every declaration reads alike, so only Pad's and Guard's underlying bits are seeded through.
//
// Set: Held, whose struct holds a Pad by value; Behind, which points at such a struct, since the line writes the
// field wherever the struct is; Shelved, whose struct holds a Shelf, neither of whose bits is set, since a field
// prints as the Guards behind Shelf's slice do and only a walk that enters Shelf's declaration finds them; Give, by
// its result; Outer's Inner, a field; and Taker's Take, an interface's method. Unset, each line reading alike:
// Pointed and Guarded, a pointer being as long and printing alike whatever it points at; Named, written by its name;
// and Exported and Embedded, whose fields the line enters and writes by name. Inferred's Inner is a field no unit
// declares, its var declaring no type, and is read through its type as a member's own, both bits set, by each reader
// of such an object: the live graph, the graph read back from its records by the object's name, and another graph's
// counterparts by that name; and SelectsLocal, which selects such a field of a local, is dependent by what its
// record keeps of the field's type. PassesLocal, which hands on a local of an unnamed struct holding Guards, is
// dependent, a body's local read as a package-level var of its type is; ReentersLocal, whose local holds a Box of
// itself in an observed field and a Shelf beside it, is dependent, the observation meeting the local within the
// local's own walk and entering it again; and Sharer's Share is set, whose parameter holds one instance in an observed
// field and in an exported one, so one walk meets its type argument both ways. The graph read back from its records
// resolves and judges alike.
//
// Read a member's own type as any name (borrowedMemberReferences) and each of the set ones is unset; stop observe at a
// named type and Shelved alone is; read an object no unit declares through its type as any name, in any one of its
// five readers, and Inferred's Inner is unset there, or SelectsLocal or PassesLocal independent; let a type met in an
// observation stand for one met in the member's walk (walkKey) and Share is unset; let an observation that meets a
// local within the local's own walk read only its type arguments (enter) and ReentersLocal is independent.
func TestAMemberReadsWhatItsOwnLineObservesOfAnUnnamedStruct(test *testing.T) {
	test.Parallel()

	judged := judge(test, "observed", linuxBuild)
	held, isHeld := judged.host["example.com/observed"]
	if !isHeld {
		test.Fatal("the observed fixture has no package example.com/observed")
	}
	scope := held.Types.Scope()
	firstField := func(name string) types.Object {
		structure, isStruct := scope.Lookup(name).Type().Underlying().(*types.Struct)
		if !isStruct || structure.NumFields() == 0 {
			test.Fatalf("the observed fixture's %s is no struct with a field", name)
		}
		return structure.Field(0)
	}
	firstMethod := func(name string) types.Object {
		declared, isInterface := scope.Lookup(name).Type().Underlying().(*types.Interface)
		if !isInterface || declared.NumExplicitMethods() == 0 {
			test.Fatalf("the observed fixture's %s is no interface with a method", name)
		}
		return declared.ExplicitMethod(0)
	}

	live := graphOf(judged.host, nil)
	expectNoUnnameable(test, "observed", live)
	recorded := recordedGraphOf(test, live)
	expectAlike(test, "observed resolved", resolvedLines(live), resolvedLines(recorded))
	recordedDependence := recorded.Against(judged.difference)
	expectAlike(test, "observed under linux", unitVerdicts(judged.dependence), unitVerdicts(recordedDependence))
	identified := NewIdentifiedObjects(recordedDependence, map[*types.Package]string{held.Types: held.ID})
	byName := NewCounterparts(recorded, recordedDependence)
	for _, graph := range []struct {
		name       string
		dependence *Dependence
	}{
		{"the live graph", judged.dependence},
		{"the graph read back from its records", recordedDependence},
	} {
		judgedUnits := verdicts(test, judged.host, graph.dependence)
		for _, name := range []string{"func SelectsLocal", "func PassesLocal", "func ReentersLocal"} {
			if !judgedUnits[name] {
				test.Errorf("%s: want it dependent on linux in %s, by what its local's type observes, got independent",
					name, graph.name)
			}
		}
	}

	for _, each := range []struct {
		name   string
		object types.Object
		want   Bits
	}{
		{"Pad", scope.Lookup("Pad"), Bits{Underlying: true}},
		{"Guard", scope.Lookup("Guard"), Bits{Underlying: true}},
		{"Shelf", scope.Lookup("Shelf"), Bits{}},
		{"Held", scope.Lookup("Held"), Bits{Name: true}},
		{"Behind", scope.Lookup("Behind"), Bits{Name: true}},
		{"Shelved", scope.Lookup("Shelved"), Bits{Name: true}},
		{"Pointed", scope.Lookup("Pointed"), Bits{}},
		{"Guarded", scope.Lookup("Guarded"), Bits{}},
		{"Named", scope.Lookup("Named"), Bits{}},
		{"Exported", scope.Lookup("Exported"), Bits{}},
		{"Embedded", scope.Lookup("Embedded"), Bits{}},
		{"Give", scope.Lookup("Give"), Bits{Name: true}},
		{"Outer's Inner", firstField("Outer"), Bits{Name: true}},
		{"Taker's Take", firstMethod("Taker"), Bits{Name: true}},
		{"Sharer's Share", firstMethod("Sharer"), Bits{Name: true}},
		{"Inferred's Inner, which no unit declares", firstField("Inferred"), Bits{Name: true, Underlying: true}},
	} {
		if got := judged.dependence.ObjectBits(each.object); got != each.want {
			test.Errorf("%s: want its bits %+v on linux, got %+v", each.name, each.want, got)
		}
		if got := identified.Bits(each.object); got != each.want {
			test.Errorf("%s: want its bits %+v on linux by its name in the graph read back, got %+v", each.name,
				each.want, got)
		}
		name, underlying := byName.DependentObject(each.object)
		if got := (Bits{Name: name, Underlying: underlying}); got != each.want {
			test.Errorf("%s: want its bits %+v on linux by its counterpart's name, got %+v", each.name, each.want, got)
		}
	}
}

// architectureBuild is a linux build on architecture, named by both, whatever the host's `GOARCH`: loading for another
// architecture needs no machine of it, so two such builds differ by architecture on any host.
func architectureBuild(architecture string) fixtureBuild {
	var environment []string
	for _, pair := range buildEnvironment("linux", "") {
		if !strings.HasPrefix(pair, "GOARCH=") {
			environment = append(environment, pair)
		}
	}
	return fixtureBuild{name: "linux/" + architecture, environment: append(environment, "GOARCH="+architecture)}
}

// A named type's underlying bit reads a struct behind a pointer that no expression names (#mtfdb1m). A selection
// through a defined pointer type dereferences it, and so does a field promoted through an embedded pointer, and the
// body holds no expression of the struct's type for its own reads to stop at, so the named type's underlying bit is
// the one read that carries the struct's layout. In the pointed fixture Pad's length moves with the architecture,
// while every declaration reads alike, loaded as amd64 against arm64 and as 386 against arm, each pair on any host:
// the bits read no word size, so a 32-bit pair, where SA1027 judges a field's offset, reads as a 64-bit one does.
//
// Underlying set: Counted and Exposed, defined pointers to an unnamed struct holding a Pad, its fields unexported and
// exported; Pointer and Pointers, to an Inner through one pointer and two; Holder, which embeds a pointer to an Inner;
// and Chained, which embeds a pointer to a Holder. The same spelled through an alias, each underlying set:
// InnerPointer, `= *Inner`, and AliasHolder, which embeds it; Shared, `= struct{ *Inner }`, and Wrapper, which embeds
// it, so the embedded pointer sits inside a struct no named type declares; and SharedPointer, a defined pointer to
// Shared. Neither bit set: Linked, whose pointer is a field it does not embed, and Listed, a slice of pointers, which a
// body names by expressions of their own. Each name bit is unset, as no build changes what a name of them carries. The
// graph read back from its records resolves and judges alike.
//
// Read a named type's underlying with a name behind each pointer, as before the rule, and every set one is unset; read
// an embedded pointer's element as a name and Holder and Chained are; read it for a field that is not embedded and
// Linked is set; read an alias's underlying bit as its target in full alone, with no pointer rule, and InnerPointer,
// Shared and Wrapper are unset, and AliasHolder and SharedPointer too unless the rule sees through an alias
// (types.Unalias) itself.
func TestANamedTypesUnderlyingReadsAStructBehindAPointerNoExpressionNames(test *testing.T) {
	test.Parallel()

	for _, pair := range []struct{ host, build string }{{"amd64", "arm64"}, {"386", "arm"}} {
		host := loadFixture(test, "pointed", architectureBuild(pair.host))
		built := loadFixture(test, "pointed", architectureBuild(pair.build))
		difference := differenceOf(host, built)
		live := graphOf(host, nil)
		expectNoUnnameable(test, "pointed", live)
		recorded := recordedGraphOf(test, live)
		expectAlike(test, "pointed resolved", resolvedLines(live), resolvedLines(recorded))
		against := pair.build + " against " + pair.host
		for _, graph := range []struct {
			name       string
			dependence *Dependence
		}{
			{"the live graph", live.Against(difference)},
			{"the graph read back from its records", recorded.Against(difference)},
		} {
			for _, each := range []struct {
				local string
				want  Bits
			}{
				{"Pad", Bits{Underlying: true}},
				{"Counted", Bits{Underlying: true}},
				{"Exposed", Bits{Underlying: true}},
				{"Inner", Bits{Underlying: true}},
				{"Pointer", Bits{Underlying: true}},
				{"Pointers", Bits{Underlying: true}},
				{"Holder", Bits{Underlying: true}},
				{"Chained", Bits{Underlying: true}},
				{"InnerPointer", Bits{Underlying: true}},
				{"AliasHolder", Bits{Underlying: true}},
				{"Shared", Bits{Underlying: true}},
				{"Wrapper", Bits{Underlying: true}},
				{"SharedPointer", Bits{Underlying: true}},
				{"Linked", Bits{}},
				{"Listed", Bits{}},
			} {
				bits, isDeclared := graph.dependence.NameBits("example.com/pointed", each.local)
				switch {
				case !isDeclared:
					test.Errorf("%s: no unit of the pointed fixture declares it in %s", each.local, graph.name)
				case bits != each.want:
					test.Errorf("%s: want its bits %+v on %s in %s, got %+v", each.local, each.want, against,
						graph.name, bits)
				}
			}
		}
	}
}
