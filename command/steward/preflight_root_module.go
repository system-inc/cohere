package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// The root module as go loads it on its own, with the workspace off (#01ksfaj). Tests load cohere's packages that way,
// and so does anyone who takes the module as a dependency. The workspace hides a requirement go.mod lacks, since
// another module of go.work's names it: #1689 passed every check submit ran, each of which loads through go.work, and
// was refused ten minutes into its landing with go's "updates to go.mod needed".

// rootModuleRefused lists every package of tree's root module with the workspace off, offline in environment, within
// bounded. It returns what it couldn't check, when go stops at a module this machine's cache lacks, and why the merge
// is refused, in go's words, when go can't load the module for any other reason. With -e a package that doesn't load
// is no refusal: the packages that import the compiler never do without the workspace, and nothing loads them so. It
// writes nothing into tree.
func rootModuleRefused(bounded context.Context, tree string, environment []string) (string, string, error) {
	listing := exec.CommandContext(bounded, "go", "list", "-e", "-deps", "./...")
	listing.Dir, listing.Env = tree, append(environment[:len(environment):len(environment)], "GOWORK=off")
	var said bytes.Buffer
	listing.Stderr = &said
	listError := listing.Run()
	if errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return "", fmt.Sprintf("the merge's go.mod wasn't checked on its own: go list with GOWORK=off ran past the "+
			"type-check's bound of %s and was stopped", preflightOnlyVetBound), nil
	}
	var exited *exec.ExitError
	if listError != nil && !errors.As(listError, &exited) {
		return "", "", fmt.Errorf("listing the root module with GOWORK=off: %w", listError)
	}
	if listError == nil {
		return "", "", nil
	}
	words := strings.ReplaceAll(strings.TrimSpace(said.String()), "\n", "\n  ")
	if preflightOnlyCacheGap.MatchString(words) {
		return "go.mod on its own (this machine's module cache lacks a module it needs: " +
			strings.Join(strings.Fields(words), " ") + ")", "", nil
	}
	return "", "the merge's go.mod doesn't load on its own: `GOWORK=off go list -e -deps ./...` at its root is " +
		"refused, and tests that load the module without go.work would be, at the integration. go says:\n  " +
		words, nil
}
