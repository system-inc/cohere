// Package secondmeanings declares each word that has a second common meaning in that second sense, where a rename to
// the first would compile and say the wrong thing, beside database products, which are proper nouns.
package secondmeanings

import "time"

// Daylight saving time, where `destination` would name a place.
func isDst(moment time.Time) bool { // want `Identifier "isDst" abbreviates "Dst"\. Use "isDestination" or "isDaylightSavingTime", whichever it means\.`
	return moment.IsDST()
}

// Minutes, as the standard library's Clock answers them, and as a wait is told.
func label(moment time.Time) (hour int, min int, second int) { // want `Identifier "min" should not be abbreviated\. Use "minimum" or "minutes", whichever it means, or a more descriptive name\.`
	hour, min, second = moment.Clock()
	etaMin := min + 1 // want `Identifier "etaMin" should not end with "Min"\. Use "etaMinimum" or "etaMinutes", whichever it means\.`
	return hour, etaMin, second
}

// link is a radio's: a gain in decibels, the transmit side's power, and a level that shares a product's letters.
type link struct {
	gainDb  float64 // want `Identifier "gainDb" abbreviates "Db"\. Use "gainDatabase" or "gainDecibels", whichever it means\.`
	levelDb float64 // want `Identifier "levelDb" abbreviates "Db"\. Use "levelDatabase" or "levelDecibels", whichever it means\.`
	txPower float64 // want `Identifier "txPower" should not be abbreviated\. Use "transactionPower" or "transmitPower", whichever it means\.`
}

// cursor walks a list.
type cursor struct{ index int }

func advance(cur *cursor) bool { // want `Identifier "cur" should not be abbreviated\. Use "current" or "cursor", whichever it means\.`
	cur.index++
	return cur.index > 0
}

func send() bool {
	succ := advance(&cursor{index: 0}) // want `Identifier "succ" should not be abbreviated\. Use "successor" or "success", whichever it means, or a more descriptive name\.`
	return succ
}

// One field's own meaning is no second one, so this is renamed, as a word with one meaning is.
func validate(sample float64) (float64, string) {
	valLoss := sample * sample // want `Identifier "valLoss" should not be abbreviated\. Use "valueLoss"\.`
	tmpPath := "loss"          // want `Identifier "tmpPath" should not be abbreviated\. Use "temporaryPath"\.`
	return valLoss, tmpPath
}

// Database products spelled with `Db`, inside a name and as its first word, and the words spelled out.
type stores struct {
	innoDbLimit         int
	mongoDb             string
	readDynamoDbTable   string
	rocksDb             string
	openMariaDb         string
	couchDbUrl          string
	duckDb              string
	indexedDb           string
	gainDecibels        float64
	transmitPower       float64
	daylightSavingTime  bool
	minutes             int
	cursorPosition      int
	successRate         float64
	destinationDatabase string
}
