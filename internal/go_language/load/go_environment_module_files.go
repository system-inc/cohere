package load

import "crypto/sha256"

// moduleFilesNow is each file of graph as it is on the disk now, by its path, but for one a go command of the run can
// rewrite (rewritableByGo).
func moduleFilesNow(graph moduleGraph) map[string]moduleFileState {
	files := make(map[string]moduleFileState, len(graph.files))
	for _, file := range graph.files {
		if !rewritableByGo(file) {
			files[file] = moduleFileStateOf(moduleFileDigest(file))
		}
	}
	return files
}

// moduleFileState is a module file as moduleFileDigest reads it: the digest of its bytes, that it is absent, or that it
// couldn't be read.
type moduleFileState struct {
	digest   [sha256.Size]byte
	absent   bool
	readable bool
}

// moduleFileStateOf is what moduleFileDigest gave, as one value.
func moduleFileStateOf(digest [sha256.Size]byte, absent bool, readable bool) moduleFileState {
	return moduleFileState{digest: digest, absent: absent, readable: readable}
}

// moduleFilesMoved reports whether a module file is no longer, as fingerprints read it, what it was before any go
// command listed under the answer. The build list comes of these files first of all, and a kept listing's fingerprint
// reads them after it, ahead of the packages alone: one saved between the two would be in the fingerprint and not in
// the listing, which would then read as current in every later run, against the versions and replacements the file no
// longer names (#ybe1md5). A go.work.sum isn't judged, since the run's own go commands write it.
func (goEnvironment *GoEnvironment) moduleFilesMoved(fingerprints *Fingerprints) bool {
	for file, before := range goEnvironment.moduleFiles {
		if moduleFileStateOf(fingerprints.moduleFile(file)) != before {
			return true
		}
	}
	return false
}
