// Write a weekly newsletter digest for every week that lacks one. The loop body only awaits, but the
// function it calls prints a progress block for each week, so the order the loop keeps is the order
// the reader watches. Silent through the one-level callee scan. The console.error inside the
// callee's catch is not what silences it: a catch is a failure path, and the scan skips it.
declare const console: { log(...values: unknown[]): void; error(...values: unknown[]): void };
declare function draftDigest(prompt: string): Promise<string>;
declare function getWeeksNeedingDigests(topic: string): Array<{ isoWeek: string; reason: string }>;

async function writeWeeklyDigest(topic: string, isoWeek: string, options: { tone: string }): Promise<void> {
    console.log(`\nWriting the digest for ${isoWeek}...`);
    try {
        const output = await draftDigest(`${topic} ${isoWeek} ${options.tone}`);
        console.log(`  Wrote ${output.length} characters`);
    }
    catch(error) {
        console.error(`  The digest for ${isoWeek} could not be written`, error);
    }
}

export async function updateWeeklyDigests(topic: string, options: { tone: string }): Promise<void> {
    const weeksNeeding = getWeeksNeedingDigests(topic);
    for(const week of weeksNeeding) {
        await writeWeeklyDigest(topic, week.isoWeek, options);
    }
}
