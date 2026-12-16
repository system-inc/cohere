// Package infowords declares `info` as a whole name, a suffix and a segment, beside the standard library's spellings,
// os.FileInfo named as a type and log/slog's Info called, and words that open with the same letters.
package infowords

import (
	"log/slog"
	"os"
)

func getPeriodInfo() int { // want `Identifier "getPeriodInfo" should not end with "Info"\. Use "getPeriodInformation"\.`
	slog.Info("period")
	return 1
}

func describe(path string) (os.FileInfo, error) {
	info, statError := os.Stat(path) // want `Identifier "info" should not be abbreviated\. Use "information" or a more descriptive name\.`
	return info, statError
}

type entry struct {
	userInfoPanel bool // want `Identifier "userInfoPanel" abbreviates "Info"\. Use "userInformationPanel"\.`
	information   string
	isInformal    bool
}
