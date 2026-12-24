package main

import "strings"

// How many of a landing's test parts run at a time (#nen0by5). One after another they kept 7 of Shackler's 16 cores
// busy for half an hour, and all at once they were slower than that and turned timing tests red (#df7s7ej). Two at a
// time, the longest first, took 17% off six of a landing's parts on a 14-core Mac and 5% on a 10-core one, each run
// twice, with no test red that passed one after another. Each part is slower in company, the longest by 1.7 times, and
// its shards and threads stay sized to the whole box.

// boxPartsAtOnce is how many test parts an integrate job runs at a time where its forecast doesn't ask them all at once
// (testsForecast). At 1 they run one after another, which is the whole way back.
const boxPartsAtOnce = 2

// boxPartsMemory is the memory, in whole GiB, that has to be available as the parts start for more than one to run at a
// time. The most a whole 14-core Mac held with two at once was 34.4 GiB, so this leaves room over it. A Mac with less
// runs them one after another and says so, whichever Mac it is, since swapping would cost more than a second part
// saves.
const boxPartsMemory = "40"

// boxPartsLongestFirst are the parts' names as their steps say them, the longest first, by their walls on Shackler in a
// landing that ran nearly everything (J-wn8qr88). A part not named here comes after them, in the script's own order. An
// order that has gone stale costs some of the gain and nothing else.
const boxPartsLongestFirst = "race-tagged:internal/driver:cohere_rules " +
	"sharded:github.com/system-inc/cohere/command/steward " +
	"race " +
	"tests " +
	"sharded:github.com/system-inc/cohere/internal/go_language " +
	"whole-tree " +
	"race-runs " +
	"race-sharded:github.com/system-inc/cohere/internal/driver " +
	"whole-tree-race " +
	"sharded:github.com/system-inc/cohere/internal/go_language/check " +
	"tagged:internal/driver:cohere_rules " +
	"sharded:github.com/system-inc/cohere/internal/driver"

// boxTurnsMarker opens the line a box's run prints when its test parts run a few at a time, how many and why after it,
// as boxSeriesMarker's says they run one after another.
const boxTurnsMarker = "steward-gate: turns "

// boxAvailableMemoryLine is the script's function that prints the memory available, in whole GiB, or nothing where it
// can't be read: free, file-backed and purgeable pages on a Mac, as cohere counts it for its own limit
// (internal/driver's darwinAvailableMemory), and MemAvailable on Linux. It is a line of its own so a test says it.
const boxAvailableMemoryLine = `availableMemory() { boxAvailableMemory; }`

// boxPartsTurnsChosen is the branch of the stage's choice where an integrate job's forecast doesn't ask every part at
// once: inTurns is set when more than one part is asked at a time and the memory is there for it.
const boxPartsTurnsChosen = `  boxAvailableMemory() {
    if [ -r /proc/meminfo ]; then
      awk '$1 == "MemAvailable:" { printf "%d", $2 / 1048576 }' /proc/meminfo
      return 0
    fi
    local page free backed purgeable
    page=$(sysctl -n hw.pagesize 2>/dev/null) && free=$(sysctl -n vm.page_free_count 2>/dev/null) &&
      backed=$(sysctl -n vm.page_pageable_external_count 2>/dev/null) &&
      purgeable=$(sysctl -n vm.page_purgeable_count 2>/dev/null) || return 0
    echo "$((page * (free + backed + purgeable) / 1073741824))"
  }
  ` + boxAvailableMemoryLine + `
  availableNow=""
  [ "${partsAtOnce:-1}" -le 1 ] || availableNow=$(availableMemory)
  case "$availableNow" in *[!0-9]*) availableNow="" ;; esac
  if [ "${partsAtOnce:-1}" -le 1 ]; then
    echo "` + boxSeriesMarker + `the test jobs run one after another, as the integrate job's forecast asks"
  elif [ -z "$availableNow" ]; then
    echo "` + boxSeriesMarker + `the test jobs run one after another, since the memory available can't be read"
  elif [ "$availableNow" -lt ` + boxPartsMemory + ` ]; then
    echo "` + boxSeriesMarker + `the test jobs run one after another, since $availableNow GiB of memory is available" \
      "and $partsAtOnce at a time ask ` + boxPartsMemory + `"
  else
    inTurns=$partsAtOnce
    echo "` + boxTurnsMarker + `$partsAtOnce test jobs run at a time, the longest first, with $availableNow GiB of" \
      "memory available"
  fi`

// boxPartsTurns gives the parts their turns once every one of them waits for its own (stoppedBefore): the longest first
// (boxPartsLongestFirst), a waiting part started whenever fewer than inTurns run. It returns once every part has ended,
// or at the first red: a package's fail as its part says it, or a part that ended failed, as a sharded package's does,
// whose shards print only once all have ended. The parts still running are then named stopped, as beside each other
// (stoppedJobs), and each still waiting gets its turn to write that it was stopped before it started. A part whose
// process is gone and that said no end is over, and printJob refuses on it.
const boxPartsTurns = `partsLongestFirst="` + boxPartsLongestFirst + `"
if [ -n "$inTurns" ]; then
  waiting=""; running=""; redPart=""
  for longest in $partsLongestFirst; do
    for partName in $partNames; do
      [ "${partName#*=}" != "$longest" ] || waiting="$waiting ${partName%%=*}"
    done
  done
  for partName in $partNames; do
    case "$waiting " in *" ${partName%%=*} "*) ;; *) waiting="$waiting ${partName%%=*}" ;; esac
  done
  while :; do
    # The processes first and the ends after, so a part that ends between the two is read as ended.
    alive=" $(jobs -rp | tr '\n' ' ') "; still=""
    for part in $running; do
      if [ -e "$beside/$part.end" ]; then
        partFailed=""; read -r partFailed _ < "$beside/$part.end" || true
        [ "$partFailed" = 0 ] || redPart="${redPart:-$part}"
        continue
      fi
      for besideJob in $besideJobs; do
        [ "${besideJob#*:}" = "$part" ] || continue
        case "$alive" in *" ${besideJob%%:*} "*) still="$still $part" ;; *) redPart="${redPart:-$part}" ;; esac
      done
    done
    running="$still"
    if [ -n "$redPart" ] || redSeen; then
      stoppedJobs="$stoppedJobs${running# } "
      for red in "$beside"/red-*; do
        [ -s "$red" ] && firstRed=$(sed -n 's/.*"Package":"\([^"]*\)".*/\1/p' "$red") && break
      done
      for partName in $partNames; do
        [ -n "$firstRed" ] || [ "${partName%%=*}" != "$redPart" ] || firstRed="${partName#*=}"
      done
      touch "$beside/stop"
      for part in $waiting; do
        touch "$beside/turn-$part"
        for besideJob in $besideJobs; do
          [ "${besideJob#*:}" != "$part" ] || wait "${besideJob%%:*}" || true
        done
      done
      break
    fi
    started=0
    for part in $running; do started=$((started + 1)); done
    rest=""
    for part in $waiting; do
      if [ "$started" -lt "$inTurns" ]; then
        touch "$beside/turn-$part"; running="$running $part"; started=$((started + 1))
      else
        rest="$rest $part"
      fi
    done
    waiting="$rest"
    [ -n "$running" ] || break
    sleep 0.5
  done
fi
`

// partsWaySaid is what output's stage said of how it ran its parts, a few at a time (boxTurnsMarker) or one after
// another (boxSeriesMarker) and why, for the account, empty when it said neither, as when they all ran at once.
func partsWaySaid(output []byte) string {
	for line := range strings.SplitSeq(string(output), "\n") {
		for _, marker := range []string{boxTurnsMarker, boxSeriesMarker} {
			if way, isWay := strings.CutPrefix(line, marker); isWay {
				return way
			}
		}
	}
	return ""
}
