package check

import (
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/cache"
)

// declaredPath is the path of the declared reads fixture's package.
const declaredPath = "example.com/declared"

// declaredReads are what a use of a type's name, or of what it declares, must read past the type's own line, by what
// tells the two builds apart: the declarations both hold, and Word or Inner as the host and the build declare it. Word
// is a slice in both, so a line that writes only its name, or its kind, reads alike.
var declaredReads = map[string]struct {
	declared string
	host     string
	build    string
	kind     build_reads.UseKind
}{
	"an interface an interface embeds": {
		declared: "type Outer interface{ Inner }\n",
		host:     "type Inner interface{ Open() }\n",
		build:    "type Inner interface{ Close() }\n",
		kind:     build_reads.UseDeclared,
	},
	"a method of an embedded type": {
		declared: "type Outer struct{ Inner }\n\ntype Inner struct{}\n",
		host:     "func (Inner) Open() {}\n",
		build:    "func (Inner) Close() {}\n",
		kind:     build_reads.UseDeclared,
	},
	"an exported field of an embedded type": {
		declared: "type Outer struct{ Inner }\n",
		host:     "type Inner struct{ Opened bool }\n",
		build:    "type Inner struct{ Closed bool }\n",
		kind:     build_reads.UseDeclared,
	},
	"an exported field two types down": {
		declared: "type Outer struct{ *Middle }\n\ntype Middle struct{ Inner }\n",
		host:     "type Inner struct{ Opened bool }\n",
		build:    "type Inner struct{ Closed bool }\n",
		kind:     build_reads.UseDeclared,
	},
	"an unexported type another embedded type embeds too": {
		declared: "type Outer struct {\n\tFirst\n\tInner\n}\n\ntype First struct{ base }\n\n" +
			"type base struct{ Held int }\n",
		host:  "type Inner struct{ count int }\n",
		build: "type Inner struct{ base }\n",
		kind:  build_reads.UseDeclared,
	},
	"a method that hides a field another embedded type has": {
		declared: "type Outer struct {\n\tFirst\n\tInner\n}\n\ntype First struct{ Held int }\n\ntype Inner struct{}\n",
		host:     "func (Inner) held() {}\n",
		build:    "func (Inner) Held() {}\n",
		kind:     build_reads.UseDeclared,
	},
	"an interface's method that hides a field another embedded type has": {
		declared: "type Outer struct {\n\tFirst\n\tInner\n}\n\ntype First struct{ Held int }\n",
		host:     "type Inner interface{}\n",
		build:    "type Inner interface{ Held() }\n",
		kind:     build_reads.UseDeclared,
	},
	"an interface an embedded one makes a constraint": {
		declared: "type Outer interface{ Inner }\n",
		host:     "type Inner interface{ Ask() }\n",
		build:    "type Inner interface {\n\tAsk()\n\tcomparable\n}\n",
		kind:     build_reads.UseDeclared,
	},
	"type terms an embedded interface gains": {
		declared: "type Outer interface{ Inner }\n",
		host:     "type Inner interface{ Ask() }\n",
		build:    "type Inner interface {\n\tAsk()\n\t~int | ~string\n}\n",
		kind:     build_reads.UseDeclared,
	},
	"a constraint two interfaces down": {
		declared: "type Outer interface{ Middle }\n\ntype Middle interface{ Inner }\n",
		host:     "type Inner interface{ Ask() }\n",
		build:    "type Inner interface {\n\tAsk()\n\tcomparable\n}\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias inside an embedded interface's terms": {
		declared: "type Outer interface{ Inner }\n\ntype Inner interface{ []Word | ~string }\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseDeclared,
	},
	"the kind of an embedded type": {
		declared: "type Outer struct{ Inner }\n",
		host:     "type Inner struct{}\n",
		build:    "type Inner int\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias a field writes": {
		declared: "type Outer struct{ Held Word }\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias an unexported field writes": {
		declared: "type Outer struct{ held Word }\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias a method writes": {
		declared: "type Outer struct{}\n\nfunc (Outer) Get() Word { return nil }\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias a promoted method writes": {
		declared: "type Outer struct{ Inner }\n\ntype Inner struct{}\n\nfunc (Inner) Get() Word { return nil }\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias a promoted field writes": {
		declared: "type Outer struct{ Inner }\n\ntype Inner struct{ Held Word }\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias a field writes beside an embedded type": {
		declared: "type Outer struct {\n\tInner\n\tHeld Word\n}\n\ntype Inner struct{}\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias a constraint writes beside an embedded type": {
		declared: "type Outer[Value interface{ Get() Word }] struct{ Inner }\n\ntype Inner struct{}\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseDeclared,
	},
	"an alias a type's constraint writes": {
		declared: "type Outer[Value interface{ Get() Word }] struct{}\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseName,
	},
	"an alias an alias's constraint writes": {
		declared: "type Outer[Value interface{ Get() Word }] = int\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseName,
	},
	"an alias of an alias": {
		declared: "type Outer = []Word\n",
		host:     "type Word = []int32\n",
		build:    "type Word = []int64\n",
		kind:     build_reads.UseName,
	},
}

// A use of a type reads what each row names, though the type's own line, which writes the name of what differs, is the
// same in both builds: Outer digests apart as a use of the row's kind, and alike against the host's own twin, so what
// tells them apart is the difference and nothing else.
func TestAUseOfATypeReadsPastTheNamesItsLineWrites(test *testing.T) {
	test.Parallel()

	for name, read := range declaredReads {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			digest := func(differing string) cache.Key {
				checked := checkedInMemory(test, declaredPath, "package declared\n\n"+read.declared+"\n"+differing, nil)
				return measuredReadsBuild().useDigest(checked.Scope().Lookup("Outer"), read.kind)
			}
			host := digest(read.host)
			if digest(read.build) == host {
				test.Error("Outer reads alike in both builds")
			}
			if digest(read.host) != host {
				test.Error("Outer reads apart from the host's own twin")
			}
		})
	}
}

// What an importer can't select of an embedded type is no part of what a type declares: os.File embeds a struct of
// unexported fields and methods laid out by target, and every package that holds a *os.File would be checked again in
// each build.
func TestAnEmbeddedTypesUnexportedMembersAreNoPartOfWhatATypeDeclares(test *testing.T) {
	test.Parallel()

	digest := func(member string) cache.Key {
		checked := checkedInMemory(test, declaredPath,
			"package declared\n\ntype File struct{ *file }\n\n"+member+"\n", nil)
		return measuredReadsBuild().useDigest(checked.Scope().Lookup("File"), build_reads.UseDeclared)
	}
	want := digest("type file struct{ descriptor int32 }")
	for name, member := range map[string]string{
		"field":  "type file struct{ handle uintptr }",
		"method": "type file struct{ descriptor int32 }\n\nfunc (*file) close() {}",
	} {
		if digest(member) != want {
			test.Errorf("File reads apart by a %s no importer can select", name)
		}
	}
}

// What a type whose methods have type parameters of their own declares (go 1.27) is written once, however each
// instance's method leads to another: by a use of what it declares, of it whole, and of a type that embeds an instance
// of it, whose methods are the instance's own. Two checks of one source read alike. A walk that doesn't end takes all
// the stack or memory there is, so the process is stopped by its own words well before that.
func TestATypeWithGenericMethodsIsReadOnce(test *testing.T) {
	test.Parallel()

	const source = "package declared\n\ntype Option[Value any] struct{ Values []Value }\n\n" +
		"func (Option[Value]) Map[Changed any](func(Value) Changed) (option Option[Changed]) { return }\n\n" +
		"func (Option[Value]) Group[Changed any](func(Value) Changed) (option Option[[]Changed]) { return }\n\n" +
		"type Holder struct{ Option[int] }\n"
	stopped := time.AfterFunc(10*time.Second, func() { panic("reading a type with generic methods doesn't end") })
	defer stopped.Stop()
	for _, name := range []string{"Option", "Holder"} {
		for _, kind := range []build_reads.UseKind{build_reads.UseName, build_reads.UseDeclared, build_reads.UseWhole} {
			digest := func() cache.Key {
				checked := checkedInMemory(test, declaredPath, source, nil)
				return measuredReadsBuild().useDigest(checked.Scope().Lookup(name), kind)
			}
			first, again := digest(), digest()
			if first != again {
				test.Errorf("%s reads apart from itself as a use of kind %s", name, kind)
			}
		}
	}
}
