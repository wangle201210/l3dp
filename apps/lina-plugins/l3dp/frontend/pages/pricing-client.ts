// Pricing policy is persisted by the official configuration owner and versioned by the business service.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";
export interface PostProcess {
  code: string;
  name: string;
  rateBps: number;
  enabled: boolean;
}
export interface ShippingRates {
  shippingFeeFen: number;
  standardFirstWeightG: number;
  standardExtraWeightG: number;
  standardExtraFeeFen: number;
  expressFirstWeightG: number;
  expressFirstFeeFen: number;
  expressExtraWeightG: number;
  expressExtraFeeFen: number;
  packagingWeightG: number;
}
export interface PricingPolicy extends ShippingRates {
  version: number;
  startFeePerPieceFen: number;
  minimumMaterialFen: number;
  expeditedRateBps: number;
  postProcesses: PostProcess[];
}
export const getPricing = () =>
  requestClient.get<PricingPolicy>(printingApi("platform/pricing"));
export const updatePricing = (policy: PricingPolicy) =>
  requestClient.put<PricingPolicy>(printingApi("platform/pricing"), policy);

// Parse decimal currency exactly; no float multiplication or silent rounding is used for saved prices.
export function yuanToFen(value: string): number | null {
  if (!/^\d{1,8}(?:\.\d{1,2})?$/.test(value)) return null;
  const [whole, fraction = ""] = value.split(".");
  const fen = BigInt(whole!) * 100n + BigInt(fraction.padEnd(2, "0"));
  return fen <= 1000000000n ? Number(fen) : null;
}

// Parse percentages as integer basis points without rounding user input.
export function percentToBps(value: string): number | null {
  if (!/^\d{1,3}(?:\.\d{1,2})?$/.test(value)) return null;
  const [whole, fraction = ""] = value.split(".");
  const bps = Number(whole) * 100 + Number(fraction.padEnd(2, "0"));
  return bps <= 10000 ? bps : null;
}
