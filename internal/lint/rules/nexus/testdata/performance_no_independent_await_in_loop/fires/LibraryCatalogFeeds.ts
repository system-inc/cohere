// A library pulls new titles and shelf holdings from every partner branch's feed. The unapproved
// branch records a row and continues, the catch records a row and moves on, nothing is printed, and
// every write lands in `results`, which the body never reads back. importTitles and importHoldings
// are synchronous and keyed by branch, so running the feeds together only interleaves whole
// synchronous imports, and no iteration can see what another left behind.
// Expected: 1 finding.
interface TitleSummaryInterface {
    unmatchedShelves: string[];
}
interface BranchSyncResultInterface {
    label: string;
    ranTitles: boolean;
    titleSummary: TitleSummaryInterface | null;
    holdingsInserted: number;
    unmatchedShelves: string[];
    skippedReason: string | null;
}
interface BranchFeedInterface {
    label: string;
    branch: string;
    isApproved(): boolean;
    fetchNewTitles(sinceDate: string): Promise<unknown[]>;
    fetchHoldings(): Promise<unknown[]>;
}
declare class FeedNotApprovedError extends Error {}
declare function importTitles(titles: unknown[]): TitleSummaryInterface;
declare function importHoldings(holdings: unknown[]): { inserted: number; unmatchedShelves: string[] };

export class LibraryCatalogFeeds {
    constructor(private readonly feeds: BranchFeedInterface[]) {}

    async syncAll(sinceDate: string): Promise<BranchSyncResultInterface[]> {
        const results: BranchSyncResultInterface[] = [];
        for(const feed of this.feeds) {
            if(!feed.isApproved()) {
                results.push({
                    label: feed.label,
                    ranTitles: false,
                    titleSummary: null,
                    holdingsInserted: 0,
                    unmatchedShelves: [],
                    skippedReason: 'not approved, a librarian has to accept this branch feed first',
                });
                continue;
            }
            try {
                const titles = await feed.fetchNewTitles(sinceDate);
                const titleSummary = importTitles(titles);
                const holdings = await feed.fetchHoldings();
                const holdingResult = importHoldings(holdings);
                results.push({
                    label: feed.label,
                    ranTitles: true,
                    titleSummary,
                    holdingsInserted: holdingResult.inserted,
                    unmatchedShelves: [
                        ...new Set([...titleSummary.unmatchedShelves, ...holdingResult.unmatchedShelves]),
                    ],
                    skippedReason: null,
                });
            }
            catch(error) {
                const skippedReason =
                    error instanceof FeedNotApprovedError
                        ? error.message
                        : `error during sync: ${(error as Error).message}`;
                results.push({
                    label: feed.label,
                    ranTitles: false,
                    titleSummary: null,
                    holdingsInserted: 0,
                    unmatchedShelves: [],
                    skippedReason,
                });
            }
        }
        return results;
    }
}
