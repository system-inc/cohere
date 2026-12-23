//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/system-inc/cohere/internal/testing/process_reading"
)

// goWorkCase is a sweep over a temporary folder of the test's own, logged in a pool directory of its own, with the
// running processes the test hands it, none at first, and its clock ahead of the machine's by ahead.
type goWorkCase struct {
	temporary string
	pool      string
	running   []goWorkProcess
	ahead     time.Duration
	sweep     *goWorkSweep
}

func newGoWorkCase(test *testing.T) *goWorkCase {
	test.Helper()
	temporary, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	workCase := &goWorkCase{temporary: temporary, pool: test.TempDir()}
	workCase.sweep = &goWorkSweep{
		temporary: []string{temporary},
		account:   os.Getuid(),
		now:       func() time.Time { return time.Now().Add(workCase.ahead) },
		processes: func() ([]goWorkProcess, error) { return workCase.running, nil },
	}
	return workCase
}

// idle moves the case's clock past goWorkIdle, so every folder made before it is dead by the idle rule alone.
func (workCase *goWorkCase) idle() {
	workCase.ahead = goWorkIdle + time.Hour
}

// make makes a go command's work folder at name, slash-separated beneath the temporary folder, holding a package's
// folder with a test binary in it, and returns the binary's path.
func (workCase *goWorkCase) make(test *testing.T, name string) string {
	test.Helper()
	binary := filepath.Join(workCase.temporary, filepath.FromSlash(name), "b001", "edit.test")
	if makeError := os.MkdirAll(filepath.Dir(binary), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(binary, []byte("a test binary\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return binary
}

// run sweeps and returns the line the sweep logged, without its time, empty when it logged none.
func (workCase *goWorkCase) run(test *testing.T) string {
	test.Helper()
	workCase.sweep.removed, workCase.sweep.removedBytes, workCase.sweep.left = 0, 0, nil
	before := len(readMaybeMissing(test, filepath.Join(workCase.pool, goWorkSweepLog)))
	workCase.sweep.run(workCase.pool)
	logged := string(readMaybeMissing(test, filepath.Join(workCase.pool, goWorkSweepLog))[before:])
	if logged == "" {
		return ""
	}
	return strings.TrimSpace(logged[len("2006-01-02 15:04:05 "):])
}

// goWorkStands fails the test when the file at place is gone.
func goWorkStands(test *testing.T, place string) {
	test.Helper()
	if _, lookError := os.Lstat(place); lookError != nil {
		test.Errorf("the sweep took %s: %v", place, lookError)
	}
}

// goWorkGone fails the test when a file still stands at place.
func goWorkGone(test *testing.T, place string) {
	test.Helper()
	if _, lookError := os.Lstat(place); !errors.Is(lookError, os.ErrNotExist) {
		test.Errorf("the sweep left %s (%v)", place, lookError)
	}
}

// goStartedAt is a running go of this account that started then, standing in no folder a test makes.
func goStartedAt(started time.Time) goWorkProcess {
	return goWorkProcess{accountProcess: accountProcess{id: 4511, name: "go", started: started},
		executable: "/usr/local/go/bin/go", workingFolder: "/a/checkout"}
}

// A folder a running go could have made stays, and goes once nothing in it was touched for six hours. A go whose start
// couldn't be read, the zero time, could have made any.
func TestAGoWorkFolderARunningGoMayHaveMadeStaysUntilIdle(test *testing.T) {
	test.Parallel()
	for name, started := range map[string]time.Time{"an earlier go": time.Now().Add(-time.Hour), "no start read": {}} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			workCase := newGoWorkCase(test)
			binary := workCase.make(test, "go-build12")
			workCase.running = []goWorkProcess{goStartedAt(started)}
			for _, ahead := range []time.Duration{0, goWorkIdle - time.Minute} {
				workCase.ahead = ahead
				if line := workCase.run(test); !strings.HasPrefix(line, "removed 0, 0.0 GB; left 1: 1 "+
					goWorkMakerRuns+" (first go-build12, ") {
					test.Errorf("%s ahead the sweep says %q", ahead, line)
				}
				goWorkStands(test, binary)
			}
			workCase.idle()
			if line := workCase.run(test); line != "removed 1, 0.0 GB; left 0" {
				test.Errorf("idle, the sweep says %q", line)
			}
			goWorkGone(test, filepath.Join(workCase.temporary, "go-build12"))
		})
	}
}

// The idle rule reads a folder's top two levels: a file touched in the second keeps the folder, and one touched in the
// third doesn't.
func TestAGoWorkFolderIsIdleByItsTopTwoLevels(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	second := workCase.make(test, "go-build2")
	third := filepath.Join(workCase.temporary, "go-build3", "b001", "exe", "steward")
	if makeError := os.MkdirAll(filepath.Dir(third), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(third, nil, 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	workCase.running = []goWorkProcess{goStartedAt(time.Now().Add(-time.Hour))}
	workCase.idle()
	// Two hours before the case's clock, so well inside goWorkIdle.
	touched := time.Now().Add(goWorkIdle - time.Hour)
	for _, file := range []string{second, third} {
		if touchError := os.Chtimes(file, touched, touched); touchError != nil {
			test.Fatal(touchError)
		}
	}
	workCase.run(test)
	goWorkStands(test, second)
	goWorkGone(test, filepath.Join(workCase.temporary, "go-build3"))
}

// Every running go must have started more than the slack after a folder's birth for its maker to be gone, whatever
// other programs run, and a folder with no birth time may be any go's.
func TestAGoWorkFoldersMakerIsAnyGoStartedBeforeItOrWithinTheSlack(test *testing.T) {
	test.Parallel()
	born := time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC)
	shell := goWorkProcess{accountProcess: accountProcess{id: 7, name: "zsh", started: born.Add(-time.Hour)}}
	for _, row := range []struct {
		name    string
		born    time.Time
		running []goWorkProcess
		may     bool
	}{
		{name: "no go", born: born, running: []goWorkProcess{shell}},
		{name: "a later go", born: born, running: []goWorkProcess{shell, goStartedAt(born.Add(3 * time.Second))}},
		{name: "a go within the slack", born: born, running: []goWorkProcess{goStartedAt(born.Add(goWorkMakerSlack))},
			may: true},
		{name: "an earlier go", born: born, running: []goWorkProcess{goStartedAt(born.Add(-time.Minute))}, may: true},
		{name: "an earlier go after a later one", born: born, running: []goWorkProcess{
			goStartedAt(born.Add(time.Hour)), goStartedAt(born.Add(-time.Hour))}, may: true},
		{name: "a go with no start read", born: born, running: []goWorkProcess{goStartedAt(time.Time{})}, may: true},
		{name: "no birth time", running: []goWorkProcess{shell}, may: true},
	} {
		if maker := goWorkMaker(row.born, row.running); (maker != "") != row.may {
			test.Errorf("%s: the maker reads as %q, want one: %t", row.name, maker, row.may)
		}
	}
}

// A folder a process runs from or stands in stays, idle or not, and so does every folder while a process's place can't
// be read, since it may be in any of them.
func TestAGoWorkFolderAProcessIsInStays(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		process func(folder string) goWorkProcess
		reason  string
	}{
		{name: "running from it", reason: goWorkInUse, process: func(folder string) goWorkProcess {
			return goWorkProcess{executable: filepath.Join(folder, "b001", "edit.test"), workingFolder: "/a/checkout"}
		}},
		{name: "standing in it", reason: goWorkInUse, process: func(folder string) goWorkProcess {
			return goWorkProcess{executable: "/bin/zsh", workingFolder: folder}
		}},
		{name: "by another name of the temporary folder", reason: goWorkInUse, process: func(string) goWorkProcess {
			return goWorkProcess{executable: "/another/name/go-build12/b001/edit.test", workingFolder: "/a/checkout"}
		}},
		{name: "a place unread", reason: goWorkPlaceUnread, process: func(string) goWorkProcess {
			return goWorkProcess{executable: "/usr/bin/top", placeUnread: "operation not permitted"}
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			workCase := newGoWorkCase(test)
			binary := workCase.make(test, "go-build12")
			workCase.idle()
			workCase.running = []goWorkProcess{row.process(filepath.Join(workCase.temporary, "go-build12"))}
			if line := workCase.run(test); !strings.HasPrefix(line, "removed 0, 0.0 GB; left 1: 1 "+row.reason) {
				test.Errorf("the sweep says %q", line)
			}
			goWorkStands(test, binary)
			// The same folder goes once that process has ended, so the process is what kept it.
			workCase.running = nil
			workCase.run(test)
			goWorkGone(test, filepath.Join(workCase.temporary, "go-build12"))
		})
	}
}

// Only this account's real folders named go-build and digits, directly in the temporary folder and on its volume, are
// swept: a link, a file, a folder of any other name and one nested deeper all stay, however idle.
func TestTheGoWorkSweepTakesOnlyGoWorkFolders(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	workCase.idle()
	kept := []string{}
	for _, name := range []string{"go-build", "go-build12x", "ago-build12", "go-builder1", "go-build-1", "go-build 1",
		"nested/go-build3", "elsewhere"} {
		kept = append(kept, workCase.make(test, name))
	}
	link := filepath.Join(workCase.temporary, "go-build1")
	if linkError := os.Symlink(filepath.Join(workCase.temporary, "elsewhere"), link); linkError != nil {
		test.Fatal(linkError)
	}
	file := filepath.Join(workCase.temporary, "go-build2")
	if writeError := os.WriteFile(file, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if line := workCase.run(test); line != "removed 0, 0.0 GB; left 2: 2 "+goWorkNotOurs+" (first go-build1)" {
		test.Errorf("the sweep says %q", line)
	}
	for _, place := range append(kept, link, file) {
		goWorkStands(test, place)
	}
}

// Another account's folder stays, and so does one on another volume than the temporary folder's, or one holding
// another volume, each idle and goes when only that is changed.
func TestAGoWorkFolderOfAnotherAccountOrVolumeStays(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	workCase.idle()
	binary := workCase.make(test, "go-build12")
	workCase.sweep.account++
	if line := workCase.run(test); !strings.Contains(line, "left 1: 1 "+goWorkNotOurs) {
		test.Errorf("over another account's folder the sweep says %q", line)
	}
	goWorkStands(test, binary)
	workCase.sweep.account--

	root, openError := os.OpenRoot(workCase.temporary)
	if openError != nil {
		test.Fatal(openError)
	}
	// Ignored: the root is only read and removed through, so its close loses nothing.
	defer root.Close()
	look, lookError := lookAtGoWork(root, "go-build12")
	if lookError != nil {
		test.Fatal(lookError)
	}
	if sweepError := workCase.sweep.sweepFolder(root, look.device+1, "go-build12"); sweepError != nil {
		test.Error(sweepError)
	}
	goWorkStands(test, binary)
	if _, measureError := measureGoWork(root, look.device+1); measureError == nil {
		test.Error("a folder holding another volume was measured whole, so it would have been removed")
	}
	workCase.run(test)
	goWorkGone(test, filepath.Join(workCase.temporary, "go-build12"))
}

// When the running processes can't be read nothing is swept, and the line says why.
func TestUnreadableProcessesSweepNoGoWork(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	workCase.idle()
	binaries := []string{workCase.make(test, "go-build1"), workCase.make(test, "go-build2")}
	workCase.sweep.processes = func() ([]goWorkProcess, error) { return nil, errors.New("the table is shut") }
	if line := workCase.run(test); line !=
		"removed 0, 0.0 GB; left 0; stopped: the running processes couldn't be read: the table is shut" {
		test.Errorf("the sweep says %q", line)
	}
	for _, binary := range binaries {
		goWorkStands(test, binary)
	}
}

// The processes are read after a folder is looked at, for each folder again, so a go that starts during the sweep is
// in the read that judges the folder it made.
func TestTheGoWorkSweepReadsTheProcessesForEachFolder(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	workCase.idle()
	first, second := workCase.make(test, "go-build1"), workCase.make(test, "go-build2")
	reads := 0
	workCase.sweep.processes = func() ([]goWorkProcess, error) {
		reads++
		if reads == 1 {
			return nil, nil
		}
		return []goWorkProcess{{executable: second, workingFolder: "/a/checkout"}}, nil
	}
	workCase.run(test)
	goWorkGone(test, first)
	goWorkStands(test, second)
}

// A folder swapped between the look and the removal stays, whether another folder or a link stands in its place, and
// what a link names stays too. The reader of the processes makes the swap, since it runs between the two.
func TestAGoWorkFolderSwappedBeforeItsRemovalStays(test *testing.T) {
	test.Parallel()
	for _, linked := range []bool{false, true} {
		test.Run(map[bool]string{false: "for a folder", true: "for a link"}[linked], func(test *testing.T) {
			test.Parallel()
			workCase := newGoWorkCase(test)
			workCase.idle()
			workCase.make(test, "go-build12")
			other := workCase.make(test, "elsewhere")
			folder := filepath.Join(workCase.temporary, "go-build12")
			workCase.sweep.processes = func() ([]goWorkProcess, error) {
				if renameError := os.Rename(folder, filepath.Join(workCase.temporary, "moved")); renameError != nil {
					test.Error(renameError)
				}
				if linked {
					return nil, os.Symlink("elsewhere", folder)
				}
				return nil, os.Rename(filepath.Join(workCase.temporary, "elsewhere"), folder)
			}
			if line := workCase.run(test); line != "removed 0, 0.0 GB; left 1: 1 "+goWorkSwapped+
				" (first go-build12)" {
				test.Errorf("the sweep says %q", line)
			}
			goWorkStands(test, folder)
			goWorkStands(test, filepath.Join(workCase.temporary, "moved", "b001", "edit.test"))
			if linked {
				goWorkStands(test, other)
			} else {
				goWorkStands(test, filepath.Join(folder, "b001", "edit.test"))
			}
		})
	}
}

// A dead folder's links are removed as links: what one names, outside the folder, stays.
func TestADeadGoWorkFoldersLinksCarryNoRemovalOut(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	workCase.idle()
	workCase.make(test, "go-build12")
	outside := filepath.Join(test.TempDir(), "kept")
	if writeError := os.WriteFile(outside, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for _, link := range []string{"link", "b001/link"} {
		if linkError := os.Symlink(filepath.Dir(outside),
			filepath.Join(workCase.temporary, "go-build12", filepath.FromSlash(link))); linkError != nil {
			test.Fatal(linkError)
		}
	}
	workCase.run(test)
	goWorkGone(test, filepath.Join(workCase.temporary, "go-build12"))
	goWorkStands(test, outside)
}

// A folder that can't be removed whole is said and left, and the sweep goes on to the next. Run as root, which removes
// from a directory whatever its mode, it has nothing to show, and skips.
func TestAGoWorkFolderThatCannotBeRemovedWholeIsSaid(test *testing.T) {
	test.Parallel()
	if os.Geteuid() == 0 {
		test.Skip("root removes from a directory whatever its mode")
	}
	workCase := newGoWorkCase(test)
	workCase.idle()
	binary := workCase.make(test, "go-build1")
	workCase.make(test, "go-build2")
	if modeError := os.Chmod(filepath.Dir(binary), 0o555); modeError != nil {
		test.Fatal(modeError)
	}
	test.Cleanup(func() {
		// Ignored: it only lets the test's own temporary folder be removed, which fails the test if it can't be.
		_ = os.Chmod(filepath.Dir(binary), 0o755)
	})
	if line := workCase.run(test); !strings.HasPrefix(line, "removed 1, 0.0 GB; left 1: 1 "+goWorkUnremoved+
		" (first go-build1: ") {
		test.Errorf("the sweep says %q", line)
	}
	goWorkStands(test, binary)
	goWorkGone(test, filepath.Join(workCase.temporary, "go-build2"))
}

// The sweep does nothing, and says nothing, while another holds its lock, and only says why inside a quiet window or a
// Loom job.
func TestTheGoWorkSweepHoldsOff(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	workCase.idle()
	binary := workCase.make(test, "go-build12")

	lock, openError := os.OpenFile(filepath.Join(workCase.pool, goWorkSweepLock), os.O_CREATE|os.O_RDWR, 0o644)
	if openError != nil {
		test.Fatal(openError)
	}
	// Ignored: the lock file is never written, and its lock is let go below.
	defer lock.Close()
	if taken, lockError := tryLockFile(lock); lockError != nil || !taken {
		test.Fatalf("taking the sweep's lock: %t, %v", taken, lockError)
	}
	if line := workCase.run(test); line != "" {
		test.Errorf("with its lock held elsewhere the sweep says %q", line)
	}
	goWorkStands(test, binary)
	unlockFile(lock)

	window := time.Now().Add(workCase.ahead+time.Hour).Format(time.RFC3339) + "\nopened for cold runs\n"
	if writeError := os.WriteFile(quietPath(workCase.pool), []byte(window), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if line := workCase.run(test); !strings.HasPrefix(line, "not swept: a quiet window holds until") ||
		!strings.Contains(line, "opened for cold runs") {
		test.Errorf("inside a quiet window the sweep says %q", line)
	}
	goWorkStands(test, binary)
	if removeError := os.Remove(quietPath(workCase.pool)); removeError != nil {
		test.Fatal(removeError)
	}

	workCase.sweep.insideJob = true
	if line := workCase.run(test); line != "not swept: this is a Loom job, whose runner owns its folders" {
		test.Errorf("inside a Loom job the sweep says %q", line)
	}
	goWorkStands(test, binary)

	workCase.sweep.insideJob = false
	workCase.run(test)
	goWorkGone(test, filepath.Join(workCase.temporary, "go-build12"))
}

// Any variable Loom's runner sets in a job says the process is inside one, and none of them set says it isn't.
// Not parallel: it sets the process's own environment.
func TestALoomJobIsKnownByItsRunnersVariables(test *testing.T) {
	variables := []string{integrateJobCommitVariable, integrateJobBoxVariable, integrateJobHistoryVariable,
		jobStartedVariable}
	for _, variable := range variables {
		test.Setenv(variable, "")
	}
	if insideLoomJob() {
		test.Error("with none of the runner's variables set the process reads as inside a Loom job")
	}
	for _, variable := range variables {
		test.Setenv(variable, "set")
		if !insideLoomJob() {
			test.Errorf("with %s set the process doesn't read as inside a Loom job", variable)
		}
		test.Setenv(variable, "")
	}
}

// steward status says the sweep's last line, how many folders went, their size and how many were left and why, and
// before any sweep that there was none.
func TestTheStatusSaysTheLastGoWorkSweep(test *testing.T) {
	test.Parallel()
	workCase := newGoWorkCase(test)
	never := "dead go-build folders: swept every 10m0s at most; never swept"
	if status := goWorkStatus(workCase.pool); status != never {
		test.Errorf("before any sweep the status says %q", status)
	}
	workCase.run(test)
	workCase.idle()
	// Three halves of a gigabyte by its size, though the file holds no data on the disk.
	if truncateError := os.Truncate(workCase.make(test, "go-build1"), 3<<29); truncateError != nil {
		test.Fatal(truncateError)
	}
	running := workCase.make(test, "go-build2")
	workCase.running = []goWorkProcess{{accountProcess: accountProcess{id: 12, name: "edit.test"}, executable: running,
		workingFolder: "/a/checkout"}}
	workCase.run(test)
	status := goWorkStatus(workCase.pool)
	if !strings.HasPrefix(status, "dead go-build folders: swept every 10m0s at most; last sweep 20") ||
		!strings.HasSuffix(status, " removed 1, 1.5 GB; left 1: 1 "+goWorkInUse+
			" (first go-build2, process 12 (edit.test))") || strings.Contains(status, "\n") {
		test.Errorf("the status says %q", status)
	}
}

// The real reader places this process, its executable and its working folder, and the read of every process lists it
// with that place and its start, as process_reading reads it, to within the second Linux's boot time is cut to. A
// process can always read its own place, so the first half holds on a machine that hides the others, where the whole
// read is refused and the sweep removes nothing.
func TestTheGoWorkSweepReadsThisProcess(test *testing.T) {
	test.Parallel()
	executable, executableError := os.Executable()
	// The kernel's own answer, links resolved: filepath.EvalSymlinks would look at every folder above this package, the
	// repository's root among them, and Go would then rerun these tests for any file added there.
	workingFolder, workingFolderError := unix.Getwd()
	described, describeError := process_reading.Describe(os.Getpid())
	if readError := errors.Join(executableError, workingFolderError, describeError); readError != nil {
		test.Fatal(readError)
	}
	executable, executableError = filepath.EvalSymlinks(executable)
	if executableError != nil {
		test.Fatal(executableError)
	}
	placedHere := func(own goWorkProcess) {
		test.Helper()
		if own.executable != executable || own.workingFolder != workingFolder || own.placeUnread != "" {
			test.Errorf("this process reads as running from %q in %q (%s), want %q in %q", own.executable,
				own.workingFolder, own.placeUnread, executable, workingFolder)
		}
	}
	alone, running := placeProcess(accountProcess{id: os.Getpid()})
	if !running {
		test.Fatal("this process reads as ended")
	}
	placedHere(alone)

	processes, readError := readGoWorkProcesses()
	if processesHidden(readError) {
		test.Skipf("this machine hides processes, so the sweep removes nothing here: %v", readError)
	}
	if readError != nil {
		test.Fatal(readError)
	}
	index := slices.IndexFunc(processes, func(process goWorkProcess) bool { return process.id == os.Getpid() })
	if index < 0 {
		test.Fatalf("this process isn't among the %d read", len(processes))
	}
	placedHere(processes[index])
	if apart := processes[index].started.Sub(described.Started).Abs(); apart > 2*time.Second {
		test.Errorf("this process reads as started at %s, %s from %s", processes[index].started, apart,
			described.Started)
	}
}

// This package's stewards sweep no temporary folder of the machine's: TestMain names an empty folder of the process's
// own in goWorkFolderVariable, which every child it starts inherits.
func TestThisPackagesStewardsSweepNoRealTemporaryFolder(test *testing.T) {
	test.Parallel()
	folders, foldersError := goWorkTemporaryFolders()
	if foldersError != nil || len(folders) != 1 {
		test.Fatalf("this process's sweep looks in %q (%v), want one folder of its own", folders, foldersError)
	}
	for _, machines := range []string{os.TempDir(), "/tmp"} {
		if resolved, resolveError := filepath.EvalSymlinks(machines); resolveError != nil || folders[0] == resolved {
			test.Errorf("this process's sweep looks in %s, the machine's %s (%v)", folders[0], machines, resolveError)
		}
	}
	if entries, listError := os.ReadDir(folders[0]); listError != nil || len(entries) > 0 {
		test.Errorf("this process's sweep looks in %s, which holds %d entries (%v)", folders[0], len(entries),
			listError)
	}
	if !slices.Contains(outsideThePool(os.Environ()), goWorkFolderVariable+"="+os.Getenv(goWorkFolderVariable)) {
		test.Errorf("a steward a test starts isn't handed %s", goWorkFolderVariable)
	}
}

// The sweep looks in the temporary folder and /tmp, links resolved, and once when they are one. It only names the
// folders, and sweeps nothing.
// Not parallel: it sets the process's own environment.
func TestTheGoWorkSweepLooksInEachTemporaryFolderOnce(test *testing.T) {
	temporary, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	shared, resolveError := filepath.EvalSymlinks("/tmp")
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	link := filepath.Join(temporary, "link")
	if linkError := os.Symlink(shared, link); linkError != nil {
		test.Fatal(linkError)
	}
	test.Setenv(goWorkFolderVariable, "")
	for _, row := range []struct {
		temporary string
		want      []string
	}{{temporary, []string{temporary, shared}}, {"/tmp", []string{shared}}, {link, []string{shared}}} {
		test.Setenv("TMPDIR", row.temporary)
		if folders, foldersError := goWorkTemporaryFolders(); foldersError != nil ||
			!slices.Equal(folders, row.want) {
			test.Errorf("with TMPDIR=%s the sweep looks in %q (%v), want %q", row.temporary, folders, foldersError,
				row.want)
		}
	}
}

// The background trim sweeps before it looks at the cache, and steward status says the sweep. The cap can't be read,
// so the trim ends at its first step, and only a sweep ahead of it leaves a line. The temporary folder it is handed
// holds a file under a work folder's name, which stays whatever runs on the machine.
func TestTheBackgroundTrimSweepsGoWorkFirst(test *testing.T) {
	test.Parallel()
	trimCase := newQuietTrimCase(test)
	temporary := test.TempDir()
	if writeError := os.WriteFile(filepath.Join(temporary, "go-build7"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	// A run inside a Loom job hands this test the job's variables, and this steward isn't in that job.
	trimCase.environment = append(slices.DeleteFunc(trimCase.environment, func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_JOB_")
	}), goWorkFolderVariable+"="+temporary)
	trim := exec.Command(trimCase.wrapper, trimCacheVerb)
	trim.Env = append(slices.Clip(trimCase.environment), cacheCapVariable+"=none")
	output, trimError := trim.CombinedOutput()
	if exited := (*exec.ExitError)(nil); !errors.As(trimError, &exited) || exited.ExitCode() != 2 {
		test.Fatalf("the trim with a cap that can't be read ended %v, want exit 2:\n%s", trimError, output)
	}
	want := "removed 0, 0.0 GB; left 1: 1 " + goWorkNotOurs + " (first go-build7)"
	if status := trimCase.run(test, "status"); !strings.Contains(status, "dead go-build folders: swept every") ||
		!strings.Contains(status, want) {
		test.Errorf("steward status doesn't say %q:\n%s", want, status)
	}
	goWorkStands(test, filepath.Join(temporary, "go-build7"))
}
