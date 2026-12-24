package nexus

import "testing"

// A number whose unit is declared beside it, under the same name with Unit after it, is left alone wherever the two
// are declared together.
func TestConsistencyRequireTimeUnitLeavesANumberWhoseUnitIsBesideIt(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "in an interface and a type",
			source: `export interface PlanInterface { interval: number; intervalUnit: 'day' | 'month' }
export type CourseType = { sessionDurationUnit?: string | null; sessionDuration: number };`,
			want: []string{},
		},
		{
			name: "in a class",
			source: `export class Plan {
    interval = 1;
    intervalUnit = 'month';
    #delay = 5;
    #delayUnit: 'days' | 'weeks' = 'days';
    describe(): string { return this.#delay + this.#delayUnit; }
}`,
			want: []string{},
		},
		{
			name: "in an object, written out, as shorthand keys and quoted",
			source: `const intervalUnit = 'month';
export function planOf(count: number) {
    const row = { interval: count, intervalUnit };
    return [row, { 'delay': 1, 'delayUnit': 'day' }, { ['age']: 4, ['ageUnit']: 'months' }];
}`,
			want: []string{},
		},
		{
			name: "in a parameter list",
			source: `export function schedule(delay: number, delayUnit: 'day' | 'week'): string {
    return delay + delayUnit;
}
export type ScheduleType = (interval: number, intervalUnit: string) => void;`,
			want: []string{},
		},
		{
			name: "in names spelled with underscores, and with an enum's unit",
			source: `export enum CadenceUnit { Day, Month }
export interface RowInterface { billing_interval: number; billing_interval_unit: string }
export interface CadenceInterface { startTime: number; startTimeUnit: CadenceUnit }
export const settings = { CACHE_TTL: 5, CACHE_TTL_UNIT: 'hours' };`,
			want: []string{},
		},
	})
}

// A unit that is another number's, that says no unit's name, or that is declared somewhere else leaves the number
// reported.
func TestConsistencyRequireTimeUnitReportsANumberWithNoUnitOfItsOwnBesideIt(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "beside another number's unit, and beside a plain one",
			source: `export interface ParcelInterface { timeout: number; weight: number; weightUnit: 'kg' | 'lb' }
export interface CourseInterface { duration: number; unit: 'hours' | 'days' }`,
			want: []string{"duration timeout", "duration duration"},
		},
		{
			name: "beside the unit of a longer or a shorter name, or of one that only opens alike",
			source: `export interface RetryInterface { retryDelay: number; delayUnit: string }
export interface WaitInterface { delay: number; retryDelayUnit: string }
export interface StepInterface {
    interval: number; intervalUnitCount: string; interval2: number; intervalUnits: string;
}`,
			want: []string{
				"duration retryDelay", "duration delay", "duration interval", "duration interval2",
			},
		},
		{
			name: "beside a number, a function or text or a number under the unit's name",
			source: `export interface PlanInterface { interval: number; intervalUnit: number }
export interface MethodInterface { delay: number; delayUnit(): string }
export interface MixedInterface { duration: number; durationUnit: string | number }
export interface EmptyInterface { timeout: number; timeoutUnit: null }`,
			want: []string{"duration interval", "duration delay", "duration duration", "duration timeout"},
		},
		{
			name: "declared in another type, object or parameter list, or as a variable",
			source: `export interface PlanInterface { interval: number }
export interface UnitInterface { intervalUnit: string }
export const plan = { delay: 1, unit: { delayUnit: 'day' } };
export function schedule(duration: number): (durationUnit: string) => string {
    return (durationUnit) => duration + durationUnit;
}
const timeout = 5;
const timeoutUnit = 'seconds';
export const text = timeout + timeoutUnit;`,
			want: []string{"duration interval", "duration delay", "duration duration", "duration timeout"},
		},
		{
			name: "beside a spread and a destructured parameter",
			source: `const base = { intervalUnit: 'day' };
export const plan = { ...base, interval: 1 };
export function schedule(delay: number, { delayUnit }: { delayUnit: string }): string { return delay + delayUnit; }`,
			want: []string{"duration interval", "duration delay"},
		},
	})
}

// A schema's field says its unit in the field beside it as a member does in the member beside it.
func TestConsistencyRequireTimeUnitReadsAUnitInTheSchemasFieldBesideIt(test *testing.T) {
	test.Parallel()
	runFieldNameCases(test, ConsistencyRequireTimeUnit, []fieldNameCase{
		{
			name: "that holds text",
			source: `export const PlanSchema = Schema.object({
    interval: Schema.number(), intervalUnit: Schema.string().optional(),
});`,
			want: []string{},
		},
		{
			name: "that holds a number, or is another number's",
			source: `export const PlanSchema = Schema.object({
    interval: Schema.number(), intervalUnit: Schema.number(),
});
export const ParcelSchema = Schema.object({ timeout: Schema.number(), weightUnit: Schema.string() });`,
			want: []string{"duration interval", "duration timeout"},
		},
	})
}
