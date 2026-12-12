import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { pluginApiPath } from "@host-tests/fixtures/config";
import { execPgSQL } from "@host-tests/support/postgres";
import { L3dpOperationsPage } from "../pages/L3dpOperationsPage";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";

test.describe("TC-3 l3dp 周结与打款登记", () => {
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
  test("TC-3a~d: 生成和重放不重复结算，冻结金额且凭证必填", async ({
    adminPage,
  }) => {
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const ui = new L3dpOperationsPage(adminPage);
    const stamp = Date.now();
    const name = `周结界面验证${stamp}`;
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    let shopId = 0;
    let statementId = 0;
    try {
      const shop = await api.post(pluginApiPath("l3dp", "platform/shops"), {
        data: {
          code: `FIN${stamp}`,
          name,
          status: "active",
          commissionRateBps: 1000,
          payee: { name: "隔离测试收款人", account: "E2E-NO-TRANSFER" },
        },
      });
      const shopPayload = await shop.json();
      expect(shopPayload.code).toBe(0);
      shopId = Number(shopPayload.data.id);
      await ui.goto("settlements");
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-finance-loaded.png`),
        fullPage: true,
        animations: "disabled",
      });
      const dialog = await ui.generate(name);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-finance-generate.png`),
        fullPage: true,
        animations: "disabled",
      });
      const generated = adminPage.waitForResponse(
        (r) =>
          r.url().includes(pluginApiPath("l3dp", "platform/settlements")) &&
          r.request().method() === "POST",
      );
      await ui.confirm();
      const payload = await (await generated).json();
      expect(payload.code).toBe(0);
      const statement = payload.data;
      statementId = Number(statement.id);
      expect(statementId).toBeGreaterThan(0);
      expect(statement.orderCount).toBe(0);
      expect(statement.commissionAmountFen).toBe(0);
      await expect(dialog).toBeHidden();
      await expect(
        adminPage.getByText(statement.settlementNo, { exact: true }).first(),
      ).toBeVisible();
      const replay = await api.post(
        pluginApiPath("l3dp", "platform/settlements"),
        { data: { shopId, periodStart: statement.periodStart } },
      );
      expect((await replay.json()).data.id).toBe(statementId);
      const firstDetailRead = adminPage.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            pluginApiPath("l3dp", `platform/settlements/${statementId}`) &&
          response.request().method() === "GET",
      );
      const detail = await ui.statement(statementId, "detail");
      const firstDetailPayload = await (await firstDetailRead).json();
      expect(firstDetailPayload.code).toBe(0);
      expect(firstDetailPayload.data.total).toBe(0);
      expect(firstDetailPayload.data.statement.id).toBe(statementId);
      await expect(
        detail.getByText(statement.settlementNo, { exact: true }),
      ).toBeVisible();
      expect(firstDetailPayload.data.items).toEqual([]);
      await expect(detail.getByText("0 笔订单", { exact: true })).toBeVisible();
      await expect(
        detail.getByText("¥0.00", { exact: true }).first(),
      ).toBeVisible();
      await ui.dismiss();
      const payment = await ui.statement(statementId, "pay");
      await ui.confirmPayment();
      await expect(payment).toBeVisible();
      await expect(payment.getByLabel("打款流水 / 凭证")).toHaveAttribute(
        "aria-invalid",
        "true",
      );
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-finance-invalid-reference.png`),
        fullPage: true,
        animations: "disabled",
      });
      const reference = `E2E-NO-TRANSFER-${stamp}`;
      await ui.payment(reference);
      const marked = adminPage.waitForResponse(
        (r) =>
          r.url().includes(`/settlements/${statementId}/payment`) &&
          r.request().method() === "PUT",
      );
      await ui.confirmPayment();
      expect((await (await marked).json()).code).toBe(0);
      await expect(payment).toBeHidden();
      const saved = await api.get(
        pluginApiPath("l3dp", `platform/settlements/${statementId}`),
      );
      const record = (await saved.json()).data.statement;
      expect(record.status).toBe("paid");
      expect(record.paymentReference).toBe(reference);
      expect(record.commissionAmountFen).toBe(0);
      await expect(
        adminPage.getByText(statement.settlementNo, { exact: true }).first(),
      ).toBeVisible();
      await expect(
        adminPage.getByText("已打款", { exact: true }).first(),
      ).toBeVisible();
      const paidRow = adminPage
        .getByText(statement.settlementNo, { exact: true })
        .first();
      // Nested tab tables must stay within their explicit container after modal cycles.
      const tableHeight = await paidRow
        .locator(
          "xpath=ancestor::div[contains(concat(' ',normalize-space(@class),' '),' vxe-table--body-wrapper ')][1]",
        )
        .evaluate((el) => el.getBoundingClientRect().height);
      const financeGrid = adminPage
        .getByTestId("l3dp-settlement-panel")
        .locator(".l3dp-grid");
      expect(tableHeight).toBeLessThanOrEqual(
        (await financeGrid.boundingBox())!.height,
      );
      await new L3dpVisualPage(adminPage).paginationInsideCard(
        adminPage.getByTestId("l3dp-settlement-panel"),
      );
      await paidRow.scrollIntoViewIfNeeded();
      await expect(paidRow).toBeInViewport();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-finance-paid.png`),
        fullPage: true,
        animations: "disabled",
      });
    } finally {
      // Financial records are immutable in product APIs; only this isolated fixture is removed.
      if (Number.isSafeInteger(statementId) && statementId > 0)
        execPgSQL(
          `DELETE FROM plugin_l3dp_settlement_item WHERE settlement_id=${statementId}; DELETE FROM plugin_l3dp_settlement WHERE id=${statementId};`,
        );
      if (shopId)
        await api.delete(pluginApiPath("l3dp", `platform/shops/${shopId}`));
      await api.dispose();
    }
  });
});
