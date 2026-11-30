// Order APIs carry server-frozen amounts and versions; merchant routes never widen their scope.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface Order {
  id: number;
  orderNo: string;
  customerId: number;
  shopId: number;
  shopName: string;
  factoryId: number;
  factoryName: string;
  status: string;
  reviewStatus: string;
  reviewNote: string;
  goodsAmountFen: number;
  paidGoodsAmountFen: number;
  shippingAmountFen: number;
  totalAmountFen: number;
  paidAmountFen: number;
  commissionRateBps: number;
  commissionAmountFen: number;
  receiver: {
    name?: string;
    phone?: string;
    province?: string;
    city?: string;
    district?: string;
    address?: string;
  };
  version: number;
  createdAt: number;
  paidAt: number;
  reviewedAt: number;
  assignedAt: number;
  productionStartedAt: number;
  productionFinishedAt: number;
  deliveredAt: number;
  completedAt: number;
  remark: string;
}
export interface OrderItem {
  id: number;
  modelId: number;
  materialId: number;
  quantity: number;
  estimatedWeightG: string;
  unitAmountFen: number;
  goodsAmountFen: number;
  material: { name?: string; color?: string; processCode?: string };
  printSpec: {
    metrics?: {
      dimensionsMm?: string[];
      volumeCm3?: string;
      unitAssumed?: boolean;
      watertight?: boolean;
    };
  };
}
export interface OrderEvent {
  type: string;
  fromStatus: string;
  toStatus: string;
  note: string;
  createdAt: number;
}
export interface OrderDetail {
  order: Order;
  items: OrderItem[];
  events: OrderEvent[];
}
export interface OrderQuery {
  page?: number;
  pageSize?: number;
  status?: string;
  keyword?: string;
  shopId?: number;
}
export const listOrders = (merchant: boolean, params: OrderQuery) =>
  requestClient.get<{ items: Order[]; total: number }>(
    printingApi(`${merchant ? "shop" : "platform"}/orders`),
    { params },
  );
export const getOrder = (merchant: boolean, id: number) =>
  requestClient.get<OrderDetail>(
    printingApi(`${merchant ? "shop" : "platform"}/orders/${id}`),
  );
export const reviewOrder = (order: Order, approved: boolean, note: string) =>
  requestClient.put(printingApi(`platform/orders/${order.id}/review`), {
    version: order.version,
    approved,
    note,
  });
export const assignFactory = (order: Order, factoryId: number, note: string) =>
  requestClient.put(printingApi(`platform/orders/${order.id}/factory`), {
    version: order.version,
    factoryId,
    note,
  });
export const progressOrder = (
  order: Order,
  status: "producing" | "pending_shipment",
) =>
  requestClient.put(printingApi(`platform/orders/${order.id}/production`), {
    version: order.version,
    status,
  });
export const completeOrder = (order: Order) =>
  requestClient.put(printingApi(`platform/orders/${order.id}/completion`), {
    version: order.version,
  });

export async function downloadOrderModel(orderId: number, itemId: number) {
  const response = await requestClient.download<{
    data: Blob;
    headers: Record<string, string>;
  }>(printingApi(`platform/orders/${orderId}/items/${itemId}/model`), {
    responseReturn: "raw",
  });
  if (!response.data.size || response.data.type.includes("application/json"))
    throw new Error("模型原件暂时不可下载");
  const filename =
    response.headers["content-disposition"]?.match(
      /filename="?([^";]+)"?/i,
    )?.[1] || `model-${itemId}`;
  return { data: response.data, filename };
}
