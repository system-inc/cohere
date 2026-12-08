package rules_reach_repository

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rules_reach_repository/tree_tests"
	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

// coheresRoot is cohere's own root, three directories above this package's own, the one way the package's tests reach
// cohere's tree: the typed load of the rules' reach takes its root from here, and the guard holds every test that
// reaches it to tree_tests.Names (TestEveryRulesReachTestThatReachesCoheresTreeIsNamed). Unless tree_tests.Gate is 1
// it skips the test (#y9x94tc): the load walks every directory of the repository, so go's test cache would rerun its
// tests on any change, and steward runs them apart with the gate at 1, keyed by what they judge, while the package's
// other tests, the parse of the go_language directory among them (goLanguageSource), run in Tests with the gate
// unset, under go's own key, which then holds none of the tree.
func coheresRoot(test *testing.T) string {
	test.Helper()
	tree_gate.SkipUnlessOpen(test, tree_tests.Gate)
	return filepath.Join("..", "..", "..")
}

// oncePerRoot is compute run once for each root it is asked of, every later ask of that root answered from the first:
// the tests share one typed load of cohere's tree, the costliest thing they do.
func oncePerRoot[Answer any](compute func(root string) (Answer, error)) func(root string) (Answer, error) {
	var lock sync.Mutex
	answers := map[string]func() (Answer, error){}
	return func(root string) (Answer, error) {
		lock.Lock()
		answer, isAsked := answers[root]
		if !isAsked {
			answer = sync.OnceValues(func() (Answer, error) { return compute(root) })
			answers[root] = answer
		}
		lock.Unlock()
		return answer()
	}
}

// Every test of the package whose calls reach coheresRoot is in tree_tests.Names, and every name there is such a test
// (#y9x94tc): steward runs the names alone with their gate open, so a test reaching the root unnamed would skip in
// Tests and never run keyed, and a name no such test has would run nothing.
func TestEveryRulesReachTestThatReachesCoheresTreeIsNamed(test *testing.T) {
	test.Parallel()
	found, readError := tree_gate.NamesUnheld(".", "coheresRoot", tree_tests.Names)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, finding := range found {
		test.Error(finding)
	}
}
