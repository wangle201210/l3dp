import { test, expect } from "@host-tests/fixtures/auth";
import { L3dpConversationPage } from "../pages/L3dpConversationPage";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
} from "../support/l3dp-client-fixture";

test.describe("TC-16 H5文字客服对话自动更新", () => {
  test("TC-16a~f: 5秒读取真实客服回复，保留历史、错误恢复、隐藏暂停与关闭停止", async ({
    page,
  }) => {
    test.setTimeout(150000);
    const fixture = await ClientFixture.create();
    try {
      const actor = await fixture.actor("poll");
      await fixture.register(actor);
      const oldest = `最早咨询${fixture.stamp}`;
      const ticket = await clientSuccess<{ id: number }>(
        actor.api.post(clientPath("customer/tickets"), {
          data: {
            title: `轮询咨询${fixture.stamp}`,
            kind: "consultation",
            content: oldest,
            clientMessageKey: `first-${fixture.stamp}`,
          },
        }),
      );
      // Real owner APIs provide enough history for a second page without sending any external notification.
      for (let i = 0; i < 50; i++)
        await clientSuccess(
          fixture.admin.post(
            clientPath(`platform/tickets/${ticket.id}/messages`),
            {
              data: {
                content: `历史回复${i}-${fixture.stamp}`,
                clientMessageKey: `history-${fixture.stamp}-${i}`,
              },
            },
          ),
        );
      const detailPath = clientPath(`customer/tickets/${ticket.id}`);
      let reads = 0;
      page.on("request", (request) => {
        if (
          request.method() === "GET" &&
          new URL(request.url()).pathname === detailPath
        )
          reads++;
      });
      const ui = new L3dpConversationPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(actor.username, actor.password);
      await ui.nav("mine");
      await ui.nav("support");
      await ui.openConversation(ticket.id);
      await expect(page.locator('input[type="file"]')).toHaveCount(0);
      await ui.item("messages-older").click();
      await ui.expectMessage(oldest);
      await ui.expectUniqueMessages(51);

      const reply = `无需手动刷新${fixture.stamp}`;
      await clientSuccess(
        fixture.admin.post(
          clientPath(`platform/tickets/${ticket.id}/messages`),
          {
            data: {
              content: reply,
              clientMessageKey: `latest-${fixture.stamp}`,
            },
          },
        ),
      );
      await ui.expectMessage(reply);
      await ui.expectMessage(oldest);
      await ui.expectUniqueMessages(52);
      await ui.capture(fixture.image("poll-latest-with-history"));

      let failNext = true;
      const routePattern = `**${detailPath}`;
      await page.route(routePattern, async (route) => {
        if (failNext) {
          failNext = false;
          await route.abort("failed");
        } else await route.continue();
      });
      try {
        await expect(ui.item("conversation-error")).toBeVisible({
          timeout: 8500,
        });
        await expect(ui.item("conversation-error")).toContainText(
          "消息暂未更新，将自动重试。",
        );
        await expect(ui.item("conversation-error")).not.toContainText(
          /订单|付款/,
        );
        await ui.expectMessage(reply);
        await ui.capture(fixture.image("poll-error-keeps-history"));
        await expect(ui.item("conversation-error")).toHaveCount(0, {
          timeout: 8500,
        });
        await ui.expectUniqueMessages(52);
      } finally {
        await page.unroute(routePattern);
      }

      await ui.setVisible(false);
      const hiddenReads = reads;
      for (let i = 0; i < 51; i++)
        await clientSuccess(
          fixture.admin.post(
            clientPath(`platform/tickets/${ticket.id}/messages`),
            {
              data: {
                content: `离线期间回复${i}-${fixture.stamp}`,
                clientMessageKey: `hidden-${fixture.stamp}-${i}`,
              },
            },
          ),
        );
      await page.waitForTimeout(5500);
      expect(reads, "隐藏页面不能轮询当前对话").toBe(hiddenReads);
      const resumed = page.waitForRequest(
        (request) =>
          request.method() === "GET" &&
          new URL(request.url()).pathname === detailPath,
        { timeout: 3000 },
      );
      await ui.setVisible(true);
      await resumed;
      await ui.expectMessage(`离线期间回复0-${fixture.stamp}`);
      await ui.expectUniqueMessages(103);
      await ui.expectMessage(oldest);
      const customerReply = `继续文字沟通${fixture.stamp}`;
      await ui.message(customerReply);
      await ui.expectMessage(customerReply);
      await ui.expectMessage(oldest);
      await ui.expectUniqueMessages(104);
      await ui.capture(fixture.image("poll-resumed"));

      await ui.closeModal();
      const closedReads = reads;
      await page.waitForTimeout(5500);
      expect(reads, "关闭对话后不能继续发起读取").toBe(closedReads);
      await ui.openConversation(ticket.id);
      await page.evaluate(() => {
        location.hash = "/home";
      });
      await expect(ui.item("page-home")).toBeVisible();
      const unmountedReads = reads;
      await page.waitForTimeout(5500);
      expect(reads, "离开客服组件后不能继续轮询").toBe(unmountedReads);
      await ui.bounds();
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-16h: 提交旧问题后迟到的创建结果保留草稿和当前工单", async ({
    page,
  }) => {
    const fixture = await ClientFixture.create();
    let release: (() => void) | undefined;
    try {
      const actor = await fixture.actor("latecreate");
      await fixture.register(actor);
      const ticket = await clientSuccess<{ id: number }>(
        actor.api.post(clientPath("customer/tickets"), {
          data: {
            title: "当前工单",
            kind: "consultation",
            content: "处理中的问题",
            clientMessageKey: `current-${fixture.stamp}`,
          },
        }),
      );
      const ui = new L3dpConversationPage(page);
      await ui.goto();
      await ui.login(actor.username, actor.password);
      await ui.nav("mine");
      await ui.nav("support");
      let submitted = false;
      const gate = new Promise<void>((resolve) => {
        release = resolve;
      });
      await page.route(
        `**${clientPath("customer/tickets")}`,
        async (route) => {
          const response = await route.fetch();
          submitted = true;
          await gate;
          await route.fulfill({ response });
        },
        { times: 1 },
      );
      await ui.item("support-new").click();
      await ui.item("support-title").fill("第一次提交");
      await ui.item("support-content").fill("原始问题");
      await ui.item("support-create").click();
      await expect.poll(() => submitted).toBe(true);
      await ui.item("support-content").fill("尚未发送的草稿");
      await ui.closeModal();
      await ui.openConversation(ticket.id);
      release?.();
      await expect(page.getByText("问题已提交", { exact: true })).toBeVisible();
      await ui.expectMessage("处理中的问题");
      await ui.closeModal();
      await ui.item("support-new").click();
      await expect(ui.item("support-content")).toHaveValue("尚未发送的草稿");
      await ui.capture(fixture.image("late-create-draft"));
    } finally {
      release?.();
      await fixture.dispose();
    }
  });

  test("TC-16g: 关闭旧工单后迟到读取不能覆盖新工单", async ({ page }) => {
    test.setTimeout(90000);
    const fixture = await ClientFixture.create();
    let release: (() => void) | undefined;
    try {
      const actor = await fixture.actor("latepoll");
      await fixture.register(actor);
      const tickets = [];
      for (const suffix of ["A", "B"])
        tickets.push(
          await clientSuccess<{ id: number }>(
            actor.api.post(clientPath("customer/tickets"), {
              data: {
                title: `独立工单${suffix}${fixture.stamp}`,
                kind: "consultation",
                content: `工单${suffix}原文${fixture.stamp}`,
                clientMessageKey: `${suffix}-${fixture.stamp}`,
              },
            }),
          ),
        );
      const ui = new L3dpConversationPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(actor.username, actor.password);
      await ui.nav("mine");
      await ui.nav("support");
      const oldPath = clientPath(`customer/tickets/${tickets[0]!.id}`);
      let intercepted = false;
      const gate = new Promise<void>((resolve) => {
        release = resolve;
      });
      const delayed = async (route: import("@playwright/test").Route) => {
        const response = await route.fetch();
        intercepted = true;
        await gate;
        await route.fulfill({ response });
      };
      await page.route(`**${oldPath}`, delayed);
      await ui
        .item(`ticket-${tickets[0]!.id}`)
        .getByRole("button", { name: "查看沟通", exact: true })
        .click();
      await expect.poll(() => intercepted, { timeout: 5000 }).toBe(true);
      await ui.closeModal();
      await ui.openConversation(tickets[1]!.id);
      await ui.expectMessage(`工单B原文${fixture.stamp}`);
      release?.();
      await page.waitForTimeout(300);
      await expect(ui.conversation()).toContainText(
        `独立工单B${fixture.stamp}`,
      );
      await expect(
        ui
          .conversation()
          .getByText(`工单A原文${fixture.stamp}`, { exact: true }),
      ).toHaveCount(0);
      await ui.capture(fixture.image("poll-late-ticket-isolated"));
      await ui.bounds();
      await page.unroute(`**${oldPath}`, delayed);
    } finally {
      release?.();
      await fixture.dispose();
    }
  });
});
