// A weather network checks every station and every rain gauge it watches, one loop each. Each check
// reads one instrument and pushes its row; nothing in one check feeds the next. The sort runs after
// the loop, so the order the rows were pushed in is thrown away and Promise.all returns the same list.
// Expected: 2 findings, one per loop.
interface StationHealthInterface {
    station: string;
    status: 'Offline' | 'Drifting' | 'Healthy';
}
interface RainGaugeReadingInterface {
    gauge: string;
    status: 'Silent' | 'Clogged' | 'Unchanged' | 'Reporting';
}
declare const watchedStations: string[];
declare const watchedRainGauges: string[];
declare function checkStationHealth(station: string): Promise<StationHealthInterface>;
declare function readRainGauge(gauge: string): Promise<RainGaugeReadingInterface>;

// Check every watched station, the ones needing a visit first.
export async function checkAllStations(): Promise<StationHealthInterface[]> {
    const results: StationHealthInterface[] = [];
    for(const station of watchedStations) {
        results.push(await checkStationHealth(station));
    }
    const rank = { Offline: 0, Drifting: 1, Healthy: 2 };
    return results.sort((first, second) => rank[first.status] - rank[second.status]);
}

// Read every watched rain gauge. One row each, the troubled ones first, so whoever reads the list
// meets the gauge that needs cleaning before the ones that are fine.
export async function readAllRainGauges(): Promise<RainGaugeReadingInterface[]> {
    const results: RainGaugeReadingInterface[] = [];
    for(const gauge of watchedRainGauges) {
        results.push(await readRainGauge(gauge));
    }
    const rank = { Silent: 0, Clogged: 1, Unchanged: 2, Reporting: 3 };
    return results.sort((first, second) => rank[first.status] - rank[second.status]);
}
