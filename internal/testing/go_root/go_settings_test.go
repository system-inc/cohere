package go_root

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Settings answers as go env does, here, for every name it reads: the go command asked once, as the one reference.
func TestSettingsAnswerAsTheGoCommandDoes(test *testing.T) {
	test.Parallel()
	settings, settingsError := Settings()
	if settingsError != nil {
		test.Fatal(settingsError)
	}
	output, outputError := exec.Command("go", append([]string{"env", "-json"}, SettingNames...)...).Output()
	if outputError != nil {
		test.Fatalf("go env: %v", outputError)
	}
	var reported map[string]string
	if decodeError := json.Unmarshal(output, &reported); decodeError != nil {
		test.Fatalf("reading go env's answer: %v", decodeError)
	}
	for _, name := range SettingNames {
		if settings[name] != reported[name] {
			test.Errorf("%s is %q in process, and go env says %q", name, settings[name], reported[name])
		}
	}
}

// Each setting is the environment's when set there, else the go env file's, else go's default under the home, and a
// line of the file that is no setting sets nothing.
//
// Not parallel: it sets the environment Settings reads, as a person's shell and go env file would.
func TestASettingIsTheEnvironmentsThenTheFilesThenGosDefault(test *testing.T) {
	home := test.TempDir()
	settingsFile := filepath.Join(home, "go-env")
	contents := "GOFLAGS=-trimpath\nGOCACHE=/from/the/file\n# GOPATH=/a/comment\nnot a setting\n\n"
	if writeError := os.WriteFile(settingsFile, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("HOME", home)
	test.Setenv("GOENV", settingsFile)
	test.Setenv("GOFLAGS", "")
	test.Setenv("GOCACHE", "/from/the/environment")
	test.Setenv("GOPATH", "")
	test.Setenv("GOMODCACHE", "")
	settings, settingsError := Settings()
	if settingsError != nil {
		test.Fatal(settingsError)
	}
	for name, want := range map[string]string{
		"GOENV":      settingsFile,
		"GOFLAGS":    "-trimpath",
		"GOCACHE":    "/from/the/environment",
		"GOPATH":     filepath.Join(home, "go"),
		"GOMODCACHE": filepath.Join(home, "go", "pkg", "mod"),
	} {
		if settings[name] != want {
			test.Errorf("%s is %q, want %q", name, settings[name], want)
		}
	}
}
