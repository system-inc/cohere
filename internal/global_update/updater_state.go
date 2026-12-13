package global_update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// statePath is the state file's path under the home directory.
func (updater Updater) statePath() string {
	return filepath.Join(updater.Home, "Library", "Application Support", "cohere", "global-update.json")
}

// readState reads the state file, and an empty state when there is none yet. A file that cannot be read is an error
// rather than an empty state, which would try again a version that failed before.
func (updater Updater) readState() (state, error) {
	content, readError := os.ReadFile(updater.statePath())
	if errors.Is(readError, fs.ErrNotExist) {
		return state{}, nil
	}
	if readError != nil {
		return state{}, fmt.Errorf("the state file could not be read: %w", readError)
	}
	var read state
	if unmarshalError := json.Unmarshal(content, &read); unmarshalError != nil {
		return state{}, fmt.Errorf("the state file %s is not JSON the updater wrote: %w", updater.statePath(),
			unmarshalError)
	}
	return read, nil
}

// writeState writes the state file, making its directory.
func (updater Updater) writeState(written state) error {
	if makeError := os.MkdirAll(filepath.Dir(updater.statePath()), 0o755); makeError != nil {
		return fmt.Errorf("the failed version could not be recorded: %w", makeError)
	}
	content, marshalError := json.MarshalIndent(written, "", "\t")
	if marshalError != nil {
		return fmt.Errorf("the failed version could not be recorded: %w", marshalError)
	}
	if writeError := os.WriteFile(updater.statePath(), append(content, '\n'), 0o644); writeError != nil {
		return fmt.Errorf("the failed version could not be recorded: %w", writeError)
	}
	return nil
}
