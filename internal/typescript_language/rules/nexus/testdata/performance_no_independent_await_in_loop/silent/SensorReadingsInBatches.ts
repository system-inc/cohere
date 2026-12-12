// Read every greenhouse sensor's latest reading, thirty sensors at a time. Each chunk's reads start
// together under Promise.all, and the chunks run in turn so that no more than thirty reads are in
// flight against the controller. The loop is already the bounded pool the finding would ask for.
// Silent because the loop's only await is Promise.all over its own element mapped.
declare function arrayChunk<ValueType>(values: ValueType[], size: number): ValueType[][];
declare function readSensor(identifier: string): Promise<number>;

export async function readAllSensors(identifiers: string[]): Promise<number[]> {
    const readings: number[] = [];
    for(const batch of arrayChunk(identifiers, 30)) {
        readings.push(...(await Promise.all(batch.map((identifier) => readSensor(identifier)))));
    }
    return readings;
}
