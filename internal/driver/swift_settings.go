package driver

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// swiftSettingsFileName is the file in a Swift project's cache directory the driver writes these settings to, as JSON,
// for cohere-swift to read. It is named by what it holds, so two runs at once with different settings each hand over
// their own (#d18xyfk). A file is left when the settings move on: each is small, a project has few, and a run beside
// this one may be about to read it.
func swiftSettingsFileName(contents []byte) string {
	sum := sha256.Sum256(contents)
	return "swift-settings-" + hex.EncodeToString(sum[:8]) + ".json"
}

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
// written only when no file holds it yet, so a walk of the cache directory never sees it move between runs that read
// the same settings, and cohere-swift's inputs record never names it.
func swiftSettingsArguments(cacheDirectory string, location projectLocation) ([]string, error) {
	source := location.LintConfigurationFileName
	var arguments []string
	if !location.LintConfigurationFileNameGiven {
		for _, candidate := range settings_file.CandidatesIn(filepath.Dir(location.LintConfigurationFileName)) {
			arguments = append(arguments, "--settings-candidate", candidate)
		}
	}
	contents, readError := settings_file.Read(source)
	if errors.Is(readError, fs.ErrNotExist) {
		if location.LintConfigurationFileNameGiven {
			return nil, fmt.Errorf("reading %s: no such file, and a config named by flag is never replaced by the "+
				"defaults", source)
		}
		return arguments, nil
	}
	if readError != nil {
		return nil, fmt.Errorf("reading lint config %s: %w", source, readError)
	}
	jsonPath := filepath.Join(cacheDirectory, swiftSettingsFileName(contents))
	// Ignored: a file missing or unreadable holds other bytes, so it is written afresh.
	if written, _ := os.ReadFile(jsonPath); !bytes.Equal(written, contents) {
		if writeError := writeSwiftSettings(jsonPath, contents); writeError != nil {
			return nil, fmt.Errorf("handing cohere-swift the settings of %s: %w", source, writeError)
		}
	}
	return append(arguments, "--settings-source", source, "--settings-json", jsonPath), nil
}

// writeSwiftSettings writes the settings beside their place and renames them into it, so a cohere-swift another run
// started never reads half of them.
func writeSwiftSettings(jsonPath string, contents []byte) (writeError error) {
	if makeError := os.MkdirAll(filepath.Dir(jsonPath), 0o755); makeError != nil {
		return makeError
	}
	temporary, createError := os.CreateTemp(filepath.Dir(jsonPath), filepath.Base(jsonPath)+".*")
	if createError != nil {
		return createError
	}
	defer func() {
		if writeError != nil {
			// Ignored: the failure returned says what went wrong, and a file left here is read by nothing.
			_ = os.Remove(temporary.Name())
		}
	}()
	_, contentsError := temporary.Write(contents)
	if writeError := errors.Join(contentsError, temporary.Close()); writeError != nil {
		return writeError
	}
	return os.Rename(temporary.Name(), jsonPath)
}
