package program

import (
	"crypto/sha256"
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// typeGraphParts is typeGraph's answer.
type typeGraphParts struct {
	// everyone hashes, by text and resolutions, every file whose types any other may see without importing it:
	// every file that is not the project's, and every project file that reaches beyond its imports.
	everyone [sha256.Size]byte

	// reached is every member that the files everyone sees something of reach through their imports, by anchored
	// path: those that reach beyond their imports, but for one that only adds to members
	// (program_facts.AugmentedModules).
	reached []tspath.PathKey

	// members are the files the import graph joins: the project's, and each module outside it that is no
	// declaration file and reaches nobody except through its importers.
	members []tspath.PathKey

	// components are the members' strongly connected components, each after every one it reaches, and orders is each
	// one's load order, one for one with them (loadOrders).
	components [][]tspath.PathKey
	orders     [][sha256.Size]byte

	// shared is every file any other may see the types of without importing it: everyone's and the reached ones.
	shared map[tspath.PathKey]bool

	// sharedOrder is the order the program loaded in every file any other may see the types of without importing it:
	// everyone's and the reached ones.
	sharedOrder [sha256.Size]byte

	// edges are each member's imports among the members, and the files that add to it (program_facts.AugmentedModules).
	edges       map[tspath.PathKey][]tspath.PathKey
	contents    map[tspath.PathKey][sha256.Size]byte
	resolutions map[tspath.PathKey][sha256.Size]byte
}

// fingerprints is each member's fingerprint and the outside's, where shown is the hash of what a file shows its
// importers, its text or its shape. A member shown leaves out is hashed by its text.
//
// What the global component reaches through imports is hashed as an importer would hash it, by shown, since every file
// in effect imports the files that reach beyond their own imports.
func (parts *typeGraphParts) fingerprints(
	anchor PathAnchor,
	shown map[tspath.PathKey][sha256.Size]byte,
) ComponentFingerprints {
	sums := make(map[tspath.PathKey][sha256.Size]byte, len(parts.members))
	for _, path := range parts.members {
		own, found := shown[path]
		if !found {
			own = parts.contents[path]
		}
		sums[path] = withResolutions(own, parts.resolutions[path])
	}
	global := sha256.New()
	global.Write(parts.everyone[:])
	for _, path := range parts.reached {
		sum := sums[path]
		global.Write([]byte(anchor.Stable(string(path))))
		global.Write([]byte{0})
		global.Write(sum[:])
	}
	var globalSum [sha256.Size]byte
	copy(globalSum[:], global.Sum(nil))
	return ComponentFingerprints{
		ByFile:  parts.fingerprintComponents(anchor, sums, globalSum),
		Outside: sha256.Sum256(append(globalSum[:], parts.sharedOrder[:]...)),
	}
}

// fingerprintComponents hashes each component after every one it reaches, so its hash can include their finished hashes
// in one pass. A component's hash covers the global component, its members' anchored paths and contents in order, and
// its dependencies' hashes in order. Every member gets it, with the component's load order.
func (parts *typeGraphParts) fingerprintComponents(
	anchor PathAnchor,
	contents map[tspath.PathKey][sha256.Size]byte,
	global [sha256.Size]byte,
) map[tspath.PathKey][sha256.Size]byte {
	componentOf := make(map[tspath.PathKey]int, len(parts.members))
	componentSums := make([][sha256.Size]byte, len(parts.components))
	fingerprints := make(map[tspath.PathKey][sha256.Size]byte, len(parts.members))
	for component, members := range parts.components {
		for _, member := range members {
			componentOf[member] = component
		}
		// By the anchored path, in sort and in hash, so every spelling of the root hashes alike (#547dhjz).
		stableMembers := make(map[tspath.PathKey]string, len(members))
		for _, member := range members {
			stableMembers[member] = anchor.Stable(string(member))
		}
		sorted := slices.SortedFunc(slices.Values(members), func(first, second tspath.PathKey) int {
			return strings.Compare(stableMembers[first], stableMembers[second])
		})

		hash := sha256.New()
		hash.Write(global[:])
		for _, member := range sorted {
			sum := contents[member]
			hash.Write([]byte(stableMembers[member]))
			hash.Write([]byte{0})
			hash.Write(sum[:])
		}
		dependencies := dependenciesOf(component, members, parts.edges, componentOf)
		dependencySums := make([]string, 0, len(dependencies))
		for other := range dependencies {
			dependencySums = append(dependencySums, string(componentSums[other][:]))
		}
		sort.Strings(dependencySums)
		for _, dependency := range dependencySums {
			hash.Write([]byte(dependency))
		}
		copy(componentSums[component][:], hash.Sum(nil))
		fingerprint := sha256.Sum256(append(componentSums[component][:], parts.orders[component][:]...))
		for _, member := range members {
			fingerprints[member] = fingerprint
		}
	}
	return fingerprints
}

// seeing is every member whose fingerprint holds one of files: each of them, each that reaches one through its imports,
// and all of them when everyone sees one.
func (parts *typeGraphParts) seeing(files map[tspath.PathKey]bool) []tspath.PathKey {
	for path := range files {
		if parts.shared[path] {
			return parts.members
		}
	}
	var seeing []tspath.PathKey
	componentOf := make(map[tspath.PathKey]int, len(parts.members))
	sees := make([]bool, len(parts.components))
	// Each component comes after every one it reaches, so those have their answer already.
	for component, members := range parts.components {
		for _, member := range members {
			componentOf[member] = component
		}
		sees[component] = slices.ContainsFunc(members, func(member tspath.PathKey) bool {
			return files[member] || slices.ContainsFunc(parts.edges[member], func(toward tspath.PathKey) bool {
				return sees[componentOf[toward]]
			})
		})
		if sees[component] {
			seeing = append(seeing, members...)
		}
	}
	return seeing
}

// dependenciesOf is every other component that component's members import a file of. componentOf holds each of them,
// since a component comes after every one it reaches.
func dependenciesOf(
	component int,
	members []tspath.PathKey,
	edges map[tspath.PathKey][]tspath.PathKey,
	componentOf map[tspath.PathKey]int,
) map[int]bool {
	dependencies := map[int]bool{}
	for _, member := range members {
		for _, toward := range edges[member] {
			if other := componentOf[toward]; other != component {
				dependencies[other] = true
			}
		}
	}
	return dependencies
}

// stronglyConnected is the import graph's strongly connected components by Tarjan's algorithm, which emits each one
// after every component it reaches.
func stronglyConnected(files []tspath.PathKey, edges map[tspath.PathKey][]tspath.PathKey) [][]tspath.PathKey {
	index := 0
	indices := make(map[tspath.PathKey]int, len(files))
	lowlinks := make(map[tspath.PathKey]int, len(files))
	onStack := make(map[tspath.PathKey]bool, len(files))
	stack := []tspath.PathKey{}
	components := [][]tspath.PathKey{}

	var connect func(path tspath.PathKey)
	connect = func(path tspath.PathKey) {
		indices[path], lowlinks[path] = index, index
		index++
		stack = append(stack, path)
		onStack[path] = true

		for _, toward := range edges[path] {
			if _, visited := indices[toward]; !visited {
				connect(toward)
				lowlinks[path] = min(lowlinks[path], lowlinks[toward])
			} else if onStack[toward] {
				lowlinks[path] = min(lowlinks[path], indices[toward])
			}
		}
		if lowlinks[path] != indices[path] {
			return
		}

		members := []tspath.PathKey{}
		for {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[top] = false
			members = append(members, top)
			if top == path {
				break
			}
		}
		components = append(components, members)
	}

	for _, path := range files {
		if _, visited := indices[path]; !visited {
			connect(path)
		}
	}
	return components
}
