package nexus

import "testing"

// A number named for what is left of a time, a lifetime or a latency is a span with no unit, wherever it is declared
// and as the end of a longer name.
func TestConsistencyRequireTimeUnitReadsTimeLeftLifetimeAndLatency(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "what a countdown has left",
			source: `export interface CountdownInterface { timeLeft: number }
export function tick(quizTimeLeft: number): number { return quizTimeLeft - 1; }
export const TURN_TIME_LEFT = 30;`,
			want: []string{"duration timeLeft", "duration quizTimeLeft", "duration TURN_TIME_LEFT"},
		},
		{
			name: "how long a link and a particle last, in one word and in two",
			source: `export const linkLifetime = 7 * 24 * 60 * 60;
export const LINK_LIFETIME = 60;
export interface ParticleInterface { lifetime: number; speed: number; maximumLifeTime: number }`,
			want: []string{
				"duration linkLifetime", "duration LINK_LIFETIME", "duration lifetime", "duration maximumLifeTime",
			},
		},
		{
			name: "how long a request takes",
			source: `export interface RequestInterface { latency: number; status: number }
export class Probe { #lastLatency = 0; read(): number { return this.#lastLatency; } }`,
			want: []string{"duration latency", "duration #lastLatency"},
		},
	})
}

// The same words before another word, with a unit, on a value that is no number or on a library's member give nothing.
func TestConsistencyRequireTimeUnitLeavesTheThreeWordsElsewhereInAName(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "before a word that names something else",
			source: `export interface CustomerInterface {
    lifetimeValue: number; lifetimeRevenue: number; latencyScore: number;
}
export interface LabelInterface { timeLeftEdge: number; left: number; seatsLeft: number; overtimeLeft: number }`,
			want: []string{},
		},
		{
			name: "with a unit",
			source: `export interface LinkInterface {
    lifetimeInSeconds: number; latencyInMilliseconds: number; timeLeftInSeconds: number;
}`,
			want: []string{},
		},
		{
			name: "held as a question, as text or as a Duration",
			source: `import type { Duration } from './time';
export interface PlanInterface { isLifetime: boolean; lifetime: string; latency: Duration; timeLeft: Duration | null }`,
			want: []string{},
		},
		{
			name:   "of a library's own member",
			source: `export class Sound implements Pick<AudioContext, 'outputLatency'> { outputLatency = 0; }`,
			want:   []string{},
		},
		{
			name: "beside the words that name too many other things",
			source: `export interface StatusInterface {
    uptime: number; totalWait: number; timeouts: number; delays: number;
}
export const pollIntervals: Record<string, number> = { mail: 30, chat: 5 };
export const retryDelays = [1, 2, 4];`,
			want: []string{},
		},
	})
}

// A known limit: a number that is no time is reported where its whole name is one of the three words, since nothing
// else in the file says what it holds.
func TestConsistencyRequireTimeUnitReportsAnotherNumberNamedForOneOfTheThree(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name:   "a plan's price",
			source: `export const prices = { monthly: 9, yearly: 90, lifetime: 249 };`,
			want:   []string{"duration lifetime"},
		},
		{
			name:   "a total since the start",
			source: `export interface PointsInterface { today: number; week: number; lifetime: number }`,
			want:   []string{"duration lifetime"},
		},
		{
			name:   "a battery's life in charges",
			source: `export interface BatteryInterface { ratedLifetime: number; charges: number }`,
			want:   []string{"duration ratedLifetime"},
		},
		{
			name:   "a weight",
			source: `export const weights = { cost: 0.3, quality: 0.5, latency: 0.2 };`,
			want:   []string{"duration latency"},
		},
		{
			name:   "where a date's label starts, in pixels",
			source: `export interface AxisLabelInterface { dateTimeLeft: number; dateTimeTop: number }`,
			want:   []string{"duration dateTimeLeft"},
		},
	})
}
