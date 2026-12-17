import type { Response } from "@playwright/test";
import { writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config } from "@host-tests/fixtures/config";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import { L3dpClientPage } from "../pages/l3dp-client";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
} from "../support/l3dp-client-fixture";

test.describe("TC-29 H5个人资料与精确状态入口", () => {
  test("TC-29a~e: 概览直接退出、资料独立保存刷新、四卡首请求精确筛选及非法值回全部", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create(),
      ui = new L3dpClientPage(page, config.baseURL),
      statusLinks = [
        ["pending_payment", "待支付"],
        ["pending_review", "待审核"],
        ["producing", "生产中"],
        ["completed", "已完成"],
      ] as const;
    const demoHash = () =>
      queryPgScalar(
        "SELECT md5(COALESCE(json_agg(row_to_json(o) ORDER BY id)::text,'[]')) FROM plugin_l3dp_order o WHERE order_no LIKE 'L3DP_DEMO_ORDER_%'",
      );
    const before = demoHash(),
      calls: string[] = [],
      orderIds: number[] = [],
      evidence: Array<Record<string, unknown>> = [];
    let completed = false;
    const isOrderList = (url: URL) =>
      url.pathname === clientPath("customer/orders") &&
      url.searchParams.get("pageSize") === "10";
    const nextList = (status: string) =>
      page.waitForResponse((response) => {
        const url = new URL(response.url());
        return (
          response.request().method() === "GET" &&
          isOrderList(url) &&
          (url.searchParams.get("status") || "") === status
        );
      });
    const result = (response: Promise<Response>) =>
      clientSuccess<{
        items: Array<{ id: number; status: string }>;
        total: number;
      }>(response);
    page.on("request", (request) => {
      const url = new URL(request.url());
      if (request.method() === "GET" && isOrderList(url))
        calls.push(url.searchParams.get("status") || "");
    });
    try {
      const actor = await fixture.actor("profilefilters"),
        other = await fixture.actor("foreignfilters"),
        customer = await fixture.register(actor),
        foreign = await fixture.register(other),
        material = await fixture.material(),
        factory = await fixture.factory(),
        own = new Map<string, number>();
      const foreignProfile = await clientSuccess<{ nickname: string }>(
        other.api.get("user/profile"),
      );
      // These are isolated read fixtures, not evidence of real payment, production or delivery.
      // No payment/shipment rows or completed merchant commission are created.
      for (const state of [
        ...statusLinks.map(([status]) => status),
        "pending_production",
        "pending_shipment",
      ]) {
        const waitingProduction = ["producing", "pending_shipment"].includes(
          state,
        );
        const id = fixture.commercialOrder(
          customer.customerId,
          `F${state}`,
          waitingProduction ? "pending_production" : state,
          material.id,
          factory.id,
        );
        if (waitingProduction)
          execPgSQL(
            `UPDATE plugin_l3dp_order SET status='${state}',factory_id=${factory.id},assigned_at=CURRENT_TIMESTAMP,production_started_at=CURRENT_TIMESTAMP,production_finished_at=${state === "pending_shipment" ? "CURRENT_TIMESTAMP" : "NULL"} WHERE id=${id} AND customer_id=${customer.customerId}`,
          );
        own.set(state, id);
        orderIds.push(id);
      }
      const foreignOrder = fixture.commercialOrder(
        foreign.customerId,
        "ForeignFilter",
        "pending_payment",
        material.id,
        0,
      );
      orderIds.push(foreignOrder);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(actor.username, actor.password);
      await ui.nav("mine");
      await expect(ui.item("profile-nickname")).toHaveCount(0);
      await expect(ui.item("profile-save")).toHaveCount(0);
      await expect(ui.item("logout")).toHaveText("退出登录");
      await expect(ui.item("nav-profile")).toBeVisible();
      await expect(page.locator(".bottom-nav a")).toHaveCount(4);
      await ui.capture(fixture.image("mine-independent-overview"));
      await ui.nav("profile");
      await ui.stableURL("profile");
      await expect(
        page.getByRole("heading", { name: "个人资料", exact: true }),
      ).toHaveCount(1);
      await expect(ui.item("order-summary-pending_payment")).toHaveCount(0);
      const nickname = `个人资料页${fixture.stamp}`;
      await ui.profile(nickname);
      await expect
        .poll(
          async () =>
            (
              await clientSuccess<{ nickname: string }>(
                actor.api.get("user/profile"),
              )
            ).nickname,
        )
        .toBe(nickname);
      expect(
        (
          await clientSuccess<{ nickname: string }>(
            other.api.get("user/profile"),
          )
        ).nickname,
      ).toBe(foreignProfile.nickname);
      await ui.reloadPage("profile");
      await expect(ui.item("profile-nickname")).toHaveValue(nickname);
      await expect(ui.item("logout")).toBeVisible();
      await ui.capture(fixture.image("profile-independent-refreshed"));
      await ui.backToMine();
      await expect(
        ui.item("page-mine").getByText(nickname, { exact: true }),
      ).toBeVisible();

      for (const [state, title] of statusLinks) {
        const summary = ui.item(`order-summary-${state}`);
        await expect(summary).toContainText(title);
        await expect(
          summary.locator(".ant-statistic-content-value"),
        ).toHaveText("1");
        const start = calls.length,
          response = nextList(state);
        await ui.orderSummary(state);
        const rows = await result(response);
        expect(calls.slice(start)).toEqual([state]);
        expect(rows.total).toBe(1);
        expect(rows.items).toEqual([
          expect.objectContaining({ id: own.get(state), status: state }),
        ]);
        expect(rows.items.some((item) => item.id === foreignOrder)).toBe(false);
        await expect(ui.item("order-filter")).toContainText(title);
        await expect(ui.item(`order-${own.get(state)}`)).toBeVisible();
        const reloadStart = calls.length,
          reloaded = nextList(state);
        await ui.reloadPage(`orders?status=${state}`);
        expect((await result(reloaded)).items.map((item) => item.id)).toEqual([
          own.get(state),
        ]);
        expect(calls.slice(reloadStart)).toEqual([state]);
        await ui.capture(fixture.image(`order-filter-${state}`));
        evidence.push({
          state,
          firstRequest: state,
          ownOrder: own.get(state),
          refreshed: true,
        });
        await ui.nav("mine");
      }

      for (const route of [
        "orders",
        "orders?status=not_a_status",
        "orders?status=pending_payment?extra=1",
        "orders?status=pending_payment&status=completed",
      ]) {
        const start = calls.length,
          response = nextList("");
        await ui.goto(route);
        const rows = await result(response);
        expect(calls.slice(start)).toEqual([""]);
        expect(rows.total).toBe(own.size);
        expect(rows.items.map((item) => item.id).sort()).toEqual(
          [...own.values()].sort(),
        );
        await expect(ui.item("order-filter")).toContainText("全部");
        if (route === "orders?status=not_a_status") {
          await ui.bounds();
          await ui.capture(fixture.image("order-filter-invalid-fallback"));
        }
        evidence.push({ route, firstRequest: "", ownRows: rows.total });
      }
      await expect(ui.item("order-filter")).toContainText("失效订单（0）");
      const chosen = nextList("completed");
      await ui.chooseOrderStatus("已完成（1）");
      expect((await result(chosen)).items.map((item) => item.id)).toEqual([
        own.get("completed"),
      ]);
      await ui.stableURL("orders?status=completed");
      // Remove only this fixture's completed order to exercise a legitimate zero-count state bucket.
      const completedID = own.get("completed")!;
      execPgSQL(
        `DELETE FROM plugin_l3dp_order_item WHERE order_id=${completedID}; DELETE FROM plugin_l3dp_order WHERE id=${completedID} AND customer_id=${customer.customerId}`,
      );
      own.delete("completed");
      const statistics = page.waitForResponse((response) => {
        const url = new URL(response.url());
        return (
          url.pathname === clientPath("customer/orders") &&
          url.searchParams.get("pageSize") === "1"
        );
      });
      await ui.nav("mine");
      const zeroStats = await clientSuccess<{
        statusCounts: Array<{ status: string; count: number }>;
      }>(statistics);
      expect(
        zeroStats.statusCounts.find((bucket) => bucket.status === "completed")
          ?.count,
      ).toBe(0);
      await expect(
        ui
          .item("order-summary-completed")
          .locator(".ant-statistic-content-value"),
      ).toHaveText("0");
      const zeroStart = calls.length,
        zeroResponse = nextList("completed");
      await ui.orderSummary("completed");
      const empty = await result(zeroResponse);
      expect(empty.total).toBe(0);
      expect(empty.items).toEqual([]);
      expect(calls.slice(zeroStart)).toEqual(["completed"]);
      await expect(ui.item("order-filter")).toContainText("已完成（0）");
      await expect(ui.item("order-filter")).not.toContainText("completed");
      await ui.capture(fixture.image("order-filter-zero-bucket"));
      evidence.push({
        state: "completed",
        count: 0,
        translatedSelection: true,
      });
      // Isolated read fixtures. Payment reconciliation is covered in the PostgreSQL service tests.
      const expiredId = own.get("pending_payment")!;
      execPgSQL(
        `UPDATE plugin_l3dp_order SET status='expired',created_at=CURRENT_TIMESTAMP-INTERVAL '73 hours',payment_expires_at=CURRENT_TIMESTAMP-INTERVAL '1 hour' WHERE id IN (${expiredId},${foreignOrder}) AND status='pending_payment'`,
      );
      await ui.reloadPage("orders?status=completed");
      await expect(ui.item("order-filter")).toContainText("失效订单（1）");
      const expired = nextList("expired");
      await ui.chooseOrderStatus("失效订单（1）");
      expect((await result(expired)).items).toEqual([
        expect.objectContaining({ id: expiredId, status: "expired" }),
      ]);
      await ui.stableURL("orders?status=expired");
      await expect(ui.item(`order-status-${expiredId}`)).toHaveText("已失效");
      await ui.order(expiredId);
      await expect(ui.item("detail-status")).toHaveText("已失效");
      await expect(ui.item("page-orders")).toContainText("3 天内未付款");
      await expect(ui.item("detail-payment")).toHaveCount(0);
      await expect(ui.item("page-orders")).not.toContainText("取消订单");
      await expect(ui.item("page-orders")).not.toContainText("发货后在此显示");
      await ui.capture(fixture.image("order-expired"));
      await ui.nav("mine");
      await ui.logout();
      await ui.reloadPage("home");
      await expect(
        page.getByRole("button", { name: "登录 / 注册", exact: true }),
      ).toBeVisible();
      await ui.capture(fixture.image("mine-logout-refreshed"));
      completed = true;
    } finally {
      await fixture.dispose();
      for (const actor of fixture.actors)
        execPgSQL(
          `DELETE FROM sys_user WHERE id=${actor.id} AND username='${actor.username}' AND deleted_at IS NOT NULL`,
        );
      execPgSQL(
        `DELETE FROM plugin_l3dp_material WHERE id IN (${fixture.materialIds.join(",") || "0"}) AND code='H5M${fixture.stamp}' AND deleted_at IS NOT NULL; DELETE FROM plugin_l3dp_factory WHERE id IN (${fixture.factoryIds.join(",") || "0"}) AND code='H5F${fixture.stamp}' AND deleted_at IS NOT NULL`,
      );
      const remaining = queryPgScalar(
        `SELECT (SELECT count(*) FROM sys_user WHERE id IN (${fixture.userIds.join(",") || "0"})) + (SELECT count(*) FROM plugin_l3dp_customer WHERE host_user_id IN (${fixture.userIds.map((id) => `'${id}'`).join(",") || "'0'"})) + (SELECT count(*) FROM plugin_l3dp_order WHERE id IN (${orderIds.join(",") || "0"})) + (SELECT count(*) FROM plugin_l3dp_material WHERE id IN (${fixture.materialIds.join(",") || "0"})) + (SELECT count(*) FROM plugin_l3dp_factory WHERE id IN (${fixture.factoryIds.join(",") || "0"}))`,
      );
      expect(remaining).toBe("0");
      expect(demoHash()).toBe(before);
      await writeFile(
        path.join(
          fixture.output,
          `${fixture.stamp}-h5-profile-filters-verification.json`,
        ),
        JSON.stringify(
          {
            completed,
            evidence,
            cleanup: remaining,
            demoBefore: before,
            demoAfter: demoHash(),
          },
          null,
          2,
        ),
      );
    }
  });
});
