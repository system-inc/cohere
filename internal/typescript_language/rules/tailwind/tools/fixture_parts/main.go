// Command fixture_parts keeps a generated Tailwind fixture as the plain parts every recorded file is kept
// in (#7nf1r8v): the generator's whole JSON document, read from stdin, is cut by recorded.Split into
// part_<n>.json files under 50 KB in the fixture's own directory, which the tests read back through
// recorded.Join.
//
// Usage, from the repository root:
//
//	node <generator> ... | go run ./internal/typescript_language/rules/tailwind/tools/fixture_parts <directory>
//	node <generator> ... | go run ./internal/typescript_language/rules/tailwind/tools/fixture_parts -check <directory>
//	go run ./internal/typescript_language/rules/tailwind/tools/fixture_parts -join <directory>
//
// The first writes the parts, and removes any part a longer document left past them. `-check` writes
// nothing and fails unless the committed parts are byte for byte what the document splits into now, so a
// regeneration that changes one answer is a failure naming the part it lands in. `-join` prints the
// document the committed parts hold, as compact JSON, which is what a review or a diff against an older
// recording reads.
//
// The split is a function of the document alone, so a generator that writes the same document writes the
// same parts.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/system-inc/cohere/internal/testing/recorded"
)

func main() {
	check := flag.Bool("check", false, "fail unless the committed parts are what stdin splits into")
	join := flag.Bool("join", false, "print the document the committed parts hold, as compact JSON")
	flag.Parse()
	if flag.NArg() != 1 || (*check && *join) {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "usage: fixture_parts [-check | -join] <directory>")
		os.Exit(2)
	}
	directory := flag.Arg(0)

	if *join {
		joined, joinError := recorded.Join(directory)
		if joinError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "join: %v\n", joinError)
			os.Exit(1)
		}
		if _, writeError := os.Stdout.Write(joined); writeError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "write: %v\n", writeError)
			os.Exit(1)
		}
		return
	}

	document, readError := io.ReadAll(os.Stdin)
	if readError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "read stdin: %v\n", readError)
		os.Exit(1)
	}
	parts, splitError := recorded.Split(document, recorded.PartLimit)
	if splitError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "split: %v\n", splitError)
		os.Exit(1)
	}

	if *check {
		if checkError := recorded.CheckParts(directory, parts); checkError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "%v; rerun without -check\n", checkError)
			os.Exit(1)
		}
		// Ignored: the check has passed, and the exit code says so whether or not this lands.
		fmt.Fprintf(os.Stderr, "%s is up to date, %d parts\n", directory, len(parts))
		return
	}

	if writeError := recorded.WriteParts(directory, parts); writeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "write %s: %v\n", directory, writeError)
		os.Exit(1)
	}
	total := 0
	for _, part := range parts {
		total += len(part)
	}
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(os.Stderr, "wrote %s: %d parts, %d bytes\n", directory, len(parts), total)
}
