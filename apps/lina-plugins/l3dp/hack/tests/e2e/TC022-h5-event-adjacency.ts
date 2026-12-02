import { writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config } from "@host-tests/fixtures/config";
import { queryPgScalar } from "@host-tests/support/postgres";
import { L3dpEventAdjacencyPage } from "../pages/L3dpEventAdjacencyPage";
import {
  ClientFixture,
  clientDenied,
  clientPath,
  clientSuccess,
} from "../support/l3dp-client-fixture";

test.describe("TC-22 H5订单时间线与相邻块", () => {
  test("TC-22a~d: 0/1/4个只读事件逐项可见，长轨迹不进入运单摘要，错误恢复保留订单内容", async ({
    browser,
  }) => {
    test.setTimeout(180000);
    const fixture = await ClientFixture.create();
    const metrics: unknown[] = [];
    const demoCount = () =>
      Number(
        queryPgScalar(
          "SELECT count(*) FROM plugin_l3dp_order WHERE order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$'",
        ),
      );
    const before = demoCount();
    try {
      const actor = await fixture.actor("eventui");
      const other = await fixture.actor("eventother");
      const customer = await fixture.register(actor);
      await fixture.register(other);
      const material = await fixture.material();
      const factory = await fixture.factory();
      const id = fixture.commercialOrder(
        customer.customerId,
        "EVENTUI",
        "shipped",
        material.id,
        factory.id,
        false,
      );
      const actualDetail = await clientSuccess<{
        order: { createdAt: number };
      }>(actor.api.get(clientPath(`customer/orders/${id}`)));
      await clientDenied(other.api.get(clientPath(`customer/orders/${id}`)));
      await clientDenied(
        other.api.get(clientPath(`customer/orders/${id}/shipment`)),
      );
      const context = await browser.newContext({
        viewport: { width: 390, height: 844 },
        locale: "zh-CN",
      });
      try {
        const page = await context.newPage();
        const ui = new L3dpEventAdjacencyPage(page, config.baseURL);
        await ui.goto();
        await ui.login(actor.username, actor.password);
        for (const width of [320, 390, 768, 1280]) {
          await page.setViewportSize({ width, height: 844 });
          for (const count of [0, 1, 4]) {
            const orderEvents = Array.from({ length: count }, (_, index) => ({
              type: "created",
              toStatus: "shipped",
              createdAt: actualDetail.order.createdAt + index * 1000,
              note: `只读布局投影订单记录${index}：${"不代表新发生的订单操作，仅验证文字排列。".repeat(index % 2 ? 5 : 1)}`,
            }));
            const shipmentEvents = Array.from(
              { length: count },
              (_, index) => ({
                type: "layout_only",
                at: actualDetail.order.createdAt + index * 1000,
                description: `只读布局投影轨迹${index}：${"不代表真实承运轨迹，仅验证多行显示。".repeat(index % 2 ? 5 : 1)}`,
              }),
            );
            const release = await ui.projectEvents(
              id,
              orderEvents,
              shipmentEvents,
            );
            try {
              await ui.goto(`orders/${id}`);
              await expect(ui.item("detail-status")).toHaveText("已发货");
              await expect(ui.item("detail-complete")).toHaveCount(0);
              await expect(ui.item("detail-refund")).toHaveCount(0);
              await expect(ui.item("shipment-summary")).toContainText(
                "LAYOUT_ONLY_NOT_A_REAL_WAYBILL",
              );
              const facts = await ui.inspectEvents(
                orderEvents.map((event) => event.note),
                shipmentEvents.map((event) => event.description),
              );
              metrics.push({
                width,
                count,
                projection:
                  "browser-only owner GET projection; no provider or business actions",
                facts,
              });
              await ui.captureTimelines((name) =>
                fixture.image(`event-adjacency-${width}-${count}-${name}`),
              );
            } finally {
              await release();
            }
          }
          const orderEvents = [
            {
              type: "created",
              toStatus: "shipped",
              createdAt: actualDetail.order.createdAt,
              note: "错误期间订单记录仍保留",
            },
          ];
          const error = "布局读取错误：物流查询暂不可用，请稍后刷新。".repeat(
            width === 1280 ? 1 : 6,
          );
          const release = await ui.projectEvents(id, orderEvents, [], error);
          try {
            await ui.goto(`orders/${id}`);
            metrics.push({ width, error: await ui.inspectError(error) });
            await expect(
              ui.item("order-events").locator(".ant-timeline-item-content"),
            ).toHaveCount(1);
            await expect(ui.item("order-events")).toContainText(
              orderEvents[0]!.note,
            );
            await expect(ui.item("detail-total")).toHaveText("¥12.34");
            await ui.capture(
              fixture.image(`event-adjacency-${width}-read-error`),
            );
          } finally {
            await release();
          }
          const releaseRecovery = await ui.projectEvents(id, orderEvents, [
            {
              type: "layout_only",
              at: actualDetail.order.createdAt,
              description: "错误恢复后的只读轨迹",
            },
          ]);
          try {
            await ui.goto(`orders/${id}`);
            await expect(ui.item("order-error")).toHaveCount(0);
            metrics.push({
              width,
              recovered: await ui.inspectEvents(
                [orderEvents[0]!.note],
                ["错误恢复后的只读轨迹"],
              ),
            });
          } finally {
            await releaseRecovery();
          }
        }
      } finally {
        await context.close();
      }
    } finally {
      await fixture.dispose();
      const after = demoCount();
      await writeFile(
        path.join(
          fixture.output,
          `${fixture.stamp}-h5-event-adjacency-metrics.json`,
        ),
        JSON.stringify(
          { demoBefore: before, demoAfter: after, metrics },
          null,
          2,
        ),
      );
      expect(after).toBe(before);
    }
  });
});
