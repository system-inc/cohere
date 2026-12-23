package generated_project

import (
	"fmt"
	"math/rand/v2"
)

// reach is how much of the project a module can see, each reach seeing all the ones before it do. A module imports only
// from its own reach or a lesser one, so an edit to a reach's root moves the files of that reach and the greater ones,
// and no other.
type reach int

const (
	// reachAlone sees none of the hub, the middle and the leaf.
	reachAlone reach = iota
	reachHub
	reachMiddle
	reachLeaf
)

// The share of the modules at each reach, in thousandths, reachHub taking the rest.
const (
	thousandthsAlone  = 100
	thousandthsMiddle = 325
	thousandthsLeaf   = 25
)

// The share of the modules with each part, in thousandths. A class with an accessor is one module in fifty.
const (
	thousandthsClass     = 20
	thousandthsRoad      = 50
	thousandthsCopy      = 100
	thousandthsComponent = 60
)

// fewestClasses is the classes a small project has all the same: one of each kind classKindAt gives, and a few plain.
const fewestClasses = 10

// modulesInArea is how many modules share a folder.
const modulesInArea = 25

// importedModules is how many modules written before it a module imports, when there are as many it may.
const importedModules = 3

// nearbyModules is how far back a module looks for the ones it imports, among those it may, so chains run through the
// project and no one early module gathers every importer.
const nearbyModules = 60

// nouns are what modules are named for, with their number. They are of one length, so a line is as long in one module as
// in another and every module breaks it where the formatter would.
var nouns = []string{"Lantern", "Orchard", "Foundry", "Granary", "Cottage", "Station", "Pasture", "Thicket", "Library",
	"Kitchen"}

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
	// sections is the type work written in it, by the number of a section in sectionTexts.
	sections []int
}

// planModules is count modules planned from seed, in the order they are numbered. Every choice is taken from the
// generator's own numbers and never from a map's order.
func planModules(count int, seed uint64) []*module {
	// PCG's own numbers are fixed by its algorithm, where rand.Rand may turn them into a choice another way in another
	// Go release, so a choice is taken from them here.
	random := rand.NewPCG(seed, 0)
	pick := func(limit int) int { return int(random.Uint64() % uint64(limit)) }
	modules := make([]*module, count)
	for number := range modules {
		modules[number] = &module{number: number, noun: nouns[pick(len(nouns))],
			accessor: accessorNames[pick(len(accessorNames))]}
	}
	for position, number := range shuffled(count, pick) {
		modules[number].reach = reachAt(position * 1000 / count)
	}
	classes := max(fewestClasses, count*thousandthsClass/1000)
	for position, number := range shuffled(count, pick)[:classes] {
		modules[number].class = classKindAt(position)
	}
	for _, each := range modules {
		each.imports = choose(before(modules, each, func(*module) bool { return true }), importedModules, pick)
		if pick(1000) < thousandthsRoad {
			if carried := before(modules, each, carriesPlainly); len(carried) != 0 {
				// Mostly the same few pairs: the first classes a module may import.
				each.carries = carried[pick(min(len(carried), 3))]
			}
		}
		each.copies = pick(1000) < thousandthsCopy
		each.component = pick(1000) < thousandthsComponent
		if each.component {
			rendered := choose(before(modules, each, func(other *module) bool { return other.component }), 1, pick)
			if len(rendered) != 0 {
				each.renders = rendered[0]
			}
		}
		// Every kind of section twice, then up to six more, so files differ in weight as a project's do. With less in a
		// file, a run has so little to do that any rule's own work looks dear beside it.
		for section := range 2 * len(sectionTexts) {
			each.sections = append(each.sections, section%len(sectionTexts))
		}
		for range pick(7) {
			each.sections = append(each.sections, pick(len(sectionTexts)))
		}
	}
	return modules
}

// reachAt is the reach of the module at thousandth of the way through them all.
func reachAt(thousandth int) reach {
	switch {
	case thousandth < thousandthsAlone:
		return reachAlone
	case thousandth < thousandthsAlone+thousandthsMiddle:
		return reachMiddle
	case thousandth < thousandthsAlone+thousandthsMiddle+thousandthsLeaf:
		return reachLeaf
	}
	return reachHub
}

// classKindAt is the kind of the class at position among them: one in eight inherits its accessor, one in twenty is
// generic and the first of every hundred is tagged, with one of each among the first few.
func classKindAt(position int) classKind {
	switch {
	case position%100 == 0:
		return classTagged
	case position%20 == 1:
		return classGeneric
	case position%8 == 2:
		return classInheriting
	}
	return classPlain
}

// carriesPlainly is whether a module's class is one a value of the accessor's own interface may hold.
func carriesPlainly(other *module) bool {
	return other.class == classPlain
}

// before is every module numbered before one that it may import and accepts takes, in order.
func before(modules []*module, one *module, accepts func(other *module) bool) []*module {
	var found []*module
	for _, other := range modules[:one.number] {
		if other.reach <= one.reach && accepts(other) {
			found = append(found, other)
		}
	}
	return found
}

// choose is up to count of the last nearbyModules of from, each once, in the order they are numbered.
func choose(from []*module, count int, pick func(limit int) int) []*module {
	from = from[max(0, len(from)-nearbyModules):]
	if len(from) <= count {
		return from
	}
	var chosen []*module
	for index, each := range from {
		// Each is taken with the chance that leaves every one as likely as the others.
		if pick(len(from)-index) < count-len(chosen) {
			chosen = append(chosen, each)
		}
	}
	return chosen
}

// shuffled is the numbers below count, in an order pick gives.
func shuffled(count int, pick func(limit int) int) []int {
	order := make([]int, count)
	for index := range order {
		other := pick(index + 1)
		order[index], order[other] = order[other], index
	}
	return order
}

// name is what the module is named: its noun and its number, `Harbor0123`.
func (one *module) name() string {
	return fmt.Sprintf("%s%04d", one.noun, one.number)
}

// path is the module's file, a .tsx when it holds a component.
func (one *module) path() string {
	extension := "ts"
	if one.component {
		extension = "tsx"
	}
	return fmt.Sprintf("%s.%s", one.importPath(), extension)
}

// importPath is the module's path below the project with no extension.
func (one *module) importPath() string {
	return fmt.Sprintf("source/areas/area-%03d/%s", one.number/modulesInArea, one.name())
}
