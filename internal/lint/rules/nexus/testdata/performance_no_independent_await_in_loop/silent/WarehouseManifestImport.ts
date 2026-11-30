// Apply a warehouse's shipment manifests to its inventory, one archive at a time. Silent for three
// separate reasons, each also pinned alone by a synthetic case: a progress callback before and after
// the awaits, `totalUnitsReceived +=` accumulating across iterations, and `results.length` naming
// each archive's scratch directory, which reads the collection the loop fills.
interface ManifestImportResultInterface {
    manifestArchive: string;
    shelf: string;
    linesParsed: number;
    unitsReceived: number;
}
type ManifestProgressCallbackType = (progress: { phase: string; message: string; manifestsApplied: number }) => void;
declare function discoverManifests(directory: string, warehouse: string): Array<{ archivePath: string; checksumPath: string }>;
declare function verifyChecksumOrThrow(archivePath: string, checksumPath: string): Promise<void>;
declare function unpackArchive(archivePath: string, destination: string): Promise<void>;
declare function soleManifestFolder(directory: string): string;
declare function applyManifestFolder(
    inventoryPath: string,
    folder: string,
    warehouse: string,
): Array<{ shelf: string; linesParsed: number; unitsReceived: number }>;
declare const NodeFileSystem: { rmSync(path: string, options: { recursive: boolean; force: boolean }): void };
declare const NodePath: { basename(path: string): string };

export async function applyShipmentManifests(
    warehouse: string,
    inventoryPath: string,
    scratchPrefix: string,
    manifestDirectory: string,
    onProgress?: ManifestProgressCallbackType,
): Promise<{ results: ManifestImportResultInterface[]; totalUnitsReceived: number }> {
    const manifests = discoverManifests(manifestDirectory, warehouse);
    const results: ManifestImportResultInterface[] = [];
    let totalUnitsReceived = 0;

    for(const manifest of manifests) {
        onProgress?.({
            phase: 'ApplyingManifests',
            message: `Checking and applying ${NodePath.basename(manifest.archivePath)}`,
            manifestsApplied: results.length,
        });
        await verifyChecksumOrThrow(manifest.archivePath, manifest.checksumPath);

        const manifestScratch = `${scratchPrefix}-${results.length}`;
        NodeFileSystem.rmSync(manifestScratch, { recursive: true, force: true });
        await unpackArchive(manifest.archivePath, manifestScratch);
        const manifestFolder = soleManifestFolder(manifestScratch);
        const applied = applyManifestFolder(inventoryPath, manifestFolder, warehouse);
        NodeFileSystem.rmSync(manifestScratch, { recursive: true, force: true });

        for(const perShelf of applied) {
            totalUnitsReceived += perShelf.unitsReceived;
            results.push({
                manifestArchive: NodePath.basename(manifest.archivePath),
                shelf: perShelf.shelf,
                linesParsed: perShelf.linesParsed,
                unitsReceived: perShelf.unitsReceived,
            });
            onProgress?.({
                phase: 'ApplyingManifests',
                message: `${NodePath.basename(manifest.archivePath)} -> ${perShelf.shelf}`,
                manifestsApplied: results.length,
            });
        }
    }
    return { results, totalUnitsReceived };
}
