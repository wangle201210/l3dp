import { writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config } from "@host-tests/fixtures/config";
import {
  execPgSQL,
  pgEscapeLiteral,
  queryPgScalar,
} from "@host-tests/support/postgres";
import { L3dpClientLayoutPage } from "../pages/L3dpClientLayoutPage";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
  boxSTL,
} from "../support/l3dp-client-fixture";

test.describe("TC-18 H5长内容及窄容器布局", () => {
  test("TC-18a~g: 原生响应式列表、昵称、地址输入、长标题、真实双模型及终态说明保持可读", async ({
    browser,
  }) => {
    test.setTimeout(360000);
    const fixture = await ClientFixture.create();
    const scenes: unknown[] = [];
    const widths = [320, 390, 768, 1024, 1280];
    const demoCount = () =>
      Number(
        queryPgScalar(
          "SELECT count(*) FROM plugin_l3dp_order WHERE order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$'",
        ),
      );
    const before = demoCount();
    try {
      const actor = await fixture.actor("longui");
      const customer = await fixture.register(actor);
      const nickname = "LongCustomerNicknameWithoutAnySpaces"
        .repeat(2)
        .slice(0, 64);
      await clientSuccess(
        actor.api.put("user/profile", { data: { nickname } }),
      );
      const material = await fixture.material();
      await fixture.material("B");
      const address = await fixture.address(actor);
      const ticketTitle = `LongTicketTitleWithoutBreak${fixture.stamp}`.repeat(
        3,
      );
      const ticket = await clientSuccess<{ id: number }>(
        actor.api.post(clientPath("customer/tickets"), {
          data: {
            title: ticketTitle,
            kind: "consultation",
            content: `客服正文${fixture.stamp}：${"长消息保留完整内容。".repeat(20)}`,
            clientMessageKey: `layout-${fixture.stamp}`,
          },
        }),
      );
      const notice = await fixture.notice();
      const noticeTitle = `PublishedNoticeWithoutSpaces${fixture.stamp}`.repeat(
        3,
      );
      const noticeMarker = `__l3dpNoticeProbe${fixture.stamp}`;
      const noticeBody = `H5只读公告${fixture.stamp}`;
      const noticeContent = `<p>${noticeBody}</p><script>window["${noticeMarker}"]=true;parent["${noticeMarker}"]=true;</script>`;
      // Only this fixture's published draft projection changes; no owner broadcast is invoked.
      execPgSQL(
        `UPDATE plugin_linapro_content_notice SET title='${pgEscapeLiteral(noticeTitle)}',content='${pgEscapeLiteral(noticeContent)}' WHERE id=${notice.id}`,
      );
      const context = await browser.newContext({
        viewport: { width: 390, height: 844 },
        locale: "zh-CN",
      });
      try {
        const page = await context.newPage();
        const ui = new L3dpClientLayoutPage(page, config.baseURL);
        scenes.push({ sandboxDiagnostics: ui.sandboxDiagnostics });
        const capture = async (name: string, width: number) => {
          const native = await ui.inspect(name, width);
          expect(native.problems).toEqual([]);
          await ui.bounds();
          scenes.push({ name, width, native });
          await ui.capture(fixture.image(`long-layout-${width}-${name}`));
          await ui.captureBottom(
            fixture.image(`long-layout-${width}-${name}-bottom`),
          );
        };
        await ui.goto();
        await ui.login(actor.username, actor.password);
        for (const width of widths) {
          await page.setViewportSize({ width, height: 844 });
          await ui.nav("mine");
          await expect(page.locator(".profile-banner h2")).toHaveText(nickname);
          scenes.push({ width, profile: await ui.readableProfile() });
          await capture("profile", width);
          await ui.nav("address");
          await expect(ui.item(`address-${address.id}`)).toContainText(
            "13800000012",
          );
          scenes.push({ width, addressRows: await ui.readableRecords() });
          await capture("address", width);
          await ui.item(`address-edit-${address.id}`).click();
          await expect(ui.item("address-phone")).toHaveValue("13800000012");
          scenes.push({ width, inputs: await ui.readableAddressInputs() });
          await capture("address-modal", width);
          await ui.closeModal();
          await ui.nav("mine");
          await ui.nav("support");
          await expect(ui.item(`ticket-${ticket.id}`)).toContainText(
            ticketTitle,
          );
          scenes.push({ width, ticketRows: await ui.readableRecords() });
          await capture("tickets", width);
          await ui
            .item(`ticket-${ticket.id}`)
            .getByRole("button", { name: "查看沟通", exact: true })
            .click();
          await expect(ui.item("message-input")).toBeVisible();
          scenes.push({ width, ticketDialog: await ui.readableDialogTitle() });
          await capture("ticket-dialog", width);
          await ui.closeModal();
          await ui.nav("mine");
          await ui.nav("notices");
          await expect(ui.item(`notice-${notice.id}`)).toBeVisible();
          scenes.push({ width, noticeRows: await ui.readableRecords() });
          await capture("notices", width);
          await ui.item(`notice-${notice.id}`).click();
          scenes.push({
            width,
            noticeSandbox: await ui.sandboxedNotice(noticeMarker, noticeBody),
          });
          scenes.push({ width, noticeDialog: await ui.readableDialogTitle() });
          await capture("notice-dialog", width);
          await ui.closeModal();
        }
        await page.setViewportSize({ width: 390, height: 844 });
        const modelsPath = clientPath("customer/models");
        const initialModels = page.waitForResponse(
          (response) => new URL(response.url()).pathname === modelsPath,
        );
        await ui.nav("quote");
        await clientSuccess(initialModels);
        const modelIds: number[] = [];
        for (const suffix of ["A", "B"]) {
          const recent =
            suffix === "A" ? await ui.holdRequest(modelsPath, "GET") : null;
          const uploaded = page.waitForResponse(
            (response) =>
              new URL(response.url()).pathname ===
                clientPath("customer/files") &&
              response.request().method() === "POST",
          );
          const registered = page.waitForResponse(
            (response) =>
              new URL(response.url()).pathname ===
                clientPath("customer/models") &&
              response.request().method() === "POST",
          );
          await ui.upload(
            `Distinct-${suffix}-${"LongRevisionWithoutSpaces".repeat(5)}.stl`,
            boxSTL(`distinct source ${suffix}`),
          );
          fixture.files.add(
            (await clientSuccess<{ fileId: string }>(uploaded)).fileId,
          );
          const model = await clientSuccess<{ id: number }>(registered);
          modelIds.push(model.id);
          if (recent) {
            const selection = ui
              .item(`model-${model.id}`)
              .getByRole("checkbox");
            try {
              await recent.waitUntilHeld();
              await expect(selection).toBeChecked();
              await selection.uncheck();
            } finally {
              await recent.release();
            }
            await expect(ui.item("upload-progress")).toBeHidden();
            await expect(selection).not.toBeChecked();
            await expect(ui.item("quote-next")).toBeDisabled();
            await selection.check();
          }
          await expect(ui.item(`model-status-${model.id}`)).toContainText(
            "解析完成",
            { timeout: 100000 },
          );
        }
        expect(
          new Set(modelIds).size,
          "The fixture must not reuse one SHA-deduplicated model",
        ).toBe(2);
        const historical = page.waitForResponse((response) => {
          const url = new URL(response.url());
          return url.pathname === modelsPath && url.searchParams.has("ids[]");
        });
        await ui.reselectDuringHistoryRefresh(modelsPath, modelIds[0]!);
        const refreshed = await clientSuccess<{ items: Array<{ id: number }> }>(
          historical,
        );
        expect(refreshed.items.map((item) => item.id)).toEqual([modelIds[1]]);
        await ui.next();
        await ui.selectMaterial(
          modelIds[0]!,
          `H5真实计价材料B${fixture.stamp}`,
        );
        await ui.selectMaterial(modelIds[1]!, `H5真实计价材料${fixture.stamp}`);
        await ui.applyMaterialToAll(`H5真实计价材料${fixture.stamp}`, modelIds);
        for (const width of widths) {
          await page.setViewportSize({ width, height: 844 });
          await capture("two-model-materials", width);
        }
        const quoted = page.waitForResponse((response) => {
          const url = new URL(response.url());
          const ids = url.searchParams.getAll("materialIds[]");
          return (
            url.pathname === clientPath("customer/quotation") &&
            ids.length === modelIds.length &&
            ids.every((id) => id === String(material.id))
          );
        });
        await ui.next();
        const quote = await clientSuccess<{
          items: Array<{ modelId: number; materialId: number }>;
        }>(quoted);
        expect(quote.items.map((item) => item.modelId).sort()).toEqual(
          [...modelIds].sort(),
        );
        expect(
          quote.items.every((item) => item.materialId === material.id),
        ).toBe(true);
        await expect(ui.item("quote-step")).toHaveText("3");
        for (const width of widths) {
          await page.setViewportSize({ width, height: 844 });
          scenes.push({ width, summaries: await ui.readableSummaries() });
          await capture("two-model-checkout", width);
          await ui.item("nav-address").click();
          await expect(
            page.locator(".ant-drawer-content:visible"),
          ).toBeVisible();
          scenes.push({ width, drawerRows: await ui.readableRecords() });
          await capture("address-drawer", width);
          await page.locator(".ant-drawer-close:visible").click();
        }
        const factory = await fixture.factory();
        const terminalStates = [
          ["cancelled", "订单已取消，可重新发起打印。"],
          ["refunding", "退款处理中，最新进度将在这里更新。"],
          ["refunded", "退款已完成，可在订单记录中查看处理结果。"],
        ] as const;
        for (const [status, explanation] of terminalStates) {
          const orderId = fixture.commercialOrder(
            customer.customerId,
            `COPY${status}`,
            status === "cancelled" ? "pending_payment" : "pending_review",
            material.id,
            factory.id,
          );
          if (status === "cancelled")
            await clientSuccess(
              actor.api.delete(clientPath(`customer/orders/${orderId}`)),
            );
          else
            execPgSQL(
              `UPDATE plugin_l3dp_order SET status='${status}',refunded_at=${status === "refunded" ? "CURRENT_TIMESTAMP" : "NULL"} WHERE id=${orderId}`,
            );
          await ui.goto(`orders/${orderId}`);
          await expect(page.locator(".order-state p").first()).toHaveText(
            explanation,
          );
          await expect(
            page.locator(".order-state p").first(),
          ).not.toContainText("制作与物流");
          for (const width of widths) {
            await page.setViewportSize({ width, height: 844 });
            await capture(`order-${status}`, width);
          }
        }
        const rejected = fixture.commercialOrder(
          customer.customerId,
          "COPYREJECTED",
          "pending_review",
          material.id,
          factory.id,
        );
        execPgSQL(
          `UPDATE plugin_l3dp_order SET status='refunding',review_status='rejected',reviewed_by='1',reviewed_at=CURRENT_TIMESTAMP,review_note='模型壁厚不足，无法制作' WHERE id=${rejected}`,
        );
        await ui.goto(`orders/${rejected}`);
        await expect(page.locator(".order-state p").first()).toHaveText(
          "审图未通过，已申请全额退款。模型壁厚不足，无法制作",
        );
        await expect(page.locator(".order-state p").first()).not.toContainText(
          "退款处理中",
        );
        await capture("order-rejected-reason", 1280);
      } finally {
        await context.close();
      }
    } finally {
      await fixture.dispose();
      const after = demoCount();
      await writeFile(
        path.join(
          fixture.output,
          `${fixture.stamp}-h5-long-layout-metrics.json`,
        ),
        JSON.stringify(
          { demoBefore: before, demoAfter: after, scenes },
          null,
          2,
        ),
      );
      expect(after).toBe(before);
    }
  });
});
