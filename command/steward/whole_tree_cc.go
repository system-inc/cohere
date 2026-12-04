package main

import (
	"fmt"
	"strings"
)

// A whole tree reader whose tests build cgo fixtures (#tbhxvrw): its go child runs cc, which reads C headers no test
// log shows, so the key stands on cc itself and, on a Mac, the SDK it compiles against. The build of the readers says
// the cc its go finds (boxWholeTreeCcMarker), and the wrapper's `PATH` names a directory of the job's own holding one
// script, named as go looks it up, that runs that cc (wholeTreeToolRun): never cc's own directory, which on a Mac
// is the Command Line Tools' bin, git and python3 beside it. On a Mac the build names the real cc xcrun finds, never
// /usr/bin's stand-in, and the script runs it with `DEVELOPER_DIR` and `SDKROOT` held at what the key names, so the
// SDK cc compiles against is the one keyed, whatever its default would have been. Off darwin no cc is read at all, so
// no reader that runs cc is keyed there (#zbaxvhs): the gcc driver's bytes alone leave what it reads and runs beside it
// unkeyed, libc's headers, cc1 and binutils, so two boxes whose headers differ under one driver would share a key and
// replay each other's passes. And gcc runs `as` and `ld` from `PATH`, so a directory holding cc alone leaves it unable
// to assemble (`cannot execute 'as'`, J-evmsthc on Linux), where clang assembles in-process and finds ld through the
// developer directory. So the cc road is darwin's, and a job elsewhere needs an identity for those headers and tools,
// and a `PATH` for the tools gcc runs, before it keys a reader that runs cc.

// boxWholeTreeCcMarker opens each line a build of the whole tree readers says of the cc its go runs: `name` followed
// by what `go env CC` answers, `path` by where `command -v` finds that name, or on darwin `xcrun --find`, `system` by
// `go env GOHOSTOS`, and on darwin `developer` by `xcode-select -p`, `sdk-path` by `xcrun --show-sdk-path`,
// `sdk-version` by `xcrun --show-sdk-version`, `sdk-build` by `xcrun --show-sdk-build-version`, and `linker`,
// `dsymutil` and `strip` by `xcrun --find` of each, the tools go's external link of a cgo binary runs from the
// developer directory (wholeTreeCcBlock).
const boxWholeTreeCcMarker = "steward-gate: whole tree cc "

// wholeTreeCc is the cc a reader's go child runs, as the build of the readers found it: name, what `go env CC` answers,
// which names the script go finds on `PATH`; path, its real file; digest, the sha256 of that file's bytes; developer,
// sdkPath, sdkVersion and sdkBuild, on darwin, the developer directory and the SDK's path, version and build number,
// which the script holds cc to, and linker, dsymutil and strip, the sha256 of each tool go's external link runs from
// that directory; script, the one file of the directory the wrapper's `PATH` adds for it; and keyedScript, that script
// with cc's path, the developer directory and the SDK's path written as keyedCcTool, keyedDeveloperDirectory and
// keyedSdk. A key holds what each is, never where (#zbaxvhs): cc by its digest, the developer directory by the digests
// of the tools the link runs from it, since clang's own headers follow its binary, and the SDK by its version and build
// number, Apple's name for one SDK's whole contents, about a gigabyte no job would hash.
type wholeTreeCc struct {
	name        string
	path        string
	digest      string
	developer   string
	sdkPath     string
	sdkVersion  string
	sdkBuild    string
	linker      string
	dsymutil    string
	strip       string
	script      string
	keyedScript string
}

// keyedSdk is what a cc script's key holds in place of the SDK's path, which the SDK's version and build number say by
// what it is.
const keyedSdk = "<the SDK>"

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
		sdkPath: strings.TrimSpace(said["sdk-path"]), sdkVersion: strings.TrimSpace(said["sdk-version"]),
		sdkBuild: strings.TrimSpace(said["sdk-build"])}
	variables, keyedVariables := []string{}, []string{}
	switch system := strings.TrimSpace(said["system"]); system {
	case "":
		return nil, fmt.Errorf("the build said no system of its cc %s", said["path"])
	case "darwin":
		if cc.developer == "" || cc.sdkPath == "" || cc.sdkVersion == "" || cc.sdkBuild == "" {
			return nil, fmt.Errorf("the build said no developer directory, SDK path, SDK version or SDK build for its "+
				"cc %s", said["path"])
		}
		// The tools go's external link runs from the developer directory, each by its bytes, which a key holds in
		// place of the directory's path.
		for _, tool := range []struct {
			kind   string
			digest *string
		}{{"linker", &cc.linker}, {"dsymutil", &cc.dsymutil}, {"strip", &cc.strip}} {
			found, foundError := wholeTreeRealTool(said[tool.kind], standIns, said["system"])
			if foundError != nil {
				return nil, fmt.Errorf("its cc's %s: %w", tool.kind, foundError)
			}
			digest, digestError := wholeTreeToolDigest(found)
			if digestError != nil {
				return nil, digestError
			}
			*tool.digest = digest
		}
		// The developer directory and the SDK cc would otherwise choose by xcode-select and its own default, held at
		// what the key names.
		variables = append(variables, "DEVELOPER_DIR="+cc.developer, "SDKROOT="+cc.sdkPath)
		keyedVariables = append(keyedVariables, "DEVELOPER_DIR="+keyedDeveloperDirectory, "SDKROOT="+keyedSdk)
	default:
		return nil, fmt.Errorf(
			"its cc %s runs on %s, where no key holds what the driver reads and runs beside it, libc's "+
				"headers, cc1 and binutils",
			said["path"],
			system,
		)
	}
	resolved, resolveError := wholeTreeRealTool(said["path"], standIns, said["system"])
	if resolveError != nil {
		return nil, fmt.Errorf("its CC %s: %w", cc.name, resolveError)
	}
	digest, digestError := wholeTreeToolDigest(resolved)
	if digestError != nil {
		return nil, digestError
	}
	run, runError := wholeTreeToolRun(resolved, variables)
	if runError != nil {
		return nil, runError
	}
	keyedRun, keyedError := wholeTreeToolRun(keyedCcTool, keyedVariables)
	if keyedError != nil {
		return nil, keyedError
	}
	cc.path, cc.digest, cc.script, cc.keyedScript = resolved, digest, "#!/bin/sh\n"+run, "#!/bin/sh\n"+keyedRun
	return cc, nil
}
