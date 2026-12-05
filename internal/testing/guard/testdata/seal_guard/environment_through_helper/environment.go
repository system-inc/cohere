package planted

import "os"

// buildEnvironment copies the process's environment, as any helper may once the process is sealed.
func buildEnvironment() []string {
	return withoutWorkspace(os.Environ())
}

// withoutWorkspace is environment with its go.work turned off.
func withoutWorkspace(environment []string) []string {
	return append(environment, "GOWORK=off")
}
