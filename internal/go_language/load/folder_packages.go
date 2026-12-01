package load

// FolderPackages is, by the ID of each external test package the graph built ("p_test [p.test]"), whether the package
// it tests, p, has files in this build: any of the files go list says the build compiles of it, its GoFiles, CgoFiles
// or TestGoFiles, read from the listing after the build constraints, never from disk (#zmryat5). A folder's own
// package and its external tests share the folder by Go's design, and a rule that judges folders reports one once:
// from p's pass, or its in-package test variant's, when p has files, and from the external tests' pass only when it
// has none. The bit is the build's, so a load for another target may answer it otherwise; the findings cache keys the
// external tests' entry on it (check.CacheSession's keyInputs). Filled as the graph is built, before any package is
// restored or checked, and never changed after, so it is read with no lock.
type FolderPackages struct {
	hasFiles map[string]bool
}

// newFolderPackages is an empty table, which the graph fills as it adds each root's external tests.
func newFolderPackages() *FolderPackages {
	return &FolderPackages{hasFiles: map[string]bool{}}
}

// HasFiles is whether the package the external test package packageId tests has files in this build, and whether
// packageId is an external test package the graph built at all: false for any other package, and on a nil table, as a
// caller that never loaded has.
func (folderPackages *FolderPackages) HasFiles(packageId string) (hasFiles bool, external bool) {
	if folderPackages == nil {
		return false, false
	}
	hasFiles, external = folderPackages.hasFiles[packageId]
	return hasFiles, external
}

// record keeps, for the external test package externalId of root, whether root has files the build compiles. A file
// the build constraints leave out is in IgnoredGoFiles, which is not counted: the build has no package of it there.
func (folderPackages *FolderPackages) record(externalId string, root *listedPackage) {
	folderPackages.hasFiles[externalId] = len(root.GoFiles)+len(root.CgoFiles)+len(root.TestGoFiles) > 0
}
