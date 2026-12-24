package load

import "sync/atomic"

// readOrder numbers, across the process, the moments a folder's fingerprint is done being read and a run's shared read
// of a folder begins, so a listing can tell which of the two came first (listingAhead.covers, #ybe1md5).
var readOrder atomic.Int64

// readMoment is one such moment, zero until it has come.
type readMoment struct {
	number atomic.Int64
}

// came numbers the moment now.
func (moment *readMoment) came() {
	moment.number.Store(readOrder.Add(1))
}

// isBefore reports whether the moment has come and later had not yet as it did.
func (moment *readMoment) isBefore(later *readMoment) bool {
	number, laterNumber := moment.number.Load(), later.number.Load()
	return number != 0 && (laterNumber == 0 || number < laterNumber)
}
