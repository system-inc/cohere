//go:build darwin || linux

package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"golang.org/x/sys/unix"
)

func budgetThreadCpu() time.Duration {
	var spec unix.Timespec
	if clockGettimeError := unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &spec); clockGettimeError != nil {
		panic(clockGettimeError)
	}
	return time.Duration(spec.Nano())
}

// The sleeper waits more than three times the CPU budget, so it passes only while the
// safety deadline is wall time in seconds and its CPU is the verdict. The spinner
// supplies the positive control using the same thread clock as --timing, and must be
// refused by the CPU it spent, never by reaching the deadline on a loaded box.
func TestRuleBudgetRejectsCpuWorkAndDoesNotBillWaiting(test *testing.T) {
	test.Parallel()
	graph := buildBudgetGraph(test, map[string]string{"file.ts": "export const value = 1;\n"})
	sleeper := rule.Rule[rule.NoOptions]{
		Name: "planted-waiter",
		Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindSourceFile: func(node *ast.Node) { time.Sleep(350 * time.Millisecond) }}
		},
	}
	rows, checkRuleBudgetError := checkRuleBudget(
		test,
		graph,
		rule_testing.EntriesOf(test, sleeper),
		100*time.Millisecond,
		ruleWallDeadline,
	)
	if checkRuleBudgetError != nil ||
		len(rows) != 1 ||
		rows[0].NodesOffered != 1 ||
		rows[0].TotalCpu() > 25*time.Millisecond {
		test.Fatalf("waiter was billed CPU or not run: %v %+v", checkRuleBudgetError, rows)
	}
	spinner := rule.Rule[rule.NoOptions]{
		Name: "planted-spinner",
		Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindSourceFile: func(node *ast.Node) {
				start := budgetThreadCpu()
				for budgetThreadCpu()-start < 350*time.Millisecond {
				}
			}}
		},
	}
	rows, checkRuleBudgetError = checkRuleBudget(
		test,
		graph,
		rule_testing.EntriesOf(test, spinner),
		100*time.Millisecond,
		ruleWallDeadline,
	)
	if checkRuleBudgetError == nil ||
		!strings.Contains(checkRuleBudgetError.Error(), "rule CPU budget exceeded: planted-spinner ") ||
		!strings.HasSuffix(checkRuleBudgetError.Error(), "ms > 100.000ms") {
		test.Fatalf("spinner was not refused: %v %+v", checkRuleBudgetError, rows)
	}
	test.Logf("waiter passed; spinner refused: %v", checkRuleBudgetError)
}

// A rule that never returns must not hang the gate. Its dedicated subprocess is
// also how the real land run bounds an abandoned walk: the process ends at once.
func TestRuleBudgetBoundsANonReturningListener(test *testing.T) {
	test.Parallel()
	const helper = "COHERE_BUDGET_DEADLINE_CONTROL"
	if os.Getenv(helper) == "1" {
		graph := buildBudgetGraph(test, map[string]string{"file.ts": "export const value = 1;\n"})
		stuck := rule.Rule[rule.NoOptions]{
			Name: "planted-nonreturning",
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindSourceFile: func(node *ast.Node) { select {} }}
			},
		}
		_, checkRuleBudgetError := checkRuleBudget(
			test,
			graph,
			rule_testing.EntriesOf(test, stuck),
			20*time.Millisecond,
			60*time.Millisecond,
		)
		if checkRuleBudgetError != nil {
			test.Fatal(checkRuleBudgetError)
		}
		return
	}
	binary, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	command := exec.Command(
		binary,
		"-test.run=^TestRuleBudgetBoundsANonReturningListener$",
		"-test.v",
		"-test.timeout=60s",
	)
	command.Env = append(os.Environ(), helper+"=1")
	output, outputError := command.CombinedOutput()
	text := string(output)
	if outputError == nil ||
		!strings.Contains(text, "rule CPU budget exceeded: planted-nonreturning reached deadline 60.000ms") ||
		!strings.Contains(text, "rules run=0 registered=1 corpus nodes=8 files=1") {
		test.Fatalf("unbounded or unnamed refusal (%v):\n%s", outputError, text)
	}
	test.Logf("bounded listener refused:\n%s", text)
}

// Preserve the supplied 6911526c implementation and replay it through Go's source
// overlay, never by editing a working rule. Older public main lacks its registration
// and message: the overlay adds those too, without removing any existing rule.
// When the fixed rule is present only its implementation moves. The preserved source
// is compiled against today's shim, so its calls into the shim take the shim's names
// (#fbvjw2m renamed CheckerGetTypeOfSymbol and the rest; the fork sync made ast.Symbol's
// fields accessors and split AsCaseOrDefaultClause by kind); nothing else in it is edited.
func TestRuleBudgetRefuses6911526cThroughGoOverlay(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs("../../..")
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	directory := test.TempDir()
	replacements := map[string]string{}
	add := func(target string, source []byte) {
		test.Helper()
		path := filepath.Join(directory, fmt.Sprintf("overlay-%d%s", len(replacements), filepath.Ext(target)))
		if writeError := os.WriteFile(path, source, 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		replacements[filepath.Join(root, target)] = path
	}
	source, readError := os.ReadFile("testdata/rule-budget/6911526c.go.txt")
	if readError != nil {
		test.Fatal(readError)
	}
	target := "internal/typescript_language/rules/adamic/no_cross_enum_narrowing.go"
	if _, statError := os.Stat(filepath.Join(root, target)); os.IsNotExist(statError) {
		add("internal/typescript_language/rules/adamic/no_cross_enum_narrowing_register.go", []byte(`package adamic
import "github.com/system-inc/cohere/internal/typescript_language/rule"
func init() { rule.Register(rule.Registration[rule.NoOptions]{Rule: NoCrossEnumNarrowing}) }
`))
		add("policy/messages/typescript/no-cross-enum-narrowing.json", []byte(
			`{"rules":{"TypeScript":"adamic/no-cross-enum-narrowing"},"messages":{"crossEnumNarrowing":{"text":"{{other}} collides with {{member}} at {{value}}"}}}`,
		))
	} else if statError != nil {
		test.Fatal(statError)
	}
	add(target, source)
	overlay, encodeError := json.Marshal(map[string]any{"Replace": replacements})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	overlayPath := filepath.Join(directory, "overlay.json")
	if writeError := os.WriteFile(overlayPath, overlay, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	// Uncached: the child run measures a rule's CPU time, so it has to run again each time rather than replay a
	// cached result from a run that happened to land under the budget. go changes into root itself, by -C, rather
	// than being started there, since that start stats root and keys this result on every entry added there
	// (#z15hs2d).
	command := exec.Command(
		"go",
		"-C",
		root,
		"test",
		"-overlay="+overlayPath,
		"./internal/typescript_language/registry",
		"-count=1",
		"-timeout=30s",
		"-run=^TestRegisteredRuleCpuBudget$",
		"-v",
	)
	// go names its own paths from PWD when PWD names the directory it is in, and from the directory's resolved path
	// otherwise. The overlay's keys are root's paths as given, so go must name them the same way: with the test's own
	// PWD, another directory, a root reached through a symbolic link would match no key and the overlay would be
	// dropped silently. Dir used to set PWD to root; -C doesn't, so it is set here.
	command.Env = append(os.Environ(), "PWD="+root)
	build_inputs.Record(test, root, "-test", "./internal/typescript_language/registry")
	output, outputError := command.CombinedOutput()
	text := string(output)
	if outputError == nil ||
		!strings.Contains(text, "rule CPU budget exceeded: adamic/no-cross-enum-narrowing") ||
		!strings.Contains(text, "rule CPU coverage:") {
		test.Fatalf("historical rule was not refused by name (%v):\n%s", outputError, text)
	}
	test.Logf("6911526c refused:\n%s", text)
}
