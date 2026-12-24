package program

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// The files that see one of some files are those whose fingerprint moves when what those show does, over import graphs
// of every kind: rings, files everyone sees, and files nobody imports.
func TestTheFilesThatSeeAFileAreThoseItsShapeMoves(test *testing.T) {
	test.Parallel()
	const count = 12
	random := rand.New(rand.NewPCG(7, 11))
	some, all := 0, 0
	for range 3000 {
		parts := typeGraphParts{
			edges: map[tspath.PathKey][]tspath.PathKey{}, resolutions: map[tspath.PathKey][sha256.Size]byte{},
			shared: map[tspath.PathKey]bool{},
		}
		shown := map[tspath.PathKey][sha256.Size]byte{}
		for index := range count {
			path := tspath.PathKey(fmt.Sprintf("/project/file%d.ts", index))
			parts.members = append(parts.members, path)
			shown[path] = sha256.Sum256([]byte(path))
		}
		pick := func() tspath.PathKey { return parts.members[random.IntN(count)] }
		for range random.IntN(2 * count) {
			from, toward := pick(), pick()
			parts.edges[from] = append(parts.edges[from], toward)
		}
		var frontier []tspath.PathKey
		if random.IntN(3) == 0 {
			frontier = append(frontier, pick())
		}
		parts.reached = closureOver(PathAnchor{}, frontier, parts.edges)
		for _, path := range parts.reached {
			parts.shared[path] = true
		}
		parts.components = stronglyConnected(parts.members, parts.edges)
		parts.orders = make([][sha256.Size]byte, len(parts.components))

		files := map[tspath.PathKey]bool{pick(): true, pick(): true}
		moved := maps.Clone(shown)
		for path := range files {
			moved[path] = sha256.Sum256([]byte("another shape of " + path))
		}
		before, after := parts.fingerprints(PathAnchor{}, shown), parts.fingerprints(PathAnchor{}, moved)
		var want []tspath.PathKey
		for _, path := range parts.members {
			if before.ByFile[path] != after.ByFile[path] {
				want = append(want, path)
			}
		}
		seeing := slices.Clone(parts.seeing(files))
		slices.Sort(seeing)
		slices.Sort(want)
		if !slices.Equal(seeing, want) {
			test.Fatalf("over %v, with %v seen by all, %v are said to see %v, and %v do",
				parts.edges, parts.reached, seeing, files, want)
		}
		if len(want) == count {
			all++
		} else if len(want) > len(files) {
			some++
		}
	}
	if some == 0 || all == 0 {
		test.Errorf("%d graphs had importers and %d had a file everyone sees, so this proves nothing", some, all)
	}
}
