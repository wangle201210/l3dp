// Public HTTP projections only. IDs and amounts always come from the server.
import type { ModelMetrics } from "../shared/model-preview-file";

export interface Session {
  accessToken: string;
  refreshToken: string;
}
export interface Profile {
  id: number;
  username: string;
  nickname: string;
}
export interface Registration {
  customerId: number;
  registeredAt: number;
  shopId: number;
  boundAt: number;
}
export interface Page<T> {
  items: T[];
  total: number;
}
export interface Address {
  id: number;
  digest: string;
  receiverName: string;
  receiverPhone: string;
  province: string;
  city: string;
  district: string;
  address: string;
  isDefault: boolean;
}
export interface Material {
  id: number;
  version: number;
  name: string;
  processCode: string;
  color: string;
  description: string;
  densityGCm3: string;
  pricePerGramFen: string;
}
export type MaterialLabel = Pick<
  Material,
  "id" | "name" | "color" | "processCode" | "version"
>;
export interface Model {
  id: number;
  version: number;
  filename?: string;
  fileId: string;
  // One uploaded source is at most 100MiB; distinct selected sources still total at most 500MiB per order.
  sizeBytes: number;
  extension: string;
  status: string;
  error: string;
  createdAt: number;
  metrics: ModelMetrics;
}
export interface Policy {
  version: number;
  packagingWeightG: number;
  startFeePerPieceFen: number;
  minimumMaterialFen: number;
  expeditedRateBps: number;
  postProcesses: Array<{ code: string; name: string; rateBps: number }>;
}
interface ServiceSnapshot {
  basePrintingFen: number;
  expedited: boolean;
  expeditedRateBps: number;
  postProcessFen: number;
  postProcesses: Array<{
    code: string;
    name: string;
    rateBps: number;
    amountFen: number;
  }>;
}
export interface QuoteItem {
  modelId: number;
  printSpec?: { metrics?: ModelMetrics };
  materialId: number;
  quantity: number;
  estimatedWeightG: string;
  unitAmountFen: number;
  goodsAmountFen: number;
  materialSnapshot: Pick<
    Material,
    "name" | "color" | "processCode" | "version"
  >;
  pricingSnapshot: {
    policyVersion: number;
    postProcesses: Array<{ code: string; name: string }>;
  };
}
export type ShippingProduct = "2" | "1";
interface ShippingSnapshot {
  shippingProduct: ShippingProduct;
  packagingWeightG: number;
  shippingWeightG: number;
  shippingExtraUnits: number;
}
export interface Quotation {
  quoteDigest: string;
  items: QuoteItem[];
  goodsAmountFen: number;
  shippingAmountFen: number;
  rushAmountFen: number;
  totalAmountFen: number;
  sourceSizeBytes: number;
  pricingSnapshot: ShippingSnapshot &
    ServiceSnapshot & {
      policyVersion: number;
      startFeeFen?: number;
      materialGoodsAmountFen?: number;
    };
}
// Only the original order request can be replayed. No contact details or model files are needed.
export interface CheckoutRequest {
  painting?: boolean;
  paintingFileIds?: string[];
  idempotencyKey: string;
  quoteDigest: string;
  addressId: number;
  addressDigest: string;
  expedited: boolean;
  shippingProduct: ShippingProduct;
  remark: string;
  goodsAmountFen: number;
  shippingAmountFen: number;
  rushAmountFen: number;
  totalAmountFen: number;
  items: Array<
    Pick<
      QuoteItem,
      "modelId" | "materialId" | "quantity" | "unitAmountFen" | "goodsAmountFen"
    > & {
      postProcessCodes: string[];
    }
  >;
}
export interface Order {
  painting: boolean;
  paintingAmountFen: number;
  paintingImageCount: number;
  id: number;
  orderNo: string;
  shopName: string;
  factoryName: string;
  status: string;
  reviewStatus: string;
  reviewNote: string;
  totalAmountFen: number;
  goodsAmountFen: number;
  shippingAmountFen: number;
  rushAmountFen: number;
  paidAmountFen: number;
  createdAt: number;
  expectedShipAt?: number;
  paymentExpiresAt: number;
  paidAt: number;
  deliveredAt: number;
  completedAt: number;
  version: number;
  quantity: number;
  estimatedWeightG: string;
  materialNames: string[];
  processCodes: string[];
  remark: string;
  receiver: {
    name: string;
    phone: string;
    province: string;
    city: string;
    district: string;
    address: string;
  };
  feesSnapshot: Partial<ShippingSnapshot & ServiceSnapshot> & {
    startFeeFen?: number;
  };
}
export interface OrderDetail {
  afterSaleDeadline?: number;
  afterSaleTicketId?: number;
  jsapiAppId?: string;
  order: Order;
  hasReview: boolean;
  items: Array<{
    availableQuantity: number;
    reprintAvailable: boolean;
    id: number;
    modelId: number;
    modelFilename?: string;
    quantity: number;
    estimatedWeightG: string;
    unitAmountFen: number;
    goodsAmountFen: number;
    material: { name?: string; color?: string; processCode?: string };
    postProcesses: QuoteItem["pricingSnapshot"]["postProcesses"];
    printSpec: { dimensionsMm?: string[]; volumeCm3?: string };
  }>;
  events: Array<{
    type: string;
    toStatus: string;
    note: string;
    createdAt: number;
  }>;
}
export interface OrderPage extends Page<Order> {
  filteredTotal: number;
  statusCounts: Array<{ status: string; count: number }>;
}
export type PaymentChannel = "jsapi" | "wx_native" | "ali_wap";
export type PaymentStatus =
  | "created"
  | "waiting"
  | "unknown"
  | "success"
  | "closed"
  | "failed";
export interface WechatCredential {
  appId: string;
  timeStamp: string;
  nonceStr: string;
  package: string;
  signType: "RSA";
  paySign: string;
}
export interface Payment {
  jsapi?: WechatCredential;
  id: number;
  paymentNo: string;
  orderId: number;
  status: PaymentStatus;
  channel: PaymentChannel;
  amountFen: number;
  paidAt: number;
  sandbox: boolean;
  codeUrl?: string;
  payUrl?: string;
}
export interface Shipment {
  shipment: { trackingNo: string; status: string; deliveredAt: number };
  events: Array<{ type: string; at: number; description: string }>;
}
export interface Ticket {
  reprintShipmentRevision?: string;
  afterSaleType?: "reprint";
  afterSaleState?:
    | "pending"
    | "approved"
    | "ready"
    | "done"
    | "stopped"
    | "rejected";
  afterSaleItems?: Array<{
    orderItemId: number;
    modelId: number;
    materialName: string;
    modelFilename?: string;
    quantity: number;
  }>;
  id: number;
  ticketNo: string;
  title: string;
  status: string;
  orderId: number;
  orderNo: string;
  kind: string;
  resolution: string;
  createdAt: number;
}
export interface TicketDetail {
  ticket: Ticket;
  messages: Array<{
    id: number;
    senderType: string;
    content: string;
    createdAt: number;
  }>;
  nextBeforeId: number;
}
export interface Notice {
  id: number;
  title: string;
  content: string;
  updatedAt: number;
}
