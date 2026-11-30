package dispatch

// recordedFailure is a question git failed, as replayGit answers it (recorded_git_test.go): what git printed to
// standard error, having printed nothing to standard output and exited 128.
type recordedFailure struct {
	standardError string
}

func (failure recordedFailure) Error() string {
	return failure.standardError
}
