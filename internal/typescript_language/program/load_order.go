package program

import (
	"crypto/sha256"
	"encoding/binary"
	"math/bits"
	"runtime"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// loadOrders hashes, for each component, the order the program loaded the files its types can come from in: the files
// it reaches through imports, and shared, the files whose types every file may see. One for one with components, which
// come each after every one it reaches.
//
// The compiler settles by a file's place in the program what nothing else does. Two unnamed types, or two of one name,
// stand in a union in the order of the files that declare them, which can decide the overload a call picks, and two
// files that declare one global merge in it. An import added to a file nobody here reaches can move that order and no
// text, so a cached run passed a type error (#9t3vd5s). Each such comparison is between declarations the check of a
// file came upon, and those are in the files its fingerprint covers, so the order of those among themselves is all
// that can matter. The whole program's order would do too, and would rerun every file for most new imports.
//
// What this leaves out is the module a message names a re-exported symbol by, which the compiler looks for in the
// whole program (getExternalModuleContainers): words, of a file no fingerprint reaches.
func loadOrders(
	anchor PathAnchor,
	files []*ast.SourceFile,
	shared map[tspath.PathKey]bool,
	components [][]tspath.PathKey,
	edges map[tspath.PathKey][]tspath.PathKey,
) [][sha256.Size]byte {
	// A file's token is its path and how many shared files come before it. So a list of tokens in program order says
	// how those files stand to each other and to every shared one, whose own order is hashed once.
	places := make(map[tspath.PathKey]int, len(files))
	tokens := make([][8]byte, len(files))
	sharedHash := sha256.New()
	sharedBefore := 0
	for place, sourceFile := range files {
		path := sourceFile.PathKey()
		places[path] = place
		stable := []byte(anchor.Stable(string(path)))
		if shared[path] {
			sharedHash.Write(stable)
			sharedHash.Write([]byte{0})
			sharedBefore++
		}
		token := sha256.Sum256(binary.LittleEndian.AppendUint64(stable, uint64(sharedBefore)))
		copy(tokens[place][:], token[:])
	}
	sharedOrder := sharedHash.Sum(nil)

	// Each component's reach is a bit for each file, by its place in the program.
	words := (len(files) + bits.UintSize - 1) / bits.UintSize
	componentOf := make(map[tspath.PathKey]int, len(files))
	reaches := make([][]uint, len(components))
	for component, members := range components {
		reach := make([]uint, words)
		for _, member := range members {
			componentOf[member] = component
			reach[places[member]/bits.UintSize] |= 1 << (places[member] % bits.UintSize)
		}
		for other := range dependenciesOf(component, members, edges, componentOf) {
			for word, reached := range reaches[other] {
				reach[word] |= reached
			}
		}
		reaches[component] = reach
	}

	orders := make([][sha256.Size]byte, len(components))
	workers := runtime.NumCPU()
	var waitGroup sync.WaitGroup
	for worker := range workers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for component := worker; component < len(components); component += workers {
				order := append([]byte{}, sharedOrder...)
				for word, reached := range reaches[component] {
					for ; reached != 0; reached &= reached - 1 {
						order = append(order, tokens[word*bits.UintSize+bits.TrailingZeros(reached)][:]...)
					}
				}
				orders[component] = sha256.Sum256(order)
			}
		}()
	}
	waitGroup.Wait()
	return orders
}
