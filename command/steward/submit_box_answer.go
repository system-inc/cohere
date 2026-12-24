package main

// submitBoxAnswer is a merge's checks on a box: how they stand, the job, the main its merge was made on, what the box
// said, and why it is unavailable.
type submitBoxAnswer struct {
	state submitBoxState
	job   string
	onto  string
	// reds are the head's earlier jobs that ended red, first to last.
	reds []string
	// said is each check's verdict on a green, and the box's own words on a red.
	said []string
	why  string
	// mac is how the Mac asked beside the box stands.
	mac submitMacAnswer
}

// isRed is whether the box or the Mac failed the head.
func (answer submitBoxAnswer) isRed() bool {
	return answer.state == submitBoxRed || answer.mac.state == submitBoxRed
}

// redJobs are the jobs that failed the head, the box's and the Mac's.
func (answer submitBoxAnswer) redJobs() []string {
	jobs := []string{}
	if answer.state == submitBoxRed {
		jobs = append(jobs, answer.job)
	}
	if answer.mac.state == submitBoxRed {
		jobs = append(jobs, answer.mac.Job)
	}
	return jobs
}
