// WeChat verifies the document URL without the hash. iOS may retain the original
// document URL after the login or shop query is removed via replaceState.
import { account, api, path, request, session, wechat } from "./client";
import type { Address } from "./types";

type Contact = Omit<Address, "id" | "digest" | "isDefault">;
type Signature = {
  appId: string;
  timestamp: number;
  nonceStr: string;
  signature: string;
};
type ShareCard = { title: string; link: string; imgUrl: string; desc?: string };
type SDKFailure = { errMsg?: string };
type WechatSDK = {
  updateAppMessageShareData?(card: ShareCard): void;
  updateTimelineShareData?(card: ShareCard): void;
  config(options: Signature & { debug: false; jsApiList: string[] }): void;
  ready(callback: () => void): void;
  error(callback: (error?: SDKFailure) => void): void;
  checkJsApi?(options: {
    jsApiList: string[];
    complete: (
      result: SDKFailure & { checkResult?: { openAddress?: boolean } },
    ) => void;
  }): void;
  openAddress(options: {
    success: (value: Record<string, unknown>) => void;
    cancel: () => void;
    fail: (error?: SDKFailure) => void;
  }): void;
};

const entry = location.href.split("#")[0];
const ios = /iPhone|iPad|iPod/i.test(navigator.userAgent);
let loading: Promise<WechatSDK> | undefined;
let lastSDK: WechatSDK | undefined;
let sdkConfigPromise: Promise<WechatSDK> | undefined;
let configured:
  | {
      pageUrl: string;
      address: boolean;
      revision: number;
      result: Promise<WechatSDK>;
    }
  | undefined;
const shareAPIs = ["updateAppMessageShareData", "updateTimelineShareData"];

// Only fixed messages reach the editor. Never display raw SDK errors or signed URLs.
export class WechatAddressError extends Error {}
function addressFailure(error?: SDKFailure, configuring = false) {
  const reason = String(error?.errMsg || "")
    .toLowerCase()
    .replace(/_/g, " ");
  if (reason.includes("invalid url domain"))
    return new WechatAddressError(
      "微信未授权当前网页域名，请手动填写地址并联系客服。",
    );
  if (reason.includes("invalid signature"))
    return new WechatAddressError(
      "微信网页签名验证失败，请重新打开页面或手动填写地址。",
    );
  if (
    /permission denied|access denied|no permission|unauthorized|auth error/.test(
      reason,
    )
  )
    return new WechatAddressError(
      "微信未授权使用收货地址，请手动填写或联系客服。",
    );
  if (/not support|unsupported|function not exist/.test(reason))
    return new WechatAddressError(
      "当前微信版本不支持导入收货地址，请手动填写。",
    );
  return new WechatAddressError(
    configuring
      ? "微信网页验证未完成，请重新打开页面或手动填写地址。"
      : "暂时无法导入微信地址，请手动填写或重试。",
  );
}

// Share the public entry only. Never forward handoff codes, payment data, private routes or a previous tab's shop.
function setShareCard(wx: WechatSDK) {
  const link = new URL("/x/l3dp/h5", location.origin);
  const shops = new URL(entry).searchParams.getAll("shopCode");
  if (shops.length === 1 && /^[A-Za-z0-9_-]{1,32}$/.test(shops[0])) {
    link.searchParams.set("shopCode", shops[0]);
  }
  const card = {
    title: document.title,
    link: link.href,
    imgUrl: new URL("/x/l3dp/h5-share.png", location.origin).href,
  };
  // WeChat reserves a text block beside the thumbnail even when the description is empty.
  wx.updateAppMessageShareData?.({
    ...card,
    desc: "上传模型，在线选材。\n实时报价，顺丰配送。",
  });
  wx.updateTimelineShareData?.(card);
}

// Load a single copy of the official SDK, only inside WeChat.
function sdk() {
  const read = () => (window as Window & { wx?: WechatSDK }).wx;
  const existing = read();
  if (existing?.config) return Promise.resolve(existing);
  if (loading) return loading;
  const pending = new Promise<WechatSDK>((resolve, reject) => {
    const script = document.createElement("script");
    const timer = window.setTimeout(fail, 8000);
    function fail() {
      window.clearTimeout(timer);
      script.remove();
      reject(
        new WechatAddressError(
          "微信组件加载失败，请检查网络后重试或手动填写地址。",
        ),
      );
    }
    script.referrerPolicy = "no-referrer";
    script.src = "https://res.wx.qq.com/open/js/jweixin-1.6.0.js";
    script.onload = () => {
      const wx = read();
      if (!wx?.config) return fail();
      window.clearTimeout(timer);
      resolve(wx);
    };
    script.onerror = fail;
    document.head.appendChild(script);
  });
  loading = pending;
  pending.catch(() => {
    if (loading === pending) loading = undefined;
  });
  return pending;
}

async function initialize(pageUrl: string, address: boolean, revision: number) {
  const controller = new AbortController();
  const timeout = window.setTimeout(() => controller.abort(), 10000);
  try {
    const options = {
      method: "POST",
      body: { pageUrl },
      signal: controller.signal,
    };
    const signature = await (
      address
        ? api<Signature>("customer/wechat/address-signatures", options)
        : request<Signature>(
            path("auth/wechat/share-signatures"),
            options,
            false,
          )
    ).catch(() => {
      throw new WechatAddressError(
        "未能获取微信网页签名，请重试或手动填写地址。",
      );
    });
    const wx = await sdk();
    if (revision !== account.revision) throw new Error("Session changed");
    await new Promise<void>((resolve, reject) => {
      const fail = (error?: SDKFailure) => reject(addressFailure(error, true));
      lastSDK = wx;
      wx.error(fail);
      wx.config({
        ...signature,
        timestamp: Math.floor(signature.timestamp / 1000),
        debug: false,
        jsApiList: address ? [...shareAPIs, "openAddress"] : [...shareAPIs],
      });
      wx.ready(resolve);
    });
    if (revision !== account.revision) throw new Error("Session changed");
    try {
      setShareCard(wx);
    } catch {}
    return wx;
  } finally {
    window.clearTimeout(timeout);
  }
}

// Serialize wx.config calls. A public share signature cannot replace customer authentication.
function configure(address: boolean) {
  const pageUrl = ios ? entry : location.href.split("#")[0];
  const revision = account.revision;
  if (
    configured?.pageUrl === pageUrl &&
    configured.revision === revision &&
    (!address || configured.address)
  )
    return configured.result;
  if (
    configured?.pageUrl === pageUrl &&
    configured.revision === revision &&
    !address
  )
    return configured.result;
  if (sdkConfigPromise) {
    const result = sdkConfigPromise.then(() =>
      initialize(pageUrl, address, revision),
    );
    configured = { pageUrl, address, revision, result };
    return result;
  }
  const result = initialize(pageUrl, address, revision);
  sdkConfigPromise = result;
  configured = { pageUrl, address, revision, result };
  result
    .finally(() => {
      if (sdkConfigPromise === result) sdkConfigPromise = undefined;
    })
    .catch(() => {});
  result.catch(() => {
    if (configured?.result === result) configured = undefined;
  });
  return result;
}

export function prepareWechatShare() {
  if (!wechat || location.pathname !== "/x/l3dp/h5") return;
  // JS-SDK 1.6 keeps its ready flag after the first config. Configure both
  // capabilities together for a customer, before the address button is used.
  // Guests only ever request the public share signature.
  const revision = account.revision;
  const customer = !!session.value && !!account.profile;
  void configure(customer).catch(() => {
    if (customer && revision === account.revision && !configured)
      void configure(false).catch(() => undefined);
  });
}

// Only the selected address is returned to the active editor. No API write or local persistence.
export async function chooseWechatAddress(
  signal: AbortSignal,
): Promise<Contact | null> {
  if (signal.aborted) return null;
  if (!wechat || !session.value || !account.profile)
    throw new WechatAddressError("请在微信内重新登录后导入地址。");
  const revision = account.revision;
  const wx = await configure(true);
  if (
    signal.aborted ||
    revision !== account.revision ||
    !session.value ||
    !account.profile
  )
    return null;
  if (typeof wx.openAddress !== "function")
    throw addressFailure({ errMsg: "unsupported" });
  return new Promise((resolve, reject) => {
    const timer = window.setTimeout(() => {
      clear();
      reject(new WechatAddressError("微信地址选择超时，请重试或手动填写。"));
    }, 120000);
    function clear() {
      window.clearTimeout(timer);
      signal.removeEventListener("abort", cancel);
    }
    function cancel() {
      clear();
      resolve(null);
    }
    function fail(error?: SDKFailure) {
      if (
        configured?.revision === revision &&
        /invalid signature|auth error|auth_error/i.test(error?.errMsg || "")
      )
        configured = undefined;
      clear();
      reject(addressFailure(error));
    }
    signal.addEventListener("abort", cancel, { once: true });
    try {
      wx.openAddress({
        cancel,
        fail,
        success(data) {
          if (signal.aborted || revision !== account.revision) return cancel();
          const text = (key: string) =>
            typeof data?.[key] === "string" ? data[key].trim() : "";
          const phone = text("telNumber")
            .replace(/[\s-]/g, "")
            .replace(/^(?:\+86|0086)(?=1\d{10}$)/, "");
          const contact = {
            receiverName: text("userName"),
            receiverPhone: phone,
            province: text("provinceName"),
            city: text("cityName"),
            district: text("countryName") || text("countyName"),
            address: text("detailInfo"),
          };
          if (
            !contact.receiverName ||
            !phone ||
            !contact.province ||
            !contact.city ||
            !contact.address
          ) {
            clear();
            return reject(
              new WechatAddressError(
                "微信返回的地址信息不完整，请检查微信收货地址或手动填写。",
              ),
            );
          }
          clear();
          resolve(contact);
        },
      });
    } catch {
      fail();
    }
  });
}
