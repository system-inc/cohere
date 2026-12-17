package settings_chain

import (
	"errors"
	"io/fs"
	"os"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// DetectionOf is how the project whose settings file is path was looked up, read afresh: nil when the file names its
// own `extends`, or when its chain can't be read, which the run then fails on. projectDirectory and enclosingDirectory
// are as ReadLayers reads them.
func DetectionOf(path string, projectDirectory string, enclosingDirectory string) *settings_file.Detection {
	if _, statError := os.Stat(path); errors.Is(statError, fs.ErrNotExist) {
		// Ignored: a tsconfig that can't be read leaves nothing detected, and the run's own read of the settings
		// reports it.
		detection, _ := settings_file.DetectionFor(path, projectDirectory, enclosingDirectory)
		return detection
	}
	layers, readLayersError := ReadLayers(path, projectDirectory, enclosingDirectory, nil)
	if readLayersError != nil || len(layers) == 0 {
		return nil
	}
	return layers[len(layers)-1].Detection
}
