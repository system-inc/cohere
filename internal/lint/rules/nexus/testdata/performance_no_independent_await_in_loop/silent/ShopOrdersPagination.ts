// Page through a shop's orders. Each request's `after` cursor comes from the last order of the page
// before it, and `moreAvailable` decides whether there is another page at all, so no page can be
// asked for until the previous one has answered. The loop is a `while`, which the rule never takes.
interface ShopOrderInterface {
    id: string;
}
interface ShopOrderPageInterface {
    orders: ShopOrderInterface[];
    moreAvailable: boolean;
}
declare function request(apiToken: string, method: string, path: string): Promise<unknown>;

export async function listOrders(apiToken: string, endpoint: string, parameters = {}): Promise<ShopOrderInterface[]> {
    const allOrders: ShopOrderInterface[] = [];
    let moreAvailable = true;
    let after: string | null = null;

    while(moreAvailable) {
        const queryParameters: Record<string, string> = { pageSize: '100', ...parameters };
        if(after) queryParameters.after = after;
        const query = new URLSearchParams(queryParameters).toString();
        const page = (await request(apiToken, 'GET', `${endpoint}?${query}`)) as unknown as ShopOrderPageInterface;
        allOrders.push(...page.orders);
        moreAvailable = page.moreAvailable;
        if(page.orders.length > 0) {
            const lastOrder = page.orders[page.orders.length - 1];
            if(lastOrder) {
                after = lastOrder.id;
            }
        }
    }
    return allOrders;
}
