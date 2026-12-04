import type { Payment, PaymentChannel } from "./types";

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
    !["wx_native", "ali_wap"].includes(payment.channel) ||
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
