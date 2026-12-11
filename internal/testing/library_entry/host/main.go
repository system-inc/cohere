// Command host is the smallest program that embeds cohere as `host cohere`, as Adamic's toolchain embeds it as
// `adamic cohere`: the library entry's test builds it and runs it as a person would run that toolchain, and as the
// children a run starts through Self, which are this same program again.
//
// What a test varies is in the environment, so the command line is the one a toolchain has: `host cohere <arguments>`.
//
//   - HOST_SELF is the first element of Self, which a test gives bare to have the run find it on a `PATH`.
//   - HOST_PATH, when set, is the `PATH` in the Invocation's environment, which is not the process's own.
//   - HOST_APPLY_MEMORY_POLICY, when set, has the process call cohere.ApplyMemoryPolicy before anything else.
package main

import (
	"os"
	"slices"
	"strings"

	"github.com/system-inc/cohere"
)

// variant is a value a test stamps into the binary with `-ldflags -X`, so two builds of this program differ in their
// bytes and nothing else. It is printed by `host variant`.
var variant = "none"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "variant" {
		// Ignored: standard output is the only place to say it.
		_, _ = os.Stdout.WriteString(variant + "\n")
		return
	}
	if os.Getenv("HOST_APPLY_MEMORY_POLICY") != "" {
		cohere.ApplyMemoryPolicy()
	}
	if len(os.Args) < 2 || os.Args[1] != "cohere" {
		// Ignored: standard error is the last place this can be said.
		_, _ = os.Stderr.WriteString("host: the only command is `host cohere`\n")
		os.Exit(64)
	}
	invocation := cohere.Invocation{
		Program:   "host cohere",
		Arguments: os.Args[2:],
		Self:      []string{os.Getenv("HOST_SELF"), "cohere"},
	}
	if path, isSet := os.LookupEnv("HOST_PATH"); isSet {
		// Without the process's own `PATH`, which the run reads first of two of one name.
		invocation.Environment = append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
			return strings.HasPrefix(variable, "PATH=")
		}), "PATH="+path)
	}
	os.Exit(cohere.Run(invocation))
}
