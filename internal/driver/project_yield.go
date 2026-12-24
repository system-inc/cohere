package driver

import "path/filepath"

// projectYield is what one project's run leaves to others, as its parent wrote it.
type projectYield struct {
	// Files are files the tsconfig includes that a nearer one owns, absolute.
	Files []string `json:"files"`

	// OtherProjects are the tsconfigs of the other TypeScript projects that run beside this one, absolute, so the type
	// check leaves a file this project imports to the one that holds it (program.Options.OtherProjects). Left out of
	// the encoding when empty, so a run beside none keeps the replay key it had.
	OtherProjects []string `json:"otherProjects,omitempty"`

	// Directories are directories the run's format walk leaves out, absolute, each formatted by the run
	// of the project there. The project's own directory means the walk formats nothing: another tsconfig
	// in the same directory formats it. A Swift run's are the Swift projects below it, whose files its
	// not-checked notes leave out (see discovery.swiftYield).
	Directories []string `json:"directories"`

	// LeftOutExtensions are the extensions of the files the run's format walk leaves out, those of the languages
	// the two flags did not name (#s7gt4bj), lowercase and sorted. Left out of the encoding when empty, so a run that
	// named no languages keeps the replay key it had.
	LeftOutExtensions []string `json:"leftOutExtensions,omitempty"`

	// Ignored are the Swift files the root's ignorePatterns match, absolute, which a scripts-only root's run leaves out
	// before it reads any, so none is checked or named (see discovery.swiftYield). Left out of the encoding when empty,
	// so a run that ignores none keeps the replay key it had.
	Ignored []string `json:"ignored,omitempty"`

	// RootSettings is whether another project's run reports what the repository's own settings file restates
	// (settingsReporter). Left out of the encoding when false, so the run that does report keeps the replay key it had.
	RootSettings bool `json:"rootSettings,omitempty"`
}

// yieldsNothing is whether the run leaves nothing to others, so no file is written for it and its replay key is the
// one a run that is not one of several has.
func (yield projectYield) yieldsNothing() bool {
	return len(yield.Files) == 0 && len(yield.Directories) == 0 && len(yield.LeftOutExtensions) == 0 &&
		len(yield.Ignored) == 0 && !yield.RootSettings && len(yield.OtherProjects) == 0
}

// yieldedFiles is the run's yielded files as the set program.Options.Yielded takes, nil when it yields none.
func (yield projectYield) yieldedFiles() map[string]struct{} {
	if len(yield.Files) == 0 {
		return nil
	}
	files := make(map[string]struct{}, len(yield.Files))
	for _, fileName := range yield.Files {
		files[filepath.Clean(fileName)] = struct{}{}
	}
	return files
}
