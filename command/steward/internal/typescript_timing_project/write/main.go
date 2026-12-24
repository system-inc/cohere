// Command write writes the TypeScript project a landing times cohere on into an empty directory:
//
//	go run ./command/steward/internal/typescript_timing_project/write <directory>
//
// It prints the project's digest, how many files it has and the file a measured edit is made to, one a line, each after
// its name.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/system-inc/cohere/command/steward/internal/typescript_timing_project"
)

func main() {
	if len(os.Args) != 2 {
		stop(2, errors.New("name the one directory to write the project into"))
	}
	digest, writeError := typescript_timing_project.Write(os.Args[1])
	if writeError != nil {
		stop(1, writeError)
	}
	files, filesError := typescript_timing_project.Files()
	if filesError != nil {
		stop(1, filesError)
	}
	_, printError := fmt.Printf("digest %s\nfiles %d\nhub %s\n", digest, len(files), typescript_timing_project.HubPath)
	if printError != nil {
		stop(1, printError)
	}
}

// stop ends the program with the code, saying why.
func stop(code int, reason error) {
	// Ignored: the exit code is the answer when the sentence can't be written, and there is nowhere else to say it.
	_, _ = fmt.Fprintf(os.Stderr, "write: %v\n", reason)
	os.Exit(code)
}
