// Lay out a concert program, one page per performance. A single shared document gains each page
// (`document.addPage`, a sink by its collection-building prefix), and the same document is handed to
// the await that embeds the performer's portrait. The body reads back what it fills, so the pages
// are built in order.
interface PageInterface {
    drawRectangle(options: { x: number; y: number; width: number; height: number }): void;
}
interface ProgramDocumentInterface {
    addPage(size: [number, number]): PageInterface;
}
interface PerformanceInterface {
    portrait: string | null;
}
declare function embedPerformerPortrait(document: ProgramDocumentInterface, portrait: string | null): Promise<{ width: number } | null>;
declare function drawPerformance(page: PageInterface, performance: PerformanceInterface, portrait: { width: number } | null): void;

export async function renderProgramPages(document: ProgramDocumentInterface, performances: PerformanceInterface[]): Promise<void> {
    for(const performance of performances) {
        const page = document.addPage([1240, 1754]);
        page.drawRectangle({ x: 0, y: 0, width: 1240, height: 1754 });
        const portrait = await embedPerformerPortrait(document, performance.portrait);
        drawPerformance(page, performance, portrait);
    }
}
