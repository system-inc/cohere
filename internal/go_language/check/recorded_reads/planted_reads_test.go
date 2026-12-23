package recorded_reads

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"sync"
)

// foreignSource is the package plantedReads read.
const foreignSource = `package foreign

type Box[Held any] struct{ held Held }

func (Box[Held]) Open() {}

type Word = uint32

type Twice = Word

type Opener interface{ Open() }

type Struct struct{ Field int }

func (*Struct) Open() {}

type inner struct{ Field int }

type Outer struct{ *inner }

type Reference *Struct

type List []Struct

type Row [2]Struct

type Index map[string]Struct

type Stream chan Struct

type Handler func(Struct) bool
`

// plantedRead is one read of the foreign package, made as a pass on another package makes one, and what is heard of
// it: exactly want, no less and nothing the type checker reads on the way.
type plantedRead struct {
	name string
	want string
	read func(typeOf func(name string) types.Type, own *types.Package)
}

// plantedReads are the ways a pass comes to read a type that the listener has to tell apart.
var plantedReads = []plantedRead{
	{name: "nothing", want: "", read: func(func(string) types.Type, *types.Package) {
		// Nothing is read, so nothing may be heard.
	}},
	{name: "a type's kind", want: "kind Struct", read: func(typeOf func(string) types.Type, _ *types.Package) {
		types.IsInterface(typeOf("Struct"))
	}},
	{name: "a type's field", want: "content Struct, kind Struct",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			fieldOf(typeOf("Struct"))
		}},
	{name: "a pointer's element", want: "content Reference, kind Reference",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			partOf(typeOf("Reference"))
		}},
	{name: "a slice's element", want: "content List, kind List",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			partOf(typeOf("List"))
		}},
	{name: "an array's element", want: "content Row, kind Row",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			partOf(typeOf("Row"))
		}},
	{name: "a map's key", want: "content Index, kind Index",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			partOf(typeOf("Index"))
		}},
	{name: "a channel's element", want: "content Stream, kind Stream",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			partOf(typeOf("Stream"))
		}},
	{name: "a function's parameters", want: "content Handler, kind Handler",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			partOf(typeOf("Handler"))
		}},
	{name: "a type parameter's constraint", want: "constraint Held, parameters Box",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			if generic, isNamed := typeOf("Box").(*types.Named); isNamed {
				generic.TypeParams().At(0).Constraint()
			}
		}},
	{name: "an alias of an alias", want: "alias Twice, alias Word",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			types.Unalias(typeOf("Twice"))
		}},
	{name: "an instance's kind, which the call fills in from its generic", want: "kind Box",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			types.IsInterface(instanceOf(typeOf("Box")))
		}},
	{name: "an instance's field", want: "content Box, kind Box",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			fieldOf(instanceOf(typeOf("Box")))
		}},
	// types.Implements asks whether the pointed to type is valid, so its kind is read beside the lookup.
	{name: "what a helper reads for its caller",
		want: "content Opener, kind Opener, kind Struct, lookup Struct.Open",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			implementsOpener(typeOf("Struct"), typeOf("Opener"))
		}},
	{name: "a method a type lacks, whose embedded fields the type checker then walks",
		want: "content Opener, kind Opener, kind Outer, lookup Outer.Open",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			implementsOpener(typeOf("Outer"), typeOf("Opener"))
		}},
	{name: "a method set", want: "methodset Struct", read: func(typeOf func(string) types.Type, _ *types.Package) {
		types.NewMethodSet(types.NewPointer(typeOf("Struct")))
	}},
	{name: "a lookup in a type of the pass's own, through what it embeds",
		want: "content Struct, kind Struct, method Struct.Field",
		read: func(typeOf func(string) types.Type, own *types.Package) {
			embedded := types.NewField(token.NoPos, own, "Struct", typeOf("Struct"), true)
			ownType := types.NewNamed(types.NewTypeName(token.NoPos, own, "Own", nil),
				types.NewStruct([]*types.Var{embedded}, nil), nil)
			types.LookupFieldOrMethod(ownType, true, own, "Field")
		}},
	{name: "a package's name", want: "package foreign", read: func(typeOf func(string) types.Type, _ *types.Package) {
		_ = packageOf(typeOf("Struct")).Name()
	}},
	{name: "a name looked up in a package's scope", want: "scope foreign.Struct",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			packageOf(typeOf("Struct")).Scope().Lookup("Struct")
		}},
	{name: "every name in a package's scope", want: "names foreign",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			packageOf(typeOf("Struct")).Scope().Names()
		}},
	{name: "a name looked up in a scope that is no package's", want: "",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			types.NewScope(packageOf(typeOf("Struct")).Scope(), token.NoPos, token.NoPos, "a block").Lookup("Struct")
		}},
	{name: "a read on a goroutine the pass starts", want: "kind Struct",
		read: func(typeOf func(string) types.Type, _ *types.Package) {
			var group sync.WaitGroup
			group.Go(func() { types.IsInterface(typeOf("Struct")) })
			group.Wait()
		}},
}

// packageOf is the package that declares declared, a named type.
func packageOf(declared types.Type) *types.Package {
	named, isNamed := declared.(*types.Named)
	if !isNamed {
		// Invariant: plantedReads ask it of foreignSource's named types alone.
		panic("recorded_reads: " + declared.String() + " is no named type")
	}
	return named.Obj().Pkg()
}

// partOf reads one type that composite, a type whose underlying type is made of others, is made of.
func partOf(composite types.Type) types.Type {
	switch underlying := composite.Underlying().(type) {
	case *types.Pointer:
		return underlying.Elem()
	case *types.Slice:
		return underlying.Elem()
	case *types.Array:
		return underlying.Elem()
	case *types.Map:
		return underlying.Key()
	case *types.Chan:
		return underlying.Elem()
	case *types.Signature:
		return underlying.Params()
	default:
		// Invariant: plantedReads ask it of foreignSource's composite types alone.
		panic("recorded_reads: " + composite.String() + " is made of no other type")
	}
}

// fieldOf reads the first field of structure, a type whose underlying type is a struct with one.
func fieldOf(structure types.Type) *types.Var {
	composite, isStruct := structure.Underlying().(*types.Struct)
	if !isStruct {
		// Invariant: plantedReads ask it of foreignSource's structs alone.
		panic("recorded_reads: " + structure.String() + " is no struct")
	}
	return composite.Field(0)
}

// instanceOf is generic, a type with one type parameter, instantiated by int.
func instanceOf(generic types.Type) types.Type {
	instance, instanceError := types.Instantiate(nil, generic, []types.Type{types.Typ[types.Int]}, false)
	if instanceError != nil {
		// Invariant: plantedReads ask it of Box alone, which any type instantiates.
		panic("recorded_reads: " + instanceError.Error())
	}
	return instance
}

// implementsOpener asks whether a pointer to implementer implements opener, an interface type's name.
func implementsOpener(implementer types.Type, opener types.Type) bool {
	interfaceType, isInterface := opener.Underlying().(*types.Interface)
	return isInterface && types.Implements(types.NewPointer(implementer), interfaceType)
}

// hearPlanted is what each of plantedReads is heard to read, by its name.
func hearPlanted(heard *listener) (map[string]string, error) {
	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "foreign.go", foreignSource, parser.SkipObjectResolution)
	if parseError != nil {
		return nil, parseError
	}
	foreign, checkError := (&types.Config{}).Check("foreign", fileSet, []*ast.File{file}, nil)
	if checkError != nil {
		return nil, fmt.Errorf("type-checking the planted reads' package: %w", checkError)
	}
	heard.learn(foreign)
	own := types.NewPackage("own", "own")
	// Looked up before any read is made, since a look in another package's scope is a read of its own.
	declared := map[string]types.Type{}
	for _, name := range foreign.Scope().Names() {
		declared[name] = foreign.Scope().Lookup(name).Type()
	}
	typeOf := func(name string) types.Type { return declared[name] }
	read := map[string]string{}
	for _, planted := range plantedReads {
		gathered := heard.hear(own, "planted", func() { planted.read(typeOf, own) })
		var names []string
		for key := range gathered.reads {
			of := foreign.Name()
			switch {
			case key.of != nil:
				of = key.of.Name()
			case key.under != nil:
				of = heard.ownersOf(key.under)[0].Name()
			}
			names = append(names, strings.TrimSuffix(key.kind+" "+of+"."+key.name, "."))
		}
		slices.Sort(names)
		read[planted.name] = strings.Join(names, ", ")
	}
	return read, nil
}
