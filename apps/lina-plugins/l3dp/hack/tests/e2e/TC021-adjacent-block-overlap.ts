import type { Route } from "@playwright/test";
import { test, expect } from "@host-tests/fixtures/auth";
import { writeFile } from "node:fs/promises";
import { ClientFixture, clientPath } from "../support/l3dp-client-fixture";
import { L3dpAdjacentBlocksPage } from "../pages/L3dpAdjacentBlocksPage";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";

test.describe("TC-21 提示与相邻业务内容无覆盖", () => {
  test("TC-21a~d: 物流单多行警告与一多条轨迹、空态及读取失败均不相交", async ({
    adminPage,
  }) => {
    test.setTimeout(240000);
    const fixture = await ClientFixture.create(),
      readings: Array<Record<string, unknown>> = [];
    try {
      const actor = await fixture.actor("adjacent21"),
        customer = await fixture.register(actor);
      const material = await fixture.material(),
        factory = await fixture.factory();
      const id = fixture.commercialOrder(
        customer.customerId,
        "ADJ21",
        "shipped",
        material.id,
        factory.id,
        true,
      );
      const now = Date.now();
      let mode = "single";
      const warning = "演示物流编号，不对应真实承运商，不可发起第三方操作。";
      const urlMatch = (url: URL) =>
        url.pathname === clientPath(`platform/orders/${id}/shipment`);
      const project = async (route: Route) => {
        expect(route.request().method()).toBe("GET");
        // Isolated rendering projection, never a provider success or a persisted shipment write.
        if (mode === "failure") {
          await route.fulfill({
            status: 503,
            json: { code: 51, message: "本例物流读取失败" },
          });
          return;
        }
        const events =
          mode === "none"
            ? []
            : Array.from({ length: mode === "multi" ? 3 : 1 }, (_, i) => ({
                type: "delivered",
                at: now - i * 60000,
                description:
                  i === 0
                    ? "演示：已签收，仍需客户或平台确认完成。"
                    : "物流事件说明，用于检查多条记录的自然布局。",
              }));
        await route.fulfill({
          status: 200,
          json: {
            code: 0,
            data: {
              shipment: {
                id: 999999,
                orderId: id,
                requestNo: `UI_ONLY_ADJ${fixture.stamp}`,
                trackingNo: "UI_ONLY_TRACKING",
                status: "delivered",
                handedOverAt: now - 100000,
                pickedUpAt: now - 90000,
                deliveredAt: now,
                version: 0,
                lastError:
                  mode === "clean"
                    ? ""
                    : mode === "multi"
                      ? warning.repeat(4)
                      : warning,
              },
              events,
            },
          },
        });
      };
      await adminPage.route(urlMatch, project);
      const ui = new L3dpAdjacentBlocksPage(adminPage),
        visual = new L3dpVisualPage(adminPage);
      try {
        for (const width of [1280, 768, 639]) {
          await adminPage.setViewportSize({ width, height: 960 });
          for (const theme of ["light", "dark"] as const) {
            await visual.theme(theme);
            mode = "single";
            await ui.goto(id);
            for (const state of [
              "single",
              "multi",
              "none",
              "clean",
              "failure",
            ]) {
              mode = state;
              if (state !== "single") {
                const response = adminPage.waitForResponse(
                  (r) =>
                    new URL(r.url()).pathname ===
                    clientPath(`platform/orders/${id}/shipment`),
                );
                await ui.reloadShipping();
                await response;
              }
              await expect(ui.shipping.locator(".ant-skeleton")).toHaveCount(0);
              if (state === "failure") {
                await expect(
                  ui.shipping.getByText(
                    "暂时无法读取物流信息，请刷新后重试。",
                    { exact: true },
                  ),
                ).toBeVisible();
                await expect(ui.shipping.locator(".ant-timeline")).toHaveCount(
                  0,
                );
              } else if (state === "clean") {
                await expect(ui.shipping.locator(".ant-alert")).toHaveCount(0);
                await expect(
                  ui.shipping.locator(".ant-timeline-item"),
                ).toHaveCount(1);
              } else
                readings.push({
                  width,
                  theme,
                  state,
                  ...(await ui.warningSeparated(warning, state !== "none")),
                });
              await ui.shipping.scrollIntoViewIfNeeded();
              await adminPage.screenshot({
                path: fixture.image(`adjacent-${width}-${theme}-${state}`),
                animations: "disabled",
                fullPage: false,
              });
            }
            await ui.close();
          }
        }
      } finally {
        await adminPage.unroute(urlMatch, project);
      }
    } finally {
      await writeFile(
        fixture.image("adjacent-block-metrics").replace(".png", ".json"),
        JSON.stringify(readings, null, 2),
      );
      await fixture.dispose();
    }
  });
});
