package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Each test part's own CPU (#ca09g8n): the parts of the Tests step run beside each other or one after another, and the
// rule assumed a part that reruns fills the box. Whether running them beside each other would pay is read from their
// CPU, not their wall: the parts' user and system seconds summed, held against the box's cores times the slowest part's
// wall. A ratio well under 1 is a box the parts left idle, which running them beside each other could fill.

// partCpu is one test part's own CPU as the stage said it (boxCpuMarker): its name as its step names it, its wall in
// whole seconds, and the user and system seconds of every process it waited for.
type partCpu struct {
	name         string
	wall         int
	user, system float64
}

// readPartsCpu is every part's CPU output, the tests' script's, said (boxCpuMarker), in order. A line whose fields
// don't read as a name, a whole count of seconds and two counts of seconds is passed over, since the CPU only says
// where the time went and no verdict comes from it.
func readPartsCpu(output []byte) []partCpu {
	parts := []partCpu{}
	for line := range strings.SplitSeq(string(output), "\n") {
		said, isCpu := strings.CutPrefix(line, boxCpuMarker)
		if !isCpu {
			continue
		}
		fields := strings.Fields(said)
		if len(fields) != 4 {
			continue
		}
		wall, wallError := strconv.Atoi(fields[1])
		user, userError := strconv.ParseFloat(fields[2], 64)
		system, systemError := strconv.ParseFloat(fields[3], 64)
		if wallError != nil || userError != nil || systemError != nil || wall < 0 || user < 0 || system < 0 {
			continue
		}
		parts = append(parts, partCpu{name: fields[0], wall: wall, user: user, system: system})
	}
	return parts
}

// partsCpuLines are the account's lines of output's parts' CPU (readPartsCpu) on a box of cores: one a part, `part
// <name> wall <seconds>s, user <seconds>s, sys <seconds>s`, then the parts' CPU summed against cores times the slowest
// part's wall, and their ratio. A run that said no part's CPU, as the library's road and a stage stopped before any
// part ended say none, has no lines.
func partsCpuLines(output []byte, cores int) []string {
	parts := readPartsCpu(output)
	if len(parts) == 0 {
		return nil
	}
	lines := []string{}
	summed, slowest := 0.0, 0
	for _, part := range parts {
		lines = append(lines, fmt.Sprintf("part %s wall %ds, user %.1fs, sys %.1fs", part.name, part.wall, part.user,
			part.system))
		summed += part.user + part.system
		slowest = max(slowest, part.wall)
	}
	held := cores * slowest
	ratio := "no ratio, since that is 0s"
	if held > 0 {
		ratio = fmt.Sprintf("a ratio of %.2f", summed/float64(held))
	}
	return append(lines, fmt.Sprintf("parts cpu %.1fs summed over %d parts, against %d cores times the slowest "+
		"part's wall %ds, %ds: %s", summed, len(parts), cores, slowest, held, ratio))
}
