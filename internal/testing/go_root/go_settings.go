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

// Settings is what `go env` answers for each of SettingNames, in this process, by cmd/go's rules (cmd/go/internal/cfg):
// a variable set non-empty in the environment, or else its line in the go env file (`GOENV`, none when it is `off`),
// or else its line in the go.env of the root that file names as `GOROOT`, or else of the toolchain's root, or else
// go's default, which for the caches, the file and the path sits under the user's directories. A `GOCACHE` that is
// neither absolute nor `off` is off, as cmd/go refuses it, and a `GOPATH` whose first entry is empty gives no module
// cache.
//
// Unlike CCompiler and CgoEnabled, it reads the go env file when `GOENV` names one, because these settings are there to
// be pinned as the go commands a test starts read them: a TestMain that moves `HOME`, under which go finds the module
// cache and its path, pins them first. Under own_go_cache's seal, which every TestMain calls before, `GOENV` is off and
// `GOCACHE` and `GOFLAGS` are the seal's, so what is pinned is the module cache and its path.
func Settings() (map[string]string, error) {
	root, findError := Find()
	if findError != nil {
		return nil, findError
	}
	// cfg.EnvFile: `GOENV`, `off` for none, or else the file in the user's configuration directory.
	settingsFile := os.Getenv("GOENV")
	if settingsFile == "off" {
		settingsFile = ""
	} else if settingsFile == "" {
		// Ignored: with no user configuration directory go has no settings file, and says `GOENV` is empty.
		configuration, _ := os.UserConfigDir()
		if configuration != "" {
			settingsFile = filepath.Join(configuration, "go", "env")
		}
	}
	// cfg.initEnvCache: the go env file first, then the go.env of the root it names, or else the toolchain's, which
	// sets only what the file did not.
	files := map[string]string{}
	if settingsFile != "" {
		userSettings, readError := readSettingsFile(settingsFile)
		if readError != nil && !os.IsNotExist(readError) {
			return nil, fmt.Errorf("reading go's settings file %s: %w", settingsFile, readError)
		}
		for name, value := range userSettings {
			files[name] = value
		}
	}
	settingsRoot := root
	if named := files["GOROOT"]; named != "" {
		settingsRoot = filepath.Clean(named)
	}
	// Ignored: a root without a go.env sets nothing there, as cmd/go reads a missing one.
	rootSettings, _ := readSettingsFile(filepath.Join(settingsRoot, "go.env"))
	for name, value := range rootSettings {
		if _, isSet := files[name]; !isSet {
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
	// cfg.gopathDir: under the path's first entry, and none when that entry is empty.
	if paths := filepath.SplitList(settings["GOPATH"]); settings["GOMODCACHE"] == "" && len(paths) > 0 &&
		paths[0] != "" {
		settings["GOMODCACHE"] = filepath.Join(paths[0], "pkg", "mod")
	}
	// cache.DefaultDir: a cache that is neither absolute nor `off` is refused, and go says it is off.
	settings["GOCACHE"] = setting("GOCACHE")
	switch {
	case settings["GOCACHE"] == "":
		// With no user cache directory go has no build cache, and says so as off.
		settings["GOCACHE"] = "off"
		if cache, cacheError := os.UserCacheDir(); cacheError == nil {
			settings["GOCACHE"] = filepath.Join(cache, "go-build")
		}
	case settings["GOCACHE"] != "off" && !filepath.IsAbs(settings["GOCACHE"]):
		settings["GOCACHE"] = "off"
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
