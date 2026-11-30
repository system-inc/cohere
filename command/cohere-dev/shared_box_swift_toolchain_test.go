//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The gate hands its tests the Swift toolchain its path finds, as needs.SwiftToolchainVariable, so a test that builds
// cohere-swift is keyed on it (#z31hzmy): what `swift --version` prints, its words joined by single spaces, in place of
// a value the box's environment held. Where swift doesn't answer, the tests are handed none. The stand-in swift is in
// the pinned toolchain's bin, first on the path the gate sets, so it answers before the system's own.
func TestTheGateHandsItsTestsTheSwiftToolchain(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name  string
		swift string
		want  []string
	}{
		{
			name: "a swift that answers",
			swift: "#!/bin/sh\n[ \"$1\" = --version ] || exit 1\n" +
				"echo 'Apple Swift version 9.9  (swiftlang-9.9.9.9.9)'\necho 'Target: arm64-apple-macosx99.0'\n",
			want: []string{needs.SwiftToolchainVariable +
				"=Apple Swift version 9.9 (swiftlang-9.9.9.9.9) Target: arm64-apple-macosx99.0"},
		},
		{name: "a swift that doesn't answer", swift: "#!/bin/sh\nexit 1\n", want: []string{}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			for name, script := range map[string]string{"go": barrierGo, "swift": row.swift} {
				if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", name), []byte(script),
					0o755); writeError != nil {
					test.Fatal(writeError)
				}
			}
			digest := toolchainDigest(test, goroot)
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			seen := filepath.Join(test.TempDir(), "environment")
			inherited := slices.DeleteFunc(withoutModuleCache(os.Environ()), func(variable string) bool {
				return strings.HasPrefix(variable, "LOOM_")
			})
			script := "set -euo pipefail\n" +
				`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` + "\n" + sharedBoxGate
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, filepath.Join(tree, "no-node"),
				strings.Repeat("0", 64), "", "./...")
			gate.Dir = tree
			gate.Env = append(own_go_cache.Environment(inherited, test.TempDir()), "TMPDIR="+test.TempDir(),
				"GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT=1", "GATE_ENVIRONMENT="+seen,
				needs.SwiftToolchainVariable+"=Apple Swift version 1.0")
			output, gateError := gate.CombinedOutput()
			if gateError != nil {
				test.Fatalf("the gate failed: %v\n%s", gateError, output)
			}
			environment := string(readMaybeMissing(test, seen))
			if environment == "" {
				test.Fatalf("the stand-in go recorded no environment:\n%s", output)
			}
			handed := slices.DeleteFunc(strings.Split(environment, "\n"), func(variable string) bool {
				return !strings.HasPrefix(variable, needs.SwiftToolchainVariable+"=")
			})
			if !slices.Equal(handed, row.want) {
				test.Errorf("the gate handed its tests %q, want %q", handed, row.want)
			}
		})
	}
}
