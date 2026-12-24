package driver

// verdictListenerGone watches nothing on Windows, where no run holds a verdict descriptor (TakeVerdictFile).
func verdictListenerGone(int) bool {
	return false
}
