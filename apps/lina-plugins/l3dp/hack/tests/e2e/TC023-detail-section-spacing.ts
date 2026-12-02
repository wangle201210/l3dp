import type { APIResponse, BrowserContext } from "@playwright/test";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { createAdminApiContext } from "@host-tests/fixtures/plugin";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { L3dpSectionSpacingPage } from "../pages/L3dpSectionSpacingPage";

interface Menu {
  id: number;
  perms: string;
  children?: Menu[];
}
async function success<T>(promise: Promise<APIResponse>): Promise<T> {
  const response = await promise,
    data = await response.json();
  expect(response.ok(), data.message).toBe(true);
  expect(data.code, data.message).toBe(0);
  return data.data as T;
}
function branch(nodes: Menu[], parents: number[] = []): number[] {
  for (const node of nodes) {
    const ids = [...parents, node.id];
    if (node.perms === "l3dp:shop:view") return ids;
    const result = branch(node.children || [], ids);
    if (result.length) return result;
  }
  return [];
}
const output = (stamp: number, name: string) =>
  path.resolve(
    process.cwd(),
    `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}/${stamp}-section-${name}`,
  );

test.describe("TC-23 独立页面区块原生间距", () => {
  test("TC-23a: 计价读取失败提示与保留表单表格间距至少16px且恢复后高度正常", async ({
    adminPage,
  }) => {
    const ui = new L3dpSectionSpacingPage(adminPage),
      stamp = Date.now(),
      evidence: Array<Record<string, unknown>> = [];
    await mkdir(path.dirname(output(stamp, "pricing-metrics.json")), {
      recursive: true,
    });
    try {
      for (const width of [1280, 768, 639]) {
        await adminPage.setViewportSize({ width, height: 960 });
        await ui.pricingReady();
        const before = await ui.pricing
          .locator(".vxe-table--main-wrapper .vxe-table--body-wrapper")
          .boundingBox();
        const release = await ui.pricingReadFailure();
        try {
          evidence.push({
            width,
            state: "GET failure projection only",
            ...(await ui.pricingGeometry()),
          });
          await ui.capture(output(stamp, `pricing-${width}-error.png`));
        } finally {
          await release();
        }
        await ui.recoverPricing();
        const after = await ui.pricing
          .locator(".vxe-table--main-wrapper .vxe-table--body-wrapper")
          .boundingBox();
        expect(
          Math.abs(before!.height - after!.height),
          "错误提示消失后原有自动高度预算恢复",
        ).toBeLessThanOrEqual(1);
        await ui.capture(output(stamp, `pricing-${width}-restored.png`));
      }
    } finally {
      await writeFile(
        output(stamp, "pricing-metrics.json"),
        JSON.stringify(
          {
            boundary:
              "Only a GET error is projected; no policy PUT or amount changes",
            evidence,
          },
          null,
          2,
        ),
      );
    }
  });

  test("TC-23b: 独立商户提示资料业务三块保持16px，展开后保留可读表体与分页", async ({
    browser,
  }) => {
    test.setTimeout(180000);
    const api = await createAdminApiContext(),
      stamp = Date.now(),
      evidence: Array<Record<string, unknown>> = [];
    await mkdir(path.dirname(output(stamp, "merchant-metrics.json")), {
      recursive: true,
    });
    let userId = 0,
      roleId = 0,
      shopId = 0,
      context: BrowserContext | undefined,
      originalError: unknown;
    try {
      const menus = await success<{ list: Menu[] }>(api.get("menu")),
        menuIds = branch(menus.list);
      expect(menuIds.length).toBeGreaterThan(0);
      roleId = (
        await success<{ id: number }>(
          api.post("role", {
            data: {
              name: `分区商户${stamp}`,
              key: `spacing_shop_${stamp}`,
              menuIds,
              dataScope: 2,
              status: 1,
            },
          }),
        )
      ).id;
      const username = `spacing_merchant_${stamp}`,
        password = "E2eSpacing123";
      userId = (
        await success<{ id: number }>(
          api.post("user", {
            data: {
              username,
              password,
              nickname: "独立分区布局商户",
              roleIds: [roleId],
              status: 1,
            },
          }),
        )
      ).id;
      shopId = (
        await success<{ id: number }>(
          api.post(pluginApiPath("l3dp", "platform/shops"), {
            data: {
              code: `GAP${stamp}`,
              name: `分区门店${stamp}`,
              contactName: "分区布局联系人",
              contactPhone: "13800000023",
              address: "广东省深圳市南山区分区布局验收",
              status: "active",
              commissionRateBps: 1000,
            },
          }),
        )
      ).id;
      await success(
        api.put(pluginApiPath("l3dp", `platform/shops/${shopId}/members`), {
          data: { hostUserId: String(userId), status: "active" },
        }),
      );
      const rows = await success<{ items: Array<Record<string, unknown>> }>(
          api.get(pluginApiPath("l3dp", "platform/shops"), {
            params: { keyword: `分区门店${stamp}` },
          }),
        ),
        shop = rows.items.find((x) => x.id === shopId);
      expect(shop).toBeTruthy();
      context = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1280, height: 960 },
      });
      const page = await context.newPage(),
        login = new LoginPage(page),
        ui = new L3dpSectionSpacingPage(page);
      await login.goto();
      await login.loginAndWaitForRedirect(username, password);
      const release = await ui.disabledShop(shop!);
      try {
        for (const width of [1280, 768, 639]) {
          await page.setViewportSize({ width, height: 960 });
          await ui.merchant.goto();
          await ui.merchant.information(false);
          evidence.push({
            width,
            expanded: false,
            ...(await ui.merchantGeometry()),
          });
          await ui.capture(output(stamp, `merchant-${width}-collapsed.png`));
          await ui.merchant.information(true);
          evidence.push({
            width,
            expanded: true,
            ...(await ui.merchantGeometry()),
          });
          await ui.capture(output(stamp, `merchant-${width}-expanded.png`));
        }
      } finally {
        await release();
      }
    } catch (error) {
      originalError = error;
      throw error;
    } finally {
      const errors: unknown[] = [];
      const cleanup = async (action: () => Promise<unknown>) => {
        try {
          await action();
        } catch (error) {
          errors.push(error);
        }
      };
      if (context) await cleanup(() => context!.close());
      if (userId && shopId)
        await cleanup(() =>
          success(
            api.put(pluginApiPath("l3dp", `platform/shops/${shopId}/members`), {
              data: { hostUserId: String(userId), status: "disabled" },
            }),
          ),
        );
      if (userId) await cleanup(() => success(api.delete(`user/${userId}`)));
      if (roleId) await cleanup(() => success(api.delete(`role/${roleId}`)));
      if (shopId)
        await cleanup(() =>
          success(
            api.delete(pluginApiPath("l3dp", `platform/shops/${shopId}`)),
          ),
        );
      await cleanup(() =>
        writeFile(
          output(stamp, "merchant-metrics.json"),
          JSON.stringify(
            {
              boundary:
                "Real official role/user/mapping; disabled shop status is GET rendering projection only; no business action",
              userId,
              roleId,
              shopId,
              evidence,
              cleanupErrors: errors.map(String),
            },
            null,
            2,
          ),
        ),
      );
      await cleanup(() => api.dispose());
      if (errors.length)
        throw new AggregateError(
          [...(originalError ? [originalError] : []), ...errors],
          "分区测试清理失败，保留原始异常",
        );
    }
  });
});
