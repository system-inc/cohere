package process_boundary

// releaseStandardFiles does nothing on Windows, where no run answers its caller before it ends
// (driver.TakeVerdictFile), so it is never called there.
func releaseStandardFiles(string) {
	// Nothing to let go of: the caller waits for this process to end.
}
