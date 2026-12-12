package settings_file

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A directory holding a retired settings file alone is refused in words that name the old file and the remedy that
// moves it to the new one, and one holding the new file, or neither, is not. Both is refused only for Cohere.jsonc,
// whose settings would apply to nothing beside a Cohere.ts; any other retired file beside its replacement is not read
// and not refused.
func TestARetiredSettingsFileAloneIsRefusedByName(test *testing.T) {
	test.Parallel()
	remedies := map[string]string{
		"Cohere.jsonc": "run `cohere --write-cohere-ts`, which writes Cohere.ts from it with the same settings",
		"CohereSettings.json": "rename it Cohere.jsonc and run `cohere --write-cohere-ts`, which writes Cohere.ts " +
			"from it with the same settings",
		"NexusCohereSettings.json": "rename it NexusCohere.jsonc",
	}
	for _, retired := range Retired {
		for _, holding := range []struct {
			name    string
			files   []string
			refused bool
		}{
			{"the old file alone", []string{retired.OldName}, true},
			{"the new file alone", []string{retired.NewName}, false},
			{"both", []string{retired.OldName, retired.NewName}, retired.OldName == JsoncFileName},
			{"neither", nil, false},
		} {
			test.Run(retired.OldName+", "+holding.name, func(test *testing.T) {
				test.Parallel()
				directory := test.TempDir()
				for _, file := range holding.files {
					writeError := os.WriteFile(filepath.Join(directory, file), []byte("{}"), 0o644)
					if writeError != nil {
						test.Fatal(writeError)
					}
				}
				refusal := Refuse(directory)
				if !holding.refused {
					if refusal != nil {
						test.Fatalf("refused: %v", refusal)
					}
					return
				}
				if holding.name == "both" {
					if !errors.Is(refusal, ErrorBothSettingsFiles) {
						test.Fatalf("got %v, want the refusal of both names, wrapping ErrorBothSettingsFiles", refusal)
					}
					return
				}
				want := filepath.Join(directory, retired.OldName) + ": " + retired.OldName +
					" is no longer read; " + remedies[retired.OldName]
				if refusal == nil || refusal.Error() != want || !errors.Is(refusal, ErrorRetired) {
					test.Fatalf("got %v, want %q wrapping ErrRetired", refusal, want)
				}
			})
		}
	}
}
