package program

import (
	"crypto/sha256"
	"sort"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// typeGraphParts is typeGraph's answer.
type typeGraphParts struct {
	// everyone hashes, by text and resolutions, every file whose types any other may see without importing it:
	// every file that is not the project's, and every project file that reaches beyond its imports.
	everyone [sha256.Size]byte

	// reached is every member the files that reach beyond their imports reach through them, by anchored path.
	reached []tspath.PathKey

	// members are the files the import graph joins: the project's, and each module outside it that is no
	// declaration file and reaches nobody except through its importers.
	members []tspath.PathKey

	edges       map[tspath.PathKey][]tspath.PathKey
	contents    map[tspath.PathKey][sha256.Size]byte
	resolutions map[tspath.PathKey][sha256.Size]byte
}

// fingerprints is each member's fingerprint, where shown is the hash of what a file shows its importers, its text or
// its shape. A member shown leaves out is hashed by its text.
//
// What the global component reaches through imports is hashed as an importer would hash it, by shown, since every file
// in effect imports the files that reach beyond their own imports.
func (parts *typeGraphParts) fingerprints(
	anchor PathAnchor,
	shown map[tspath.PathKey][sha256.Size]byte,
) map[tspath.PathKey][sha256.Size]byte {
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
	return fingerprintComponents(anchor, parts.members, parts.edges, sums, globalSum)
}

// fingerprintComponents runs Tarjan's algorithm over the import graph. Tarjan emits each
// strongly connected component after every component it reaches, so a component's hash can include its
// dependencies' finished hashes in one pass. A component's hash covers the global component, its
// members' anchored paths and contents in order, and its dependencies' hashes in order; every member gets it.
func fingerprintComponents(anchor PathAnchor, files []tspath.PathKey, edges map[tspath.PathKey][]tspath.PathKey,
	contents map[tspath.PathKey][sha256.Size]byte, global [sha256.Size]byte) map[tspath.PathKey][sha256.Size]byte {

	index := 0
	indices := make(map[tspath.PathKey]int, len(files))
	lowlinks := make(map[tspath.PathKey]int, len(files))
	onStack := make(map[tspath.PathKey]bool, len(files))
	stack := []tspath.PathKey{}
	componentOf := make(map[tspath.PathKey]int, len(files))
	componentSums := [][sha256.Size]byte{}
	fingerprints := make(map[tspath.PathKey][sha256.Size]byte, len(files))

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
		// By the anchored path, in sort and in hash, so every spelling of the root hashes alike (#547dhjz).
		stableMembers := make(map[tspath.PathKey]string, len(members))
		for _, member := range members {
			stableMembers[member] = anchor.Stable(string(member))
		}
		sort.Slice(
			members,
			func(first, second int) bool { return stableMembers[members[first]] < stableMembers[members[second]] },
		)

		component := len(componentSums)
		dependencies := map[int]bool{}
		for _, member := range members {
			componentOf[member] = component
		}
		for _, member := range members {
			for _, toward := range edges[member] {
				if other := componentOf[toward]; other != component {
					dependencies[other] = true
				}
			}
		}

		hash := sha256.New()
		hash.Write(global[:])
		for _, member := range members {
			sum := contents[member]
			hash.Write([]byte(stableMembers[member]))
			hash.Write([]byte{0})
			hash.Write(sum[:])
		}
		dependencySums := make([]string, 0, len(dependencies))
		for other := range dependencies {
			dependencySums = append(dependencySums, string(componentSums[other][:]))
		}
		sort.Strings(dependencySums)
		for _, dependency := range dependencySums {
			hash.Write([]byte(dependency))
		}
		var sum [sha256.Size]byte
		copy(sum[:], hash.Sum(nil))
		componentSums = append(componentSums, sum)
		for _, member := range members {
			fingerprints[member] = sum
		}
	}

	for _, path := range files {
		if _, visited := indices[path]; !visited {
			connect(path)
		}
	}
	return fingerprints
}
