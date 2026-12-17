package driver

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// swiftSettingsFileName is the file in a Swift project's cache directory the driver writes the project's settings to,
// as JSON, for cohere-swift to read.
const swiftSettingsFileName = "swift-settings.json"

// swiftSettingsArguments hands cohere-swift its project's settings (#znqn563). The driver reads the project's settings
// file once, through the reader every language's settings go through (settings_file.Read), so a Cohere.ts and a
// Cohere.jsonc are read one way, and cohere-swift is given:
//
//   - `--settings-candidate`, each name the governing settings file may have, at the root of the repository the
//     package is in (#r1wsj43), which its inputs record names there or absent, so a settings file appearing under
//     either name misses the replay; none for a file named by flag. One appearing in a folder between is refused
//     by the driver's own location of the project, which every run makes before cohere-swift starts;
//   - `--settings-source` and `--settings-json` together, only when there is a file: the file its words name, the one
//     `--lint-configuration` named or else the governing settings file (locateProject), and what the driver read
//     of it as JSON. cohere-swift refuses one without the other.
//
// cohere-swift reads one file, never a chain, so the source is read alone and never through `extends`. The JSON is
// written only when its bytes change, so a walk of the cache directory never sees it move between runs that read the
// same settings, and cohere-swift's inputs record never names it.
func swiftSettingsArguments(cacheDirectory string, location projectLocation) ([]string, error) {
	source := location.LintConfigFileName
	var arguments []string
	if !location.LintConfigFileNameGiven {
		for _, candidate := range settings_file.CandidatesIn(filepath.Dir(location.LintConfigFileName)) {
			arguments = append(arguments, "--settings-candidate", candidate)
		}
	}
	contents, readError := settings_file.Read(source)
	if errors.Is(readError, fs.ErrNotExist) {
		if location.LintConfigFileNameGiven {
			return nil, fmt.Errorf("reading %s: no such file, and a config named by flag is never replaced by the "+
				"defaults", source)
		}
		return arguments, nil
	}
	if readError != nil {
		return nil, fmt.Errorf("reading lint config %s: %w", source, readError)
	}
	jsonPath := filepath.Join(cacheDirectory, swiftSettingsFileName)
	// Ignored: a file missing or unreadable holds other bytes, so it is written afresh.
	if written, _ := os.ReadFile(jsonPath); !bytes.Equal(written, contents) {
		if makeError := os.MkdirAll(cacheDirectory, 0o755); makeError != nil {
			return nil, fmt.Errorf("handing cohere-swift the settings of %s: %w", source, makeError)
		}
		if writeError := os.WriteFile(jsonPath, contents, 0o644); writeError != nil {
			return nil, fmt.Errorf("handing cohere-swift the settings of %s: %w", source, writeError)
		}
	}
	return append(arguments, "--settings-source", source, "--settings-json", jsonPath), nil
}
