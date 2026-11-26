// An async generator that walks a photo album page by page. The outer loop is a `while (true)`
// whose cursor comes from the page just read, and the inner for-of over one page holds no await,
// only a yield that hands each photo out in order. Neither loop is a candidate.
interface PhotoAlbumPageInterface<ItemType> {
    items?: ItemType[];
    moreAvailable?: boolean;
    lastId?: string;
}
interface PhotoAlbumPaginateOptionsInterface {
    after?: string;
    limit?: number;
    order?: string;
    filters?: Record<string, string>;
    accessToken?: string;
}
declare function photoAlbumRequest<ResponseType>(
    path: string,
    options: { method: string; query: Record<string, unknown>; accessToken?: string },
): Promise<ResponseType>;

export async function* paginatePhotos<ItemType>(
    path: string,
    options: PhotoAlbumPaginateOptionsInterface = {},
): AsyncGenerator<ItemType, void, void> {
    let cursor: string | undefined = options.after;
    const pageLimit = options.limit;

    while(true) {
        const query: Record<string, string | number | boolean | undefined | null> = {
            ...(options.filters ?? {}),
        };
        if(pageLimit !== undefined) query['limit'] = pageLimit;
        if(options.order !== undefined) query['order'] = options.order;
        if(cursor !== undefined) query['after'] = cursor;

        const response = await photoAlbumRequest<PhotoAlbumPageInterface<ItemType>>(path, {
            method: 'GET',
            query,
            accessToken: options.accessToken,
        });

        const items = response.items ?? [];
        for(const item of items) {
            yield item;
        }

        if(response.moreAvailable === false) return;
        if(response.moreAvailable === undefined) {
            if(pageLimit === undefined) return;
            if(items.length < pageLimit) return;
        }

        if(!response.lastId) return;
        cursor = response.lastId;
    }
}
