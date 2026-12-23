package main

import (
	"strings"
	"testing"
	"time"
)

// A process is left out only when it ended by the kernel's word and the process table's both. One whose place stays
// unread, and one the kernel says ended while the table still shows it, each stop the read with an error naming it, and
// one told on a second asking is placed: its worktree stands either way.
func TestAProcessIsLeftOutOnlyOnceItEnded(test *testing.T) {
	test.Parallel()
	process := accountProcess{id: 41, name: "worker"}
	for name, one := range map[string]struct {
		place func(asked int) (goWorkProcess, bool)
		gone  bool
		wait  time.Duration
		want  int
		said  string
	}{
		"placed": {place: func(int) (goWorkProcess, bool) {
			return goWorkProcess{workingFolder: "/work"}, true
		}, want: 1},
		"ended": {place: func(int) (goWorkProcess, bool) { return goWorkProcess{}, false }, gone: true},
		"unread": {place: func(int) (goWorkProcess, bool) {
			return goWorkProcess{workingFolder: "/work", placeUnread: "reading its executable: refused"}, true
		}, said: "where process 41 (worker) works can't be read: reading its executable: refused"},
		"ended by the kernel alone": {place: func(int) (goWorkProcess, bool) {
			return goWorkProcess{}, false
		}, said: "the process table that it runs"},
		"told on the second asking": {place: func(asked int) (goWorkProcess, bool) {
			if asked == 1 {
				return goWorkProcess{placeUnread: "refused"}, true
			}
			return goWorkProcess{workingFolder: "/work"}, true
		}, wait: time.Minute, want: 1},
	} {
		asked := 0
		folders, readError := workingFolderReader{
			place: func(accountProcess) (goWorkProcess, bool) {
				asked++
				return one.place(asked)
			},
			gone: func(accountProcess) bool { return one.gone },
			wait: one.wait,
		}.of([]accountProcess{process})
		if len(folders) != one.want || (one.want == 1 && folders[0].folder != "/work") {
			test.Errorf("%s: it reads %v, want %d placed", name, folders, one.want)
		}
		said := ""
		if readError != nil {
			said = readError.Error()
		}
		if (said == "") != (one.said == "") || !strings.Contains(said, one.said) {
			test.Errorf("%s: it answers %q, want %q", name, said, one.said)
		}
	}
}
