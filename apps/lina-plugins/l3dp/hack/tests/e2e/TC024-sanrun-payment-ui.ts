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
  test("TC-24a~c: 显式选微信、精确金额及地址拒绝，二维码不推进订单，未知和关闭均只读查询", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    try {
      const own = await unpaidOrder(fixture, "wxpay"),
        ui = new L3dpClientPage(page),
        createdChannels: string[] = [];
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
      await expect(ui.item("payment-ali-wap")).toHaveText("支付宝网页支付");
      await expect(ui.item("payment-amount")).toHaveText("¥12.34");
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
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-24d: 两渠道沙箱均明确提示且不渲染可调起二维码、不跳支付宝，查询不能把测试凭证转实盘", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    try {
      const own = await unpaidOrder(fixture, "sandbox"),
        ui = new L3dpClientPage(page);
      let current: Payment = { ...own.payment, sandbox: true },
        externalRequests = 0;
      await page.route(
        (url) =>
          url.pathname === clientPath(`customer/orders/${own.id}/payment`),
        async (route) => {
          current = {
            ...own.payment,
            channel: route.request().postDataJSON().channel,
            sandbox: true,
            payUrl: "https://openapi.alipay.com/gateway.do?UI_ONLY=1",
          };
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
      page.on("request", (request) => {
        if (new URL(request.url()).hostname.endsWith("alipay.com"))
          externalRequests++;
      });
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(own.actor.username, own.actor.password);
      await ui.orderDirect(own.id);
      const before = page.url();
      await ui.openPayment();
      for (const channel of ["wx_native", "ali_wap"] as const) {
        await ui.payChannel(channel);
        await expect(ui.item("payment-notice")).toContainText("沙箱／测试支付");
        await expect(ui.item("payment-notice")).toContainText(
          "不会调起真实支付应用",
        );
        await expect(ui.item("payment-qrcode")).toHaveCount(0);
        expect(page.url()).toBe(before);
        await ui.queryPayment();
        await expect(ui.item("payment-notice")).toContainText("沙箱／测试支付");
        await expect(ui.item("payment-qrcode")).toHaveCount(0);
      }
      expect(externalRequests).toBe(0);
      await expectUnpaid(own);
      await ui.bounds();
      await ui.capture(fixture.image("sanrun-sandbox-no-launch"));
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-24e~f: 支付宝仅可信HTTPS跳转，跳转返回和支付成功DTO仍以重新读取的订单事实为准", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    try {
      const own = await unpaidOrder(fixture, "alipay"),
        ui = new L3dpClientPage(page),
        payUrl = `https://openapi.alipay.com/gateway.do?UI_ONLY=${fixture.stamp}`;
      let launch: Payment = {
          ...own.payment,
          channel: "ali_wap",
          payUrl: "https://openapi.alipay.com.attacker.example/gateway.do",
        },
        queryStatus: Payment["status"] = "waiting",
        projectedPaidOrder = false,
        providerPageVisits = 0;
      await page.route(
        (url) =>
          url.pathname === clientPath(`customer/orders/${own.id}/payment`),
        async (route) => {
          expect(route.request().postDataJSON()).toEqual({
            channel: "ali_wap",
          });
          await route.fulfill({ json: { code: 0, data: launch } });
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
              data: {
                ...own.payment,
                channel: "ali_wap",
                status: queryStatus,
                codeUrl: "",
                payUrl: "",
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
      // The trusted destination is intercepted before any external HTTP. This is a local UI page, not Alipay.
      await page.route(payUrl, async (route) => {
        providerPageVisits++;
        await route.fulfill({
          contentType: "text/html",
          body: "<!doctype html><title>LOCAL PAYMENT UI PROJECTION</title><p>NOT A PAYMENT PROVIDER</p>",
        });
      });
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(own.actor.username, own.actor.password);
      await ui.orderDirect(own.id);
      await ui.openPayment();
      await ui.payChannel("ali_wap");
      await expect(ui.item("payment-error")).toHaveText(
        "支付地址校验失败，请联系客服。",
      );
      expect(providerPageVisits).toBe(0);
      await ui.capture(fixture.image("sanrun-alipay-address-rejected"));
      launch = { ...launch, payUrl };
      await ui.payChannel("ali_wap");
      await expect(page).toHaveURL(payUrl);
      expect(providerPageVisits).toBe(1);
      await expectUnpaid(own);
      await ui.orderDirect(own.id);
      await expect(ui.item("detail-status")).toHaveText("待支付");
      await expect(ui.item("payment-notice")).toContainText("暂未确认付款成功");
      launch = { ...launch, status: "success", payUrl: "" };
      await ui.openPayment();
      await ui.payChannel("ali_wap");
      await expect(ui.item("payment-notice")).toContainText("收款结果正在同步");
      await expect(ui.item("detail-status")).toHaveText("待支付");
      expect(providerPageVisits).toBe(1);
      await ui.closeModal();
      queryStatus = "success";
      await ui.queryPayment(false);
      await expect(ui.item("detail-status")).toHaveText("待支付");
      await expect(
        ui.item("payment-notice").filter({ visible: true }),
      ).toContainText("收款结果正在同步");
      projectedPaidOrder = true;
      await ui.queryPayment(false);
      await expect(ui.item("detail-status")).toHaveText("待审核");
      await expect(
        ui.item("payment-notice").filter({ visible: true }),
      ).toContainText("服务端已确认收款");
      await expect(ui.item("detail-payment")).toHaveCount(0);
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
});
