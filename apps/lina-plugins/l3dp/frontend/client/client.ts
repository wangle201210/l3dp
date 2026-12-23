import { forgetPreview } from "./preview-cache";
import { reactive, ref } from "vue";
import { previewTooLargeMessage } from "../shared/model-preview-file";
import type { CheckoutRequest, Profile, Registration, Session } from "./types";

// H5 uses the host's unique username for password login. Delivery contacts are independent.
export const mobilePattern = /^1[3-9]\d{9}$/;

export function profileNickname(profile: Profile | null) {
  const nickname = profile?.nickname?.trim();
  if (nickname && nickname !== profile?.username) return nickname;
  const username = profile?.username || "";
  return mobilePattern.test(username) || /^oidc-[a-f0-9]{16}/.test(username)
    ? ""
    : username;
}

export async function phoneLogin(
  phone: string,
  password: string,
  registration?: { email: string; nickname: string },
) {
  if (!mobilePattern.test(phone)) throw new Error("请输入正确的11位手机号");
  const credentials = { username: phone, password };
  if (registration) {
    // Host registration trims passwords, while password login compares the original input.
    if (password.trim() !== password)
      throw new Error("密码开头和结尾不能有空格。");
    await request(
      "/api/v1/auth/register",
      {
        method: "POST",
        body: {
          ...credentials,
          email: registration.email.trim(),
          nickname: registration.nickname.trim() || `用户${phone.slice(-4)}`,
        },
      },
      false,
    );
  }
  return request<Session>(
    "/api/v1/auth/login",
    { method: "POST", body: { ...credentials, clientType: "mobile" } },
    false,
  );
}

const sessionKey = "l3dp.h5.session";
// This temporary queue belongs to one host login until its profile identifies the customer.
type StoredSession = Session & { unverifiedScans?: string[] };
function readSession(): StoredSession | null {
  try {
    const value = JSON.parse(localStorage.getItem(sessionKey) || "null");
    return value &&
      typeof value.accessToken === "string" &&
      value.accessToken &&
      typeof value.refreshToken === "string"
      ? value
      : null;
  } catch {
    return null;
  }
}
function persistSession(value: Session | null, previous?: Session | null) {
  try {
    // A delayed refresh/logout from another page must not overwrite its newer login.
    const stored = readSession();
    if (previous && stored?.refreshToken !== previous.refreshToken) return;
    if (value) {
      const renewed =
        previous && stored?.unverifiedScans
          ? { ...value, unverifiedScans: stored.unverifiedScans }
          : value;
      localStorage.setItem(sessionKey, JSON.stringify(renewed));
    } else localStorage.removeItem(sessionKey);
  } catch {
    // Storage-disabled browsers may still use the current login in memory.
  }
}
export const session = ref<Session | null>(readSession());
export const account = reactive<{
  profile: Profile | null;
  registration: Registration | null;
  shopName: string;
  revision: number;
}>({ profile: null, registration: null, shopName: "", revision: 0 });

// Some webviews reject access to sessionStorage itself. Keep every access inside the guard.
function readTabItem(key: string) {
  try {
    return sessionStorage.getItem(key) || "";
  } catch {
    return "";
  }
}

function writeTabItem(key: string, value: string) {
  try {
    sessionStorage.setItem(key, value);
  } catch {
    // The active page still owns its scan, pending submission and payment numbers.
  }
}

function clearTabItem(key: string) {
  try {
    sessionStorage.removeItem(key);
  } catch {
    // A browser can deny deletion independently of replacing the value.
    writeTabItem(key, "");
  }
}

// One unresolved request per tab. Keep only the order POST fields, never the address book or login tokens.
const checkoutStorageKey = "l3dp.h5.pendingCheckout";
// Undefined means never loaded. Null prevents a failed deletion from reviving a settled request.
let pendingCheckout:
  | { owner: string; body: CheckoutRequest }
  | null
  | undefined;

export function customerOwner() {
  const user = account.profile?.id,
    customer = account.registration?.customerId;
  return session.value && user && customer && account.registration?.registeredAt
    ? `${user}:${customer}`
    : "";
}

// Reference images remain separate from model uploads and are never stored in the checkout retry payload.
export const paintingImageLimit = 3;
export function paintingImageIssue(
  file: Pick<File, "name" | "size">,
  count: number,
) {
  if (count >= paintingImageLimit) return "最多上传3张效果图";
  if (!/\.(png|jpe?g)$/i.test(file.name)) return "请选择 JPG 或 PNG 效果图";
  if (file.size <= 0 || file.size > 5 * 1024 * 1024)
    return "效果图不能为空，且每张不能超过5MB";
  return "";
}

export function rememberCheckout(body: CheckoutRequest) {
  const owner = customerOwner();
  if (!owner) throw new ShopBindingError("请重新登录确认下单账号。");
  pendingCheckout = { owner, body };
  writeTabItem(checkoutStorageKey, JSON.stringify(pendingCheckout));
}

export function resumeCheckout(): CheckoutRequest | null {
  const owner = customerOwner();
  if (!owner) return null;
  try {
    if (pendingCheckout === undefined) {
      const saved = readTabItem(checkoutStorageKey);
      if (!saved) return null;
      pendingCheckout = JSON.parse(saved);
    }
  } catch {
    return null;
  }
  const body = pendingCheckout?.body;
  if (
    pendingCheckout?.owner !== owner ||
    !body?.idempotencyKey ||
    !Array.isArray(body.items) ||
    !body.items.length
  )
    return null;
  return body;
}

export function forgetCheckout(key?: string) {
  if (key && pendingCheckout?.body?.idempotencyKey !== key) return;
  pendingCheckout = null;
  clearTabItem(checkoutStorageKey);
}

// Only a lookup reference survives navigation. Payment and order status always come from the server.
const paymentNumbers = new Map<number, string>();
export function rememberPaymentNumber(orderId: number, number: string) {
  paymentNumbers.set(orderId, number);
  const owner = customerOwner();
  if (owner) writeTabItem(`l3dp.h5.payment.${owner}.${orderId}`, number);
}

export function paymentNumber(orderId: number) {
  const active = paymentNumbers.get(orderId);
  if (active) return active;
  const owner = customerOwner();
  const stored = owner && readTabItem(`l3dp.h5.payment.${owner}.${orderId}`);
  if (stored) paymentNumbers.set(orderId, stored);
  return stored;
}

// Optional owner visibility is read from the host's public runtime-state projection.
export const capabilities = reactive({ notices: false, loaded: false });
let capabilitiesLoading = false;
export async function loadCapabilities() {
  if (capabilitiesLoading) return;
  capabilitiesLoading = true;
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 8000);
  try {
    const result = await request<{
      list: Array<{
        id: string;
        installed: number | string | boolean;
        enabled: number | string | boolean;
        runtimeState?: string;
      }>;
    }>("/api/v1/plugins/dynamic", { signal: controller.signal }, false);
    const owner = result.list.find(
      (item) => item.id === "linapro-content-notice",
    );
    const enabled = (flag: unknown) =>
      flag === 1 || flag === "1" || flag === true;
    capabilities.notices =
      !!owner &&
      enabled(owner.installed) &&
      enabled(owner.enabled) &&
      (!owner.runtimeState || owner.runtimeState === "normal");
  } catch {
    capabilities.notices = false;
  } finally {
    clearTimeout(timeout);
    capabilities.loaded = true;
    capabilitiesLoading = false;
  }
}
export const wechat = /MicroMessenger/i.test(navigator.userAgent);
const scanKey = "l3dp.h5.shopCode";
let landingScan =
  new URL(location.href).searchParams.get("shopCode") || readTabItem(scanKey);
export const pendingShopCode = ref(landingScan);
if (landingScan) writeTabItem(scanKey, landingScan);
// Keep the remaining codes on this page if this browser refuses a storage write.
let pendingScans: string[] = [];
let scanStarted = false;
const invalidShopCodeNotice =
  "商户码无效或门店已停用，请重新扫描有效的门店码。";
export const path = (part: string) => `/x/l3dp/api/v1/${part}`;
export function saveSession(value: Session | null) {
  // Explicit login, logout and expiry start a new identity. Token renewal keeps the same login.
  forgetPreview(customerOwner());
  forgetCheckout();
  paymentNumbers.clear();
  // Leave verified retries with their owner. A pre-login scan still belongs to this login flow.
  if ((account.profile || scanStarted) && pendingShopCode.value) {
    clearScanEntry(landingScan || pendingShopCode.value);
    pendingShopCode.value = "";
    pendingScans = [];
  }
  scanStarted = false;
  const previous = session.value;
  session.value = value;
  persistSession(value, value ? undefined : previous);
  account.profile = null;
  account.registration = null;
  account.shopName = "";
  account.revision++;
}

// Expiration during the first profile read leaves the landing scan with this
// sign-in flow. An explicit logout still discards the page's pending scan.
function expireSession() {
  if (!account.profile) scanStarted = false;
  saveSession(null);
}

export class RequestError extends Error {
  constructor(
    message: string,
    public status: number,
    public code: number,
    public errorCode = "",
    public messageParams: Record<string, unknown> = {},
  ) {
    super(message);
  }
}
// This Chinese-only client projects the printing owner's stable business codes without adding a translation subsystem.
const printingErrors: Record<string, string> = {
  AUTH_INVALID_CREDENTIALS: "手机号或密码错误。",
  AUTH_USER_DISABLED: "账号已停用，请联系客服。",
  AUTH_TOKEN_INVALID: "登录已过期，请重新登录。",
  AUTH_TENANT_UNAVAILABLE: "当前账号暂时无法登录，请联系客服。",
  AUTH_IP_BLACKLISTED: "当前网络无法登录，请联系客服。",
  AUTH_REGISTER_DISABLED: "暂未开放注册，请联系客服。",
  AUTH_REGISTER_RATE_LIMITED: "注册过于频繁，请稍后重试。",
  AUTH_REGISTER_USERNAME_EXISTS: "该手机号已注册，请直接登录。",
  AUTH_REGISTER_EMAIL_EXISTS: "该邮箱已被使用，请更换邮箱。",
  L3DP_INVALID: "提交内容有误，请检查后重试。",
  L3DP_DENIED: "无权访问此资源。",
  L3DP_NOT_FOUND: "未找到可访问的记录，请刷新后重试。",
  L3DP_CONFLICT: "内容已更新或当前状态不支持此操作，请刷新后重试。",
  L3DP_PAYMENT_CHANNEL_CONFLICT:
    "当前订单已有未结束的支付，请继续原支付方式，或先查询付款结果。关闭支付窗口不会关闭支付单。",
  L3DP_DATABASE: "数据处理暂未完成，请稍后重试。",
  L3DP_UNAVAILABLE: "服务暂未配置或暂时不可用，请稍后重试或联系客服。",
  L3DP_REGISTRATION_REQUIRED: "请先确认打印业务注册，再上传模型或下单。",
  L3DP_MODEL_IN_USE: "模型关联了未结束的订单或未关闭的工单，暂时无法删除。",
  L3DP_MODEL_TOO_SMALL: "模型过小，请核对文件单位和尺寸后重新上传。",
  L3DP_MODEL_SOURCE_MISSING:
    "模型原件不可用，请重新上传相同文件。若仍无法下单，请联系客服。",
  L3DP_ZERO_QUOTE: "订单应付金额为零，请核对模型、材料或联系平台确认计价。",
  L3DP_ADDRESS_CHANGED: "收货信息已变更，请重新确认地址后再下单。",
  L3DP_PREVIEW_TOO_LARGE: previewTooLargeMessage,
  L3DP_PREVIEW_BUSY: "模型预览正在准备中，请稍后重试。",
};
let refreshing: Promise<void> | null = null;
async function refresh() {
  if (!refreshing) {
    const original = session.value;
    refreshing = (async () => {
      try {
        const result = await request<Session>(
          "/api/v1/auth/refresh",
          {
            method: "POST",
            body: { refreshToken: original?.refreshToken },
          },
          false,
          false,
        );
        if (session.value !== original)
          throw new RequestError("登录状态已变化，请重新操作。", 0, -1);
        if (
          typeof result?.accessToken !== "string" ||
          !result.accessToken ||
          typeof result.refreshToken !== "string" ||
          !result.refreshToken
        )
          throw new RequestError(
            "响应未完整收到，请重试本次操作，或查询订单确认结果。",
            0,
            -1,
          );
        session.value = result;
        persistSession(result, original);
      } catch (error) {
        // Only the host's definitive rejection ends the login. Network/5xx failures remain retryable.
        if (
          session.value === original &&
          error instanceof RequestError &&
          (error.status === 401 ||
            [
              "AUTH_TOKEN_INVALID",
              "AUTH_USER_DISABLED",
              "AUTH_TENANT_UNAVAILABLE",
            ].includes(error.errorCode))
        )
          expireSession();
        throw error;
      } finally {
        refreshing = null;
      }
    })();
  }
  return refreshing;
}
type Options = Omit<RequestInit, "body"> & {
  body?: unknown;
  responseReturn?: "response";
  onUploadProgress?: (percent: number) => void;
};
// Fetch has no upload progress events. Use the browser transport only for opted-in multipart uploads,
// then return a Response so authentication, refresh and business errors keep one shared path.
function uploadResponse(
  url: string,
  options: Options,
  headers: Headers,
  onProgress: (percent: number) => void,
): Promise<Response> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    const signal = options.signal;
    const abort = () => xhr.abort();
    const cleanup = () => signal?.removeEventListener("abort", abort);
    if (signal?.aborted) {
      reject(new DOMException("Aborted", "AbortError"));
      return;
    }
    xhr.open(options.method || "POST", url, true);
    xhr.responseType = "arraybuffer";
    xhr.withCredentials = options.credentials === "include";
    headers.forEach((value, name) => xhr.setRequestHeader(name, value));
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable && event.total > 0)
        onProgress(
          Math.max(
            0,
            Math.min(99, Math.floor((event.loaded / event.total) * 100)),
          ),
        );
    };
    xhr.onload = () => {
      cleanup();
      try {
        const responseHeaders = new Headers();
        for (const line of xhr
          .getAllResponseHeaders()
          .trim()
          .split(/[\r\n]+/)) {
          const separator = line.indexOf(":");
          if (separator > 0)
            responseHeaders.append(
              line.slice(0, separator),
              line.slice(separator + 1).trim(),
            );
        }
        resolve(
          new Response(
            [204, 205, 304].includes(xhr.status) ? null : xhr.response,
            {
              status: xhr.status,
              statusText: xhr.statusText,
              headers: responseHeaders,
            },
          ),
        );
      } catch (error) {
        reject(error);
      }
    };
    xhr.onerror = () => {
      cleanup();
      reject(new TypeError("Upload network error"));
    };
    xhr.onabort = () => {
      cleanup();
      reject(new DOMException("Aborted", "AbortError"));
    };
    signal?.addEventListener("abort", abort, { once: true });
    try {
      onProgress(0);
      xhr.send(options.body as FormData);
    } catch (error) {
      cleanup();
      reject(error);
    }
  });
}
export async function request<T>(
  url: string,
  options: Options = {},
  auth = true,
  retry = true,
): Promise<T> {
  // Check again on a 401 retry: another tab may have scanned while the token was refreshing.
  if (options.method === "POST" && url === path("customer/orders"))
    checkOrderBinding();
  const original = session.value;
  const { responseReturn, onUploadProgress, ...fetchOptions } = options;
  const headers = new Headers(options.headers);
  if (!headers.has("Accept-Language")) headers.set("Accept-Language", "zh-CN");
  if (auth && original)
    headers.set("Authorization", `Bearer ${original.accessToken}`);
  const multipart = options.body instanceof FormData;
  if (options.body !== undefined && !multipart)
    headers.set("Content-Type", "application/json");
  let response: Response;
  try {
    response =
      multipart && onUploadProgress
        ? await uploadResponse(url, options, headers, onUploadProgress)
        : await fetch(url, {
            ...fetchOptions,
            headers,
            body:
              options.body === undefined
                ? undefined
                : multipart
                  ? (options.body as FormData)
                  : JSON.stringify(options.body),
          });
  } catch {
    throw new RequestError(
      "网络连接中断，请稍后重试；订单与付款结果请以查询为准。",
      0,
      -1,
    );
  }
  if (response.status === 401 && auth && session.value !== original) {
    // Another request may already have renewed this same host session.
    if (
      retry &&
      original?.refreshToken &&
      session.value?.refreshToken === original.refreshToken
    )
      return request<T>(url, options, auth, false);
    throw new RequestError("登录状态已变化，请重新操作。", 0, -1);
  }
  if (response.status === 401 && auth && retry && original?.refreshToken) {
    await refresh();
    return request<T>(url, options, auth, false);
  }
  // The host returns a plain-text 401. Expiry is authoritative even when no JSON envelope is present.
  if (response.status === 401 && auth) {
    if (session.value === original) expireSession();
    throw new RequestError("登录已过期，请重新登录。", 401, 401);
  }
  if (
    responseReturn === "response" &&
    (response.ok ||
      (response.status === 304 && headers.has("If-None-Match"))) &&
    !response.headers.get("Content-Type")?.includes("json")
  )
    return response as T;
  let data;
  try {
    data = await response.json();
  } catch {
    if (response.status === 401)
      throw new RequestError("登录已过期，请重新登录。", 401, 401);
    throw new RequestError(
      "响应未完整收到，请重试本次操作，或查询订单确认结果。",
      0,
      -1,
    );
  }
  if (!data || typeof data.code !== "number")
    throw new RequestError(
      "暂未收到有效结果，请重试本次操作，或查询订单确认。",
      0,
      -1,
    );
  if (!response.ok || !data || data.code !== 0) {
    // Unstructured host auth errors can contain SQL and credential material.
    // Only trusted local text and stable codes may leave the auth request boundary.
    const code = typeof data.errorCode === "string" ? data.errorCode : "";
    const known = Object.prototype.hasOwnProperty.call(printingErrors, code)
      ? printingErrors[code]
      : undefined;
    if (
      url.startsWith("/api/v1/auth/") ||
      url === "/x/linapro-extlogin-core/api/v1/handoff/exchange"
    ) {
      const fallback =
        url === "/api/v1/auth/register"
          ? "注册失败，请换个手机号或联系客服。"
          : "登录未成功，请稍后重试或联系客服。";
      throw new RequestError(
        known || fallback,
        response.status,
        data.code,
        /^[A-Z][A-Z0-9_]{1,79}$/.test(code) ? code : "",
      );
    }
    throw new RequestError(
      known || data?.message || `请求未完成（${response.status}）`,
      response.status,
      data?.code ?? -1,
      code,
      data?.messageParams &&
        typeof data.messageParams === "object" &&
        !Array.isArray(data.messageParams)
        ? data.messageParams
        : {},
    );
  }
  return data.data as T;
}
export function api<T>(part: string, options?: Options) {
  return request<T>(path(part), options);
}
export function query(values: Record<string, unknown>) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(values)) {
    if (Array.isArray(value))
      value.forEach((item) => params.append(`${key}[]`, String(item)));
    else if (value !== undefined && value !== "")
      params.set(key, String(value));
  }
  return params.toString();
}
// Confirmation also freezes a direct customer with no shop.
function attributionFixed(registration: Registration | null) {
  return (
    !!registration && (registration.shopId > 0 || registration.registeredAt > 0)
  );
}

// A failed account read cannot distinguish a direct customer from a saved scan.
export function shopBindingPending() {
  if (attributionFixed(account.registration)) return false;
  return !account.profile || !account.registration || !!pendingShopCode.value;
}

export class ShopBindingError extends Error {}

function checkOrderBinding() {
  if (attributionFixed(account.registration)) return;
  const id = account.profile?.id;
  if (shopBindingPending() || !id || !Number.isSafeInteger(id))
    throw new ShopBindingError("尚未确认门店归属，请先重新确认。");
  // Keep an open quote intact. Only the tab handling the scan owns its retry.
  let saved: boolean;
  try {
    saved =
      !!localStorage.getItem(`l3dp.h5.shopCode.${id}`) ||
      loginScans().length > 0;
  } catch {
    // Browsers without persistent storage retain the current page's scan guard.
    return;
  }
  if (saved)
    throw new ShopBindingError("尚未确认门店归属，请在扫码页面确认后重试。");
}

// A previously unconfirmed scan has priority, but a new scan must survive its rejection.
function savedShopCodes(key: string): string[] {
  const raw = localStorage.getItem(key);
  if (!raw) return [];
  if (raw.startsWith("[")) {
    try {
      const codes: unknown = JSON.parse(raw);
      if (
        Array.isArray(codes) &&
        codes.length &&
        codes.every((code) => typeof code === "string" && code)
      )
        return codes;
    } catch {
      // A damaged entry will be discarded by the normal format check.
    }
  }
  return [raw];
}

function saveShopCodes(key: string, codes: string[]) {
  if (!codes.length) localStorage.removeItem(key);
  else localStorage.setItem(key, JSON.stringify(codes));
}

// Read the shared login at the time of each check, including before a 401 replay.
function loginScans(stored = readSession()) {
  if (
    !stored ||
    stored.refreshToken !== session.value?.refreshToken ||
    !Array.isArray(stored.unverifiedScans)
  )
    return [];
  return stored.unverifiedScans.filter(
    (code) => typeof code === "string" && code,
  );
}

// A second checkout may already be open. Publish the scan before either profile request can fail.
function stageShopScan() {
  const scan = pendingShopCode.value;
  if (!scan || !session.value) return;
  scanStarted = true;
  try {
    const stored = readSession();
    if (!stored || stored.refreshToken !== session.value.refreshToken) return;
    const codes = [...new Set([...loginScans(stored), scan])];
    localStorage.setItem(
      sessionKey,
      JSON.stringify({ ...stored, unverifiedScans: codes }),
    );
  } catch {
    // The current tab still has the scan in memory and in the landing URL.
  }
}

// Registration may not exist yet. Use the authenticated host ID, never a token or a shared customer ID of 0.
function resumeShopBinding(profile: Profile) {
  if (!Number.isSafeInteger(profile.id) || profile.id <= 0) return;
  const key = `l3dp.h5.shopCode.${profile.id}`;
  const scan = pendingShopCode.value;
  try {
    const saved = savedShopCodes(key);
    const incoming = scan ? [scan, ...pendingScans] : [];
    const stored = readSession();
    const staged = loginScans(stored);
    const codes = [...new Set([...saved, ...staged, ...incoming])];
    pendingShopCode.value = codes[0] || "";
    pendingScans = codes.slice(1);
    if (codes.length > saved.length) saveShopCodes(key, codes);
    if (stored && staged.length) {
      delete stored.unverifiedScans;
      localStorage.setItem(sessionKey, JSON.stringify(stored));
    }
    if (scan) clearScanEntry(scan);
  } catch {
    // Storage may be unavailable. Do not discard the incoming URL or page entry.
  }
}

export async function loadAccount() {
  const revision = account.revision;
  stageShopScan();
  const [, registration] = await Promise.all([
    request<Profile>("/api/v1/user/profile").then((profile) => {
      if (account.revision !== revision) return;
      // Recheck on session restore as well as OAuth returns, before any shop attribution.
      if (!mobilePattern.test(profile.username)) {
        expireSession();
        throw new Error("请重新登录微信并绑定手机号，或使用手机号登录。");
      }
      account.profile = profile;
      // Retain the retry even if the parallel registration read fails.
      resumeShopBinding(profile);
    }),
    api<Registration>("customer/registration"),
  ]);
  if (account.revision !== revision) return;
  account.registration = registration;
  // Bound retries per load. Further scans stay pending and keep checkout blocked.
  for (let attempt = 0; pendingShopCode.value && attempt < 2; attempt++) {
    if (attributionFixed(registration)) {
      clearShopCode(pendingShopCode.value, true);
      return;
    }
    if (discardMalformedShopCode()) {
      if (pendingShopCode.value) continue;
      return invalidShopCodeNotice;
    }
    const shopCode = pendingShopCode.value;
    let bound: { shopId: number; shopName: string };
    try {
      bound = await api("customer/shop", {
        method: "PUT",
        body: { shopCode },
      });
    } catch (error) {
      if (account.revision !== revision) return;
      if (
        error instanceof RequestError &&
        ["L3DP_NOT_FOUND", "L3DP_INVALID"].includes(error.errorCode)
      ) {
        clearShopCode(shopCode);
        if (pendingShopCode.value) continue;
        return invalidShopCodeNotice;
      }
      // Transport/authentication failures leave the original attribution intent available for retry.
      throw error;
    }
    if (account.revision !== revision) return;
    // A concurrent registration can win the row lock and keep this customer direct.
    const confirmed = await api<Registration>("customer/registration");
    if (account.revision !== revision) return;
    if (!attributionFixed(confirmed) || confirmed.shopId !== bound?.shopId)
      throw new Error("尚未确认门店归属，请先重新确认。");
    account.shopName = confirmed.shopId ? bound.shopName : "";
    account.registration = confirmed;
    clearShopCode(shopCode, true);
    return;
  }
  if (pendingShopCode.value) return "尚未确认门店归属，请先重新确认。";
}

// Match the catalog owner's alphabet before either binding or OAuth DTO validation can reject the scan.
function discardMalformedShopCode() {
  const shopCode = pendingShopCode.value;
  if (shopCode && !/^[A-Za-z0-9_-]{1,32}$/.test(shopCode)) {
    clearShopCode(shopCode);
    return invalidShopCodeNotice;
  }
  return "";
}

// Keep only a short-lived, local destination. An OAuth return cannot choose an external URL.
const wechatDestination = "l3dp.h5.wechatDestination";
export function takeWechatDestination() {
  const saved = readTabItem(wechatDestination);
  clearTabItem(wechatDestination);
  const [expires, route, extra] = saved.split(":");
  return route &&
    extra === undefined &&
    Number(expires) > Date.now() &&
    /^(?:quote|mine|profile|address|notices|orders(?:\/[1-9]\d{0,18}|\?status=[a-z_]{1,40})?|support(?:\?orderId=[1-9]\d{0,18})?)$/.test(
      route,
    )
    ? route
    : "home";
}

// An invalid scan must not prevent a new customer from reaching the existing WeChat authorization flow.
export function wechatAuthorizationURL(profile = false) {
  discardMalformedShopCode();
  const destination = location.hash.replace(/^#\/?/, "");
  if (!profile && destination.length <= 100)
    writeTabItem(wechatDestination, `${Date.now() + 600000}:${destination}`);
  else if (!profile) clearTabItem(wechatDestination);
  const params = new URLSearchParams(
    pendingShopCode.value ? { shopCode: pendingShopCode.value } : {},
  );
  if (profile) params.set("profile", "true");
  return `${path("auth/wechat/authorize")}?${params}`;
}

function clearShopCode(shopCode: string, bound = false) {
  let codes = bound ? [] : pendingScans;
  if (account.profile?.id) {
    const key = `l3dp.h5.shopCode.${account.profile.id}`;
    try {
      if (!bound) {
        const remaining = savedShopCodes(key).filter(
          (code) => code !== shopCode,
        );
        codes = [...new Set([...remaining, ...codes])];
      }
      saveShopCodes(key, codes);
    } catch {
      // The server's permanent binding takes precedence on the next load.
    }
  }
  if (pendingShopCode.value === shopCode) {
    pendingShopCode.value = codes[0] || "";
    pendingScans = codes.slice(1);
  }
  const scan = bound && landingScan;
  clearScanEntry(scan || shopCode);
}

// Remove only the handled code, retaining unrelated query parameters, history state and fragment navigation.
function clearScanEntry(shopCode: string) {
  if (landingScan === shopCode) {
    landingScan = "";
    clearTabItem(scanKey);
  }
  const url = new URL(location.href);
  if (url.searchParams.get("shopCode") === shopCode) {
    url.searchParams.delete("shopCode");
    history.replaceState(history.state, "", url);
  }
}

// Account attribution and dictionaries are independent: a bad scan cannot prevent status labels from loading.
export async function ready() {
  const [accountResult, dictionaryResult] = await Promise.allSettled([
    loadAccount(),
    loadDictionaries(),
  ]);
  if (accountResult.status === "rejected") throw accountResult.reason;
  if (accountResult.value) return accountResult.value;
  if (dictionaryResult.status === "rejected")
    return "状态名称加载失败，请刷新重试。";
  return "";
}
export const dictionaries = reactive<Record<string, Record<string, string>>>(
  {},
);
export async function loadDictionaries(
  types = [
    "l3dp_order_status",
    "l3dp_parse_status",
    "l3dp_print_process",
    "l3dp_ticket_status",
    "l3dp_order_event",
    "l3dp_shipment_status",
    "l3dp_sf_product",
  ],
) {
  await Promise.all(
    types.map(async (type) => {
      const result = await request<{
        list: Array<{ value: string; label: string }>;
      }>(`/api/v1/dict/data/type/${type}`);
      dictionaries[type] = Object.fromEntries(
        (result.list || []).map((item) => [item.value, item.label]),
      );
    }),
  );
}
export const label = (type: string, value: string) =>
  dictionaries[`l3dp_${type === "model_status" ? "parse_status" : type}`]?.[
    value
  ] || value;
// Historical orders received a fixed shipping fee without a selected SF service.
export function shippingLabel(product?: string) {
  if (!product) return "顺丰配送";
  return (
    dictionaries.l3dp_sf_product?.[product] ||
    (product === "1" ? "顺丰特快" : product === "2" ? "顺丰标快" : "顺丰配送")
  );
}
// Only format policy rates. All rounded charge amounts come from the order snapshot.
export const money = (fen = 0) => `¥${(fen / 100).toFixed(2)}`;
// Material prices are exact decimal fen per gram, distinct from integer-fen order totals.
export function unitPrice(fen: string) {
  const [whole = "0", fraction = ""] = fen.split(".");
  const digits = whole.padStart(3, "0");
  const yuan = digits.slice(0, -2).replace(/^0+(?=\d)/, "");
  const decimals = (digits.slice(-2) + fraction)
    .replace(/0+$/, "")
    .padEnd(2, "0");
  return `¥${yuan}.${decimals}`;
}
export const date = (ms: number) =>
  ms
    ? new Intl.DateTimeFormat("zh-CN", {
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        hour12: false,
      }).format(ms)
    : "—";
export const key = () => crypto.randomUUID();
export function go(route: string) {
  location.hash = `/${route}`;
}
export function errorText(error: unknown) {
  return error instanceof Error ? error.message : "操作未完成，请稍后重试。";
}
