import { test, expect } from "@host-tests/fixtures/auth";
import { L3dpClientPage } from "../pages/l3dp-client";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
} from "../support/l3dp-client-fixture";
import type { OrderDetail, Payment } from "../../../frontend/client/types";

// Only the payment HTTP projection is controlled here. The account and unpaid order are real,
// but no payment provider is called and a projected success never changes persisted money.
async function unpaidOrder(fixture: ClientFixture, suffix: string) {
  const actor = await fixture.actor(suffix),
    customer = await fixture.register(actor),
    material = await fixture.material(),
    id = fixture.commercialOrder(
      customer.customerId,
      suffix,
      "pending_payment",
      material.id,
      0,
    ),
    detail = await clientSuccess<OrderDetail>(
      actor.api.get(clientPath(`customer/orders/${id}`)),
    );
  const payment: Payment = {
    id: 1,
    paymentNo: `UI_ONLY_NOT_A_TRANSACTION_${fixture.stamp}`,
    orderId: id,
    channel: "wx_native",
    status: "waiting",
    amountFen: detail.order.totalAmountFen,
    paidAt: 0,
    sandbox: false,
    codeUrl: `weixin://wxpay/bizpayurl?pr=UI_ONLY_NOT_PAYABLE_${fixture.stamp}`,
  };
  return { actor, id, detail, payment };
}

async function expectUnpaid(value: Awaited<ReturnType<typeof unpaidOrder>>) {
  const persisted = await clientSuccess<OrderDetail>(
    value.actor.api.get(clientPath(`customer/orders/${value.id}`)),
  );
  expect(persisted.order.status).toBe("pending_payment");
  expect(persisted.order.paidAmountFen).toBe(0);
  expect(persisted.order.totalAmountFen).toBe(value.payment.amountFen);
}

test.describe("TC-24 三润支付页面契约（受控HTTP投影，非真实资金联调）", () => {
  test("TC-24a~c: 禁用会话存储仍可微信扫码，校验金额和地址，二维码不推进订单，未知和关闭均只读查询", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    try {
      const own = await unpaidOrder(fixture, "wxpay"),
        ui = new L3dpClientPage(page),
        createdChannels: string[] = [];
      // Deny access before the H5 module loads, including the initial landing scan read.
      await page.addInitScript(() => {
        Object.defineProperty(window, "sessionStorage", {
          configurable: true,
          get() {
            throw new DOMException("Unavailable", "SecurityError");
          },
        });
      });
      let projection: Payment = {
          ...own.payment,
          amountFen: own.payment.amountFen + 1,
        },
        queriedStatus: Payment["status"] = "unknown",
        queries = 0;
      await page.route(
        (url) =>
          url.pathname === clientPath(`customer/orders/${own.id}/payment`),
        async (route) => {
          expect(route.request().method()).toBe("POST");
          createdChannels.push(route.request().postDataJSON().channel);
          await route.fulfill({ json: { code: 0, data: projection } });
        },
      );
      await page.route(
        (url) =>
          url.pathname ===
          clientPath(`customer/payments/${own.payment.paymentNo}`),
        async (route) => {
          expect(route.request().method()).toBe("GET");
          queries++;
          await route.fulfill({
            json: {
              code: 0,
              data: { ...own.payment, status: queriedStatus, codeUrl: "" },
            },
          });
        },
      );
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(own.actor.username, own.actor.password);
      await ui.orderDirect(own.id);
      await ui.openPayment();
      await expect(ui.item("payment-wx-native")).toHaveText("微信扫码支付");
      await expect(ui.item("payment-ali-wap")).toHaveCount(0);
      await expect(ui.item("payment-amount")).toHaveText("¥12.34");
      expect(createdChannels).toEqual([]);
      await ui.capture(fixture.image("sanrun-wechat-only"));
      await ui.payChannel("wx_native");
      await expect(ui.item("payment-error")).toHaveText(
        "付款信息与当前订单不一致，请刷新后重试。",
      );
      await expect(ui.item("payment-qrcode")).toHaveCount(0);
      await ui.capture(fixture.image("sanrun-amount-mismatch"));
      projection = { ...own.payment, codeUrl: "https://attacker.example/pay" };
      await ui.payChannel("wx_native");
      await expect(ui.item("payment-error")).toHaveText(
        "支付地址校验失败，请联系客服。",
      );
      await expect(ui.item("payment-qrcode")).toHaveCount(0);
      projection = { ...own.payment, status: "created", codeUrl: "" };
      await ui.payChannel("wx_native");
      await expect(ui.item("payment-error")).toHaveCount(0);
      await expect(ui.item("payment-notice")).toContainText("付款信息正在生成");
      await expect(ui.item("payment-qrcode")).toHaveCount(0);
      await expectUnpaid(own);
      await ui.capture(fixture.image("sanrun-created-no-credential"));
      projection = { ...own.payment };
      await ui.payChannel("wx_native");
      await expect(ui.item("payment-error")).toHaveCount(0);
      await expect(ui.item("payment-qrcode").locator("svg")).toBeVisible();
      await expect(ui.item("detail-status")).toHaveText("待支付");
      await expectUnpaid(own);
      expect(createdChannels).toEqual([
        "wx_native",
        "wx_native",
        "wx_native",
        "wx_native",
      ]);
      expect(queries).toBe(0);
      for (const width of [390, 768, 1280]) {
        await page.setViewportSize({ width, height: 900 });
        await ui.bounds();
        await expect(ui.item("payment-amount")).toBeInViewport();
        await expect(ui.item("payment-query")).toBeInViewport();
        await ui.capture(fixture.image(`sanrun-wechat-qr-${width}`));
      }
      await ui.queryPayment();
      await expect(ui.item("payment-notice")).toContainText("付款结果暂未确认");
      await expect(ui.item("payment-qrcode")).toHaveCount(0);
      queriedStatus = "closed";
      await ui.queryPayment();
      await expect(ui.item("payment-notice")).toContainText("本次支付已关闭");
      await expect(ui.item("payment-qrcode")).toHaveCount(0);
      queriedStatus = "failed";
      await ui.queryPayment();
      await expect(ui.item("payment-notice")).toContainText("本次支付未成功");
      expect(queries).toBe(3);
      expect(createdChannels).toHaveLength(4);
      await expectUnpaid(own);
      await ui.capture(fixture.image("sanrun-query-terminal-unpaid"));
      // Cancellation can discover a verified payment while the original detail still says unpaid.
      await ui.closeModal();
      let conflict = false;
      await page.route(
        (url) => url.pathname === clientPath(`customer/orders/${own.id}`),
        async (route) => {
          if (route.request().method() === "DELETE") {
            conflict = true;
            return route.fulfill({
              json: { code: 51, errorCode: "L3DP_CONFLICT" },
            });
          }
          expect(route.request().method()).toBe("GET");
          expect(conflict).toBe(true);
          await route.fulfill({
            json: {
              code: 0,
              data: {
                ...own.detail,
                order: {
                  ...own.detail.order,
                  status: "pending_review",
                  paidAt: Date.now(),
                  paidAmountFen: own.payment.amountFen,
                },
              },
            },
          });
        },
      );
      await ui.cancelOrder();
      await expect(ui.item("detail-status")).toHaveText("待审核");
      await expect(ui.item("detail-payment")).toHaveCount(0);
      await expect(ui.item("payment-notice")).toHaveCount(0);
      await expectUnpaid(own);
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-24d: 微信沙箱明确提示且不渲染可调起二维码，查询不能把测试凭证转实盘", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    try {
      const own = await unpaidOrder(fixture, "sandbox"),
        ui = new L3dpClientPage(page);
      const current: Payment = { ...own.payment, sandbox: true };
      await page.route(
        (url) =>
          url.pathname === clientPath(`customer/orders/${own.id}/payment`),
        async (route) => {
          expect(route.request().postDataJSON()).toEqual({
            channel: "wx_native",
          });
          await route.fulfill({ json: { code: 0, data: current } });
        },
      );
      await page.route(
        (url) =>
          url.pathname ===
          clientPath(`customer/payments/${own.payment.paymentNo}`),
        async (route) => {
          await route.fulfill({
            json: {
              code: 0,
              data: { ...current, sandbox: false, codeUrl: "", payUrl: "" },
            },
          });
        },
      );
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(own.actor.username, own.actor.password);
      await ui.orderDirect(own.id);
      const before = page.url();
      await ui.openPayment();
      await ui.payChannel("wx_native");
      await expect(ui.item("payment-notice")).toContainText("沙箱／测试支付");
      await expect(ui.item("payment-notice")).toContainText(
        "不会调起真实支付应用",
      );
      await expect(ui.item("payment-qrcode")).toHaveCount(0);
      expect(page.url()).toBe(before);
      await ui.queryPayment();
      await expect(ui.item("payment-notice")).toContainText("沙箱／测试支付");
      await expect(ui.item("payment-qrcode")).toHaveCount(0);
      await expectUnpaid(own);
      await ui.bounds();
      await ui.capture(fixture.image("sanrun-sandbox-no-launch"));
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-24e~f: 历史支付宝单未结束时只允许查单，收款仍以重新读取的订单事实为准", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    try {
      const own = await unpaidOrder(fixture, "alipay"),
        ui = new L3dpClientPage(page),
        payUrl = `https://openapi.alipay.com/gateway.do?UI_ONLY=${fixture.stamp}`;
      let queryStatus: Payment["status"] = "waiting",
        projectedPaidOrder = false,
        attempts = 0,
        queries = 0,
        providerPageVisits = 0;
      await page.route(
        (url) =>
          url.pathname === clientPath(`customer/orders/${own.id}/payment`),
        async (route) => {
          attempts++;
          expect(route.request().postDataJSON()).toEqual({
            channel: "wx_native",
          });
          await route.fulfill({
            json: {
              code: 1,
              errorCode: "L3DP_PAYMENT_CHANNEL_CONFLICT",
              messageParams: {
                channel: "ali_wap",
                paymentNo: own.payment.paymentNo,
              },
            },
          });
        },
      );
      await page.route(
        (url) =>
          url.pathname ===
          clientPath(`customer/payments/${own.payment.paymentNo}`),
        async (route) => {
          expect(route.request().method()).toBe("GET");
          queries++;
          await route.fulfill({
            json: {
              code: 0,
              data: {
                ...own.payment,
                channel: "ali_wap",
                status: queryStatus,
                codeUrl: "",
                payUrl,
              },
            },
          });
        },
      );
      await page.route(
        (url) => url.pathname === clientPath(`customer/orders/${own.id}`),
        async (route) => {
          const response = await route.fetch();
          const payload = await response.json();
          if (projectedPaidOrder)
            Object.assign(payload.data.order, {
              status: "pending_review",
              paidAmountFen: own.payment.amountFen,
              paidGoodsAmountFen: own.detail.order.goodsAmountFen,
              paidAt: Date.now(),
            });
          await route.fulfill({ response, json: payload });
        },
      );
      // A historical credential must never launch the external provider.
      await page.route(payUrl, async (route) => {
        providerPageVisits++;
        await route.abort();
      });
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(own.actor.username, own.actor.password);
      await ui.orderDirect(own.id);
      await ui.openPayment();
      await ui.payChannel("wx_native");
      await expect(ui.item("payment-error")).toContainText(
        "请查询付款结果，暂时无法发起微信支付",
      );
      await expect(ui.item("payment-wx-native")).toBeDisabled();
      await expect(ui.item("payment-ali-wap")).toHaveCount(0);
      await ui.queryPayment();
      await expect(ui.item("payment-notice")).toContainText("暂未确认付款成功");
      await expect(ui.item("payment-channel-notice")).toContainText(
        "暂时无法发起微信支付",
      );
      await expect(ui.item("payment-wx-native")).toBeDisabled();
      await expect(ui.item("payment-ali-wap")).toHaveCount(0);
      await expect(ui.item("payment-qrcode")).toHaveCount(0);
      await expect(ui.item("detail-status")).toHaveText("待支付");
      await expectUnpaid(own);
      await ui.capture(fixture.image("sanrun-historical-query-only"));
      await ui.closeModal();
      queryStatus = "success";
      await ui.queryPayment(false);
      await expect(ui.item("detail-status")).toHaveText("待支付");
      await expect(
        ui.item("payment-notice").filter({ visible: true }),
      ).toContainText("收款结果正在同步");
      await expect(ui.item("detail-payment")).toHaveCount(0);
      await expect(ui.item("page-orders")).not.toContainText("取消订单");
      projectedPaidOrder = true;
      await ui.queryPayment(false);
      await expect(ui.item("detail-status")).toHaveText("待审核");
      await expect(
        ui.item("payment-notice").filter({ visible: true }),
      ).toContainText("服务端已确认收款");
      await expect(ui.item("detail-payment")).toHaveCount(0);
      expect(attempts).toBe(1);
      expect(queries).toBe(3);
      expect(providerPageVisits).toBe(0);
      // Only this GET projection changed: the real DB/API must still have zero paid money.
      await expectUnpaid(own);
      await ui.bounds();
      await ui.capture(
        fixture.image("sanrun-query-paid-order-projection-only"),
      );
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-24g: 手机号用户付款授权保留原订单，微信返回成功也需查单确认", async ({
    page,
  }) => {
    const fixture = await ClientFixture.create();
    try {
      const own = await unpaidOrder(fixture, "jsapi");
      const ui = new L3dpClientPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(own.actor.username, own.actor.password);
      await page.addInitScript(() => {
        Object.defineProperty(navigator, "userAgent", {
          value: "MicroMessenger",
        });
        Object.assign(window, {
          WeixinJSBridge: {
            invoke(
              method: string,
              payload: unknown,
              done: (r: unknown) => void,
            ) {
              sessionStorage.setItem(
                "fixture-invoke",
                JSON.stringify({ method, payload }),
              );
              done({ err_msg: "get_brand_wcpay_request:ok" });
            },
          },
        });
      });
      const jsapi = {
        appId: "wx-test",
        timeStamp: "1795996800",
        nonceStr: "abc",
        package: "prepay_id=wx-id",
        signType: "RSA",
        paySign: "YWJjZA==",
      };
      const payment = { ...own.payment, channel: "jsapi", codeUrl: undefined };
      let creates = 0,
        queries = 0;
      await page.route(
        (url) => url.pathname === clientPath("customer/orders/" + own.id),
        (route) =>
          route.fulfill({
            json: { code: 0, data: { ...own.detail, jsapiAppId: jsapi.appId } },
          }),
      );
      await page.route(
        "https://open.weixin.qq.com/connect/oauth2/authorize**",
        async (route) => {
          const params = new URL(route.request().url()).searchParams;
          expect(params.get("appid")).toBe(jsapi.appId);
          expect(params.get("scope")).toBe("snsapi_base");
          const redirect = new URL(params.get("redirect_uri")!);
          expect(redirect.origin).toBe(new URL(ui.origin).origin);
          redirect.searchParams.set("state", params.get("state")!);
          redirect.searchParams.set("code", "one-use");
          await route.fulfill({
            contentType: "text/html",
            body: `<script>location.replace(${JSON.stringify(redirect.href)})</script>`,
          });
        },
      );
      await page.route(
        (url) =>
          url.pathname === clientPath("customer/orders/" + own.id + "/payment"),
        async (route) => {
          expect(route.request().postDataJSON()).toEqual({
            channel: "jsapi",
            wechatCode: "one-use",
          });
          creates++;
          await route.fulfill({
            json: { code: 0, data: { ...payment, jsapi } },
          });
        },
      );
      await page.route(
        (url) =>
          url.pathname === clientPath("customer/payments/" + payment.paymentNo),
        async (route) => {
          queries++;
          await route.fulfill({ json: { code: 0, data: payment } });
        },
      );
      await ui.orderDirect(own.id);
      await ui.openPayment();
      await ui.capture(fixture.image("sanrun-jsapi-options"));
      await ui.item("payment-jsapi").click();
      await expect(ui.item("payment-notice")).toContainText("暂未确认付款成功");
      await ui.stableURL("orders/" + own.id);
      expect(new URL(page.url()).search).toBe("");
      expect(
        await page.evaluate(() =>
          JSON.parse(sessionStorage.getItem("fixture-invoke")!),
        ),
      ).toEqual({ method: "getBrandWCPayRequest", payload: jsapi });
      expect([creates, queries]).toEqual([1, 1]);
      await expectUnpaid(own);
      await ui.capture(fixture.image("sanrun-jsapi-waiting"));
    } finally {
      await fixture.dispose();
    }
  });
});
