package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// What memory each timed round had, so a Mac short of it is never read as a slower cohere (#0v38gvz).
//
// A run holds its heap under half of the memory free as it starts. Near that limit Go's collector works much harder:
// the same binary over the same tree took 7 to 12% more instructions once less was free than about twice what it holds
// (#bw5rz39). A run that keeps more than half of the limit is then handed to Go's own collector under a higher one
// (#hescjc6), which is more work too. Instructions are what a landing is judged by, so a row timed there says nothing
// of the change. Every round's limit, what was free, what the limit was raised to and its peak are kept, and a row with
// a round that reached its limit or had it raised, on either side, is compared with nothing and says why.
//
// So a change that makes cohere hold much more memory could hide there, and the log says every row whose peak grew
// (performanceMemoryGrown).

// performanceMemory is one round's memory in bytes: by its types record, the limit cohere started under and the memory
// it read as free then; by its lint record, what the limit had been raised to; and the peak footprint /usr/bin/time
// said. A run of the TypeScript project says the first three in its summary. A number not said is 0, and RaisedToBytes
// is 0 for a limit never raised.
type performanceMemory struct {
	LimitBytes     int64 `json:"limitBytes"`
	AvailableBytes int64 `json:"availableBytes"`
	RaisedToBytes  int64 `json:"raisedToBytes,omitempty"`
	PeakBytes      int64 `json:"peakBytes"`
}

// performanceShortPercent is how much of the limit it started under a round's peak reaches, in percent, when it was
// short of memory. In 64 cold runs on one Mac with the free memory turned down in steps, 24 of them once a limit could
// be raised (#hescjc6), every run that took more instructions peaked at 97% of its limit or more, and no other passed
// 93%.
const performanceShortPercent = 95

// performanceGrownPercent is how much a row's peak grows over main's last, in percent, before the log says so.
const performanceGrownPercent = 10

// performanceMemoryOf reads a memory line after its kind, said on box, `<mode> <tree> <round> <limit> <available>
// <raised> <peak>`, each number `-` when the run didn't say it, and returns the run it is of (performanceRunKey) and
// its memory, or why it doesn't read.
func performanceMemoryOf(box string, rest string) (string, performanceMemory, string) {
	fields := strings.Fields(rest)
	numbers := []int64{}
	for _, field := range fields[min(3, len(fields)):] {
		if field == "-" {
			numbers = append(numbers, 0)
			continue
		}
		number, parseError := strconv.ParseInt(field, 10, 64)
		if parseError != nil || number < 0 {
			break
		}
		numbers = append(numbers, number)
	}
	if len(fields) != 7 || len(numbers) != 4 {
		return "", performanceMemory{}, fmt.Sprintf("%s's memory line %q doesn't read as a row, a round, a limit, "+
			"what was free, a raised limit and a peak", box, rest)
	}
	return performanceRunKey(fields[0], fields[1], fields[2]),
		performanceMemory{LimitBytes: numbers[0], AvailableBytes: numbers[1], RaisedToBytes: numbers[2],
			PeakBytes: numbers[3]}, ""
}

// performanceRowTightest is the round of row that had its limit raised, or else whose peak came nearest its limit, and
// whether every round said both, so a row with a round that didn't is never read as one with room.
func performanceRowTightest(row performanceRow) (performanceMemory, bool) {
	tightest := performanceMemory{}
	for index, round := range row.Memory {
		if round.LimitBytes <= 0 || round.PeakBytes <= 0 {
			return performanceMemory{}, false
		}
		isRaised, wasRaised := round.RaisedToBytes > 0, tightest.RaisedToBytes > 0
		if index == 0 || isRaised && !wasRaised ||
			isRaised == wasRaised && performanceLimitUsed(round) > performanceLimitUsed(tightest) {
			tightest = round
		}
	}
	return tightest, len(row.Memory) > 0
}

// performanceLimitUsed is how much of its limit, which is over 0, a round's peak reached, in percent.
func performanceLimitUsed(round performanceMemory) float64 {
	return 100 * float64(round.PeakBytes) / float64(round.LimitBytes)
}

// performanceRowShort is why row's counts, of side's record, can't be judged for the memory it had, empty when no round
// of it reached performanceShortPercent of its limit or had it raised, or when its rounds don't say.
func performanceRowShort(row performanceRow, side performanceSide) performanceUncompared {
	tightest, known := performanceRowTightest(row)
	if !known || tightest.RaisedToBytes == 0 && performanceLimitUsed(tightest) < performanceShortPercent {
		return performanceUncompared{}
	}
	used, more := int(math.Round(performanceLimitUsed(tightest))), "where Go's collector takes many more instructions"
	if tightest.RaisedToBytes > 0 {
		more = "and went on in Go's own collector under " + gigabytes(tightest.RaisedToBytes) + ", which is more work"
	}
	return performanceUncompared{Reason: performanceShortOfMemory, Side: side, FreeBytes: tightest.AvailableBytes,
		LimitBytes: tightest.LimitBytes, RaisedToBytes: tightest.RaisedToBytes, PeakPercent: used,
		Said: fmt.Sprintf("ran on a Mac short of memory%s: %s were free, so cohere held itself under %s, and it "+
			"reached %d%% of that, %s", performanceSideNamed(side), gigabytes(tightest.AvailableBytes),
			gigabytes(tightest.LimitBytes), used, more)}
}

// performanceMemorySaid is what the log says of a measured record on every landing: how near its limit each row's
// tightest round came, and what was free then, short or not, so a Mac filling up shows before it moves a number.
func performanceMemorySaid(record performanceFile) string {
	said := make([]string, 0, len(performanceRows))
	for _, row := range performanceRows {
		if !performanceRowTimed(row.row(record.Checks)) {
			continue
		}
		used := "unknown"
		if tightest, known := performanceRowTightest(row.row(record.Checks)); known {
			used = fmt.Sprintf("%.0f%% with %s free", performanceLimitUsed(tightest),
				gigabytes(tightest.AvailableBytes))
			if tightest.RaisedToBytes > 0 {
				used += ", raised to " + gigabytes(tightest.RaisedToBytes)
			}
		}
		said = append(said, row.mode+" "+performanceTreeNamed(row.tree, referenceTagOf(record))+" "+used)
	}
	return "the most of its memory limit each row reached: " + strings.Join(said, ", ")
}

// performanceMemoryGrown is what the log says of each row of record whose peak, the highest of its rounds, is more than
// performanceGrownPercent over main's last at the same tree on the same Mac, short of memory or not, and empty when
// none is: a row short of memory is compared with nothing, so a change that makes cohere hold much more, enough to run
// short by itself, would otherwise go by unsaid.
func performanceMemoryGrown(record performanceFile, baseline performanceBaseline) string {
	last := baseline.record
	if !baseline.found || baseline.unread != "" || record.Checks == nil || last.Checks == nil ||
		machineNamed(record.Machine) != machineNamed(last.Machine) {
		return ""
	}
	said := []string{}
	for _, row := range performanceRows {
		if performanceOtherTree(row.tree, record, last) != "" {
			continue
		}
		peak, before := performanceRowPeak(row.row(record.Checks)), performanceRowPeak(row.row(last.Checks))
		if before <= 0 || float64(peak) <= float64(before)*(1+performanceGrownPercent/100.0) {
			continue
		}
		said = append(said, fmt.Sprintf("%s %s holds %s where main's last held %s, %.1f%% more", row.mode,
			performanceTreeNamed(row.tree, referenceTagOf(record)), gigabytes(peak), gigabytes(before),
			percentChanged(peak, before)))
	}
	return strings.Join(said, "; ")
}

// performanceRowPeak is the most memory a round of row held, 0 when none says.
func performanceRowPeak(row performanceRow) int64 {
	peak := int64(0)
	for _, round := range row.Memory {
		peak = max(peak, round.PeakBytes)
	}
	return peak
}
