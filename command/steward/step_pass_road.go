package main

import (
	"fmt"
	"time"
)

// stepPassRoad is how one step's passes come and go for a job: through program, the runner's verdict-cache program,
// held to waits, none travelling when it is empty. The step's goroutine asks it (find) and tells it how its run ended
// (runEnded), and once that goroutine has returned the job takes the pass it left (passed).
type stepPassRoad struct {
	program string
	waits   verdictCacheWaits
	// box is the Mac the job runs on, now its clock, and say prints a line of the step's account.
	box string
	now func() time.Time
	say func(line string)
	// stays is why a pass keyed by inputs neither comes from another Mac nor goes to one, empty when it may, and nil
	// for a step whose every pass may.
	stays func(inputs []string) string
	// passed is the pass of the run this job made, to put once the job has passed, nil when it made none.
	passed *stepPass
}

// redStep is the replay store's step a run of step that went red is noted under, by its key.
func redStep(step string) string {
	return step + "-red"
}

// session is a stretch of asks of the road's program.
func (road *stepPassRoad) session() *verdictCacheSession {
	return &verdictCacheSession{program: road.program, waits: road.waits}
}

// staysHere is why a pass keyed by inputs stays on the Mac that made it, empty when it may travel.
func (road *stepPassRoad) staysHere(inputs []string) string {
	if road.stays == nil {
		return ""
	}
	return road.stays(inputs)
}

// find is what a landing says of the pass another Mac made of step at key, keyed by inputs, and whether there is one to
// use. A key whose passes stay where they are made (staysHere), or that store notes a red run of here, is never asked
// for, and a body that isn't the pass asked for, or is past its day, is said and not used. The pass is used for this
// job alone: nothing of it is filed.
func (road *stepPassRoad) find(store integrateJobReplay, step string, key string, inputs []string) (string, bool) {
	if road.program == "" {
		return "", false
	}
	if why := road.staysHere(inputs); why != "" {
		road.say(fmt.Sprintf("%s takes no other Mac's pass at key %s and gives none, since %s", step, shortKey(key),
			why))
		return "", false
	}
	if _, _, isRed := store.recorded(redStep(step), key); isRed {
		road.say(fmt.Sprintf("%s was red here at key %s, so no other Mac's pass stands for it", step, shortKey(key)))
		return "", false
	}
	session := road.session()
	defer session.stop(road.say, "asking for "+step+"'s pass")
	client := session.started(road.say)
	if client == nil {
		return "", false
	}
	body, found, getError := client.get(stepPassAction(step, key), wholeTreePassMost)
	if getError != nil {
		road.say(fmt.Sprintf("%s's pass wasn't got from the runner's verdict-cache program: %v", step, getError))
		return "", false
	}
	if !found {
		road.say(fmt.Sprintf("%s has no pass from another Mac at key %s", step, shortKey(key)))
		return "", false
	}
	pass, readError := readStepPass(body, step, key)
	if readError == nil {
		readError = pass.unusable(road.now())
	}
	if readError != nil {
		road.say(fmt.Sprintf("%s's pass from another Mac isn't used, since %v", step, readError))
		return "", false
	}
	road.say(fmt.Sprintf("skipped %s: passed on another Mac, key %s, %s", step, shortKey(key), pass.madeBy()))
	return pass.said + ", passed on another Mac at key " + shortKey(key) + ": " + pass.madeBy(), true
}

// runEnded keeps what step's run at key, which ended with code and said, leaves for the other Macs: a red's note in
// store, or its pass, for the job to put once it has passed. A run that checked nothing leaves neither, one whose pass
// stays here (staysHere) leaves none, and a key red here once leaves no pass however it ends later, so the other Macs
// run it themselves. A run stopped for another step's red is noted as one of its own, which only means this Mac runs
// that key itself.
func (road *stepPassRoad) runEnded(store integrateJobReplay, step string, key string, inputs []string, code int,
	said string) {
	ended := road.now()
	if code != 0 {
		road.noteRed(store, step, key, ended)
		return
	}
	if said == "" || road.staysHere(inputs) != "" {
		return
	}
	if _, _, isRed := store.recorded(redStep(step), key); isRed {
		road.say(fmt.Sprintf("%s passed at key %s, red here before, so its pass stays on this Mac", step,
			shortKey(key)))
		return
	}
	road.passed = &stepPass{step: step, key: key, inputs: inputs, said: said, by: shortCommit(store.by),
		box: road.box, ended: ended}
}

// noteRed notes in store that step was red here at key.
func (road *stepPassRoad) noteRed(store integrateJobReplay, step string, key string, ended time.Time) {
	if noteError := writeReplayRecord(store.recordPath(redStep(step), key), "red on "+road.box+", ended "+
		ended.UTC().Format(time.RFC3339)+"\nrecorded by "+shortCommit(store.by)+"\n"); noteError != nil {
		// The red is the landing's verdict. Without its note this Mac may take another's pass at this key for a day.
		road.say(fmt.Sprintf("%s was red at key %s, and the note of it couldn't be written: %v", step, shortKey(key),
			noteError))
	}
}

// put hands the pass this job's run made to the road's program, called only once the job has passed. Its lines go
// through say, the job's own by then, since the step's were said when it was collected, and every failure is said.
func (road *stepPassRoad) put(say func(line string)) {
	if road.passed == nil || road.program == "" {
		return
	}
	pass := *road.passed
	body, bodyError := pass.body()
	if bodyError != nil {
		say(fmt.Sprintf("%s's pass wasn't put to the runner's verdict-cache program, since %v", pass.step,
			bodyError))
		return
	}
	session := road.session()
	defer session.stop(say, "putting "+pass.step+"'s pass")
	client := session.started(say)
	if client == nil {
		return
	}
	if putError := client.put(stepPassAction(pass.step, pass.key), body); putError != nil {
		say(fmt.Sprintf("%s's pass wasn't put to the runner's verdict-cache program: %v", pass.step, putError))
		return
	}
	say(fmt.Sprintf("%s's pass at key %s was put to the runner's verdict-cache program", pass.step,
		shortKey(pass.key)))
}

// shortKey is a key's first twelve digits, as the account names it.
func shortKey(key string) string {
	return key[:min(12, len(key))]
}
