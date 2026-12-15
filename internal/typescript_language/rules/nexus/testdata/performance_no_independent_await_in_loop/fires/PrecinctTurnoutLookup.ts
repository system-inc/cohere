// Look up each precinct's turnout through the registry's private `#lookUp`, which reads one
// precinct and writes nothing. Each lookup's result lands in its own key of a map nothing in the loop
// reads back, so the lookups could all start together, and the loop reports.
interface TurnoutInterface {
    voted: number;
    registered: number;
}

declare function readTurnout(precinct: string): Promise<TurnoutInterface>;

export class PrecinctRegistry {
    readonly turnouts = new Map<string, number>();

    async #lookUp(precinct: string): Promise<number> {
        const turnout = await readTurnout(precinct);
        return turnout.registered === 0 ? 0 : turnout.voted / turnout.registered;
    }

    async refresh(precincts: readonly string[]): Promise<void> {
        for(const precinct of precincts) {
            this.turnouts.set(precinct, await this.#lookUp(precinct));
        }
    }
}
