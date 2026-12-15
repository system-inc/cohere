// The twin of the private-name precinct tally: the same report and the same loop, its writer the
// TypeScript-private `write` rather than `#write`. A precinct whose count disagrees is written as one
// report line, in the order the precincts are counted, so the loop is sequential on purpose.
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
    private closed = false;
    readonly writer: ReportWriterInterface;

    constructor(writer: ReportWriterInterface) {
        this.writer = writer;
    }

    private write(line: ReportLineInterface): void {
        if(this.closed) {
            throw new Error('the tally report is closed');
        }
        this.writer.append(line);
    }

    discrepancy(line: ReportLineInterface): void {
        this.write(line);
    }

    close(): void {
        this.closed = true;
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
