package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// overlayFlags are the spellings of go's -overlay flag, each taking its path as the next argument or after `=`.
var overlayFlags = []string{"-overlay", "--overlay"}

// overlayIntoGoFlags moves a test run's -overlay from its command line into `GOFLAGS`, and returns the arguments
// for go test without it, the `GOFLAGS` the run is to carry, goFlags with `-overlay=<absolute path>` joined on, and
// the overlay's path, which the run names in guard_overlay.Variable too: the command line's made absolute, else the one
// goFlags already names, else "".
//
// `go test -overlay x.json` builds the test binary through the overlay and stops there: nothing in the binary
// can see it, so a test that reads source itself, as internal/testing/guard's do through go_types, checked the
// working tree while the command line said it checked the overlay, and two wrong "dispatch green" claims went
// through on it. `GOFLAGS` builds the test binary through the overlay, and the guards read it from
// guard_overlay.Variable, since their TestMain seals the machine's `GOFLAGS` away (own_go_cache.Seal), so moving the
// flag makes the command line's claim true. The guard used to ask `ps` for its
// parent's command line to refuse the spelling; this is the one road the hook lets a test run take, so the
// judgment lives here, on the arguments it was handed.
//
// workingDirectory is where go test will run, which a relative path is read against, as go reads it. It refuses,
// running nothing, when the flag has no path, when the path cannot be made absolute or holds a space, which
// `GOFLAGS` would split, when the command line names two overlays, and when goFlags carries one already, since
// either way one of the two would be dropped without a word. Arguments after `-args` are the test binary's, and
// stay as they are.
func overlayIntoGoFlags(
	arguments []string,
	goFlags string,
	workingDirectory string,
) ([]string, string, string, error) {
	kept := make([]string, 0, len(arguments))
	overlay, named := "", false
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		if argument == "-args" || argument == "--args" {
			kept = append(kept, arguments[index:]...)
			break
		}
		name, value, hasValue := strings.Cut(argument, "=")
		if !slices.Contains(overlayFlags, name) {
			kept = append(kept, argument)
			continue
		}
		if !hasValue {
			if index+1 == len(arguments) {
				return nil, "", "", fmt.Errorf("%s names no overlay file", argument)
			}
			index++
			value = arguments[index]
		}
		if named {
			return nil, "", "", fmt.Errorf("the command line names two overlays, %s and %s; name one", overlay, value)
		}
		overlay, named = value, true
	}
	if !named {
		// An overlay the caller's `GOFLAGS` already names is the run's too, so the guards are told of it as well.
		for _, flag := range strings.Fields(goFlags) {
			if name, value, _ := strings.Cut(flag, "="); slices.Contains(overlayFlags, name) {
				return arguments, goFlags, value, nil
			}
		}
		return arguments, goFlags, "", nil
	}
	if slices.ContainsFunc(strings.Fields(goFlags), isOverlayFlag) {
		return nil, "", "", fmt.Errorf(
			"GOFLAGS (%s) names an overlay and so does the command line (%s); name it in one place", goFlags, overlay)
	}
	if !filepath.IsAbs(overlay) {
		if workingDirectory == "" {
			return nil, "", "", fmt.Errorf(
				"the overlay %s is relative and this run's directory cannot be read; name it absolutely", overlay)
		}
		overlay = filepath.Join(workingDirectory, overlay)
	}
	if strings.ContainsAny(overlay, " \t\n") {
		return nil, "", "", fmt.Errorf("the overlay path %q holds a space, which GOFLAGS would split", overlay)
	}
	return kept, strings.TrimSpace(goFlags + " -overlay=" + overlay), overlay, nil
}

// isOverlayFlag reports whether flag, one field of `GOFLAGS`, names an overlay.
func isOverlayFlag(flag string) bool {
	name, _, _ := strings.Cut(flag, "=")
	return slices.Contains(overlayFlags, name)
}
