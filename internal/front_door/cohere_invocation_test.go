package front_door

import "testing"

// A run's environment is looked up as its system looks one up (#5e6zvke): on Windows a name in any case is the one
// variable, as os.LookupEnv and a child's environment read it there, so `NO_COLOR` set as `no_color` still turns the
// color off, and setting `PATH` replaces `Path` rather than standing beside it. Everywhere else a name is letter for
// letter.
func TestARunLooksAVariableUpAsItsSystemDoes(test *testing.T) {
	test.Parallel()
	environment := []string{"Path=C:\\bin", "no_color=1", "=C:=C:\\work", "HOME=/home/someone"}
	for _, testCase := range []struct {
		goos      string
		name      string
		wantValue string
		wantFound bool
	}{
		{"windows", "PATH", "C:\\bin", true},
		{"windows", "NO_COLOR", "1", true},
		{"windows", "home", "/home/someone", true},
		{"windows", "C:", "", false},
		{"darwin", "PATH", "", false},
		{"darwin", "Path", "C:\\bin", true},
		{"linux", "NO_COLOR", "", false},
		{"linux", "no_color", "1", true},
	} {
		value, found := lookupVariable(testCase.goos, environment, testCase.name)
		if value != testCase.wantValue || found != testCase.wantFound {
			test.Errorf("on %s, %s is %q (found %v), want %q (found %v)", testCase.goos, testCase.name, value, found,
				testCase.wantValue, testCase.wantFound)
		}
	}
	// withoutVariable matches by the same rule, on the system it runs on.
	for _, testCase := range []struct {
		goos  string
		first string
		want  bool
	}{{"windows", "PATH", true}, {"windows", "Path", true}, {"darwin", "PATH", false}, {"linux", "Path", true}} {
		if matches := variableNamesMatch(testCase.goos, testCase.first, "Path"); matches != testCase.want {
			test.Errorf("on %s, %s and Path match: %v, want %v", testCase.goos, testCase.first, matches, testCase.want)
		}
	}
}

// A run makes its temporary files where os.TempDir would, read from the run's environment rather than the process's:
// `TMPDIR`, or /tmp, on every system but Windows, where `TMPDIR` is no native program's and GetTempPath reads `TMP`,
// `TEMP` and `USERPROFILE` in turn, and otherwise names the Windows directory, which "" leaves os.MkdirTemp to ask
// the system for.
func TestARunsTemporaryDirectoryIsTheOneItsSystemNames(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		goos        string
		environment map[string]string
		want        string
	}{
		{"darwin", map[string]string{"TMPDIR": "/var/folders/run/T/"}, "/var/folders/run/T/"},
		{"darwin", map[string]string{"TMP": "/elsewhere"}, "/tmp"},
		{"linux", map[string]string{"TMPDIR": ""}, "/tmp"},
		{"android", map[string]string{}, "/data/local/tmp"},
		{"plan9", map[string]string{"TMPDIR": "/usr/run/tmp"}, "/usr/run/tmp"},
		{"windows", map[string]string{"TMPDIR": "/tmp"}, ""},
		{"windows", map[string]string{"TMPDIR": "/tmp", "TMP": "C:\\Temp", "TEMP": "D:\\Temp"}, "C:\\Temp"},
		{"windows", map[string]string{"TEMP": "D:\\Temp", "USERPROFILE": "C:\\Users\\someone"}, "D:\\Temp"},
		{"windows", map[string]string{"USERPROFILE": "C:\\Users\\someone"}, "C:\\Users\\someone"},
	} {
		lookup := func(name string) (string, bool) {
			value, found := testCase.environment[name]
			return value, found
		}
		if got := temporaryDirectoryOf(testCase.goos, lookup); got != testCase.want {
			test.Errorf("on %s with %v, the temporary directory is %q, want %q", testCase.goos, testCase.environment,
				got, testCase.want)
		}
	}
}
