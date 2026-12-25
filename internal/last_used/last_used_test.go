package last_used

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A file is marked used once its time is an hour old, and one used within the hour keeps its exact time, so a file in
// steady use is written to once an hour and no more. Every time is given, in whole seconds, and none is read from the
// clock.
func TestAFileIsMarkedUsedAtMostOnceAnHour(test *testing.T) {
	test.Parallel()
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.UTC)
	for _, row := range []struct {
		name string
		used time.Time
		want time.Time
	}{
		{"three days ago", now.Add(-72 * time.Hour), now},
		{"an hour ago", now.Add(-time.Hour), now},
		{"just under an hour ago", now.Add(-time.Hour + time.Second), now.Add(-time.Hour + time.Second)},
		{"a moment ago", now, now},
		{"a time ahead of the clock", now.Add(time.Hour), now.Add(time.Hour)},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			path := filepath.Join(test.TempDir(), "kept")
			if writeError := os.WriteFile(path, []byte("kept"), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			if changeTimesError := os.Chtimes(path, row.used, row.used); changeTimesError != nil {
				test.Fatal(changeTimesError)
			}
			Mark(path, now)
			information, statError := os.Stat(path)
			if statError != nil {
				test.Fatal(statError)
			}
			if !information.ModTime().Equal(row.want) {
				test.Errorf("a file used %s has the time %v once marked at %v, want %v", row.name,
					information.ModTime().UTC(), now, row.want)
			}
		})
	}
}

// Marking a file that isn't there, as one a trim took since it was read, makes none.
func TestMarkingAFileThatIsGoneMakesNone(test *testing.T) {
	test.Parallel()
	path := filepath.Join(test.TempDir(), "gone")
	Mark(path, time.Now())
	if _, statError := os.Lstat(path); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("marking a file that isn't there left something at %s: %v", path, statError)
	}
}
