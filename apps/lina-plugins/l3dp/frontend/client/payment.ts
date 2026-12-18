import type { Payment, PaymentChannel, WechatCredential } from "./types";

// An unresolved attempt keeps its original channel until the server confirms it has ended.
export function pendingPaymentChannel(payment: Payment | null) {
  return payment && ["created", "waiting", "unknown"].includes(payment.status)
    ? payment.channel
    : null;
}

// Check the server's payment projection before showing a credential for this order.
export function validatePayment(
  payment: Payment,
  orderId: number,
  amountFen: number,
  channel?: PaymentChannel,
) {
  if (
    payment.orderId !== orderId ||
    !Number.isSafeInteger(payment.amountFen) ||
    payment.amountFen <= 0 ||
    payment.amountFen !== amountFen ||
    typeof payment.paymentNo !== "string" ||
    !payment.paymentNo.trim() ||
    typeof payment.sandbox !== "boolean" ||
    !["jsapi", "wx_native", "ali_wap"].includes(payment.channel) ||
    (channel && payment.channel !== channel) ||
    !["created", "waiting", "unknown", "success", "closed", "failed"].includes(
      payment.status,
    )
  )
    throw new Error("付款信息与当前订单不一致，请刷新后重试。");
}

// Never render provider HTML or follow an arbitrary URL returned as a credential.
export function paymentCredentialURL(payment: Payment) {
  if (payment.sandbox) throw new Error("沙箱／测试支付不会调起真实支付应用。");
  const value =
    payment.channel === "wx_native" ? payment.codeUrl : payment.payUrl;
  let url: URL;
  try {
    url = new URL(value || "");
  } catch {
    throw new Error("支付地址校验失败，请联系客服。");
  }
  if (
    !["wx_native", "ali_wap"].includes(payment.channel) ||
    url.username ||
    url.password ||
    url.port ||
    url.hash ||
    (payment.channel === "wx_native"
      ? url.protocol !== "weixin:" ||
        url.hostname !== "wxpay" ||
        url.pathname !== "/bizpayurl" ||
        !url.searchParams.get("pr")?.trim()
      : url.protocol !== "https:" ||
        !["openapi.alipay.com", "mapi.alipay.com"].includes(url.hostname) ||
        url.pathname !== "/gateway.do")
  )
    throw new Error("支付地址校验失败，请联系客服。");
  return url.href;
}

// An authorization state lives only in the initiating tab. The server still verifies
// ownership, exchanges the code with WeChat and calculates the payable amount.
const stateKey = "l3dp.h5.jsapi";
type PaymentIntent = {
  orderId: number;
  amountFen: number;
  appId: string;
  customerId: number;
};

export function startWechatPayment(intent: PaymentIntent) {
  const state =
    "pay" +
    Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
      b.toString(16).padStart(2, "0"),
    ).join("");
  const saved = JSON.stringify({
    ...intent,
    state,
    expires: Date.now() + 300000,
  });
  try {
    sessionStorage.setItem(stateKey, saved);
    if (sessionStorage.getItem(stateKey) !== saved) throw new Error();
  } catch {
    throw new Error("当前浏览器无法保存支付授权，请使用微信扫码支付。");
  }
  const redirect = new URL("/x/l3dp/h5", location.origin);
  redirect.searchParams.set("payOrder", String(intent.orderId));
  const target = new URL("https://open.weixin.qq.com/connect/oauth2/authorize");
  target.search = new URLSearchParams({
    appid: intent.appId,
    redirect_uri: redirect.href,
    response_type: "code",
    scope: "snsapi_base",
    state,
  }).toString();
  target.hash = "wechat_redirect";
  location.assign(target.href);
}

// Strip the short-lived code before loading any order data or changing routes.
export function takeWechatReturn() {
  const url = new URL(location.href);
  const id = url.searchParams.get("payOrder");
  if (id === null) return;
  const state = url.searchParams.get("state"),
    code = url.searchParams.get("code");
  const orderId = Number(id);
  url.searchParams.delete("payOrder");
  url.searchParams.delete("state");
  url.searchParams.delete("code");
  url.hash =
    Number.isSafeInteger(orderId) && orderId > 0
      ? "#/orders/" + orderId
      : "#/orders";
  history.replaceState(history.state, "", url);
  try {
    const saved = JSON.parse(sessionStorage.getItem(stateKey) || "null");
    if (!saved || !state || saved.state !== state || saved.orderId !== orderId)
      return { orderId };
    sessionStorage.removeItem(stateKey);
    if (code && code !== "authdeny" && saved.expires > Date.now())
      return { orderId, code, intent: saved as PaymentIntent };
  } catch {
    /* Denied storage cannot authorize a payment. */
  }
  return { orderId };
}

type WechatBridge = {
  invoke(
    method: "getBrandWCPayRequest",
    payload: WechatCredential,
    done: (result: { err_msg?: string }) => void,
  ): void;
};

// Never treat the browser's outcome as a receipt. Even "ok" requires a server lookup.
export function invokeWechat(payment: Payment, appId: string) {
  const v = payment.jsapi;
  if (
    payment.channel !== "jsapi" ||
    payment.sandbox ||
    payment.status !== "waiting" ||
    !v ||
    !appId ||
    v.appId !== appId ||
    !/^\d+$/.test(v.timeStamp) ||
    !v.nonceStr ||
    !/^prepay_id=\S+$/.test(v.package) ||
    v.signType !== "RSA" ||
    !v.paySign
  )
    throw new Error("微信支付参数不完整，请重新发起支付。");
  const { timeStamp, nonceStr, package: prepay, signType, paySign } = v;
  return new Promise<string>((resolve, reject) => {
    const current = () =>
      (window as Window & { WeixinJSBridge?: WechatBridge }).WeixinJSBridge;
    function finish(result: string) {
      clearTimeout(timeout);
      document.removeEventListener("WeixinJSBridgeReady", launch);
      if (result) resolve(result);
      else
        reject(new Error("微信支付未能调起，请在微信中重试或查询付款结果。"));
    }
    function launch() {
      const bridge = current();
      if (!bridge) return;
      clearTimeout(timeout);
      timeout = setTimeout(() => finish("unknown"), 120000);
      try {
        bridge.invoke(
          "getBrandWCPayRequest",
          { appId, timeStamp, nonceStr, package: prepay, signType, paySign },
          (r) => finish(r?.err_msg || "unknown"),
        );
      } catch {
        finish("");
      }
    }
    let timeout = setTimeout(() => finish(""), 5000);
    if (current()) launch();
    else
      document.addEventListener("WeixinJSBridgeReady", launch, { once: true });
  });
}
