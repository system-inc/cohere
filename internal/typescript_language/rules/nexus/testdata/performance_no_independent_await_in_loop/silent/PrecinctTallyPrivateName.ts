// Tally a county's precincts into one report. Each precinct's count is awaited in turn, and a precinct
// whose count disagrees with its ballots is recorded through the report's discrepancy method, which
// writes one line to the report through its own `#write`. The report's lines come out in the order
// the precincts are counted, so the loop is sequential on purpose, as it is when the writer is the
// TypeScript-private `write` in the twin fixture beside this one.
interface ReportLineInterface {
    precinct: string;
    message: string;
}
interface PrecinctCountInterface {
    counted: number;
    ballots: number;
}
interface ReportWriterInterface {
    append(line: ReportLineInterface): void;
}

declare function countPrecinct(precinct: string): Promise<PrecinctCountInterface>;

export class TallyReport {
    #closed = false;
    readonly writer: ReportWriterInterface;

    constructor(writer: ReportWriterInterface) {
        this.writer = writer;
    }

    #write(line: ReportLineInterface): void {
        if(this.#closed) {
            throw new Error('the tally report is closed');
        }
        this.writer.append(line);
    }

    discrepancy(line: ReportLineInterface): void {
        this.#write(line);
    }

    close(): void {
        this.#closed = true;
    }
}

export async function tallyCounty(report: TallyReport, precincts: readonly string[]): Promise<void> {
    for(const precinct of precincts) {
        const count = await countPrecinct(precinct);
        if(count.counted !== count.ballots) {
            report.discrepancy({ precinct, message: `counted ${count.counted} of ${count.ballots} ballots` });
        }
    }
}
