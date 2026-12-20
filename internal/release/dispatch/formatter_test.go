package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The formatter's identity keys the format record, so it must move with everything that can change
// what the formatter prints and with nothing else. A missed input keeps a record across a printer
// change, which skips files the new printer would rewrite; an extra one throws the record away on a
// lint commit, which is the cost this identity exists to remove.

func TestFormatterIdentityMovesWithEveryInputAndNotWithOrder(test *testing.T) {
	test.Parallel()

	inputs := []FormatterInput{
		{Name: "github.com/system-inc/cohere/internal/format/native/native.go", Sum: strings.Repeat("a", 64)},
		{Name: "github.com/microsoft/TypeScript/tsc/internal/parser/parser.go", Sum: strings.Repeat("b", 64)},
		{Name: FormatterPassLoops()[0], Sum: strings.Repeat("c", 64)},
	}
	base := hashFormatterInputs("go1.27.0 darwin arm64", inputs)

	reversed := []FormatterInput{inputs[2], inputs[1], inputs[0]}
	if hashFormatterInputs("go1.27.0 darwin arm64", reversed) != base {
		test.Fatal("the same inputs in another order hashed differently, so go list's order would discard the record")
	}
	if hashFormatterInputs("go1.28.0 darwin arm64", inputs) == base {
		test.Fatal("a toolchain change did not move the identity")
	}
	for index := range inputs {
		changed := append([]FormatterInput(nil), inputs...)
		changed[index].Sum = strings.Repeat("d", 64)
		if hashFormatterInputs("go1.27.0 darwin arm64", changed) == base {
			test.Errorf("an edit to %s did not move the identity", inputs[index].Name)
		}
		renamed := append([]FormatterInput(nil), inputs...)
		renamed[index].Name += ".moved"
		if hashFormatterInputs("go1.27.0 darwin arm64", renamed) == base {
			test.Errorf("moving %s did not move the identity", inputs[index].Name)
		}
	}
	if hashFormatterInputs("go1.27.0 darwin arm64", inputs[:2]) == base {
		test.Fatal("dropping an input did not move the identity")
	}
}

// A launcher is compiled once and builds trees from every layout the run has had: command/cohere, then
// `internal/front_door` (#kvxzwaa), then internal/driver (#sbty59e). One build of this code must find the pass loop in
// each, name it by the path it stood at, and refuse a tree holding none. Dropping any path from FormatterPassLoops
// fails here.
func TestFormatterPassLoopIsFoundInATreeFromBeforeAndAfterTheMove(test *testing.T) {
	test.Parallel()

	for _, layout := range []struct {
		name string
		path string
	}{
		{"after the rename to driver", "internal/driver/format.go"},
		{"after the move", "internal/front_door/format.go"},
		{"before the move", "command/cohere/format.go"},
	} {
		root := test.TempDir()
		fixture := filepath.Join(root, filepath.FromSlash(layout.path))
		if makeError := os.MkdirAll(filepath.Dir(fixture), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(fixture, []byte("package pass\n"), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
		input, passLoopError := formatterPassLoopIn(root)
		if passLoopError != nil {
			test.Errorf("a tree %s has no pass loop found: %v", layout.name, passLoopError)
			continue
		}
		if input.Name != layout.path || len(input.Sum) != 64 {
			test.Errorf("a tree %s names its pass loop %q with sum %q, want %q", layout.name, input.Name, input.Sum,
				layout.path)
		}
	}
	if _, passLoopError := formatterPassLoopIn(test.TempDir()); passLoopError == nil {
		test.Error("a tree holding no pass loop was accepted")
	}
}

// The ignore check and the format record's skip decide whether a formatted text is recorded at all (#ft27ahs), so
// a tree holding the check names both as inputs, by their paths, and a tree from before it has no such input and
// keeps the identity it had.
func TestTheIgnoreCheckAndTheRecordAreInputsWhereTheTreeHoldsTheCheck(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	write := func(name string) {
		fixture := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(fixture), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(fixture, []byte("package driver\n"), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
	}
	// A tree from before the check holds the format record but no check, and names neither.
	write(FormatterRecord)
	if _, holds, ignoreCheckError := formatterIgnoreCheckIn(root); holds || ignoreCheckError != nil {
		test.Fatalf("a tree from before the ignore check named it (%v)", ignoreCheckError)
	}
	write(FormatterIgnoreCheck)
	inputs, holds, ignoreCheckError := formatterIgnoreCheckIn(root)
	if !holds || ignoreCheckError != nil || len(inputs) != 2 ||
		inputs[0].Name != FormatterIgnoreCheck || inputs[1].Name != FormatterRecord ||
		len(inputs[0].Sum) != 64 || len(inputs[1].Sum) != 64 {
		test.Fatalf("a tree holding the ignore check gave %+v, %t, %v", inputs, holds, ignoreCheckError)
	}
}
