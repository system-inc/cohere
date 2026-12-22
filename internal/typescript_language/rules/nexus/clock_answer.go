package nexus

// clockAnswer is one way a nexus's Clock answers a reading: the member that reads it, and what is called on its answer
// to get the value the platform's own read gives, where the member answers an instant or a Duration.
type clockAnswer struct {
	member       string
	answerMember string
	arguments    string
	// isInstant is whether the instant itself is the answer, for code to hold in place of the Date the platform gives.
	// answerMember then only tells that the member answers an instant, and isn't called.
	isInstant bool
	// isReserved is whether nexus keeps the member for its own timing, StopWatch, Deadline and the clocks, since one
	// reading alone means nothing. The rewrite is then a suggestion, whatever type the reading has.
	isReserved bool
}

// call is how code asks the clock in effect this way, `Clock.instant().toMillisecondsSinceUnixEpoch()`.
func (answer clockAnswer) call() string {
	call := clockCapabilityName + "." + answer.member + "()"
	if answer.answerMember == "" || answer.isInstant {
		return call
	}
	return call + "." + answer.answerMember + "(" + answer.arguments + ")"
}
