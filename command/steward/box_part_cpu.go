package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Each test part's own CPU (#ca09g8n): the parts of the Tests step run beside each other or one after another, and
// whether running more of them at once could pay is read from how many of the box's cores they kept busy as they ran
// (#nen0by5): their user and system seconds summed, over the time they took together. The slowest part's wall is no
// measure of that, only of how short the step could ever be: parts that kept 7 of 16 cores busy, one after another,
// summed to over three times what the box could do in the slowest one's time.

// partCpu is one test part's own CPU as the stage said it (boxCpuMarker): its name as its step names it, its wall in
// whole seconds, and the user and system seconds of every process it waited for.
type partCpu struct {
	name         string
	wall         int
	user, system float64
}

// ownGoLanePart is the account's own lane as it names itself (goTestVerbLaneEnd), which runs beside every other part.
const ownGoLanePart = "own-go"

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
// <name> wall <seconds>s, user <seconds>s, sys <seconds>s`, then the parts' CPU summed, the time they took together
// (partsTogether), and how many of the cores that kept busy on average. A run that said no part's CPU, as the
// library's road and a stage stopped before any part ended say none, has no lines.
func partsCpuLines(output []byte, cores int) []string {
	parts := readPartsCpu(output)
	if len(parts) == 0 {
		return nil
	}
	lines := []string{}
	summed := 0.0
	for _, part := range parts {
		lines = append(lines, fmt.Sprintf("part %s wall %ds, user %.1fs, sys %.1fs", part.name, part.wall, part.user,
			part.system))
		summed += part.user + part.system
	}
	together, how := partsTogether(output, parts)
	busy := "too short to say how many of its cores were busy"
	if together > 0 {
		busy = fmt.Sprintf("%.1f of %d cores busy on average", summed/together, cores)
	}
	return append(lines, fmt.Sprintf("parts cpu %.1fs summed over %d parts, which took %.0fs %s: %s", summed,
		len(parts), together, how, busy))
}

// partsTogether is the seconds parts took together as output's stage ran them, and how that was: the stage's own wall
// when it ran them at once (boxStep's beside), and one after another their walls summed. The account's own lane
// (ownGoLanePart) runs beside those, so it adds nothing unless it outlasted them.
func partsTogether(output []byte, parts []partCpu) (float64, string) {
	for _, step := range readBoxSteps(output) {
		if step.name == "beside" {
			return step.seconds, "beside each other"
		}
	}
	summed, lane := 0, 0
	for _, part := range parts {
		if part.name == ownGoLanePart {
			lane = part.wall
			continue
		}
		summed += part.wall
	}
	return float64(max(summed, lane)), "one after another"
}
