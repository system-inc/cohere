// Package go_telemetry turns the go command's telemetry off in a home a test hands go, so no go the test starts
// writes into that home after it exits.
//
// Go reads its telemetry mode from one file, `mode` in the go/telemetry directory of the user's configuration
// directory (os.UserConfigDir), and from nothing else: `GOTELEMETRY` is a value go env reports, never one it reads,
// and go env -w refuses it. A home with no such file is in mode `local`, where every go command opens its counter file
// under the home, and the first one there takes the day's upload token and starts telemetry's child, detached, which
// goes on writing into the home after go exits. A test that removed that home as it ended raced the child and failed
// its cleanup, directory not empty (#dg50n61, #qwf8p4c). With the file holding `off`, go opens no counters and starts
// no child.
package go_telemetry

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// configurationDirectories are where os.UserConfigDir puts the user's configuration under a home: macOS's
// Library/Application Support, and the .config other Unix systems use where `XDG_CONFIG_HOME` is unset.
var configurationDirectories = []string{filepath.Join("Library", "Application Support"), ".config"}

// TurnOff writes go's telemetry mode file, holding `off`, under each configuration directory of home, so a go
// command run with home as its `HOME` writes no telemetry there. It is for a TestMain, which has no test to fail; a
// test calls OffHome.
func TurnOff(home string) error {
	for _, configuration := range configurationDirectories {
		telemetry := filepath.Join(home, configuration, "go", "telemetry")
		if makeError := os.MkdirAll(telemetry, 0o755); makeError != nil {
			return fmt.Errorf("making go's telemetry directory in the home %s: %w", home, makeError)
		}
		if writeError := os.WriteFile(filepath.Join(telemetry, "mode"), []byte("off"), 0o644); writeError != nil {
			return fmt.Errorf("turning go's telemetry off in the home %s: %w", home, writeError)
		}
	}
	return nil
}

// OffHome is a temporary directory of test's whose go telemetry is off (TurnOff), for `HOME` in a go command the test
// starts, or fails the test naming why it could not be made.
func OffHome(test testing.TB) string {
	test.Helper()
	home := test.TempDir()
	if turnOffError := TurnOff(home); turnOffError != nil {
		test.Fatal(turnOffError)
	}
	return home
}
