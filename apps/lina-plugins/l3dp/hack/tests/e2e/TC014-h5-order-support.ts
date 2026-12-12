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
});
