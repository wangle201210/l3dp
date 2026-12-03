// Official menu sync upserts resources; each merchant role must explicitly grant both groups and all five pages.
export const merchantMenuPaths = [
  "/l3dp-shop-business",
  "/l3dp-my-shop",
  "/l3dp/shop/orders",
  "/l3dp/shop/settlements",
  "/l3dp/shop",
  "/l3dp/shop/qrcode",
  "/l3dp/shop/notices",
] as const;
export interface MerchantMenuNode {
  id: number;
  path: string;
  children?: MerchantMenuNode[];
}
export function merchantMenuIds(nodes: MerchantMenuNode[]): number[] {
  const all = nodes.flatMap(function flatten(node): MerchantMenuNode[] {
    return [node, ...(node.children || []).flatMap(flatten)];
  });
  return merchantMenuPaths.map((path) => {
    const matches = all.filter((node) => node.path === path);
    if (matches.length !== 1)
      throw new Error(
        `Expected one merchant menu for ${path}, found ${matches.length}`,
      );
    return matches[0]!.id;
  });
}
