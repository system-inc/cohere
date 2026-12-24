package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// submitBoxPlantedSource is the command that holds cohere's cached runs to its cold ones.
const submitBoxPlantedSource = "./command/cohere-cache-proof"

// submitBoxBinaries are cohere and the cache proof, built from the merge into a folder of their own.
type submitBoxBinaries struct {
	directory string
	cohere    string
	proof     string
	// buildError is why they didn't build, with go's own words said already.
	buildError error
}

// buildSubmitBoxBinaries builds both from tree. The folder is there to be removed whether they build or not.
func buildSubmitBoxBinaries(tree string, environment []string) submitBoxBinaries {
	directory, temporaryDirectoryError := os.MkdirTemp("", "steward-submit-")
	if temporaryDirectoryError != nil {
		return submitBoxBinaries{buildError: fmt.Errorf("making a place to build cohere: %w", temporaryDirectoryError)}
	}
	built := submitBoxBinaries{directory: directory, cohere: filepath.Join(directory, "cohere"),
		proof: filepath.Join(directory, "cohere-cache-proof")}
	building := exec.Command("go", "build", "-o", directory+string(filepath.Separator), cohereSource,
		submitBoxPlantedSource)
	building.Dir, building.Env = tree, environment
	building.Stdout, building.Stderr = streams.Errors, streams.Errors
	if goError := building.Run(); goError != nil {
		built.buildError = fmt.Errorf("cohere and its cache proof did not build at the merge: %w", goError)
	}
	return built
}

// remove takes the folder and all the cases left in it away.
func (built submitBoxBinaries) remove() {
	// Ignored: a temporary directory left behind costs a disk the job's end clears.
	_ = os.RemoveAll(built.directory)
}
