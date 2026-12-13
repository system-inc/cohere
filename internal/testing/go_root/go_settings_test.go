package go_root

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_telemetry"
)

// goEnvironmentAnswer is what `go env -json` answers for SettingNames in this process's environment, asked from an
// empty directory, so no go.mod near the test decides the toolchain.
func goEnvironmentAnswer(test *testing.T) map[string]string {
	test.Helper()
	command := exec.Command("go", append([]string{"env", "-json"}, SettingNames...)...)
	command.Dir = test.TempDir()
	output, outputError := command.Output()
	if outputError != nil {
		test.Fatalf("go env: %v", outputError)
	}
	var reported map[string]string
	if decodeError := json.Unmarshal(output, &reported); decodeError != nil {
		test.Fatalf("reading go env's answer: %v", decodeError)
	}
	return reported
}

// Settings answers as `go env -json` does for every name it reads, in each case cmd/go decides differently, with the go
// command asked as the one reference. Each case has a home of its own and a go env file the test writes, or none, so
// neither side reads the machine's go configuration: a file that sets nothing, where every name is go's default; the
// environment over the file and the file over the default, a comment and a line that is no setting setting nothing;
// `GOENV=off`, which names no file; a relative `GOCACHE`, which go refuses as off; a `GOPATH` whose first entry is
// empty, which gives no module cache; a `GOROOT` the file names, whose go.env is read where the toolchain's is not;
// and the file over that go.env, which a reading of the two in the other order gets wrong.
//
// Not parallel: it sets the environment Settings and go read, as a person's shell and go env file would.
func TestSettingsAnswerAsTheGoCommandDoes(test *testing.T) {
	for _, testCase := range []struct {
		name string
		// settingsFile is the go env file's contents, `GOROOT` in it standing for the stand-in root's directory.
		settingsFile string
		// rootSettings is the stand-in root's go.env, which the file names as `GOROOT`.
		rootSettings string
		environment  map[string]string
		want         map[string]string
	}{
		{
			name: "a file that sets nothing",
		},
		{
			name:         "the environment, then the file, then the default",
			settingsFile: "GOFLAGS=-trimpath\nGOCACHE=/from/the/file\n# GOPATH=/a/comment\nnot a setting\n\n",
			environment:  map[string]string{"GOCACHE": "/from/the/environment"},
			want:         map[string]string{"GOFLAGS": "-trimpath", "GOCACHE": "/from/the/environment"},
		},
		{
			name:         "GOENV off",
			settingsFile: "GOFLAGS=-trimpath\n",
			environment:  map[string]string{"GOENV": "off"},
			want:         map[string]string{"GOENV": "", "GOFLAGS": ""},
		},
		{
			name:        "a relative GOCACHE",
			environment: map[string]string{"GOCACHE": filepath.Join("relative", "cache")},
			want:        map[string]string{"GOCACHE": "off"},
		},
		{
			name: "a GOPATH whose first entry is empty",
			environment: map[string]string{
				"GOPATH": string(os.PathListSeparator) + filepath.Join(test.TempDir(), "path"),
			},
			want: map[string]string{"GOMODCACHE": ""},
		},
		{
			name:         "the go.env of the GOROOT the file names",
			settingsFile: "GOROOT=GOROOT\n",
			rootSettings: "GOPATH=/from/the/root\n",
			want:         map[string]string{"GOPATH": "/from/the/root", "GOMODCACHE": "/from/the/root/pkg/mod"},
		},
		{
			name:         "the file over the root's go.env",
			settingsFile: "GOROOT=GOROOT\nGOFLAGS=-from-the-file\n",
			rootSettings: "GOFLAGS=-from-the-root\nGOPATH=/from/the/root\n",
			want:         map[string]string{"GOFLAGS": "-from-the-file", "GOPATH": "/from/the/root"},
		},
	} {
		// Not parallel: each case sets the environment Settings and go read, as the test does.
		test.Run(testCase.name, func(test *testing.T) {
			// Go's telemetry off in it, so the go env asked starts no child that writes into the home as the test's
			// cleanup removes it.
			home := go_telemetry.OffHome(test)
			standInRoot := filepath.Join(home, "root")
			if testCase.rootSettings != "" {
				if makeError := os.MkdirAll(standInRoot, 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				rootSettingsFile := filepath.Join(standInRoot, "go.env")
				writeError := os.WriteFile(rootSettingsFile, []byte(testCase.rootSettings), 0o644)
				if writeError != nil {
					test.Fatal(writeError)
				}
			}
			settingsFile := filepath.Join(home, "go-env")
			contents := strings.ReplaceAll(testCase.settingsFile, "GOROOT=GOROOT", "GOROOT="+standInRoot)
			if writeError := os.WriteFile(settingsFile, []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			test.Setenv("HOME", home)
			// The toolchain go was found by stays the one asked, whatever a go.env says of switching.
			test.Setenv("GOTOOLCHAIN", "local")
			for _, name := range SettingNames {
				test.Setenv(name, "")
			}
			test.Setenv("GOENV", settingsFile)
			for name, value := range testCase.environment {
				test.Setenv(name, value)
			}
			settings, settingsError := Settings()
			if settingsError != nil {
				test.Fatal(settingsError)
			}
			reported := goEnvironmentAnswer(test)
			for _, name := range SettingNames {
				if settings[name] != reported[name] {
					test.Errorf("%s is %q in process, and go env says %q", name, settings[name], reported[name])
				}
			}
			// And what go says is the case's, so a case that decided nothing is seen.
			for name, want := range testCase.want {
				if reported[name] != filepath.FromSlash(want) {
					test.Errorf("go env says %s is %q, where the case wants %q", name, reported[name], want)
				}
			}
		})
	}
}
