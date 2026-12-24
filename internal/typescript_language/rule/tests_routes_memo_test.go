package rule

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// A build of the routes that panics keeps nothing for its program, so the next to ask is given what the program has
// rather than being told it has none (#hx41vaa). Once built, the set is kept.
func TestTestsRoutesThatPanickedAreBuiltAgain(test *testing.T) {
	test.Parallel()
	memo := &testsRoutesMemo{}
	program := identityOf(&compiler.Program{})
	func() {
		defer func() {
			if recover() == nil {
				test.Error("the first ask didn't panic, so the second shows nothing")
			}
		}()
		memo.of(program, func() source_name.TestsRoutes { panic("planted") })
	}()
	builds := 0
	build := func() source_name.TestsRoutes {
		builds++
		return source_name.TestsRoutes{"app/tests": true}
	}
	for range 2 {
		if routes := memo.of(program, build); len(routes) != 1 {
			test.Errorf("after a build that panicked, the program's routes are %v, want the one it has", routes)
		}
	}
	if builds != 1 {
		test.Errorf("the routes were built %d times after the panic, want once", builds)
	}
}
