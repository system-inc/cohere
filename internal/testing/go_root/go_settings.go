package go_root

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SettingNames are the go command's settings Settings reads: its build cache, its settings file, its flags, its module
// cache and its path.
var SettingNames = []string{"GOCACHE", "GOENV", "GOFLAGS", "GOMODCACHE", "GOPATH"}

// Settings is what `go env` answers for each of SettingNames, in this process, by cmd/go's rules: a variable set
// non-empty in the environment, or else its line in the go env file (`GOENV`), or else in the toolchain's go.env, or
// else go's default, which for the caches, the file and the path sits under the user's directories.
//
// Unlike CCompiler and CgoEnabled, it reads the go env file, the machine's go configuration, because these settings
// are there to be pinned as the go commands a test starts read them: TestMain pins them before it moves `HOME`, under
// which go finds the file and both caches, so every go command a test starts keeps the caches and flags its person's
// go has, and is not a cold build with no -trimpath.
func Settings() (map[string]string, error) {
	root, findError := Find()
	if findError != nil {
		return nil, findError
	}
	// Lowest first: the toolchain's go.env, then the go env file over it.
	files := map[string]string{}
	// Ignored: a toolchain without a go.env sets nothing there, as cmd/go reads a missing one.
	toolchainSettings, _ := readSettingsFile(filepath.Join(root, "go.env"))
	for name, value := range toolchainSettings {
		files[name] = value
	}
	settingsFile := os.Getenv("GOENV")
	if settingsFile == "" {
		// Ignored: with no user configuration directory go has no settings file, and says `GOENV` is empty.
		configuration, _ := os.UserConfigDir()
		if configuration != "" {
			settingsFile = filepath.Join(configuration, "go", "env")
		}
	}
	if settingsFile != "" && settingsFile != "off" {
		userSettings, readError := readSettingsFile(settingsFile)
		if readError != nil && !os.IsNotExist(readError) {
			return nil, fmt.Errorf("reading go's settings file %s: %w", settingsFile, readError)
		}
		for name, value := range userSettings {
			files[name] = value
		}
	}
	setting := func(name string) string {
		if value := os.Getenv(name); value != "" {
			return value
		}
		return files[name]
	}
	settings := map[string]string{"GOENV": settingsFile, "GOFLAGS": setting("GOFLAGS")}
	settings["GOPATH"] = setting("GOPATH")
	if settings["GOPATH"] == "" {
		// go/build's default: the go directory in the home, unless that is the toolchain's root.
		if home, homeError := os.UserHomeDir(); homeError == nil &&
			filepath.Clean(filepath.Join(home, "go")) != filepath.Clean(root) {
			settings["GOPATH"] = filepath.Join(home, "go")
		}
	}
	settings["GOMODCACHE"] = setting("GOMODCACHE")
	if paths := filepath.SplitList(settings["GOPATH"]); settings["GOMODCACHE"] == "" && len(paths) > 0 {
		settings["GOMODCACHE"] = filepath.Join(paths[0], "pkg", "mod")
	}
	settings["GOCACHE"] = setting("GOCACHE")
	if settings["GOCACHE"] == "" {
		// With no user cache directory go has no build cache, and says so as off.
		settings["GOCACHE"] = "off"
		if cache, cacheError := os.UserCacheDir(); cacheError == nil {
			settings["GOCACHE"] = filepath.Join(cache, "go-build")
		}
	}
	return settings, nil
}

// readSettingsFile is a go env file's settings, each `NAME=value` line, as cmd/go's readEnvFile reads one: a line
// holding no `=`, or not starting with a capital letter, as a blank line or a comment does not, sets nothing.
func readSettingsFile(path string) (map[string]string, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return nil, readError
	}
	settings := map[string]string{}
	for line := range strings.SplitSeq(string(contents), "\n") {
		name, value, isSetting := strings.Cut(line, "=")
		if !isSetting || line[0] < 'A' || line[0] > 'Z' {
			continue
		}
		settings[name] = value
	}
	return settings, nil
}
