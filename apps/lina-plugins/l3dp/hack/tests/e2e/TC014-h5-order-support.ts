import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { L3dpClientPage } from "../pages/l3dp-client";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
  clientDenied,
} from "../support/l3dp-client-fixture";

test.describe("TC-14 H5本人订单、履约与客服", () => {
  test("TC-14a~f: 订单范围、审后拒退、签收确认、评价与客服真实写入", async ({
    page,
  }) => {
    test.setTimeout(150000);
    const fixture = await ClientFixture.create();
    page.on("dialog", (dialog) => dialog.accept());
    try {
      const actor = await fixture.actor("orders"),
        other = await fixture.actor("foreign");
      const customer = await fixture.register(actor),
        otherCustomer = await fixture.register(other);
      const material = await fixture.material(),
        factory = await fixture.factory(),
        notice = await fixture.notice();
      const approved = fixture.commercialOrder(
        customer.customerId,
        "APP",
        "pending_production",
        material.id,
        factory.id,
      );
      const unsigned = fixture.commercialOrder(
        customer.customerId,
        "UNSIGNED",
        "shipped",
        material.id,
        factory.id,
        false,
      );
      const signed = fixture.commercialOrder(
        customer.customerId,
        "SIGNED",
        "shipped",
        material.id,
        factory.id,
      );
      const foreign = fixture.commercialOrder(
        otherCustomer.customerId,
        "FOREIGN",
        "pending_review",
        material.id,
        factory.id,
      );
      const ui = new L3dpClientPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(actor.username, actor.password);
      await ui.nav("orders");
      await expect(ui.item(`order-${approved}`)).toBeVisible();
      await expect(ui.item(`order-${foreign}`)).toHaveCount(0);
      await clientDenied(
        actor.api.get(clientPath(`customer/orders/${foreign}`)),
      );
      await ui.order(approved);
      await expect(ui.item("detail-status")).toHaveText("待生产");
      await expect(ui.item("detail-total")).toHaveText("¥12.34");
      await expect(ui.item("detail-refund")).toHaveCount(0);
      await clientDenied(
        actor.api.post(clientPath(`customer/orders/${approved}/refund`), {
          data: { note: "已审不得退款" },
        }),
      );
      await ui.bounds();
      await ui.capture(fixture.image("order-approved-no-refund"));
      for (const width of [390, 768, 1280]) {
        await page.setViewportSize({ width, height: 900 });
        await ui.bounds();
        await ui.capture(fixture.image(`order-layout-${width}`));
      }
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.nav("orders");
      await ui.order(unsigned);
      await expect(ui.item("detail-complete")).toHaveCount(0);
      await expect(ui.item("reprint")).toHaveCount(0);
      await clientDenied(
        actor.api.put(clientPath(`customer/orders/${unsigned}/completion`), {
          data: { version: 0 },
        }),
      );
      await ui.nav("orders");
      await ui.order(signed);
      const completing = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname ===
            clientPath(`customer/orders/${signed}/completion`) &&
          r.request().method() === "PUT",
      );
      await ui.complete();
      await clientSuccess(completing);
      await expect(ui.item("detail-status")).toHaveText("已完成");
      const completed = await clientSuccess<{
        order: { status: string };
        hasReview: boolean;
      }>(actor.api.get(clientPath(`customer/orders/${signed}`)));
      expect(completed.order.status).toBe("completed");
      expect(completed.hasReview).toBe(false);
      const reviewText = `H5客户原始评价${fixture.stamp}`;
      const releaseReviewFailure = await ui.failReviewNetwork(
        clientPath(`customer/orders/${signed}/review`),
      );
      try {
        await ui.review(reviewText);
        const modal = page.getByRole("dialog");
        await expect(modal.getByTestId("l3dp-h5-review-error")).toContainText(
          "网络连接中断",
        );
        await expect(
          modal.getByTestId("l3dp-h5-review-error"),
        ).toBeInViewport();
        await expect(modal.locator("textarea")).toHaveValue(reviewText);
        await expect(
          modal.getByRole("button", { name: "提交评价" }),
        ).toBeEnabled();
        expect(
          (
            await clientSuccess<{ hasReview: boolean }>(
              actor.api.get(clientPath(`customer/orders/${signed}`)),
            )
          ).hasReview,
        ).toBe(false);
        await ui.capture(fixture.image("review-network-error-in-modal"));
      } finally {
        await releaseReviewFailure();
      }
      const reviewing = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname ===
            clientPath(`customer/orders/${signed}/review`) &&
          r.request().method() === "POST",
      );
      await ui.submitReview();
      const review = await clientSuccess<{ id: number }>(reviewing);
      expect(review.id).toBeGreaterThan(0);
      await expect(ui.item("detail-review")).toHaveText("已评价");
      await expect(ui.item("detail-review")).toBeDisabled();
      await ui.reloadOrder();
      await expect(ui.item("detail-review")).toHaveText("已评价");
      await expect(ui.item("detail-review")).toBeDisabled();
      expect(
        (
          await clientSuccess<{ hasReview: boolean }>(
            actor.api.get(clientPath(`customer/orders/${signed}`)),
          )
        ).hasReview,
      ).toBe(true);
      await clientDenied(
        other.api.get(clientPath(`customer/orders/${signed}`)),
      );
      await clientDenied(
        other.api.post(clientPath(`customer/orders/${signed}/review`), {
          data: { score: 1, content: "另一客户不可评价" },
        }),
      );
      await clientDenied(
        actor.api.post(clientPath(`customer/orders/${signed}/review`), {
          data: { score: 1, content: "不可覆盖原评价" },
        }),
      );
      expect(
        (
          await clientSuccess<{ id: number }>(
            actor.api.post(clientPath(`customer/orders/${signed}/review`), {
              data: { score: 5, content: reviewText },
            }),
          )
        ).id,
      ).toBe(review.id);
      const saved = await clientSuccess<{
        items: Array<{ content: string; score: number }>;
      }>(
        fixture.admin.get(clientPath("platform/reviews"), {
          params: { orderId: String(signed), page: 1, pageSize: 20 },
        }),
      );
      expect(saved.items).toEqual([
        expect.objectContaining({ content: reviewText, score: 5 }),
      ]);
      await ui.capture(fixture.image("order-completed-reviewed"));

      // Another same-customer session can submit while this detail remains stale.
      // The backend rejects an overwrite, and the current modal must keep its draft and show the real error.
      const race = fixture.commercialOrder(
        customer.customerId,
        "REVIEWRACE",
        "completed",
        material.id,
        factory.id,
      );
      await ui.orderDirect(race);
      const staleDraft = `当前弹窗尚未提交的评价${fixture.stamp}`;
      await ui.openReview(staleDraft);
      const firstContent = `另一会话已保存的原评价${fixture.stamp}`;
      await clientSuccess(
        actor.api.post(clientPath(`customer/orders/${race}/review`), {
          data: { score: 4, content: firstContent },
        }),
      );
      const duplicateResponse = page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            clientPath(`customer/orders/${race}/review`) &&
          response.request().method() === "POST",
      );
      await ui.submitReview();
      expect((await (await duplicateResponse).json()).code).not.toBe(0);
      const duplicateModal = page.getByRole("dialog");
      await expect(
        duplicateModal.getByTestId("l3dp-h5-review-error"),
      ).toHaveText("内容已更新或当前状态不支持此操作，请刷新后重试。");
      await expect(
        duplicateModal.getByTestId("l3dp-h5-review-error"),
      ).toBeInViewport();
      await expect(duplicateModal.locator("textarea")).toHaveValue(staleDraft);
      await ui.capture(fixture.image("review-duplicate-error-in-modal"));
      await ui.closeModal();
      await ui.openReview(staleDraft);
      await expect(
        page.getByRole("dialog").getByTestId("l3dp-h5-review-error"),
      ).toHaveCount(0);
      await ui.closeModal();
      await ui.reloadOrder();
      await expect(ui.item("detail-review")).toHaveText("已评价");
      await expect(ui.item("detail-review")).toBeDisabled();
      const originalRace = await clientSuccess<{
        items: Array<{ content: string; score: number }>;
      }>(
        fixture.admin.get(clientPath("platform/reviews"), {
          params: { orderId: race, page: 1, pageSize: 20 },
        }),
      );
      expect(originalRace.items).toEqual([
        expect.objectContaining({ content: firstContent, score: 4 }),
      ]);
      await ui.orderDirect(signed);
      await ui.orderSupport();
      const creating = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/tickets") &&
          r.request().method() === "POST",
      );
      await ui.consultation(
        `H5材料咨询${fixture.stamp}`,
        "请推荐适合课程原型的材料",
      );
      const ticket = await clientSuccess<{ id: number }>(creating);
      await expect(ui.item(`ticket-${ticket.id}`)).toBeVisible();
      await expect(ui.item("message-input")).toBeVisible();
      const sending = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname ===
            clientPath(`customer/tickets/${ticket.id}/messages`) &&
          r.request().method() === "POST",
      );
      await ui.message("补充：模型需要装配验证");
      await clientSuccess(sending);
      const messages = await clientSuccess<{
        messages: Array<{ content: string }>;
      }>(actor.api.get(clientPath(`customer/tickets/${ticket.id}`)));
      expect(
        messages.messages.some((m) => m.content === "补充：模型需要装配验证"),
      ).toBe(true);
      await clientDenied(
        other.api.get(clientPath(`customer/tickets/${ticket.id}`)),
      );
      const currentToken = async () =>
        (
          await clientSuccess<{ editToken: string }>(
            fixture.admin.get(clientPath(`platform/tickets/${ticket.id}`)),
          )
        ).editToken;
      await clientSuccess(
        fixture.admin.put(clientPath(`platform/tickets/${ticket.id}`), {
          data: {
            editToken: await currentToken(),
            status: "resolved",
            resolution: "H5测试材料说明已完成",
          },
        }),
      );
      await ui.closeModal();
      await ui.ticket(ticket.id);
      const resolvedReply = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname ===
            clientPath(`customer/tickets/${ticket.id}/messages`) &&
          r.request().method() === "POST",
      );
      await ui.message("已解决后仍可补充材料问题");
      await clientSuccess(resolvedReply);
      const afterResolved = await clientSuccess<{
        messages: Array<{ content: string }>;
      }>(actor.api.get(clientPath(`customer/tickets/${ticket.id}`)));
      expect(
        afterResolved.messages.some(
          (m) => m.content === "已解决后仍可补充材料问题",
        ),
      ).toBe(true);
      await ui.bounds();
      await ui.capture(fixture.image("support-messages"));
      await clientSuccess(
        fixture.admin.put(clientPath(`platform/tickets/${ticket.id}`), {
          data: {
            editToken: await currentToken(),
            status: "closed",
            resolution: "H5测试问题已关闭",
          },
        }),
      );
      await ui.closeModal();
      await ui.ticket(ticket.id);
      await expect(ui.item("message-send")).toHaveCount(0);
      await clientDenied(
        actor.api.post(clientPath(`customer/tickets/${ticket.id}/messages`), {
          data: {
            content: "关闭后不能继续",
            clientMessageKey: `closed-${fixture.stamp}`,
          },
        }),
      );
      await ui.capture(fixture.image("support-closed"));
      await ui.closeModal();
      await ui.nav("mine");
      await ui.nav("notices");
      await expect(ui.item(`notice-${notice.id}`)).toBeVisible();
      await ui.item(`notice-${notice.id}`).click();
      await expect(
        page
          .getByTitle("公告正文")
          .contentFrame()
          .getByText(`H5只读公告${fixture.stamp}`, { exact: true }),
      ).toBeVisible();
      await ui.capture(fixture.image("published-notice"));
      await ui.closeModal();
      // Only the public owner-state projection is substituted here; the successful notice read above is real.
      const ownerState = "**/api/v1/plugins/dynamic";
      await page.route(ownerState, async (route) => {
        const response = await route.fetch();
        const payload = await response.json();
        payload.data.list = payload.data.list.map(
          (plugin: { id: string; enabled: number }) =>
            plugin.id === "linapro-content-notice"
              ? { ...plugin, enabled: 0 }
              : plugin,
        );
        await route.fulfill({ response, json: payload });
      });
      try {
        await page.evaluate(() => window.dispatchEvent(new Event("focus")));
        await expect(ui.item("page-mine")).toBeVisible();
        await expect(ui.item("nav-notices")).toHaveCount(0);
        await ui.capture(fixture.image("notice-owner-hidden-ui-only"));
      } finally {
        await page.unroute(ownerState);
        await page.evaluate(() => window.dispatchEvent(new Event("focus")));
        await expect(ui.item("nav-notices")).toBeVisible();
      }
    } finally {
      await fixture.dispose();
    }
  });

  // Browser-only projections exercise the actual application without issuing a shipping request.
  test("TC-14g: 签收后按受损件提交补印、幂等重试、补印物流与申请期限", async ({
    page,
  }) => {
    const ui = new L3dpClientPage(page);
    const output = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(output, { recursive: true });
    const stamp = Date.now();
    const capture = (name: string) =>
      ui.capture(path.join(output, `${stamp}-h5-sale-${name}.png`));
    const lines = [520, 790].map((unitAmountFen, i) => ({
      id: i + 1,
      modelId: 17,
      modelFilename: "支架.stl",
      quantity: 3,
      availableQuantity: i ? 1 : 3,
      reprintAvailable: true,
      unitAmountFen,
      goodsAmountFen: unitAmountFen * 3,
      estimatedWeightG: "6.2",
      material: { name: i ? "光敏树脂" : "PLA标准白" },
      postProcesses: [],
    }));
    const order = {
      id: 31,
      orderNo: "O20261219",
      status: "completed",
      reviewStatus: "approved",
      totalAmountFen: 4830,
      paidAmountFen: 4830,
      goodsAmountFen: 3930,
      rushAmountFen: 100,
      shippingAmountFen: 800,
      deliveredAt: stamp - 10000,
      createdAt: stamp - 86400000,
      receiver: { name: "小林" },
      feesSnapshot: {},
    };
    const detail = {
      order,
      items: lines,
      events: [],
      afterSaleDeadline: order.deliveredAt + 72 * 3600000,
      afterSaleTicketId: 0,
    };
    const ticket = {
      id: 8,
      orderId: order.id,
      orderNo: order.orderNo,
      title: "受损件补印申请",
      ticketNo: "T123",
      reprintShipmentRevision: "",
      resolution: "",
      status: "open",
      afterSaleType: "reprint",
      afterSaleState: "pending",
      afterSaleItems: lines.map((line, i) => ({
        modelId: line.modelId,
        modelFilename: line.modelFilename,
        orderItemId: line.id,
        materialName: line.material.name,
        quantity: i ? 1 : 2,
      })),
    };
    const parcel = { trackingNo: "SF8888", status: "picked_up" };
    let reprintLoads = 0;
    const submits: Array<{
      afterSaleItems: unknown[];
      afterSaleType: string;
      clientMessageKey: string;
    }> = [];
    await page.addInitScript(() =>
      localStorage.setItem(
        "l3dp.h5.session",
        JSON.stringify({
          accessToken: "test-token",
          refreshToken: "test-refresh",
        }),
      ),
    );
    await page.route("**/api/v1/**", async (route) => {
      const req = route.request(),
        url = new URL(req.url()),
        p = url.pathname;
      let data: unknown = { items: [], list: [] };
      if (p.endsWith("/user/profile"))
        data = { id: 1, username: "13800000000", nickname: "小林" };
      if (p.endsWith("/customer/registration"))
        data = { customerId: 2, registeredAt: 1, shopId: 1 };
      if (p.endsWith("/l3dp_order_status"))
        data = {
          list: [
            { label: "已完成", value: "completed" },
            { label: "已发货", value: "shipped" },
          ],
        };
      if (p.endsWith("/l3dp_shipment_status"))
        data = { list: [{ label: "已揽收", value: "picked_up" }] };
      if (p.endsWith("/customer/orders/31")) data = detail;
      if (p.endsWith("/customer/orders/31/shipment")) {
        const replacement = url.searchParams.get("ticketId") === "8";
        if (replacement) reprintLoads++;
        data = {
          shipment: replacement
            ? parcel
            : { trackingNo: "SF0000", status: "picked_up" },
          events: [{ at: stamp, description: "快件已揽收" }],
        };
      }
      if (p.endsWith("/customer/tickets/8"))
        data = {
          ticket,
          messages: [
            {
              id: 88,
              senderType: "customer",
              content: "支架破损",
              createdAt: stamp,
            },
          ],
          nextBeforeId: 0,
        };
      if (p.endsWith("/customer/tickets")) {
        if (req.method() === "POST") {
          submits.push(req.postDataJSON());
          if (submits.length === 1) return route.abort("failed");
          data = { id: 8 };
        } else data = { items: [ticket], total: 1 };
      }
      await route.fulfill({ json: { code: 0, data } });
    });
    await page.setViewportSize({ width: 390, height: 844 });
    await ui.orderDirect(order.id);
    await expect(ui.item("reprint")).toBeVisible();
    await capture("order");
    await ui.requestReprint([1, 2]);
    await expect(
      page.getByText("签收后仅支持补印，不支持退款", { exact: true }),
    ).toBeVisible();
    await expect(page.getByText(/免费寄到原收货地址/)).toBeVisible();
    await expect(page.getByText(/同时只能处理一份售后申请/)).toBeVisible();
    await expect(ui.item("reprint-submit")).toBeDisabled();
    await ui.damageQuantity(1, 2);
    await expect(page.getByText("补印及寄送免费")).toBeVisible();
    await ui.item("reprint-description").fill("支架破损");
    await capture("request");
    await page.setViewportSize({ width: 320, height: 680 });
    await ui.bounds();
    await capture("narrow");
    await page.setViewportSize({ width: 390, height: 844 });
    await ui.item("reprint-submit").click();
    await expect(page.getByText(/暂未确认提交结果/)).toBeVisible();
    await capture("failed");
    await ui.item("reprint-submit").click();
    await expect(ui.item("reprint-status")).toContainText("待审核");
    await expect(ui.item("reprint-status")).toContainText("PLA标准白 × 2 件");
    expect(submits).toHaveLength(2);
    expect(submits[0]).toEqual(submits[1]);
    expect(submits[1].afterSaleItems).toEqual([
      { orderItemId: 1, quantity: 2 },
      { orderItemId: 2, quantity: 1 },
    ]);
    expect(submits[1].afterSaleType).toBe("reprint");
    await capture("pending");
    await ui.bounds();
    order.status = "shipped";
    lines[0].reprintAvailable = false;
    ticket.afterSaleState = "ready";
    ticket.reprintShipmentRevision = "71:picked_up";
    ticket.afterSaleItems = ticket.afterSaleItems.slice(1);
    await ui.orderDirect(order.id);
    await ui.requestReprint([2]);
    await expect(ui.item("reprint-item-1")).toBeDisabled();
    await expect(page.getByText(/原件不可用，无法补印/)).toBeVisible();
    await ui.item("reprint-description").fill("支架破损");
    await ui.item("reprint-submit").click();
    await expect(ui.item("reprint-shipment")).toContainText("SF8888");
    await expect(ui.item("reprint-shipment")).not.toContainText("SF0000");
    expect(submits[2].afterSaleType).toBe("reprint");
    expect(submits[2].afterSaleItems).toEqual([
      { orderItemId: 2, quantity: 1 },
    ]);
    await capture("reprint");
    await ui.bounds();
    // The current ticket and both parcels are in the same state. Only the shipment identity changes.
    const beforeSwap = reprintLoads;
    parcel.trackingNo = "SF9999";
    ticket.reprintShipmentRevision = "72:picked_up";
    await expect(ui.item("reprint-shipment")).toContainText("SF9999", {
      timeout: 12000,
    });
    expect(reprintLoads).toBe(beforeSwap + 1);
    await capture("rebook");
    // A refresh during the interval between exception handling and the next poll cannot promise a new booking.
    parcel.status = "exception";
    await ui
      .item("reprint-status")
      .getByRole("button", { name: "刷新物流" })
      .click();
    await expect(ui.item("reprint-status")).toContainText("本次补寄物流异常");
    await expect(ui.item("reprint-status")).not.toContainText(
      "等待平台重新寄送",
    );
    ticket.reprintShipmentRevision = "72:exception";
    detail.afterSaleDeadline = Date.now() - 1;
    await ui.orderDirect(order.id);
    await expect(ui.item("detail-complete")).toBeVisible();
    await expect(ui.item("reprint")).toHaveCount(0);
    detail.afterSaleTicketId = 8;
    await ui.reloadOrder();
    await ui.item("reprint-progress").click();
    await expect(ui.item("reprint-status")).toContainText("补寄中");
    await expect(ui.item("reprint-status")).toContainText("本次补寄物流异常");
    ticket.afterSaleState = "stopped";
    ticket.status = "closed";
    ticket.resolution = "审核说明保留";
    await page.evaluate(() =>
      document.dispatchEvent(new Event("visibilitychange")),
    );
    await expect(ui.item("reprint-status")).toContainText("补寄异常已关闭", {
      timeout: 12000,
    });
    await expect(page.getByText("审核说明保留")).toBeVisible();
    await expect(ui.item("reprint-status")).toContainText("未登记签收");
    await expect(ui.item("reprint-shipment")).toHaveCount(0);
    await capture("closed");
    await ui.bounds();
  });

  // Deliberately run outside China so browser-local date formatting cannot accidentally pass.
  test("TC-14h: 首页打印工艺与客户订单的北京时间预计发货提示", async ({
    browser,
  }) => {
    const context = await browser.newContext({
      timezoneId: "America/Los_Angeles",
      viewport: { width: 390, height: 844 },
      locale: "zh-CN",
    });
    try {
      const page = await context.newPage();
      const ui = new L3dpClientPage(page);
      const output = path.resolve(
        process.cwd(),
        "../../temp",
        new Date()
          .toLocaleDateString("sv-SE", { timeZone: "Asia/Shanghai" })
          .replaceAll("-", ""),
      );
      await mkdir(output, { recursive: true });
      const shot = (label: string) =>
        ui.capture(
          path.join(output, Date.now() + "-h5-ship-" + label + ".png"),
        );
      const year = new Date(Date.now() + 8 * 3600000).getUTCFullYear();
      const deadline = Date.UTC(year, 11, 26, 15);
      const order = {
        id: 31,
        orderNo: "O2026122109521686f531cac7458a62",
        status: "producing",
        reviewStatus: "approved",
        expectedShipAt: deadline,
        totalAmountFen: 2400,
        paidAmountFen: 2400,
        goodsAmountFen: 1600,
        shippingAmountFen: 800,
        createdAt: deadline - 86400000,
        quantity: 2,
        estimatedWeightG: "32.15",
        materialNames: ["PLA 标准白"],
        processCodes: ["fdm"],
        feesSnapshot: { shippingProduct: "2" },
        receiver: {
          name: "小林",
          province: "四川省",
          city: "成都市",
          address: "青羊街1号",
        },
      };
      const other = (id: number, status: string, expectedShipAt?: number) => ({
        ...order,
        id,
        status,
        orderNo: "O20261221" + id,
        expectedShipAt,
      });
      const orders = [
        order,
        other(32, "pending_shipment", deadline + 30 * 60000),
        other(33, "producing"),
        other(34, "pending_payment", 0),
        other(35, "shipped", deadline),
        other(36, "cancelled", deadline),
        other(37, "completed", deadline),
      ];
      let detailQueries = 0;
      await page.addInitScript(() =>
        localStorage.setItem(
          "l3dp.h5.session",
          JSON.stringify({ accessToken: "mock", refreshToken: "mock-r" }),
        ),
      );
      await page.route("**/api/v1/**", async (route) => {
        const p = new URL(route.request().url()).pathname;
        let data: unknown = { items: [], list: [] };
        if (p.endsWith("/user/profile"))
          data = { id: 1, username: "13900000000", nickname: "小林" };
        if (p.endsWith("/customer/registration"))
          data = { customerId: 1, registeredAt: 1, shopId: 0 };
        if (p.endsWith("/l3dp_order_status"))
          data = {
            list: [
              { value: "producing", label: "生产中" },
              { value: "pending_shipment", label: "待发货" },
              { value: "shipped", label: "已发货" },
              { value: "pending_payment", label: "待支付" },
              { value: "completed", label: "已完成" },
              { value: "cancelled", label: "已取消" },
            ],
          };
        if (p.endsWith("/l3dp_print_process"))
          data = { list: [{ value: "fdm", label: "FDM熔融沉积" }] };
        if (p.endsWith("/l3dp_shipment_status"))
          data = { list: [{ value: "picked_up", label: "已揽收" }] };
        if (p.endsWith("/customer/orders"))
          data = {
            items: orders,
            total: orders.length,
            filteredTotal: orders.length,
          };
        if (/\/customer\/orders\/\d+$/.test(p)) {
          detailQueries++;
          data = {
            order,
            items: [
              {
                id: 1,
                modelId: 42,
                modelFilename: "支架.stl",
                quantity: 2,
                estimatedWeightG: "16.075",
                goodsAmountFen: 1600,
                material: { name: "PLA 标准白" },
                postProcesses: [],
              },
            ],
            events: [],
          };
        }
        if (p.endsWith("/shipment"))
          data = {
            shipment: { trackingNo: "SF123456", status: "picked_up" },
            events: [],
          };
        await route.fulfill({ json: { code: 0, data } });
      });
      await ui.goto();
      const home = ui.item("page-home");
      await expect(home).toContainText("支持打印工艺");
      await expect(home).toContainText("FDM");
      await expect(home).toContainText("SLA");
      await expect(home).not.toContainText("SLM");
      await shot("home");
      await ui.nav("orders");
      await expect(ui.item("order-31")).toContainText("预计12月26日23点前发出");
      await expect(ui.item("order-32")).toContainText(
        "预计12月26日23点30分前发出",
      );
      for (const item of orders.slice(2))
        await expect(ui.item("order-" + item.id)).not.toContainText("前发出");
      expect(detailQueries).toBe(0);
      await ui.bounds();
      await shot("list");
      await ui.order(31);
      await expect(ui.item("page-orders")).toContainText(
        "预计12月26日23点前发出",
      );
      await ui.bounds();
      await shot("detail");
      order.expectedShipAt = 0;
      await ui.reloadOrder();
      await expect(ui.item("page-orders")).not.toContainText("前发出");
      order.status = "shipped";
      order.expectedShipAt = deadline;
      await ui.reloadOrder();
      await expect(ui.item("shipment-summary")).toContainText("SF123456");
      await expect(ui.item("page-orders")).not.toContainText("前发出");
      await shot("sent");
    } finally {
      await context.close();
    }
  });
});
