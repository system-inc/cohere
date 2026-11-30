package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

// A whole tree reader whose tests build cgo fixtures (#tbhxvrw): its go child runs cc, which reads C headers no test
// log shows, so the key stands on cc itself and, on a Mac, the SDK it compiles against. The build of the readers says
// the cc its go finds (boxWholeTreeCcMarker), and the wrapper's `PATH` names a directory of the job's own holding one
// script, named as go looks it up, that runs that cc (wholeTreeToolScript): never cc's own directory, which on a Mac
// is the Command Line Tools' bin, git and python3 beside it. On a Mac the build names the real cc xcrun finds, never
// /usr/bin's stand-in, and the script runs it with `DEVELOPER_DIR` and `SDKROOT` held at what the key names, so the
// SDK cc compiles against is the one keyed, whatever its default would have been.

// boxWholeTreeCcMarker opens each line a build of the whole tree readers says of the cc its go runs: `name` followed
// by what `go env CC` answers, `path` by where `command -v` finds that name, or on darwin `xcrun --find`, `system` by
// `go env GOHOSTOS`, and on darwin `developer` by `xcode-select -p`, `sdk-path` by `xcrun --show-sdk-path` and
// `sdk-version` by `xcrun --show-sdk-version` (wholeTreeCcBlock).
const boxWholeTreeCcMarker = "cohere-dev-gate: whole tree cc "

// wholeTreeCc is the cc a reader's go child runs, as the build of the readers found it: name, what `go env CC`
// answers, which names the script go finds on `PATH`; path, its real file; digest, the sha256 of that file's bytes;
// developer, sdkPath and sdkVersion, on darwin, the developer directory and the SDK's path and version, which the
// script holds cc to, empty elsewhere; and script, the one file of the directory the wrapper's `PATH` adds for it.
type wholeTreeCc struct {
	name       string
	path       string
	digest     string
	developer  string
	sdkPath    string
	sdkVersion string
	script     string
}

// readWholeTreeCc is the cc the build of the readers said (boxWholeTreeCcMarker), its path resolved through every link
// and its bytes digested, or why output says none: a CC that is a command line rather than one tool, one the build
// didn't find, on darwin one in standIns, the directory of macOS's xcrun stand-ins, or on darwin no developer
// directory, SDK path or SDK version names no cc a key could hold.
func readWholeTreeCc(output []byte, standIns string) (*wholeTreeCc, error) {
	said, sayError := wholeTreeSaid(output, boxWholeTreeCcMarker)
	if sayError != nil {
		return nil, sayError
	}
	// go splits a CC holding flags into a command line, which no one script named by it could stand for.
	if fields := strings.Fields(said["name"]); len(fields) != 1 {
		return nil, fmt.Errorf("the build's go said CC %q, not one tool", said["name"])
	}
	cc := &wholeTreeCc{name: strings.TrimSpace(said["name"]), developer: strings.TrimSpace(said["developer"]),
		sdkPath: strings.TrimSpace(said["sdk-path"]), sdkVersion: strings.TrimSpace(said["sdk-version"])}
	variables := []string{}
	switch system := strings.TrimSpace(said["system"]); system {
	case "":
		return nil, fmt.Errorf("the build said no system of its cc %s", said["path"])
	case "darwin":
		if cc.developer == "" || cc.sdkPath == "" || cc.sdkVersion == "" {
			return nil, fmt.Errorf("the build said no developer directory, SDK path or SDK version for its cc %s",
				said["path"])
		}
		// The developer directory and the SDK cc would otherwise choose by xcode-select and its own default, held at
		// what the key names.
		variables = append(variables, "DEVELOPER_DIR="+cc.developer, "SDKROOT="+cc.sdkPath)
	}
	resolved, resolveError := wholeTreeRealTool(said["path"], standIns, said["system"])
	if resolveError != nil {
		return nil, fmt.Errorf("its CC %s: %w", cc.name, resolveError)
	}
	contents, readError := os.ReadFile(resolved)
	if readError != nil {
		return nil, fmt.Errorf("the cc at %s doesn't read: %w", resolved, readError)
	}
	digest := sha256.Sum256(contents)
	script, scriptError := wholeTreeToolScript(resolved, variables)
	if scriptError != nil {
		return nil, scriptError
	}
	cc.path, cc.digest, cc.script = resolved, hex.EncodeToString(digest[:]), script
	return cc, nil
}
