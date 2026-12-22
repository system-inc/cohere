package program

import (
	"crypto/sha256"
	"runtime"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
)

// loadOrders hashes, for each component, the order the program loaded the files its types can come from in
// (program_facts.LoadOrder): the files it reaches through imports, and the shared ones order holds. One for one with
// components, which come each after every one it reaches.
func loadOrders(
	order *program_facts.LoadOrder,
	components [][]tspath.PathKey,
	edges map[tspath.PathKey][]tspath.PathKey,
) [][sha256.Size]byte {
	componentOf := map[tspath.PathKey]int{}
	reaches := make([]program_facts.FileSet, len(components))
	for component, members := range components {
		reach := order.NewFileSet()
		for _, member := range members {
			componentOf[member] = component
			reach.Add(order.Place(member))
		}
		for other := range dependenciesOf(component, members, edges, componentOf) {
			reach.Join(reaches[other])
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
				orders[component] = order.Of(reaches[component])
			}
		}()
	}
	waitGroup.Wait()
	return orders
}
