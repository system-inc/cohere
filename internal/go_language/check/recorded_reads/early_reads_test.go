package recorded_reads

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// earlySource is a file the overlay adds to internal/testlog: a logger that stands before go's test log opens, while
// the child's packages set their variables and run their init functions, and keeps all it is told, which is written
// ahead of what the log is told next. It isn't written as the log is set, since testing sets it holding the lock each
// line is written under.
const earlySource = `package testlog

import (
	"sync"
	"sync/atomic"
)

type keeping struct{}

func (keeping) Getenv(key string) { keep(func(log Interface) { log.Getenv(key) }) }
func (keeping) Stat(file string)  { keep(func(log Interface) { log.Stat(file) }) }
func (keeping) Open(file string)  { keep(func(log Interface) { log.Open(file) }) }
func (keeping) Chdir(dir string)  { keep(func(log Interface) { log.Chdir(dir) }) }

var early struct {
	lock   sync.Mutex
	isKept atomic.Bool
	told   []func(Interface)
}

func keep(tell func(Interface)) {
	early.lock.Lock()
	defer early.lock.Unlock()
	early.told = append(early.told, tell)
	early.isKept.Store(true)
}

func writeEarly(log Interface) {
	if !early.isKept.Load() {
		return
	}
	early.lock.Lock()
	defer early.lock.Unlock()
	for _, tell := range early.told {
		tell(log)
	}
	early.told = nil
	early.isKept.Store(false)
}
`

// earlyPlacing is the end of internal/testlog's Logger, which os asks for wherever it tells of a read, and earlyPlanted
// what the overlay makes of it (earlySource): there is a logger from the start, so no way of reading through os is told
// to nobody.
const (
	earlyPlacing = "\tif impl == nil {\n\t\treturn nil\n\t}\n\treturn *impl\n"
	earlyPlanted = "\tif impl == nil {\n\t\treturn keeping{}\n\t}\n\twriteEarly(*impl)\n\treturn *impl\n"
)

// plantEarly writes, by write, internal/testlog under root changed to log what a process reads before its log opens. It
// fails when log.go no longer holds earlyPlacing once.
func plantEarly(root string, write func(path string, name string, content []byte) error) error {
	directory := filepath.Join(root, "src", "internal", "testlog")
	content, readError := os.ReadFile(filepath.Join(directory, "log.go"))
	if readError != nil {
		return readError
	}
	if count := strings.Count(string(content), earlyPlacing); count != 1 {
		return fmt.Errorf("internal/testlog holds %q %d times, where the overlay changes the one", earlyPlacing, count)
	}
	changed := strings.Replace(string(content), earlyPlacing, earlyPlanted, 1)
	if writeError := write(filepath.Join(directory, "log.go"), "testlog.go", []byte(changed)); writeError != nil {
		return writeError
	}
	return write(filepath.Join(directory, "recorded_reads_early.go"), "early.go", []byte(earlySource))
}

// earlyRead is a file of this package each process of its tests looks for before its log opens, as nothing else names
// it, and earlyReadError why it wasn't found. The child's log is held to name it (openChildReads), so a log that missed
// what is read so early is refused.
const earlyRead = "./doc.go"

var _, earlyReadError = os.Lstat(earlyRead)
