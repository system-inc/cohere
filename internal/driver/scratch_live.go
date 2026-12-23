package driver

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"
)

// scratchLive prints the heap still in use at a moment of the run, for a measurement only (#a29cv84).
func scratchLive(moment string) {
	if os.Getenv("SCRATCH_LIVE") == "" {
		return
	}
	runtime.GC()
	var statistics runtime.MemStats
	runtime.ReadMemStats(&statistics)
	if name := os.Getenv("SCRATCH_PROFILE"); name != "" && strings.HasPrefix(moment, "after letting go") {
		file, _ := os.Create(name)
		_ = pprof.Lookup("heap").WriteTo(file, 0)
		_ = file.Close()
	}
	fmt.Fprintf(os.Stderr, "CLOCK live %.2f GiB, collections %d, %s\n", float64(statistics.HeapAlloc)/(1<<30),
		statistics.NumGC, moment)
}
