package rule

import (
	"flag"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
)

// plantedModuleReads is a resolver's stand-in that keeps each module read a context records.
type plantedModuleReads struct {
	reads []string
}

func (planted *plantedModuleReads) ReadModule(reader *types.Package, owner *types.Package, module string, known bool) {
	planted.reads = append(planted.reads, reader.Path()+" read "+owner.Path()+" as "+module)
	if !known {
		planted.reads = append(planted.reads, "unknown")
	}
}

// ModuleOf answers from the lookup the checker hands the pass and records the answer in the run's resolver, and in a
// run whose checker hands no lookup it panics rather than answer unknown, which a rule judging by module would read
// as nothing to judge on every package, a run that reads clean.
func TestModuleOfAnswersFromTheLookupRecordsItAndPanicsWithoutOne(test *testing.T) {
	test.Parallel()
	sealing := types.NewPackage("example.com/planted/sealing", "sealing")
	recorded := &plantedModuleReads{}
	pass := plantedPass()
	pass.ResultOf[Modules] = ModuleLookup(func(declaring *types.Package) (string, bool) {
		return "example.com/planted/sealing", declaring == sealing
	})
	pass.ResultOf[Resolved] = recorded
	context := NewContext(Namespace+"planted", pass, nil, &flag.FlagSet{}, generatedNone,
		func(string, analysis.Diagnostic) { /* Nothing here reports a finding. */ })
	if modulePath, known := context.ModuleOf(sealing); modulePath != "example.com/planted/sealing" || !known {
		test.Errorf("ModuleOf answered %q, %t, want the lookup's module, known", modulePath, known)
	}
	want := "example.com/planted read example.com/planted/sealing as example.com/planted/sealing"
	if len(recorded.reads) != 1 || recorded.reads[0] != want {
		test.Errorf("ModuleOf recorded %q, want the one read %q", recorded.reads, want)
	}
	unlooked := NewContext(Namespace+"planted", plantedPass(), nil, &flag.FlagSet{}, generatedNone,
		func(string, analysis.Diagnostic) { /* Nothing here reports a finding. */ })
	recovered := panicOf(func() { unlooked.ModuleOf(sealing) })
	if !strings.Contains(recovered, "whose checker hands no modules") {
		test.Errorf("ModuleOf with no lookup panicked with %q, want the refusal naming the missing modules", recovered)
	}
}
