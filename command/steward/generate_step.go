package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"

	"github.com/system-inc/steward-go/source/steward"
)

// generateStep is one of cohere's generators as generate declares it: a step of its own, so explain names every
// generator and a run says which it regenerated and which it skipped. A generator that runs where generate runs has
// a steward.Generator. One that needs what a clean checkout doesn't hold says what in skip, and its step ends
// Skipped with those words, never silently left out.
type generateStep struct {
	// name is the step's name, in PascalCase as every step's is.
	name string
	// description is what explain says the step makes.
	description string
	// generator is the generator the step runs, nil when it is skipped.
	generator *steward.Generator
	// skip says what the generator needs that generate doesn't have, when it isn't run, as the step's reason, such as
	// "needs node with Tailwind's installed modules".
	skip string
	// note is a line the step says on every run before its generator runs, empty for none, such as which of the files
	// it owns it can't find drift in.
	note string
}

// run runs the step's generator, or ends the step Skipped naming what it needs. It says the step's note first, and
// answers whether the generator changed a file it owns, which the Coverage step reads.
func (declared generateStep) run(stepContext *steward.Context) (bool, error) {
	if declared.generator == nil {
		return false, steward.Skip(declared.skip)
	}
	if declared.note != "" {
		if _, sayError := fmt.Fprintln(stepContext.StandardOutput, declared.note); sayError != nil {
			return false, fmt.Errorf("saying the step's note: %w", sayError)
		}
	}
	before, beforeError := ownedDigests(stepContext.WorkingDirectory, declared.generator.Owns)
	if beforeError != nil {
		return false, beforeError
	}
	if runError := steward.RunGenerators(stepContext, []steward.Generator{*declared.generator}); runError != nil {
		return false, runError
	}
	after, afterError := ownedDigests(stepContext.WorkingDirectory, declared.generator.Owns)
	if afterError != nil {
		return false, afterError
	}
	return !maps.Equal(before, after), nil
}

// ownedDigests is the SHA-256 of every regular file under owns in root, keyed by its path relative to root with forward
// slashes, so a step can tell whether its generator changed what it owns. An owned path that isn't there holds nothing.
func ownedDigests(root string, owns []string) (map[string][sha256.Size]byte, error) {
	digests := map[string][sha256.Size]byte{}
	for _, owned := range owns {
		walkError := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(owned)),
			func(file string, entry fs.DirEntry, entryError error) error {
				switch {
				case errors.Is(entryError, fs.ErrNotExist):
					return nil
				case entryError != nil:
					return entryError
				case !entry.Type().IsRegular():
					return nil
				}
				content, readError := os.ReadFile(file)
				if readError != nil {
					return readError
				}
				relative, relativeError := filepath.Rel(root, file)
				if relativeError != nil {
					return relativeError
				}
				digests[filepath.ToSlash(relative)] = sha256.Sum256(content)
				return nil
			})
		if walkError != nil {
			return nil, fmt.Errorf("reading what %s holds: %w", owned, walkError)
		}
	}
	return digests, nil
}
