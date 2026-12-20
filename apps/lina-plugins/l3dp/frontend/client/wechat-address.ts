// WeChat verifies the document URL without the hash. iOS may retain the original
// document URL after the login or shop query is removed via replaceState.
import { api } from "./client";
import type { Address } from "./types";

type Contact = Omit<Address, "id" | "digest" | "isDefault">;
type Signature = {
  appId: string;
  timestamp: number;
  nonceStr: string;
  signature: string;
};
type WechatSDK = {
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
let configured: { pageUrl: string; result: Promise<WechatSDK> } | undefined;

// Never load a third-party script during login, checkout or manual address entry.
function sdk() {
  const read = () => (window as Window & { wx?: WechatSDK }).wx;
  const existing = read();
  if (existing?.openAddress) return Promise.resolve(existing);
  if (loading) return loading;
  const pending = new Promise<WechatSDK>((resolve, reject) => {
    const script = document.createElement("script");
    const timer = window.setTimeout(fail, 8000);
    function fail() {
      window.clearTimeout(timer);
      script.remove();
      reject(new Error("微信地址组件未加载"));
    }
    script.referrerPolicy = "no-referrer";
    script.src = "https://res.wx.qq.com/open/js/jweixin-1.6.0.js";
    script.onload = () => {
      const wx = read();
      if (!wx?.openAddress) return fail();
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

async function initialize(pageUrl: string) {
  const controller = new AbortController();
  const timeout = window.setTimeout(() => controller.abort(), 10000);
  try {
    const [wx, signature] = await Promise.all([
      sdk(),
      api<Signature>("customer/wechat/address-signatures", {
        method: "POST",
        body: { pageUrl },
        signal: controller.signal,
      }),
    ]);
    await new Promise<void>((resolve, reject) => {
      const fail = () => reject(new Error("微信地址授权未完成"));
      controller.signal.addEventListener("abort", fail, { once: true });
      if (controller.signal.aborted) return fail();
      wx.error(fail);
      wx.config({
        ...signature,
        timestamp: Math.floor(signature.timestamp / 1000),
        debug: false,
        jsApiList: ["openAddress"],
      });
      wx.ready(resolve);
    });
    return wx;
  } finally {
    window.clearTimeout(timeout);
  }
}

// Only the selected address is returned to the active editor. No API write or local persistence.
export async function chooseWechatAddress(
  signal: AbortSignal,
): Promise<Contact | null> {
  const pageUrl = ios ? entry : location.href.split("#")[0];
  if (configured?.pageUrl !== pageUrl) {
    const result = initialize(pageUrl);
    configured = { pageUrl, result };
    result.catch(() => {
      if (configured?.result === result) configured = undefined;
    });
  }
  const wx = await configured.result;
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
