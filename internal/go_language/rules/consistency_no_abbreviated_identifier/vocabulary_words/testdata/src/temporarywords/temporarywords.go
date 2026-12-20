// Package temporarywords declares `temp`, which means temporary or temperature, and its plural `temps`, as a whole
// name, a prefix, a suffix and a segment, beside a dependency's CurrentTemp called and its Reading.Temp set, and the
// standard library's os.TempDir, os.CreateTemp and os.MkdirTemp called, which are other systems' spellings, and words
// that hold the same letters. A `tmp`, whose one spelling the Go engine renames, is the control.
package temporarywords

import (
	"os"
	"weather"
)

func writeTempFile(text string) string { // want `Identifier "writeTempFile" abbreviates "Temp"\. Use "writeTemporaryFile" or "writeTemperatureFile", whichever it means\.`
	file, createError := os.CreateTemp(os.TempDir(), "notes")
	if createError != nil {
		return ""
	}
	_, writeError := file.WriteString(text)
	if writeError != nil {
		return ""
	}
	return file.Name()
}

// The key Temp is the dependency's field, and the value set to it the binding this file declares.
func report(city string) string {
	temp := weather.CurrentTemp(city) // want `Identifier "temp" should not be abbreviated\. Use "temporary" or "temperature", whichever it means, or a more descriptive name\.`
	return weather.Describe(weather.Reading{Temp: temp, Humidity: 40})
}

func scratch() (string, error) {
	return os.MkdirTemp("", "scratch")
}

type sensor struct {
	tempPath           string    // want `Identifier "tempPath" should not be abbreviated\. Use "temporaryPath" or "temperaturePath", whichever it means\.`
	cpuTemp            float64   // want `Identifier "cpuTemp" should not end with "Temp"\. Use "cpuTemporary" or "cpuTemperature", whichever it means\.`
	temps              []float64 // want `Identifier "temps" should not be abbreviated\. Use "temporaries" or "temperatures", whichever it means, or a more descriptive name\.`
	tmpPath            string    // want `Identifier "tmpPath" should not be abbreviated\. Use "temporaryPath"\.`
	temperature        float64
	temporaryDirectory string
	template           string
	tempo              int
	isTemporal         bool
	attemptCount       int
	contempt           bool
}
