// Material alternatives are individual quote lines, never an order total. Match server-owned identities and quantity before displaying money.
import type { Quotation, QuoteItem } from "../types";

export interface MaterialQuoteSelection {
  modelId: number;
  materialId: number;
  quantity: number;
}
export const materialPriceKey = (modelId: number, materialId: number) =>
  `${modelId}:${materialId}`;

export function indexMaterialPrices(
  quote: Quotation,
  inputs: MaterialQuoteSelection[],
): Record<string, QuoteItem> {
  if (
    !inputs.length ||
    inputs.length > 100 ||
    quote.items.length !== inputs.length
  )
    throw new Error("材料报价不完整，请重试");
  const expected = new Map(
    inputs.map((input) => [
      materialPriceKey(input.modelId, input.materialId),
      input,
    ]),
  );
  if (expected.size !== inputs.length) throw new Error("材料报价参数重复");
  const result: Record<string, QuoteItem> = {};
  for (const item of quote.items) {
    const key = materialPriceKey(item.modelId, item.materialId),
      input = expected.get(key);
    if (
      !input ||
      input.quantity !== item.quantity ||
      result[key] ||
      !Number.isSafeInteger(item.goodsAmountFen) ||
      item.goodsAmountFen < 0
    )
      throw new Error("材料报价已变化，请重新获取");
    result[key] = item;
  }
  return result;
}

// Preserve actual process codes. An SLS material is never relabelled as SLM.
export function materialProcessTitle(code: string, fallback: string) {
  return (
    (
      {
        fdm: "FDM · 熔融沉积",
        sla: "SLA · 光固化",
        slm: "SLM · 金属激光熔化",
      } as Record<string, string>
    )[code.toLowerCase()] ||
    fallback ||
    code
  );
}
