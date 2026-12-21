// Order APIs carry server-frozen amounts and versions; merchant routes never widen their scope.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

// Frozen checkout charges are displayed from the order, never from current configuration.
export interface OrderFeesSnapshot {
  shippingProduct?: string;
  shippingWeightG?: number;
  packagingWeightG?: number;
  shippingExtraUnits?: number;
  policyVersion: number;
  expedited: boolean;
  basePrintingFen?: number;
  expeditedRateBps?: number;
  postProcesses?: Array<{
    code: string;
    name: string;
    rateBps: number;
    amountFen: number;
  }>;
  materialGoodsAmountFen: number;
  startFeeFen: number;
  postProcessFen: number;
  shippingAmountFen: number;
  rushAmountFen: number;
  goodsAmountFen: number;
  totalAmountFen: number;
}

export interface Order {
  id: number;
  orderNo: string;
  customerId: number;
  customerUsername?: string;
  shopId: number;
  shopName: string;
  factoryId: number;
  factoryName: string;
  status: string;
  reviewStatus: string;
  reviewNote: string;
  painting: boolean;
  paintingAmountFen: number;
  paintingImageCount: number;
  goodsAmountFen: number;
  paidGoodsAmountFen: number;
  shippingAmountFen: number;
  rushAmountFen: number;
  feesSnapshot: OrderFeesSnapshot;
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
  expectedShipAt?: number;
  deliveredAt: number;
  completedAt: number;
  remark: string;
  itemCount: number;
  quantity: number;
  estimatedWeightG: string;
  processCodes: string[];
  materialNames: string[];
  hasUnread: boolean;
  customerActivityVersion: number;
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
  postProcesses: Array<{ code: string; name: string }>;
  printSpec: {
    metrics?: {
      dimensionsMm?: string[];
      volumeCm3?: string;
      estimated?: boolean;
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
  customerId?: number;
  factoryId?: number;
  createdFrom?: number;
  createdTo?: number;
  processCodes?: string[];
}
export interface OrderPage {
  items: Order[];
  total: number;
  filteredTotal: number;
  statusCounts: Array<{ status: string; count: number; hasUnread: boolean }>;
  hasUnread?: boolean;
}
export const listOrders = (merchant: boolean, params: OrderQuery) =>
  requestClient.get<OrderPage>(
    printingApi(`${merchant ? "shop" : "platform"}/orders`),
    { params, paramsSerializer: "brackets" },
  );

export async function exportOrders(params: OrderQuery) {
  const response = await requestClient.download<{
    data: Blob;
    headers: Record<string, string>;
  }>(printingApi("platform/orders/export"), {
    params,
    paramsSerializer: "brackets",
    responseReturn: "raw",
  });
  if (!response.data.size || response.data.type.includes("application/json"))
    throw new Error("订单导出失败，请缩小筛选范围或检查权限");
  const filename =
    response.headers["content-disposition"]?.match(
      /filename="?([^";]+)"?/i,
    )?.[1] || "printing-orders.csv";
  return { data: response.data, filename };
}
export const getOrder = (merchant: boolean, id: number, signal?: AbortSignal) =>
  requestClient.get<OrderDetail>(
    printingApi(`${merchant ? "shop" : "platform"}/orders/${id}`),
    { signal, silentErrorMessage: true },
  );
// The summary is global to the current server-owned role/shop scope, independent of list filters.
export const getUnreadOrders = (merchant: boolean, signal?: AbortSignal) =>
  requestClient.get<{ hasUnread: boolean }>(
    printingApi(`${merchant ? "shop" : "platform"}/orders/unread`),
    { signal, silentErrorMessage: true },
  );
// Acknowledge only the activity version actually displayed; later customer events remain unread on the server.
export const markOrderRead = (
  merchant: boolean,
  id: number,
  activityVersion: number,
  signal?: AbortSignal,
) =>
  requestClient.put(
    printingApi(`${merchant ? "shop" : "platform"}/orders/${id}/read`),
    { activityVersion },
    { signal, silentErrorMessage: true },
  );
// This is a Beijing dispatch deadline, independent of carrier pickup and delivery facts.
export const setExpectedShipment = (order: Order, expectedShipAt: number) =>
  requestClient.put<void>(
    printingApi(`platform/orders/${order.id}/expected-shipment`),
    {
      version: order.version,
      expectedShipAt,
    },
  );
export const reviewOrder = (order: Order, approved: boolean, note: string) =>
  requestClient.put(printingApi(`platform/orders/${order.id}/review`), {
    version: order.version,
    approved,
    note,
  });
export const quotePainting = (order: Order, amountFen: number) =>
  requestClient.put(printingApi(`platform/orders/${order.id}/painting-quote`), {
    version: order.version,
    amountFen,
  });
export async function getPaintingImage(
  orderId: number,
  index: number,
  signal: AbortSignal,
) {
  const blob = await requestClient.download<Blob>(
    printingApi(`platform/orders/${orderId}/painting-images/${index}`),
    { signal, silentErrorMessage: true },
  );
  if (
    !(blob instanceof Blob) ||
    !["image/png", "image/jpeg"].includes(blob.type.split(";")[0] || "") ||
    !blob.size ||
    blob.size > 5 * 1024 * 1024
  )
    throw new Error("上色效果图读取失败");
  return blob;
}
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

export interface OrderRefund {
  orderId: number;
  refundNo: string;
  status: "pending" | "processing" | "unknown" | "failed" | "success";
  amountFen: number;
  reason: string;
  error: string;
  resolutionRefundNo: string;
  version: number;
}
export const getOrderRefund = (orderId: number) =>
  requestClient.get<OrderRefund>(
    printingApi(`platform/orders/${orderId}/refund`),
    { silentErrorMessage: true },
  );
export const reconcileOrderRefund = (
  orderId: number,
  version: number,
  refundNo: string,
) =>
  requestClient.post(
    printingApi(`platform/orders/${orderId}/refund/reconciliation`),
    { version, refundNo },
  );
