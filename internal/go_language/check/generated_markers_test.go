package check

import (
	"reflect"
	"runtime"
	"testing"

	"golang.org/x/tools/go/analysis"
	"honnef.co/go/tools/analysis/facts/generated"
)

// runAfterInitialization is generated.Analyzer's Run once the package has initialized. Its initializer reads
// generatedMarkersReplaced, so the language initializes it after the swap. It is taken here rather than in the test,
// since by then wrapRuns may have wrapped the Run in a test running beside it.
var runAfterInitialization = func() func(*analysis.Pass) (any, error) {
	_ = generatedMarkersReplaced
	return generated.Analyzer.Run
}()

// generated.Analyzer runs readGeneratedMarkers from the package's initialization on, before any pass, so every run
// reads generated markers through generated_markers, whose own tests hold its judgment to staticcheck's. A function
// compares only to nil, so the Run is known by the name the runtime gives the code it points at.
func TestGeneratedAnalyzerIsReplacedAsThePackageInitializes(test *testing.T) {
	test.Parallel()
	want := runtime.FuncForPC(reflect.ValueOf(readGeneratedMarkers).Pointer()).Name()
	if got := runtime.FuncForPC(reflect.ValueOf(runAfterInitialization).Pointer()).Name(); got != want {
		test.Fatalf("generated.Analyzer's Run is %s after the package initialized, want %s", got, want)
	}
}
