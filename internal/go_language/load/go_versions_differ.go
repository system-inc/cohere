package load

import "runtime"

// GoVersionsDiffer is the go command's `GOVERSION` beside the Go release cohere-go was built with, when the two differ
// (#10jd42n). The in-process lister then declines (readGoState), since go/build is compiled into cohere-go while go
// list reads files with the toolchain's own copy, and go list lists the packages instead, which costs about 3 s more
// at cohere's root. Matching the two releases is the way back to the in-process lister.
type GoVersionsDiffer struct {
	// GoCommand is the go command's `GOVERSION`, as go env answers it.
	GoCommand string
	// BuiltWith is runtime.Version() of this binary.
	BuiltWith string
}

// goVersionsDiffer is goEnvironment's go command's version beside this binary's, or nil when they are the same.
func goVersionsDiffer(goEnvironment *GoEnvironment) *GoVersionsDiffer {
	if goVersion := goEnvironment.value("GOVERSION"); goVersion != runtime.Version() {
		return &GoVersionsDiffer{GoCommand: goVersion, BuiltWith: runtime.Version()}
	}
	return nil
}
