import { test, expect } from "@host-tests/fixtures/auth";
import { writeFile } from "node:fs/promises";
import { execPgSQL } from "@host-tests/support/postgres";
import { ClientFixture } from "../support/l3dp-client-fixture";
import { L3dpConditionalLayoutPage } from "../pages/L3dpConditionalLayoutPage";

test.describe("TC-17 管理端条件操作栏与外框布局", () => {
  test("TC-17a~d: 条件分区保留间距、动作居中且无空操作栏", async ({
    adminPage,
  }) => {
    test.setTimeout(240000);
    const fixture = await ClientFixture.create();
    const evidence: Array<Record<string, unknown>> = [];
    try {
      const actor = await fixture.actor("layout17");
      const customer = await fixture.register(actor);
      const material = await fixture.material(),
        factory = await fixture.factory();
      const cases = [
        {
          key: "review",
          status: "pending_review",
          signed: false,
          assigned: false,
          actions: ["人工审图"],
        },
        {
          key: "unassigned",
          status: "pending_production",
          signed: false,
          assigned: false,
          actions: ["分配工厂"],
        },
        {
          key: "assigned",
          status: "pending_production",
          signed: false,
          assigned: true,
          actions: ["变更工厂", "记录开始生产"],
        },
        {
          key: "producing",
          status: "pending_production",
          signed: false,
          assigned: true,
          actions: ["记录生产完成"],
        },
        {
          key: "signed",
          status: "shipped",
          signed: true,
          assigned: true,
          actions: ["确认订单完成"],
        },
        {
          key: "unsigned",
          status: "shipped",
          signed: false,
          assigned: true,
          actions: [],
        },
        {
          key: "completed",
          status: "completed",
          signed: true,
          assigned: true,
          actions: [],
        },
        {
          key: "unpaid",
          status: "pending_payment",
          signed: false,
          assigned: false,
          actions: [],
        },
      ];
      const records = cases.map((c) => {
        const id = fixture.commercialOrder(
          customer.customerId,
          `L17${c.key}`,
          c.status,
          material.id,
          factory.id,
          c.signed,
        );
        if (c.assigned && c.status === "pending_production")
          execPgSQL(
            `UPDATE plugin_l3dp_order SET factory_id=${factory.id},assigned_at=CURRENT_TIMESTAMP${c.key === "producing" ? ",status='producing',production_started_at=CURRENT_TIMESTAMP" : ""} WHERE id=${id}`,
          );
        execPgSQL(
          `UPDATE plugin_l3dp_order SET review_note='${c.key === "unpaid" || c.key === "completed" ? "" : c.key === "signed" ? "模型规格已确认，进入平台工厂协调流程。".repeat(8) : "模型规格已确认，进入平台工厂协调流程。"}' WHERE id=${id}`,
        );
        return { ...c, id };
      });
      const ui = new L3dpConditionalLayoutPage(adminPage);
      for (const width of [1280, 768, 639]) {
        await adminPage.setViewportSize({ width, height: 960 });
        for (const item of records) {
          await ui.goto(item.id);
          const sectionGaps = await ui.inspectSections();
          expect(sectionGaps.length).toBeGreaterThan(3);
          for (const pair of sectionGaps)
            expect(
              pair.gap,
              JSON.stringify({ width, state: item.key, ...pair }),
            ).toBeGreaterThanOrEqual(23);
          evidence.push({ width, state: item.key, sectionGaps });
          if (!item.actions.length) await expect(ui.actionBar()).toHaveCount(0);
          else {
            for (const name of item.actions)
              await expect(
                ui.detail.getByRole("button", { name, exact: true }),
              ).toBeVisible();
            const metric = await ui.inspectActions();
            evidence.push({ width, state: item.key, ...metric });
            await adminPage.screenshot({
              path: fixture.image(`order-actions-${width}-${item.key}`),
              animations: "disabled",
              fullPage: false,
            });
            expect(metric.boxes.map((b) => b.label)).toEqual(item.actions);
            expect(
              Math.abs(metric.topGap - metric.bottomGap),
              JSON.stringify(metric),
            ).toBeLessThanOrEqual(3);
            expect(
              Math.abs(metric.centerDelta),
              JSON.stringify(metric),
            ).toBeLessThanOrEqual(1.5);
            expect(metric.topGap).toBeGreaterThanOrEqual(4);
            expect(metric.bottomGap).toBeGreaterThanOrEqual(4);
            for (const button of metric.boxes) {
              expect(button.left).toBeGreaterThanOrEqual(metric.left + 4);
              expect(button.right).toBeLessThanOrEqual(metric.right - 4);
            }
          }
          await ui.closeDetail();
        }
      }
    } finally {
      await writeFile(
        fixture.image("order-action-layout-metrics").replace(".png", ".json"),
        JSON.stringify(evidence, null, 2),
      );
      await fixture.dispose();
    }
  });
});
