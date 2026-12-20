import type { APIRequestContext, Route } from "@playwright/test";
import { request } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import {
  ClientFixture,
  clientSuccess,
  clientPath,
} from "../support/l3dp-client-fixture";
import { L3dpOperationsPage } from "../pages/L3dpOperationsPage";

test.describe("TC-4 l3dp 客服工单闭环", () => {
  test.beforeAll(async () => {
    const baseline = await createAdminApiContext();
    try {
      for (const id of ["linapro-extlogin-core", "l3dp"]) {
        const state = await findPlugin(baseline, id);
        expect(state?.installed, `${id} must be installed`).toBeTruthy();
        expect(state?.enabled, `${id} must be enabled`).toBeTruthy();
      }
    } finally {
      await baseline.dispose();
    }
  });
  test("TC-4a~f: 纯文字回复落库、五秒轮询保留历史与草稿、关闭停止及迟到响应隔离", async ({
    adminPage,
  }) => {
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const ui = new L3dpOperationsPage(adminPage);
    const stamp = Date.now();
    const username = `139${String(stamp).slice(-8)}`;
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    let ticketId = 0;
    let otherTicketId = 0;
    let userId = 0;
    let customerApi: APIRequestContext | null = null;
    let releaseHeld = () => {};
    let heldHandler: ((route: Route) => Promise<void>) | undefined;
    let detailRoute = "";
    let releaseOlder = () => {};
    let olderHandler: ((route: Route) => Promise<void>) | undefined;
    let olderRoute: RegExp | undefined;
    try {
      const account = await api.post("user", {
        data: {
          username,
          password: "E2eSupport123",
          nickname: "客服隔离测试客户",
          status: 1,
          roleIds: [],
        },
      });
      const accountPayload = await account.json();
      expect(accountPayload.code).toBe(0);
      userId = Number(accountPayload.data.id);
      expect(userId).toBeGreaterThan(0);
      const login = await api.post("auth/login", {
        data: {
          username,
          password: "E2eSupport123",
          clientType: "web",
        },
      });
      const loginPayload = await login.json();
      expect(loginPayload.code).toBe(0);
      customerApi = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: {
          Authorization: `Bearer ${loginPayload.data.accessToken}`,
        },
      });
      await ui.goto("overview");
      const summaryPath = pluginApiPath("l3dp", "platform/tickets/unread");
      const before = (await (await api.get(summaryPath)).json()).data;
      const dashboardDot = ui.supportShortcut.locator(".ant-badge-dot");
      if (!before.ticketId) await expect(dashboardDot).toHaveCount(0);
      const created = await customerApi.post(
        pluginApiPath("l3dp", "customer/tickets"),
        {
          data: {
            kind: "consultation",
            title: `界面材料咨询${stamp}`,
            content: "请问打印材料的区别？",
            clientMessageKey: `create-${stamp}`,
          },
        },
      );
      const payload = await created.json();
      expect(payload.code).toBe(0);
      ticketId = Number(payload.data.id);
      expect(ticketId).toBeGreaterThan(0);
      // Real paginated history belonging only to this fixture, not the persistent demo.
      for (let offset = 0; offset < 55; offset += 5)
        await Promise.all(
          Array.from({ length: 5 }, async (_, index) => {
            const number = offset + index;
            const response = await customerApi!.post(
              pluginApiPath("l3dp", `customer/tickets/${ticketId}/messages`),
              {
                data: {
                  content: `历史咨询${stamp}-${number}`,
                  clientMessageKey: `history-${stamp}-${number}`,
                },
              },
            );
            expect((await response.json()).code).toBe(0);
          }),
        );
      const otherCreated = await customerApi.post(
        pluginApiPath("l3dp", "customer/tickets"),
        {
          data: {
            kind: "consultation",
            title: `独立会话${stamp}`,
            content: `另一个对话${stamp}`,
            clientMessageKey: `other-${stamp}`,
          },
        },
      );
      const otherPayload = await otherCreated.json();
      expect(otherPayload.code).toBe(0);
      otherTicketId = Number(otherPayload.data.id);
      // The dashboard was already open when the customer sent the message.
      await expect(dashboardDot).toBeVisible({ timeout: 12000 });
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-attention.png`),
        animations: "disabled",
      });
      await ui.openSupportFromOverview();
      await expect(ui.ticketDot(ticketId)).toBeVisible();
      await expect(ui.ticketDot(otherTicketId)).toBeVisible();
      await expect(
        adminPage.getByRole("tab", { name: "订单评价", exact: true }),
      ).toHaveCount(0);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-loaded.png`),
        fullPage: true,
        animations: "disabled",
      });
      const detail = await ui.ticket(ticketId);
      await expect(ui.ticketDot(ticketId)).toHaveCount(1);
      await expect(
        detail.getByRole("button", { name: /加载更早消息.*有未读/ }),
      ).toBeVisible();
      await expect(ui.ticketDot(otherTicketId)).toHaveCount(1);
      await expect(detail.locator('input[type="file"]')).toHaveCount(0);
      await expect(
        detail.getByRole("button", { name: "下载附件" }),
      ).toHaveCount(0);
      let reachedOlder!: () => void;
      const olderReached = new Promise<void>((resolve) => {
        reachedOlder = resolve;
      });
      const olderReleased = new Promise<void>((resolve) => {
        releaseOlder = resolve;
      });
      olderRoute = new RegExp(
        `/x/l3dp/api/v1/platform/tickets/${ticketId}/messages\\?`,
      );
      olderHandler = async (route: Route) => {
        const actual = await route.fetch();
        reachedOlder();
        await olderReleased;
        await route.fulfill({ response: actual });
      };
      let latestWhileOlder = 0;
      const countLatest = (request: import("@playwright/test").Request) => {
        if (
          request.method() === "GET" &&
          new URL(request.url()).pathname.endsWith(
            `/platform/tickets/${ticketId}`,
          )
        )
          latestWhileOlder++;
      };
      await adminPage.route(olderRoute, olderHandler);
      adminPage.on("request", countLatest);
      await ui.loadEarlierMessages();
      await olderReached;
      await adminPage.waitForTimeout(5500);
      expect(
        latestWhileOlder,
        "加载旧消息未结束时，五秒轮询不得重叠发送latest GET",
      ).toBe(0);
      releaseOlder();
      await ui.revealMessage("请问打印材料的区别？");
      await adminPage.unroute(olderRoute, olderHandler);
      adminPage.off("request", countLatest);
      await expect(
        detail.getByText("请问打印材料的区别？", { exact: true }),
      ).toBeVisible();
      await expect(detail.locator("[data-message-id]")).toHaveCount(56);
      await ui.readConversation();
      await expect(ui.ticketDot(ticketId)).toHaveCount(0);
      await ui.draftReply("仍在编辑的回复");
      await ui.resolution("仍在编辑的处理草稿");
      const external = await customerApi.post(
        pluginApiPath("l3dp", `customer/tickets/${ticketId}/messages`),
        {
          data: {
            content: `客户另一端追加${stamp}`,
            clientMessageKey: `poll-${stamp}`,
          },
        },
      );
      expect((await external.json()).code).toBe(0);
      await expect(
        detail.getByText(`客户另一端追加${stamp}`, { exact: true }),
      ).toBeAttached({ timeout: 9000 });
      await expect(
        detail.getByText("请问打印材料的区别？", { exact: true }),
      ).toBeAttached();
      await expect(detail.locator("[data-message-id]")).toHaveCount(57);
      await expect(detail.getByLabel("回复客户")).toHaveValue("仍在编辑的回复");
      await expect(detail.getByLabel("处理结果")).toHaveValue(
        "仍在编辑的处理草稿",
      );
      await ui.revealMessage(`客户另一端追加${stamp}`);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-dialog.png`),
        fullPage: true,
        animations: "disabled",
      });
      const replyPath = `**/x/l3dp/api/v1/platform/tickets/${ticketId}/messages`;
      let releaseReply!: () => void;
      const holdReply = new Promise<void>((resolve) => {
        releaseReply = resolve;
      });
      const sending = adminPage.waitForRequest(
        (request) =>
          request.method() === "POST" &&
          request.url().endsWith(`/platform/tickets/${ticketId}/messages`),
      );
      await adminPage.route(
        replyPath,
        async (route) => {
          await holdReply;
          await route.continue();
        },
        { times: 1 },
      );
      try {
        await ui.reply(`已说明PLA与树脂的用途${stamp}`);
        await sending;
        await ui.draftReply("下一条回复草稿");
      } finally {
        releaseReply();
      }
      await expect(
        detail.getByText(`已说明PLA与树脂的用途${stamp}`, { exact: true }),
      ).toBeAttached();
      await ui.revealMessage(`已说明PLA与树脂的用途${stamp}`);
      await expect(
        detail.getByRole("button", { name: "发送回复" }),
      ).toBeEnabled();
      await expect(detail.getByLabel("回复客户")).toHaveValue("下一条回复草稿");
      await expect(
        detail.getByText(`已说明PLA与树脂的用途${stamp}`, { exact: true }),
      ).toBeVisible();
      let saved = await api.get(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}`),
      );
      let data = (await saved.json()).data;
      expect(
        data.messages.some(
          (m: { content: string; senderType: string }) =>
            m.content === `已说明PLA与树脂的用途${stamp}` &&
            m.senderType === "operator",
        ),
      ).toBeTruthy();
      await ui.state("已解决");
      await ui.resolution("");
      await ui.saveState();
      await expect(
        adminPage.getByText("解决或关闭工单前，请填写处理结果", {
          exact: true,
        }),
      ).toBeVisible();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-resolution-required.png`),
        fullPage: true,
        animations: "disabled",
      });
      await ui.resolution("已完成材料说明，客户确认");
      const resolved = adminPage.waitForResponse(
        (r) =>
          r.url().endsWith(`/platform/tickets/${ticketId}`) &&
          r.request().method() === "PUT",
      );
      await ui.saveState();
      expect((await (await resolved).json()).code).toBe(0);
      saved = await api.get(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}`),
      );
      data = (await saved.json()).data;
      expect(data.ticket.status).toBe("resolved");
      expect(data.ticket.resolvedAt).toBeGreaterThan(0);
      expect(data.editToken).toHaveLength(64);
      const stale = await api.put(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}`),
        {
          data: {
            editToken: (await resolved).request().postDataJSON().editToken,
            resolution: "旧稿",
          },
        },
      );
      expect((await stale.json()).errorCode).toBe("L3DP_CONFLICT");
      // Submit the old version through the real request client. A poll sees the current
      // version, so only the rejected write can trigger this draft warning.
      const staleVersion = (await resolved).request().postDataJSON().editToken;
      const endpoint = `**/x/l3dp/api/v1/platform/tickets/${ticketId}`;
      const submitOldVersion = async (route: Route) => {
        const request = route.request();
        if (request.method() !== "PUT") return route.continue();
        await route.continue({
          postData: JSON.stringify({
            ...request.postDataJSON(),
            editToken: staleVersion,
          }),
        });
      };
      await adminPage.route(endpoint, submitOldVersion);
      try {
        await ui.resolution("待核对草稿");
        await ui.saveState();
        await expect(
          detail.getByText("工单已由其他人更新，当前草稿已保留。"),
        ).toBeVisible();
        await expect(detail.getByLabel("处理结果")).toHaveValue("待核对草稿");
        await expect(
          detail.getByRole("button", { name: "保存处理结果" }),
        ).toBeDisabled();
        await ui.reloadDraft();
        await expect(detail.getByLabel("处理结果")).toHaveValue(
          "已完成材料说明，客户确认",
        );
      } finally {
        await adminPage.unroute(endpoint, submitOldVersion);
      }
      await ui.state("已关闭");
      const closed = adminPage.waitForResponse(
        (r) =>
          r.url().endsWith(`/platform/tickets/${ticketId}`) &&
          r.request().method() === "PUT",
      );
      await ui.saveState();
      expect((await (await closed).json()).code).toBe(0);
      await expect(
        detail.getByRole("button", { name: "发送回复" }),
      ).toHaveCount(0);
      const rejected = await api.post(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}/messages`),
        {
          data: { content: "关闭后拒绝", clientMessageKey: `closed-${stamp}` },
        },
      );
      expect((await rejected.json()).code).not.toBe(0);
      saved = await api.get(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}`),
      );
      data = (await saved.json()).data;
      expect(data.ticket.status).toBe("closed");
      expect(data.ticket.resolution).toBe("已完成材料说明，客户确认");
      expect(data.messages).toHaveLength(50);
      expect(
        Number(
          queryPgScalar(
            `SELECT count(*) FROM plugin_l3dp_service_message WHERE ticket_id=${ticketId}`,
          ),
        ),
      ).toBe(58);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-closed.png`),
        fullPage: true,
        animations: "disabled",
      });

      // Hold a real GET response. An open conversation must not overlap its poll;
      // after switching, the late old response cannot replace the new conversation.
      let heldRequests = 0;
      let reachedHeld!: () => void;
      const reached = new Promise<void>((resolve) => {
        reachedHeld = resolve;
      });
      const released = new Promise<void>((resolve) => {
        releaseHeld = resolve;
      });
      detailRoute = `**/x/l3dp/api/v1/platform/tickets/${ticketId}`;
      heldHandler = async (route: Route) => {
        heldRequests++;
        const actual = await route.fetch();
        reachedHeld();
        await released;
        await route.fulfill({ response: actual });
      };
      await adminPage.route(detailRoute, heldHandler);
      await reached;
      await adminPage.waitForTimeout(5500);
      expect(heldRequests, "前一次拉取未结束时，不得重叠启动五秒轮询").toBe(1);
      await ui.dismiss();
      await expect(ui.dialog).toBeHidden();
      const otherDetail = await ui.ticket(otherTicketId);
      await expect(
        otherDetail.getByText(`另一个对话${stamp}`, { exact: true }),
      ).toBeVisible();
      const lateResponse = adminPage.waitForResponse((response) =>
        new URL(response.url()).pathname.endsWith(
          `/platform/tickets/${ticketId}`,
        ),
      );
      releaseHeld();
      await lateResponse;
      await expect(
        otherDetail.getByText(`独立会话${stamp}`, { exact: true }),
      ).toBeVisible();
      await expect(
        otherDetail.getByText("请问打印材料的区别？", { exact: true }),
      ).toHaveCount(0);
      await expect(
        otherDetail.getByRole("button", { name: "发送回复" }),
      ).toBeVisible();
      await expect(ui.ticketDot(otherTicketId)).toHaveCount(0);
      await expect
        .poll(async () => (await (await api.get(summaryPath)).json()).data)
        .toEqual(before);
      let readsAfterClose = 0;
      const countReads = (request: import("@playwright/test").Request) => {
        if (
          request.method() === "GET" &&
          /\/platform\/tickets\/\d+$/.test(new URL(request.url()).pathname)
        )
          readsAfterClose++;
      };
      await ui.dismiss();
      await expect(ui.dialog).toBeHidden();
      adminPage.on("request", countReads);
      await adminPage.waitForTimeout(5500);
      adminPage.off("request", countReads);
      expect(readsAfterClose, "关闭对话后停止轮询").toBe(0);
      await ui.goto("overview");
      if (!before.ticketId) await expect(dashboardDot).toHaveCount(0);
      await ui.openSupportFromOverview();
      await ui.prepareConversationBacktrack();
      await ui.ticket(otherTicketId);
      await ui.leaveConversationViaBack();
      await expect(ui.dialog).toBeHidden();
      readsAfterClose = 0;
      adminPage.on("request", countReads);
      await adminPage.waitForTimeout(5500);
      adminPage.off("request", countReads);
      expect(readsAfterClose, "离开客服页后，缓存页面也不得继续轮询").toBe(0);
    } finally {
      releaseOlder();
      if (olderRoute && olderHandler)
        await adminPage.unroute(olderRoute, olderHandler);
      releaseHeld();
      if (heldHandler) await adminPage.unroute(detailRoute, heldHandler);
      for (const id of [ticketId, otherTicketId])
        if (Number.isSafeInteger(id) && id > 0)
          execPgSQL(
            `DELETE FROM plugin_l3dp_service_message WHERE ticket_id=${id}; DELETE FROM plugin_l3dp_service_ticket WHERE id=${id};`,
          );
      if (customerApi) await customerApi.dispose();
      if (Number.isSafeInteger(userId) && userId > 0) {
        execPgSQL(
          `DELETE FROM plugin_l3dp_customer WHERE host_user_id='${userId}';`,
        );
        await api.delete(`user/${userId}`);
      }
      await api.dispose();
    }
  });

  test("TC-4g: 已完成订单按受损件申请、驳回释放、免费补印与独立补寄", async ({
    adminPage,
  }) => {
    const fixture = await ClientFixture.create();
    const ui = new L3dpOperationsPage(adminPage);
    let orderId = 0;
    try {
      const actor = await fixture.actor("claim");
      const customer = await fixture.register(actor);
      const material = await fixture.material(),
        factory = await fixture.factory();
      orderId = fixture.commercialOrder(
        customer.customerId,
        "CLAIM",
        "completed",
        material.id,
        factory.id,
      );
      // Metadata only. No real file, carrier submission or live refund is involved.
      execPgSQL(
        `UPDATE plugin_l3dp_model SET archive_storage_path='fixture/${fixture.stamp}',archived_at=CURRENT_TIMESTAMP WHERE customer_id=${customer.customerId}`,
      );
      const detail = await clientSuccess<{
        afterSaleDeadline: number;
        order: { deliveredAt: number };
        items: Array<{
          id: number;
          availableQuantity: number;
          reprintAvailable: boolean;
        }>;
      }>(actor.api.get(clientPath(`customer/orders/${orderId}`)));
      expect(detail.afterSaleDeadline - detail.order.deliveredAt).toBe(
        72 * 3600000,
      );
      expect(detail.items[0].availableQuantity).toBe(1);
      expect(detail.items[0].reprintAvailable).toBe(true);
      const submit = async (type: string) =>
        clientSuccess<{ id: number }>(
          actor.api.post(clientPath("customer/tickets"), {
            data: {
              orderId,
              kind: "after_sale",
              title: "运输受损",
              content: "模型底座断裂",
              clientMessageKey: `claim-${fixture.stamp}-${type}`,
              afterSaleType: "reprint",
              afterSaleItems: [
                { orderItemId: detail.items[0].id, quantity: 1 },
              ],
            },
          }),
        );
      await adminPage.setViewportSize({ width: 1380, height: 960 });
      const first = await submit("initial");
      await ui.goto("support");
      const panel = await ui.ticket(first.id);
      await expect(panel.getByTestId("l3dp-ticket-claim")).toContainText(
        "免费补印",
      );
      await expect(panel.getByTestId("l3dp-claim-approve")).toHaveText(
        "批准补印",
      );
      await adminPage.screenshot({
        path: fixture.image("operator-claim"),
        animations: "disabled",
      });
      await ui.claimAction("reject", "请核对受损件数");
      await expect(panel.getByTestId("l3dp-ticket-claim")).toContainText(
        "已驳回",
      );
      await ui.dismiss();
      await expect(ui.dialog).toBeHidden();
      const reprint = await submit("reprint");
      await ui.goto("support");
      const reprintPanel = await ui.ticket(reprint.id);
      await ui.claimAction("approve", "同意按原规格补印");
      await expect(reprintPanel.getByTestId("l3dp-ticket-claim")).toContainText(
        "补印中",
      );
      await ui.claimAction("ready");
      await expect(reprintPanel.getByTestId("l3dp-ticket-claim")).toContainText(
        "补寄中",
      );
      // Picked-up fixtures have a future recovery time. No call to SF is needed.
      const shipping = reprintPanel.getByTestId("l3dp-order-shipment");
      const incident = async (attempt: number, action: string) => {
        execPgSQL(`INSERT INTO plugin_l3dp_shipment (
          order_id,ticket_id,factory_id,request_no,attempt_no,carrier_product,tracking_no,
          sender_snapshot,receiver_snapshot,package_snapshot,status,picked_up_at,next_action_at
        ) VALUES (${orderId},${reprint.id},${factory.id},'INC${fixture.stamp}-${attempt}',${attempt},'2','SF${fixture.stamp}-${attempt}',
          '{}','{}','{}','picked_up',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP + interval '1 day')`);
        await shipping.getByRole("button", { name: "刷新物流" }).click();
        await expect(shipping).toContainText(`SF${fixture.stamp}-${attempt}`);
        await shipping.getByRole("button", { name: "处理补寄异常" }).click();
        const confirm = shipping.getByRole("button", { name: action });
        await expect(confirm).toBeDisabled();
        await shipping
          .getByPlaceholder("填写核实结果与协商情况，仅平台可见")
          .fill("核实丢件，平台内部记录");
        await confirm.click();
        await adminPage
          .locator(".ant-popconfirm:visible")
          .getByRole("button", { name: /确\s*定/ })
          .click();
        await expect(shipping).toContainText("核实丢件，平台内部记录");
        await expect(
          shipping.getByRole("button", { name: "处理补寄异常" }),
        ).toHaveCount(0);
      };
      await incident(1, "转为待重新寄送");
      const booking = await ui.openReprintBooking();
      await expect(
        booking.locator("input").filter({ visible: true }).first(),
      ).toBeVisible();
      await expect
        .poll(() =>
          booking
            .locator("input")
            .evaluateAll((nodes) =>
              nodes.map((n) => (n as HTMLInputElement).value),
            ),
        )
        .toContain("3D打印补印件");
      const result = await clientSuccess<{
        ticket: { afterSaleState: string };
      }>(actor.api.get(clientPath(`customer/tickets/${reprint.id}`)));
      expect(result.ticket.afterSaleState).toBe("ready");
      expect(
        queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_refund WHERE order_id=${orderId}`,
        ),
      ).toBe("0");
      await adminPage.screenshot({
        path: fixture.image("operator-reprint"),
        animations: "disabled",
      });
      await booking.getByRole("button", { name: /取\s*消/ }).click();
      await expect(booking).toBeHidden();
      await shipping
        .getByRole("button", { name: "无需重寄，直接结案" })
        .click();
      await expect(
        shipping.getByRole("button", { name: "转为待重新寄送" }),
      ).toHaveCount(0);
      const close = shipping.getByRole("button", { name: "异常关闭工单" });
      await expect(close).toBeDisabled();
      await shipping
        .getByPlaceholder("填写核实结果与协商情况，仅平台可见")
        .fill("已与客户确认无需重寄");
      await close.click();
      await adminPage
        .locator(".ant-popconfirm:visible")
        .getByRole("button", { name: /确\s*定/ })
        .click();
      await expect(reprintPanel.getByTestId("l3dp-ticket-claim")).toContainText(
        "异常关闭",
      );
      await expect(
        shipping.getByRole("button", { name: "预约取件" }),
      ).toHaveCount(0);
      const closed = await clientSuccess<{
        ticket: { afterSaleState: string; resolution: string };
      }>(actor.api.get(clientPath(`customer/tickets/${reprint.id}`)));
      expect(closed.ticket.afterSaleState).toBe("stopped");
      expect(closed.ticket.resolution).toBe("同意按原规格补印");
      await expect(shipping).toContainText("已与客户确认无需重寄");
      expect(
        queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_shipment_event e JOIN plugin_l3dp_shipment s ON s.id=e.shipment_id WHERE s.order_id=${orderId} AND e.source='platform' AND e.event_type='exception'`,
        ),
      ).toBe("2");
      expect(
        queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_shipment WHERE order_id=${orderId} AND status='exception' AND delivered_at IS NULL`,
        ),
      ).toBe("1");
      await adminPage.screenshot({
        path: fixture.image("operator-exception"),
        animations: "disabled",
      });
    } finally {
      if (orderId)
        execPgSQL(
          `DELETE FROM plugin_l3dp_shipment_event WHERE shipment_id IN (SELECT id FROM plugin_l3dp_shipment WHERE order_id=${orderId});
          DELETE FROM plugin_l3dp_shipment WHERE order_id=${orderId};
          UPDATE plugin_l3dp_model SET archived_at=NULL,archive_storage_path=NULL WHERE archive_storage_path='fixture/${fixture.stamp}'`,
        );
      await fixture.dispose();
    }
  });
  test("TC-4h: 同轮两张工单来信与跨页已读按当前页双向同步", async ({
    authenticatedPage: page,
  }) => {
    const ui = new L3dpOperationsPage(page);
    const captures = path.resolve(
      process.cwd(),
      "../../temp",
      new Date()
        .toLocaleDateString("sv-SE", { timeZone: "Asia/Shanghai" })
        .replaceAll("-", ""),
    );
    await mkdir(captures, { recursive: true });
    let lists = 0;
    const ids = [43, 42, 41];
    const base = "**" + pluginApiPath("l3dp", "platform/tickets");
    const unread: Record<number, number> = { 42: 110, 41: 111 };
    const visible = (route: Route) => {
      const params = new URL(route.request().url()).searchParams;
      const size = Number(params.get("pageSize"));
      const offset = (Number(params.get("page")) - 1) * size;
      return [...ids]
        .sort((a, b) => (unread[b] || 0) - (unread[a] || 0) || b - a)
        .slice(offset, offset + size);
    };
    await page.route(base + "?*", (route) => {
      lists++;
      return route.fulfill({
        json: {
          code: 0,
          data: {
            items: visible(route).map((id) => ({
              unreadMessageId: lists === 1 ? undefined : unread[id],
              id,
              ticketNo: "T" + id,
              customerId: id,
              updatedAt: Date.now(),
              title: "打印材料咨询" + id,
              status: "open",
              kind: "consultation",
            })),
            total: ids.length,
          },
        },
      });
    });
    await page.route(base + "/unread*", (route) => {
      const pageIds = visible(route);
      const latest = ids.find((id) => unread[id]) || 0;
      const messages = Object.fromEntries(
        pageIds.filter((id) => unread[id]).map((id) => [id, unread[id]]),
      );
      return route.fulfill({
        json: {
          code: 0,
          data: {
            ticketId: latest,
            messageId: unread[latest] || 0,
            unread: messages,
            pageIds,
            total: ids.length,
          },
        },
      });
    });
    await ui.goto("support");
    await expect(ui.ticketDot(41)).toBeVisible({ timeout: 13000 });
    await expect(ui.ticketDot(42)).toBeVisible();
    await expect(ui.ticketDot(43)).toHaveCount(0);
    expect((await ui.ticketDot(41).boundingBox())!.y).toBeLessThan(
      (await ui.ticketDot(42).boundingBox())!.y,
    );
    await page.screenshot({
      path: path.join(captures, Date.now() + "-ticket-same-poll.png"),
      animations: "disabled",
    });
    delete unread[42];
    await expect(ui.ticketDot(42)).toHaveCount(0, { timeout: 11500 });
    await expect(ui.ticketDot(41)).toBeVisible();
    delete unread[41];
    await expect(ui.ticketDot(41)).toHaveCount(0, { timeout: 11500 });
    expect(lists).toBe(1);
    await page.screenshot({
      path: path.join(captures, Date.now() + "-ticket-cleared.png"),
      animations: "disabled",
    });
    // Ten slots: #33 is on page two until an incoming message moves it ahead of #34.
    ids.push(40, 39, 38, 37, 36, 35, 34, 33);
    await expect(ui.ticketEntry(34)).toBeVisible({ timeout: 12000 });
    await expect(ui.ticketEntry(33)).toHaveCount(0);
    unread[33] = 112;
    await expect(ui.ticketDot(33)).toBeVisible({ timeout: 12000 });
    await expect(ui.ticketEntry(34)).toHaveCount(0);
    delete unread[33];
    await expect(ui.ticketEntry(34)).toBeVisible({ timeout: 12000 });
    await expect(ui.ticketEntry(33)).toHaveCount(0);
    await ui.ticketPage(2);
    await expect(ui.ticketEntry(33)).toBeVisible();
    await expect(ui.ticketEntry(34)).toHaveCount(0);
    await page.screenshot({
      path: path.join(captures, Date.now() + "-ticket-second-page.png"),
      animations: "disabled",
    });
  });
});
