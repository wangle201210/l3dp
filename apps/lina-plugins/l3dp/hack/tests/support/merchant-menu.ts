// Merchant roles grant four flat business pages; profile includes the shop QR publication.
export const merchantMenuPaths = [
  "/l3dp/shop",
  "/l3dp/shop/orders",
  "/l3dp/shop/settlements",
  "/l3dp/shop/notices",
] as const;
export interface MerchantMenuNode {
  id: number;
  path: string;
  parentId?: number;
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
