// Operating facts come from bounded server aggregates; no mock KPIs are used.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface OperatingMetrics {
  orderCount: number;
  receivedAmountFen: number;
  refundedAmountFen: number;
  paidGoodsAmountFen: number;
  commissionAmountFen: number;
}
export interface OperatingSnapshot {
  generatedAt: number;
  timeZone: string;
  today: OperatingMetrics;
  last7Days: OperatingMetrics;
  daily: Array<OperatingMetrics & { date: string }>;
  pending: {
    review: number;
    production: number;
    producing: number;
    shipment: number;
    completion: number;
    payout: number;
    payoutAmountFen: number;
  };
  recentOrders: Array<{
    id: number;
    orderNo: string;
    status: string;
    totalAmountFen: number;
    createdAt: number;
  }>;
  processes: Array<{ code: string; itemCount: number; quantity: number }>;
  otherProcessItems: number;
}
export const getOperatingSnapshot = (merchant = false) =>
  requestClient.get<OperatingSnapshot>(
    printingApi(`${merchant ? "shop" : "platform"}/insights`),
  );
