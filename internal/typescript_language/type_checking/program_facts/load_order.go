package program_facts

import (
	"crypto/sha256"
	"encoding/binary"
	"math/bits"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// LoadOrder is the order a program loaded its files in, read for the files one verdict's types can come from.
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
type LoadOrder struct {
	places map[tspath.PathKey]int
	// tokens are each file's path and how many shared files come before it, by its place. So a list of tokens in
	// program order says how those files stand to each other and to every shared one, whose own order is hashed once.
	tokens [][8]byte
	shared []byte
}

// NewLoadOrder reads files, a program's own in the order it loaded them. shared are the files whose types every file
// may see, and named is how the hash names a file.
func NewLoadOrder(
	files []*ast.SourceFile,
	shared map[tspath.PathKey]bool,
	named func(file *ast.SourceFile) string,
) *LoadOrder {
	order := &LoadOrder{places: make(map[tspath.PathKey]int, len(files)), tokens: make([][8]byte, len(files))}
	sharedHash := sha256.New()
	sharedBefore := 0
	for place, sourceFile := range files {
		path := sourceFile.PathKey()
		order.places[path] = place
		name := []byte(named(sourceFile))
		if shared[path] {
			sharedHash.Write(name)
			sharedHash.Write([]byte{0})
			sharedBefore++
		}
		token := sha256.Sum256(binary.LittleEndian.AppendUint64(name, uint64(sharedBefore)))
		copy(order.tokens[place][:], token[:])
	}
	order.shared = sharedHash.Sum(nil)
	return order
}

// NewFileSet is an empty set of the program's files.
func (order *LoadOrder) NewFileSet() FileSet {
	return make(FileSet, (len(order.tokens)+bits.UintSize-1)/bits.UintSize)
}

// Place is where the program loaded the file at path, one of its own, as FileSet.Add takes it. A path the program
// doesn't list would read as the first file's place, and no file FileResolutions answers has one: where the compiler
// folds two copies of a package into one, it answers the copy it kept for both paths, by that copy's own path.
// TestEveryFileAnImportReachesIsOneItsProgramLists holds the compiler and FileResolutions to that.
func (order *LoadOrder) Place(path tspath.PathKey) int { return order.places[path] }

// Of hashes how the files of set, and the shared files with them, stand to each other in the program.
func (order *LoadOrder) Of(set FileSet) [sha256.Size]byte {
	held := append([]byte{}, order.shared...)
	for word, files := range set {
		for ; files != 0; files &= files - 1 {
			held = append(held, order.tokens[word*bits.UintSize+bits.TrailingZeros(files)][:]...)
		}
	}
	return sha256.Sum256(held)
}
