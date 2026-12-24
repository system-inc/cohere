package nexus

import "testing"

// A name that opens with a share of something is no time, whatever time it is a share of.
func TestConsistencyRequireTimeUnitLeavesAShareOfATime(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "each share word, and each word that joins it to what it is a share of",
			source: `export interface ReportInterface {
    percentWithinTimeout: number; fractionOfTime: number; percentPerInterval: number; percentageOfDelay: number;
}
export function describe(ratioOfDelay: number): string { return String(ratioOfDelay); }
export const PERCENT_OF_TIME = 40;`,
			want: []string{},
		},
		{
			name: "one taken from another moment is no span",
			source: `export function measure(fractionWithinStartedAt: number, startedAt: number) {
    const loadTime = fractionWithinStartedAt - startedAt;
    return [loadTime];
}`,
			want: []string{"instant startedAt", "instantOrDuration loadTime"},
		},
	})
}

// A share word alone says nothing, since a length opens with one as often, and neither does a share that isn't the
// name's opening.
func TestConsistencyRequireTimeUnitReportsALengthThatOnlySpeaksOfAShare(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "how often a share is worked out, and how long it takes to be drawn",
			source: `export interface MeterInterface {
    percentRefreshInterval: number;
    ratioCheckInterval: number;
    percentageAnimationDuration: number;
    fractionAnimationDelay: number;
}`,
			want: []string{
				"duration percentRefreshInterval", "duration ratioCheckInterval",
				"duration percentageAnimationDuration", "duration fractionAnimationDelay",
			},
		},
		{
			name: "a score and a count that only open like one",
			source: `export interface BoardInterface {
    scoreInterval: number; countInterval: number; scoreOfDelay: number;
}`,
			want: []string{"duration scoreInterval", "duration countInterval", "duration scoreOfDelay"},
		},
		{
			name: "a joining word further on, a share further on, and another word after the share",
			source: `export interface MeterInterface {
    ratioCheckDelayPerInterval: number;
    pausePerPercentOfInterval: number;
    percentBeforeTimeout: number;
}`,
			want: []string{
				"duration ratioCheckDelayPerInterval", "duration pausePerPercentOfInterval",
				"duration percentBeforeTimeout",
			},
		},
		{
			name:   "a known limit: a share that doesn't say what it is one of",
			source: `export interface MachineInterface { percentIdleTime: number }`,
			want:   []string{"instantOrDuration percentIdleTime"},
		},
	})
}
