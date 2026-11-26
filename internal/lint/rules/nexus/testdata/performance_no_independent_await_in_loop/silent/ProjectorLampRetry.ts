// Ask a projector whether its lamp is on, with retries. The counter is bounded by maximumAttempts
// rather than a collection's length, the first awaited answer returns, and each failed attempt
// logs a line before the next one starts.
declare const console: { log(...values: unknown[]): void };

export class ProjectorControl {
    async disconnect(): Promise<void> {}
    async connect(): Promise<void> {}
    async sendRequest(payload: object, event?: string, timeout?: number): Promise<unknown> {
        return { payload, event, timeout };
    }

    async isLampOn(): Promise<boolean> {
        const maximumAttempts = 3;
        const timeoutInMilliseconds = 5000;

        for(let attempt = 1; attempt <= maximumAttempts; attempt++) {
            try {
                await this.disconnect();
                await this.connect();
                const response = (await this.sendRequest(
                    { request: 'lamp_status' },
                    'lamp_query',
                    timeoutInMilliseconds,
                )) as { value: string };
                return response.value === 'on';
            }
            catch(error) {
                if(attempt === maximumAttempts) throw error;
                console.log(`[Projector] lamp check attempt ${attempt} failed, trying again`);
            }
        }
        throw new Error('Lamp check failed after every attempt');
    }
}
