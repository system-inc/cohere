package go_telemetry

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// In a home OffHome made, go says its telemetry is off, and the go command that said so wrote none there: no local
// directory, where go opens its counter file and starts telemetry's child from, under either configuration
// directory. A home without the mode file has one after any go command, the first there taking the upload token, so
// the check is red every run without TurnOff, never only sometimes.
func TestAGoCommandWritesNoTelemetryInAnOffHome(test *testing.T) {
	test.Parallel()
	home := OffHome(test)
	environment := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return name == "HOME" || name == "XDG_CONFIG_HOME" || name == "GOTOOLCHAIN"
	})
	// The toolchain go was found by stays the one asked, and the home is where it finds its configuration.
	environment = append(environment, "HOME="+home, "GOTOOLCHAIN=local")
	command := exec.Command("go", "env", "GOTELEMETRY")
	// An empty directory, so no go.mod near the test decides the toolchain.
	command.Dir, command.Env = test.TempDir(), environment
	output, outputError := command.Output()
	if outputError != nil {
		test.Fatalf("go env: %v", outputError)
	}
	if mode := strings.TrimSpace(string(output)); mode != "off" {
		test.Errorf("go says its telemetry is %q in the home, want off", mode)
	}
	for _, configuration := range configurationDirectories {
		local := filepath.Join(home, configuration, "go", "telemetry", "local")
		if _, statError := os.Stat(local); !errors.Is(statError, fs.ErrNotExist) {
			test.Errorf("go's telemetry wrote %s in the home (%v), so its child may outlive the go command", local,
				statError)
		}
	}
}
