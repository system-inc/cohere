package generated_project

import (
	"fmt"
	"strconv"
	"strings"
)

// The files every module may import from, with no extension.
const (
	collectionsPath = "source/foundation/Collections"
	shapesPath      = "source/foundation/Shapes"
	gaugePath       = "source/foundation/BaseGauge"
	hubEntryPath    = "source/foundation/HubEntry"
	middlePath      = "source/foundation/Middle"
	leafPath        = "source/foundation/Leaf"
)

// reachRoot is the interface each module of a reach holds a value of, and its file.
type reachRoot struct {
	path string
	name string
}

// reachRoots is each reach's root, reachAlone having none.
var reachRoots = map[reach]reachRoot{
	reachHub:    {path: hubEntryPath, name: "HubEntryInterface"},
	reachMiddle: {path: middlePath, name: "MiddleInterface"},
	reachLeaf:   {path: leafPath, name: "LeafInterface"},
}

// section is one kind of type work, written over a module's own types: its part of module.txtar, and what it imports
// from Collections.ts.
type section struct {
	part    string
	imports []string
}

// sections are the kinds of type work a module holds.
var sections = []section{
	{part: "gather", imports: []string{"gathered", "mapped"}},
	{part: "describe"},
	{part: "load", imports: []string{"type SettledType", "settled"}},
	{part: "flat", imports: []string{"type FlattenedType", "valueAt"}},
	{part: "arrange", imports: []string{"arranged"}},
	{part: "change", imports: []string{"type ChangesType", "changed"}},
}

// classKind is what a module's class is.
type classKind int

const (
	classNone classKind = iota
	classPlain
	// classInheriting extends the project's BaseGauge and holds the accessor only through it.
	classInheriting
	classGeneric
	// classTagged holds its accessor under `Symbol.toStringTag`.
	classTagged
)

// classParts is each kind of class's part of module.txtar.
var classParts = map[classKind]string{
	classPlain:      "class-plain",
	classInheriting: "class-inheriting",
	classGeneric:    "class-generic",
	classTagged:     "class-tagged",
}

// modulesInArea is how many modules share a folder.
const modulesInArea = 25

// modulesPerNamespace is how many modules with patterns there are to each one that takes a function out of another
// module's namespace by a pattern.
const modulesPerNamespace = 10

// module is one numbered module: where it stands in the project and what is in it.
type module struct {
	number  int
	noun    string
	reach   reach
	imports []*module
	class   classKind
	// accessor is the accessor of its class, and the member its copy's interface declares.
	accessor accessorName
	// carries is the module whose class this one carries to an interface, nil for none.
	carries *module
	// copies is whether it spreads a value of an interface with an accessor's name.
	copies bool
	// component is whether it declares a component that spreads its props.
	component bool
	// renders is the module whose component this one renders beside its own, nil for none.
	renders *module
	// sections is the type work written in it.
	sections []section
	// recursive is whether it declares types that hold themselves and hands literals of them to wider ones.
	recursive bool
	// walked is whether it declares a generic shape whose methods return it wrapped, with what else makes the rules'
	// flow walk go far (Extras.Walked).
	walked bool
	// patterns is whether it declares a component that takes its props, and what its hooks give, apart by patterns
	// (Extras.Patterns).
	patterns bool
	// isCallableCopied is whether it copies a value of an interface with callable members alone, those callable has
	// (Extras.PackageClasses).
	isCallableCopied bool
	callable         methodClass
}

// walkedCodes is how many literals the narrower of a walked module's two unions holds, and the wider one half as many
// again. walkedRows is how many rows its table has, each written as a literal of its own.
const (
	walkedCodes = 40
	walkedRows  = 40
)

// name is what the module is named: its noun and its number, `Lantern0123`.
func (one *module) name() string {
	return fmt.Sprintf("%s%04d", one.noun, one.number)
}

// gauge is the name of the module's class.
func (one *module) gauge() string {
	return one.name() + "Gauge"
}

// path is the module's file, a .tsx when it holds a component.
func (one *module) path() string {
	if one.component || one.patterns {
		return one.importPath() + ".tsx"
	}
	return one.importPath() + ".ts"
}

// importPath is the module's path below the project with no extension.
func (one *module) importPath() string {
	return fmt.Sprintf("source/areas/area-%03d/%s", one.number/modulesInArea, one.name())
}

// text is the module's whole file, made of parts, module.txtar's by name.
func (one *module) text(parts map[string]string) string {
	names := imported{}
	var body strings.Builder
	// write adds a part, the module's own names in it, and each of values, a word of the part's and what stands for it.
	write := func(part string, values ...string) {
		words := append([]string{"NAME", one.name(), "NUMBER", fmt.Sprint(one.number)}, values...)
		body.WriteString("\n" + strings.NewReplacer(words...).Replace(parts[part]))
	}
	write("types", "MEMBERS", one.members(names))
	for turn, each := range one.sections {
		for _, name := range each.imports {
			names.add(collectionsPath, name)
		}
		write(each.part, "TURN", fmt.Sprint(turn))
	}
	if one.class != classNone {
		if one.class == classInheriting {
			names.add(gaugePath, "BaseGauge")
		}
		write(classParts[one.class], "ACCESSOR", one.accessor.name, "HELD", one.accessor.of,
			"VALUE", one.accessor.value)
	}
	if one.carries != nil {
		names.add(one.carries.importPath(), one.carries.gauge())
		names.add(shapesPath, typeMark+one.carries.accessor.shape())
		write("road", "SHAPE", one.carries.accessor.shape(), "CARRIED", one.carries.gauge())
	}
	if one.copies {
		write("copy", "ACCESSOR", one.accessor.name, "HELD", one.accessor.of)
	}
	if one.component {
		write("component")
		shown := one
		if one.renders != nil {
			shown = one.renders
			names.add(shown.importPath(), shown.name())
		}
		write("page", "SHOWN", shown.name())
	}
	if one.patterns {
		// A file's one component is named for the file, so a module that has one already gives this another name.
		panel := one.name()
		if one.component {
			panel += "Panel"
		}
		write("patterns", "PANEL", panel)
		if one.number%modulesPerNamespace == 0 && len(one.imports) != 0 {
			other := one.imports[0]
			names.add(other.importPath(), namespaceMark+"Parts")
			names.add(other.importPath(), typeMark+other.name()+"PanelProperties")
			write("namespace", "OTHER", other.name())
		}
	}
	if one.isCallableCopied {
		write("callable", "MEMBERS", one.callable.callableMembers())
		if one.number/modulesPerCallableCopy%5 == 0 {
			names.add(one.callable.packageName(), one.callable.name())
			write("callable-road", "WORKER", one.callable.name())
		}
	}
	if one.recursive {
		write("recursive")
	}
	if one.walked {
		write("walked", one.walkedWords()...)
	}
	return names.text() + body.String()
}

// walkedWords is the words of the walked part that are too long to write out, each with what stands for it: its two
// unions of literals, and its table's rows in both types and as a value. The longer word of two that start alike comes
// first, since a replacer takes the first that fits.
func (one *module) walkedWords() []string {
	var codes strings.Builder
	var widerCodes strings.Builder
	var rows strings.Builder
	var widerRows strings.Builder
	var rowValues strings.Builder
	for code := range walkedCodes + walkedCodes/2 {
		union := &codes
		if code >= walkedCodes {
			union = &widerCodes
		}
		if union.Len() != 0 {
			union.WriteString(" | ")
		}
		union.WriteString("'code" + strconv.Itoa(code) + "'")
	}
	for row := range walkedRows {
		number := strconv.Itoa(row)
		rows.WriteString("    readonly row" + number + ": " + one.name() + "RowInterface;\n")
		widerRows.WriteString("    readonly row" + number + ": " + one.name() + "WiderRowInterface;\n")
		rowValues.WriteString("        row" + number + ": { title: 'row" + number + "', codes: ['code" + number +
			"', 'code0'], place: { row: " + number + ", spans: [" + number + ", 1] } },\n")
	}
	return []string{"WIDERCODES", widerCodes.String(), "CODES", codes.String(), "WIDERROWS", widerRows.String(),
		"ROWVALUES", rowValues.String(), "ROWS", rows.String()}
}

// members is the lines of the module's interface that hold its reach's root and the modules it imports, each added to
// names.
func (one *module) members(names imported) string {
	var written strings.Builder
	if root, held := reachRoots[one.reach]; held {
		names.add(root.path, typeMark+root.name)
		written.WriteString("    readonly origin: " + root.name + ";\n")
	}
	for index, other := range one.imports {
		names.add(other.importPath(), typeMark+other.name()+"Interface")
		// Ignored: a strings.Builder takes every write.
		_, _ = fmt.Fprintf(&written, "    readonly part%d: %sInterface;\n", index, other.name())
	}
	return written.String()
}
