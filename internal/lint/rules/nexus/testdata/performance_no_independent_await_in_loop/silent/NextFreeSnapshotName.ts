// Find the first unused snapshot number in a folder. A `while (true)` where each probe decides
// whether there is another, and `index` is carried from one iteration to the next.
declare const NodeFileSystemPromises: {
    access(path: string): Promise<void>;
    mkdir(path: string, options: { recursive: boolean }): Promise<void>;
};
declare const NodePath: { join(...parts: string[]): string };

export async function nextSnapshotPath(snapshotDirectory: string): Promise<string> {
    await NodeFileSystemPromises.mkdir(snapshotDirectory, { recursive: true });

    // Step past every number already taken
    let index = 0;
    while(true) {
        try {
            await NodeFileSystemPromises.access(NodePath.join(snapshotDirectory, `${index}.png`));
            index++;
        }
        catch {
            break;
        }
    }

    return NodePath.join(snapshotDirectory, `${index}.png`);
}
