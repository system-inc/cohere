// Wait for a video transcode job to finish. The `for` is bounded by a poll budget joined to the
// job's own state rather than by a collection's length, it sleeps through setTimeout between polls,
// and `current` is reassigned from each awaited answer, which the next poll reads.
interface TranscodeJobInterface {
    name: string;
    state: 'Queued' | 'Finished' | 'Failed';
}
declare function setTimeout(callback: (value?: unknown) => void, milliseconds: number): unknown;
declare function readErrorMessage(response: Response): Promise<string>;
declare const transcodeServiceBase: string;
interface Response {
    ok: boolean;
    status: number;
    json(): Promise<unknown>;
}
declare function fetch(url: string, init: { headers: Record<string, string> }): Promise<Response>;

export class TranscodeService {
    constructor(private readonly accessToken: string) {}

    async waitForJobToFinish(job: TranscodeJobInterface): Promise<TranscodeJobInterface> {
        let current = job;
        for(let attempt = 0; attempt < 60 && current.state === 'Queued'; attempt++) {
            await new Promise(function(resolve) {
                setTimeout(resolve, 2000);
            });
            const response = await fetch(`${transcodeServiceBase}/${current.name}`, {
                headers: { 'x-access-token': this.accessToken },
            });
            if(!response.ok) {
                throw new Error(`Transcode status check failed (${response.status}): ${await readErrorMessage(response)}`);
            }
            current = (await response.json()) as TranscodeJobInterface;
        }
        if(current.state === 'Failed') {
            throw new Error('The transcode service could not process the uploaded video.');
        }
        return current;
    }
}
