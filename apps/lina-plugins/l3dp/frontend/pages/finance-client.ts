// Settlement totals are server snapshots; the client only formats them for display.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface Statement {
  id: number;
  settlementNo: string;
  shopId: number;
  periodStart: string;
  periodEnd: string;
  cutoffAt: number;
  orderCount: number;
  paidGoodsAmountFen: number;
  commissionAmountFen: number;
  status: string;
  payee: { name?: string; account?: string; note?: string };
  paidAt: number;
  paymentReference: string;
  version: number;
}
export interface StatementItem {
  orderId: number;
  orderNo: string;
  completedAt: number;
  paidGoodsAmountFen: number;
  commissionRateBps: number;
  commissionAmountFen: number;
}
export interface StatementDetail {
  statement: Statement;
  items: StatementItem[];
  total: number;
}
export function listStatements(
  merchant: boolean,
  page: number,
  pageSize: number,
) {
  return requestClient.get<{ items: Statement[]; total: number }>(
    printingApi(merchant ? "shop/settlements" : "platform/settlements"),
    { params: { page, pageSize } },
  );
}
export function statementDetail(
  merchant: boolean,
  id: number,
  page: number,
  pageSize: number,
) {
  return requestClient.get<StatementDetail>(
    printingApi(`${merchant ? "shop" : "platform"}/settlements/${id}`),
    { params: { page, pageSize } },
  );
}
export const generateStatement = (shopId: number, periodStart?: string) =>
  requestClient.post<Statement>(printingApi("platform/settlements"), {
    shopId,
    periodStart,
  });
export const payStatement = (statement: Statement, paymentReference: string) =>
  requestClient.put(
    printingApi(`platform/settlements/${statement.id}/payment`),
    { version: statement.version, paymentReference },
  );
export const confirmStatement = (id: number) =>
  requestClient.put(printingApi(`shop/settlements/${id}/confirmation`));
