// Typed calls to l3dp's catalog API; authentication and errors remain host-owned.
import { pluginApiPath, requestClient } from "#/api/request";
import { $t } from "#/locales";
import { previewFile, type ModelMetrics } from "../shared/model-preview-file";

export type RecordStatus = "active" | "disabled";
export interface PageResult<T> {
  items: T[];
  total: number;
}
export interface CatalogQuery {
  page?: number;
  pageSize?: number;
  keyword?: string;
  status?: string;
}
export interface Payee {
  name?: string;
  account?: string;
  note?: string;
}
export interface ShopInput {
  code: string;
  name: string;
  contactName: string;
  contactPhone: string;
  address: string;
  commissionRateBps: number;
  payee: Payee;
  status: RecordStatus;
  version: number;
}
export interface Shop extends ShopInput {
  id: number;
  qrcodeFileId: string;
  createdAt: number;
  updatedAt: number;
}
export interface FactoryInput {
  version: number;
  supportedProcessCodes: string[];
  maxConcurrentOrders: number;
  code: string;
  name: string;
  contactName: string;
  contactPhone: string;
  province: string;
  city: string;
  district: string;
  address: string;
  status: RecordStatus;
  remark: string;
}
export interface Factory extends FactoryInput {
  pendingProductionCount: number;
  producingCount: number;
  pendingShipmentCount: number;
  id: number;
  createdAt: number;
  updatedAt: number;
}
export interface MaterialInput {
  code: string;
  name: string;
  processCode: string;
  color: string;
  imageFileId: string;
  description: string;
  densityGCm3: string;
  pricePerGramFen: string;
  pricingParams: { weightFactor: string };
  sort: number;
  status: RecordStatus;
  version: number;
}
export interface Material extends MaterialInput {
  id: number;
  createdAt: number;
  updatedAt: number;
}
export interface Customer {
  nickname: string;
  registeredAt: number;
  ordersCount: number;
  paidGoodsAmountFen: number;
  lastOrderAt: number;
  id: number;
  hostUserId: string;
  shopId: number;
  shopName: string;
  boundAt: number;
  remark: string;
}
// Account details are permission-gated and loaded only for the open customer.
export interface CustomerAccount {
  mobile: string;
  wechatBound: boolean;
  maskedOpenId: string;
  wechatBoundAt: number;
  released: boolean;
  version: string;
}
export interface Member {
  id: number;
  shopId: number;
  hostUserId: string;
  status: RecordStatus;
}

// The platform sees parsing controls only; original storage paths and content digests remain private.
export interface CustomerModel {
  id: number;
  filename?: string;
  extension: string;
  sizeBytes: number;
  status: "pending" | "processing" | "ready" | "failed";
  error: string;
  version: number;
  attemptCount: number;
  sourceFailureCount: number;
  nextActionAt: number;
  createdAt: number;
  metrics?: ModelMetrics;
}

export const listCustomerModels = (
  id: number,
  params: CatalogQuery,
  signal?: AbortSignal,
) =>
  requestClient.get<PageResult<CustomerModel>>(
    printingApi(`platform/customers/${id}/models`),
    { params, signal },
  );
export const reparseCustomerModel = (model: CustomerModel) =>
  requestClient.post(printingApi(`platform/models/${model.id}/reparse`), {
    version: model.version,
  });

// Binary failures still use the host's structured error vocabulary; this request owns its inline preview error.
async function previewError(data: unknown) {
  if (data instanceof Blob) {
    try {
      const body = JSON.parse(await data.text()) as {
        messageKey?: string;
        messageParams?: Record<string, unknown>;
      };
      if (body.messageKey) {
        const localized = $t(body.messageKey, body.messageParams || {});
        if (localized && localized !== body.messageKey)
          return new Error(localized);
      }
    } catch {
      /* A transport or malformed payload is not geometry. */
    }
  }
  return new Error("模型预览暂不可用，请刷新后重试。");
}

export async function loadCustomerModelPreview(
  id: number,
  signal: AbortSignal,
) {
  let response: { data: Blob; headers: Record<string, string> };
  try {
    response = await requestClient.download(
      printingApi(`platform/models/${id}/preview`),
      {
        responseReturn: "raw",
        signal,
        timeout: 15 * 60_000,
        silentErrorMessage: true,
      },
    );
  } catch (cause) {
    throw await previewError(
      (cause as { response?: { data?: unknown } })?.response?.data,
    );
  }
  if (response.data.type.includes("json"))
    throw await previewError(response.data);
  return previewFile(
    await response.data.arrayBuffer(),
    response.headers["x-l3dp-preview-format"],
  );
}

export function printingApi(path: string) {
  return pluginApiPath("l3dp", path);
}
export const listShops = (params: CatalogQuery) =>
  requestClient.get<PageResult<Shop>>(printingApi("platform/shops"), {
    params,
  });
export const createShop = (data: ShopInput) =>
  requestClient.post<{ id: number }>(printingApi("platform/shops"), data);
export const updateShop = (id: number, data: ShopInput) =>
  requestClient.put(printingApi(`platform/shops/${id}`), data);
export const deleteShop = (id: number) =>
  requestClient.delete(printingApi(`platform/shops/${id}`));
export const getMyShop = () => requestClient.get<Shop>(printingApi("shop"));
export const listShopMembers = (id: number, params: CatalogQuery) =>
  requestClient.get<PageResult<Member>>(
    printingApi(`platform/shops/${id}/members`),
    { params },
  );
export const setShopMember = (
  id: number,
  data: Pick<Member, "hostUserId" | "status">,
) => requestClient.put(printingApi(`platform/shops/${id}/members`), data);
export const listFactories = (params: CatalogQuery) =>
  requestClient.get<PageResult<Factory>>(printingApi("platform/factories"), {
    params,
  });
export const createFactory = (data: FactoryInput) =>
  requestClient.post<{ id: number }>(printingApi("platform/factories"), data);
export const updateFactory = (id: number, data: FactoryInput) =>
  requestClient.put(printingApi(`platform/factories/${id}`), data);
export const deleteFactory = (id: number) =>
  requestClient.delete(printingApi(`platform/factories/${id}`));
export const listMaterials = (params: CatalogQuery) =>
  requestClient.get<PageResult<Material>>(printingApi("platform/materials"), {
    params,
  });
export const createMaterial = (data: MaterialInput) =>
  requestClient.post<{ id: number }>(printingApi("platform/materials"), data);
export const updateMaterial = (id: number, data: MaterialInput) =>
  requestClient.put(printingApi(`platform/materials/${id}`), data);
export const deleteMaterial = (id: number) =>
  requestClient.delete(printingApi(`platform/materials/${id}`));
export const listCustomers = (params: CatalogQuery) =>
  requestClient.get<PageResult<Customer>>(printingApi("platform/customers"), {
    params,
  });
export const getCustomerAccount = (id: number, signal: AbortSignal) =>
  requestClient.get<CustomerAccount>(
    printingApi(`platform/customers/${id}/account`),
    {
      signal,
      silentErrorMessage: true,
    },
  );
export const getCustomerOpenId = (
  id: number,
  version: string,
  signal: AbortSignal,
) =>
  requestClient.get<{ openId: string }>(
    printingApi(`platform/customers/${id}/account/openid`),
    { params: { version }, signal, silentErrorMessage: true },
  );
export const releaseCustomerAccount = (
  id: number,
  version: string,
  releaseMobile: boolean,
) =>
  requestClient.post<void>(
    printingApi(`platform/customers/${id}/account/release`),
    { version, releaseMobile },
    { silentErrorMessage: true },
  );

// Only display conversion is performed here; all payable and commission amounts come from the server.
export function fenToYuan(value: number | string) {
  const raw = String(value);
  if (!/^\d+(?:\.\d+)?$/.test(raw)) return "—";
  const [whole = "0", fraction = ""] = raw.split(".");
  const padded = whole.padStart(3, "0");
  const decimals = `${padded.slice(-2)}${fraction}`
    .replace(/0+$/, "")
    .padEnd(2, "0");
  return `${padded.slice(0, -2)}.${decimals}`;
}

export const generateShopQRCode = (id: number) =>
  requestClient.post(printingApi(`platform/shops/${id}/qrcode`));
export const downloadMyShopQRCode = () =>
  requestClient.download(printingApi("shop/qrcode"));

export interface FactorySuggestions {
  orderId: number;
  requiredProcessCodes: string[];
  reason: string;
  candidates: Array<{
    factory: Factory;
    sameCity: boolean;
    queueCount: number;
  }>;
}
export const suggestFactories = (orderId: number) =>
  requestClient.get<FactorySuggestions>(
    printingApi(`platform/orders/${orderId}/factory-suggestions`),
  );
