// WeChat verifies the document URL without the hash. iOS may retain the original
// document URL after the login or shop query is removed via replaceState.
import { api, path, request, wechat } from "./client";
import type { Address } from "./types";

type Contact = Omit<Address, "id" | "digest" | "isDefault">;
type Signature = {
  appId: string;
  timestamp: number;
  nonceStr: string;
  signature: string;
};
type ShareCard = { title: string; link: string; imgUrl: string; desc?: string };
type WechatSDK = {
  updateAppMessageShareData?(card: ShareCard): void;
  updateTimelineShareData?(card: ShareCard): void;
  config(options: Signature & { debug: false; jsApiList: string[] }): void;
  ready(callback: () => void): void;
  error(callback: () => void): void;
  openAddress(options: {
    success: (value: Record<string, unknown>) => void;
    cancel: () => void;
    fail: () => void;
  }): void;
};

const entry = location.href.split("#")[0];
const ios = /iPhone|iPad|iPod/i.test(navigator.userAgent);
let loading: Promise<WechatSDK> | undefined;
let configured:
  | { pageUrl: string; address: boolean; result: Promise<WechatSDK> }
  | undefined;
const shareAPIs = ["updateAppMessageShareData", "updateTimelineShareData"];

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
      reject(new Error("微信组件未加载"));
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

async function initialize(pageUrl: string, address: boolean) {
  const controller = new AbortController();
  const timeout = window.setTimeout(() => controller.abort(), 10000);
  try {
    const options = {
      method: "POST",
      body: { pageUrl },
      signal: controller.signal,
    };
    const signature = await (address
      ? api<Signature>("customer/wechat/address-signatures", options)
      : request<Signature>(
          path("auth/wechat/share-signatures"),
          options,
          false,
        ));
    const wx = await sdk();
    await new Promise<void>((resolve, reject) => {
      const fail = () => reject(new Error("微信地址授权未完成"));
      controller.signal.addEventListener("abort", fail, { once: true });
      if (controller.signal.aborted) return fail();
      wx.error(fail);
      wx.config({
        ...signature,
        timestamp: Math.floor(signature.timestamp / 1000),
        debug: false,
        jsApiList: address ? [...shareAPIs, "openAddress"] : [...shareAPIs],
      });
      wx.ready(resolve);
    });
    try {
      setShareCard(wx);
    } catch {
      // Unsupported sharing must not prevent a customer from using the address picker.
    }
    return wx;
  } finally {
    window.clearTimeout(timeout);
  }
}

// Serialize wx.config calls. A public share signature cannot replace customer authentication.
function configure(address: boolean) {
  const pageUrl = ios ? entry : location.href.split("#")[0];
  if (configured?.pageUrl === pageUrl && (!address || configured.address))
    return configured.result;
  const previous = configured?.result;
  const result = previous
    ? previous.catch(() => undefined).then(() => initialize(pageUrl, address))
    : initialize(pageUrl, address);
  configured = { pageUrl, address, result };
  result.catch(() => {
    if (configured?.result === result) configured = undefined;
  });
  return result;
}

export function prepareWechatShare() {
  if (!wechat || location.pathname !== "/x/l3dp/h5") return;
  // Sharing is optional. No login prompt, page error or automatic address selection.
  void configure(false).catch(() => undefined);
}

// Only the selected address is returned to the active editor. No API write or local persistence.
export async function chooseWechatAddress(
  signal: AbortSignal,
): Promise<Contact | null> {
  const wx = await configure(true);
  if (signal.aborted) return null;
  return new Promise((resolve, reject) => {
    const timer = window.setTimeout(fail, 120000);
    function clear() {
      window.clearTimeout(timer);
      signal.removeEventListener("abort", cancel);
    }
    function cancel() {
      clear();
      resolve(null);
    }
    function fail() {
      clear();
      reject(new Error("未能使用微信地址"));
    }
    signal.addEventListener("abort", cancel, { once: true });
    try {
      wx.openAddress({
        cancel,
        fail,
        success(data) {
          if (signal.aborted) return cancel();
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
          )
            return fail();
          clear();
          resolve(contact);
        },
      });
    } catch {
      fail();
    }
  });
}
