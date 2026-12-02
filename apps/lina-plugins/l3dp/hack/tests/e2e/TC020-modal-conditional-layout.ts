import type {
  APIRequestContext,
  BrowserContext,
  Route,
} from "@playwright/test";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { queryPgScalar } from "@host-tests/support/postgres";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";
import { ClientFixture } from "../support/l3dp-client-fixture";
import { L3dpOrderPage } from "../pages/L3dpOrderPage";
import { L3dpModalLayoutPage } from "../pages/L3dpModalLayoutPage";

interface Menu {
  id: number;
  perms?: string;
  children?: Menu[];
}
async function success<T>(
  pending: ReturnType<APIRequestContext["get"]>,
): Promise<T> {
  const r = await pending;
  const body = await r.json();
  expect(r.ok(), body.message).toBe(true);
  expect(body.code, body.message).toBe(0);
  return body.data;
}
function branch(
  nodes: Menu[],
  permission: string,
  parents: number[] = [],
): number[] {
  for (const node of nodes) {
    const ids = [...parents, node.id];
    if (node.perms === permission) return ids;
    const found = branch(node.children || [], permission, ids);
    if (found.length) return found;
  }
  return [];
}

test.describe("TC-20 管理弹窗条件容器布局", () => {
  test("TC-20a~d: 成员表首开空态/多页、权限隐藏与窄屏暗色不产生假外框或挡住footer", async ({
    adminPage,
    browser,
  }) => {
    test.setTimeout(240000);
    const fixture = await ClientFixture.create();
    const api = await createAdminApiContext(),
      stamp = Date.now();
    const output = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(output, { recursive: true });
    const roles: number[] = [],
      users: number[] = [],
      contexts: BrowserContext[] = [];
    const evidence: Array<Record<string, unknown>> = [];
    let shopId = 0,
      mode: "empty" | "many" = "empty";
    const before = Number(
      queryPgScalar(
        "SELECT count(*) FROM plugin_l3dp_order WHERE order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$'",
      ),
    );
    try {
      const menus = (await success<{ list: Menu[] }>(api.get("menu"))).list;
      const shop = await success<{ id: number }>(
        api.post(pluginApiPath("l3dp", "platform/shops"), {
          data: {
            code: `MOD20${stamp}`,
            name: `弹窗布局${stamp}`,
            status: "active",
            commissionRateBps: 1000,
          },
        }),
      );
      shopId = shop.id;
      const rows = Array.from({ length: 87 }, (_, index) => ({
        id: index + 1,
        shopId,
        hostUserId: `UI_ONLY_${String(index + 1).padStart(3, "0")}`,
        status: index % 2 ? "disabled" : "active",
      }));
      const routeURL = (url: URL) =>
        url.pathname ===
        pluginApiPath("l3dp", `platform/shops/${shopId}/members`);
      const project = async (route: Route) => {
        expect(route.request().method()).toBe("GET");
        const url = new URL(route.request().url()),
          size = Number(url.searchParams.get("pageSize") || 10),
          page = Number(url.searchParams.get("page") || 1);
        // UI-only response projection. These 87 rows never create accounts/mappings or claim a successful business write.
        const items =
          mode === "many" ? rows.slice((page - 1) * size, page * size) : [];
        await route.fulfill({
          status: 200,
          json: { code: 0, data: { items, total: mode === "many" ? 87 : 0 } },
        });
      };
      const ui = new L3dpModalLayoutPage(adminPage),
        visual = new L3dpVisualPage(adminPage);
      await adminPage.route(routeURL, project);
      await ui.goto("shops");
      await ui.searchShop(`弹窗布局${stamp}`);
      for (const width of [1280, 768, 639])
        for (const theme of ["light", "dark"] as const) {
          await adminPage.setViewportSize({ width, height: 900 });
          await visual.theme(theme);
          for (const state of ["empty", "many"] as const) {
            mode = state;
            const response = adminPage.waitForResponse(
              (r) =>
                new URL(r.url()).pathname ===
                  pluginApiPath("l3dp", `platform/shops/${shopId}/members`) &&
                r.request().method() === "GET",
            );
            await ui.members(shopId);
            await response;
            await expect(
              ui.dialog.locator(".vxe-table--main-wrapper .vxe-body--row"),
            ).toHaveCount(state === "many" ? 10 : 0);
            if (state === "empty") {
              // VXE renders a hidden body placeholder plus one visible overlay; verify the real overlay, never the clone.
              const empty = ui.dialog
                .locator(".vxe-table--empty-place-wrapper:visible")
                .getByText("暂无数据", { exact: true });
              await expect(empty).toHaveCount(1);
              await expect(empty).toBeVisible();
            } else
              await expect(
                ui.dialog
                  .locator(".vxe-table--main-wrapper")
                  .getByText("UI_ONLY_001", { exact: true }),
              ).toBeVisible();
            const metrics = await ui.checkFrame();
            evidence.push({
              width,
              theme,
              state,
              projection: "UI-only GET members",
              ...metrics,
            });
            await visual.capture(
              path.join(
                output,
                `${stamp}-members-${state}-${width}-${theme}.png`,
              ),
            );
            await ui.close();
          }
        }
      await adminPage.unroute(routeURL, project);
      await new (
        await import("../pages/L3dpNavigationPage")
      ).L3dpNavigationPage(adminPage).goto("pricing");
      for (const width of [1280, 639]) {
        await adminPage.setViewportSize({ width, height: 960 });
        await adminPage.getByTestId("l3dp-pricing-post-add").click();
        await ui.dialog
          .getByRole("heading", { name: "后处理服务", exact: true })
          .waitFor();
        evidence.push({
          width,
          state: "new-post-process-native-switch",
          ...(await ui.postSwitchBounds()),
        });
        await visual.capture(
          path.join(output, `${stamp}-pricing-post-native-switch-${width}.png`),
        );
        await ui.close();
      }
      const actor = await fixture.actor("modal20");
      const customer = await fixture.register(actor),
        material = await fixture.material(),
        factory = await fixture.factory();
      const orderId = fixture.commercialOrder(
        customer.customerId,
        "MOD20SHIP",
        "pending_production",
        material.id,
        factory.id,
      );
      const shipmentURL = (url: URL) =>
        url.pathname ===
        pluginApiPath("l3dp", `platform/orders/${orderId}/shipment`);
      const noExternalWrites: string[] = [];
      const guard = (request: import("@playwright/test").Request) => {
        if (
          /\/platform\/(shipments|orders\/\d+\/shipment)/.test(
            new URL(request.url()).pathname,
          ) &&
          request.method() !== "GET"
        )
          noExternalWrites.push(request.url());
      };
      adminPage.on("request", guard);
      const shipmentProjection = async (route: Route) => {
        expect(route.request().method()).toBe("GET");
        await route.fulfill({
          status: 200,
          json: {
            code: 0,
            data: {
              shipment: {
                id: orderId,
                orderId,
                requestNo: "UI_ONLY_ORDERED_REQUEST",
                product: "2",
                trackingNo: "UI_ONLY_NO_REAL_WAYBILL",
                status: "ordered",
                lastError: "",
                handedOverAt: 0,
                pickedUpAt: 0,
                deliveredAt: 0,
                version: 0,
              },
              events: [],
            },
          },
        });
      };
      await adminPage.route(shipmentURL, shipmentProjection);
      const orderPage = new L3dpOrderPage(adminPage);
      for (const width of [1280, 768, 639]) {
        await adminPage.setViewportSize({ width, height: 960 });
        await orderPage.goto(orderId);
        const shipment = orderPage.detail.getByTestId("l3dp-order-shipment");
        const action = shipment.getByRole("button", {
          name: "平台登记工厂已交件",
          exact: true,
        });
        await expect(action).toBeVisible();
        await action.scrollIntoViewIfNeeded();
        const metric = await action.evaluate((button) => {
          const group = button.parentElement!,
            container = group.parentElement!;
          const rect = (element: Element) =>
            JSON.parse(JSON.stringify(element.getBoundingClientRect()));
          return {
            group: rect(group),
            container: rect(container),
            buttons: [...group.querySelectorAll("button")].map((b) => ({
              label: b.textContent?.trim(),
              rect: rect(b),
            })),
          };
        });
        expect(metric.buttons.map((b) => b.label)).toEqual([
          "平台登记工厂已交件",
          "核对受理 / 重试",
          "取消寄件",
        ]);
        for (const button of metric.buttons) {
          expect(button.rect.bottom).toBeLessThanOrEqual(
            metric.container.bottom + 1,
          );
          expect(button.rect.top).toBeGreaterThanOrEqual(
            metric.container.top - 1,
          );
        }
        evidence.push({
          width,
          state: "shipment-ordered-multiple-actions",
          projection: "UI-only verified-shape GET, no provider action",
          ...metric,
        });
        await visual.capture(
          path.join(output, `${stamp}-shipment-multiple-${width}.png`),
        );
        await orderPage.detail
          .getByRole("button", { name: /取\s*消/, exact: true })
          .last()
          .click();
        await expect(orderPage.detail).toBeHidden();
      }
      await adminPage.unroute(shipmentURL, shipmentProjection);
      adminPage.off("request", guard);
      expect(noExternalWrites).toEqual([]);
      for (const variant of ["limited-member", "readonly"] as const) {
        const permissions =
          variant === "limited-member"
            ? ["l3dp:shops:read", "l3dp:shops:write"]
            : ["l3dp:shops:read"];
        const ids = [
          ...new Set(
            permissions.flatMap((permission) => branch(menus, permission)),
          ),
        ];
        expect(ids.length).toBeGreaterThan(0);
        const name = `m20_${variant === "limited-member" ? "lim" : "ro"}_${stamp}`;
        const role = await success<{ id: number }>(
          api.post("role", {
            data: { name, key: name, dataScope: 1, status: 1, menuIds: ids },
          }),
        );
        roles.push(role.id);
        const user = await success<{ id: number }>(
          api.post("user", {
            data: {
              username: name,
              nickname: `弹窗${variant}`,
              password: "E2eModalRead123",
              status: 1,
              roleIds: [role.id],
            },
          }),
        );
        users.push(user.id);
        const context = await browser.newContext({
          baseURL: config.baseURL,
          viewport: { width: 768, height: 900 },
          locale: "zh-CN",
        });
        contexts.push(context);
        const page = await context.newPage();
        const login = new LoginPage(page);
        await login.goto();
        await login.loginAndWaitForRedirect(name, "E2eModalRead123");
        const limited = new L3dpModalLayoutPage(page);
        await limited.goto("shops");
        await limited.searchShop(`弹窗布局${stamp}`);
        if (variant === "readonly") {
          await expect(
            limited.shopPanel.getByTestId("l3dp-shop-add"),
          ).toHaveCount(0);
          await expect(
            limited.shopPanel.getByTestId(`l3dp-shop-more-${shopId}`),
          ).toHaveCount(0);
          evidence.push({ variant, realRole: true, writesHidden: true });
        } else {
          mode = "empty";
          await page.route(routeURL, project);
          await limited.members(shopId);
          await expect(
            limited.dialog.getByRole("heading", {
              name: "添加关联账号",
              exact: true,
            }),
          ).toHaveCount(0);
          await expect(
            limited.dialog.getByRole("button", {
              name: "关联账号",
              exact: true,
            }),
          ).toHaveCount(0);
          await expect(
            limited.dialog.locator(".vxe-table--main-wrapper .vxe-body--row"),
          ).toHaveCount(0);
          evidence.push({
            variant,
            realRole: true,
            ...(await limited.checkFrame()),
          });
          await page.screenshot({
            path: path.join(output, `${stamp}-members-no-user-query-768.png`),
            animations: "disabled",
          });
          await limited.close();
        }
      }
    } finally {
      await writeFile(
        path.join(output, `${stamp}-modal-layout-metrics.json`),
        JSON.stringify({ evidence, demoBefore: before }, null, 2),
      );
      for (const context of contexts) await context.close();
      for (const id of users) await api.delete(`user/${id}`);
      for (const id of roles) await api.delete(`role/${id}`);
      if (shopId)
        await api.delete(pluginApiPath("l3dp", `platform/shops/${shopId}`));
      await api.dispose();
      await fixture.dispose();
      expect(
        Number(
          queryPgScalar(
            "SELECT count(*) FROM plugin_l3dp_order WHERE order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$'",
          ),
        ),
      ).toBe(before);
    }
  });
});
