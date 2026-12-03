import { merchantMenuIds } from "../support/merchant-menu";
import type {
  APIRequestContext,
  APIResponse,
  BrowserContext,
} from "@playwright/test";
import { request } from "@playwright/test";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { createAdminApiContext } from "@host-tests/fixtures/plugin";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { L3dpPageContainerStatesPage } from "../pages/L3dpPageContainerStatesPage";
import { l3dpPages, type L3dpSection } from "../pages/L3dpNavigationPage";
import {
  L3dpMerchantPage,
  type MerchantSection,
} from "../pages/L3dpMerchantPage";

type Row = Record<string, unknown>;
interface ListData {
  items: Row[];
  total: number;
  filteredTotal?: number;
  statusCounts?: Array<{ status: string; count: number }>;
}
interface MenuNode {
  path: string;
  id: number;
  perms: string;
  children?: MenuNode[];
}
const sections = Object.keys(l3dpPages) as L3dpSection[];
const listSections: L3dpSection[] = sections.filter(
  (x) => x !== "overview" && x !== "pricing",
);
async function success<T>(pending: Promise<APIResponse>): Promise<T> {
  const response = await pending,
    result = await response.json();
  expect(response.ok(), result.message).toBe(true);
  expect(result.code, result.message).toBe(0);
  return result.data as T;
}
function branch(
  nodes: MenuNode[],
  permission: string,
  parents: number[] = [],
): number[] {
  for (const node of nodes) {
    const here = [...parents, node.id];
    if (node.perms === permission) return here;
    const found = branch(node.children || [], permission, here);
    if (found.length) return found;
  }
  return [];
}
const apiPath = (section: L3dpSection) =>
  pluginApiPath("l3dp", l3dpPages[section].api);
function pressure(original: ListData, section: L3dpSection): ListData {
  expect(
    original.items.length,
    `${section} uses real seeded DTO projection, never invented schema`,
  ).toBeGreaterThan(0);
  const text = "界面压力长文本".repeat(22);
  const items = Array.from({ length: 10 }, (_, i) => {
    const row = {
      ...structuredClone(original.items[i % original.items.length]!),
    };
    // Preserve real identifiers and associations. Only visible descriptive values vary.
    for (const key of [
      "name",
      "contactName",
      "address",
      "nickname",
      "shopName",
      "factoryName",
      "remark",
      "title",
      "content",
      "reply",
    ])
      if (typeof row[key] === "string") row[key] = `${i} ${text}`;
    if (section === "orders") {
      row.materialNames = [text];
      row.processCodes = ["fdm", "sla", "sls"];
    }
    if (["shops", "factories", "materials"].includes(section))
      row.status = i % 2 ? "active" : "disabled";
    return row;
  });
  return {
    ...original,
    items,
    total: 87,
    ...(section === "orders" ? { filteredTotal: 87 } : {}),
  };
}
function empty(original: ListData): ListData {
  return {
    ...original,
    items: [],
    total: 0,
    ...("filteredTotal" in original
      ? { filteredTotal: 0, statusCounts: [] }
      : {}),
  };
}
function output(stamp: number, name: string) {
  return path.resolve(
    process.cwd(),
    `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}/${stamp}-page-${name}`,
  );
}

test.describe("TC-19 管理页面状态与父容器布局", () => {
  test("TC-19a~c: 九页面真实有数据及只读压力投影下外框、分页、空态和展开筛选", async ({
    adminPage,
  }) => {
    test.setTimeout(360000);
    const api = await createAdminApiContext(),
      ui = new L3dpPageContainerStatesPage(adminPage),
      stamp = Date.now(),
      evidence: Array<Record<string, unknown>> = [];
    await mkdir(path.dirname(output(stamp, "metrics.json")), {
      recursive: true,
    });
    const baselines = new Map<L3dpSection, ListData>();
    try {
      for (const section of listSections)
        baselines.set(
          section,
          await success<ListData>(api.get(apiPath(section))),
        );
      for (const width of [1280, 768, 639]) {
        await adminPage.setViewportSize({ width, height: 960 });
        for (const section of sections) {
          await ui.goto(section);
          if (width >= 768) await ui.expandedSidebar();
          const panel = ui.panel(section);
          if (listSections.includes(section))
            await expect(
              panel
                .locator(".vxe-table:visible")
                .first()
                .locator(".vxe-body--row")
                .first(),
            ).toBeVisible();
          evidence.push({
            width,
            section,
            state: "real-populated",
            ...(await ui.inspect(panel, listSections.includes(section))),
          });
          if (section === "overview")
            evidence.push({
              width,
              section,
              state: "pending-wrap",
              ...(await ui.pendingInset()),
            });
          await ui.capture(output(stamp, `${section}-${width}-populated.png`));
        }
      }
      // Reproduce the previous full-pager overflow at 768px with sidebar expanded.
      await adminPage.setViewportSize({ width: 768, height: 960 });
      for (const section of listSections) {
        const release = await ui.readProjection(
          apiPath(section),
          pressure(baselines.get(section)!, section),
        );
        try {
          await ui.goto(section);
          await ui.expandedSidebar();
          await ui.expectRows(ui.panel(section), 10);
          await ui.expandFilters(ui.panel(section));
          evidence.push({
            width: 768,
            section,
            state: "render-only-long-disabled-87-rows",
            ...(await ui.inspect(ui.panel(section))),
          });
          await ui.capture(output(stamp, `${section}-768-long-pager.png`));
          if (["shops", "factories", "materials"].includes(section))
            await expect(
              ui.panel(section).getByText("停用", { exact: true }).first(),
            ).toBeVisible();
        } finally {
          await release();
        }
      }
      // Empty is a read projection only; no record is deleted to obtain this state.
      await adminPage.setViewportSize({ width: 639, height: 960 });
      for (const section of listSections) {
        const release = await ui.readProjection(
          apiPath(section),
          empty(baselines.get(section)!),
        );
        try {
          await ui.goto(section);
          await ui.expectRows(ui.panel(section), 0);
          evidence.push({
            width: 639,
            section,
            state: "render-only-empty",
            ...(await ui.inspect(ui.panel(section))),
          });
          await ui.capture(output(stamp, `${section}-639-empty.png`));
        } finally {
          await release();
        }
      }
      // Both support domains have independent grid instances and lazy tab mounting.
      const reviewPath = pluginApiPath("l3dp", "platform/reviews"),
        reviews = await success<ListData>(api.get(reviewPath));
      const release = await ui.readProjection(
        reviewPath,
        pressure(reviews, "support"),
      );
      try {
        await adminPage.setViewportSize({ width: 768, height: 960 });
        await ui.goto("support");
        await ui.expandedSidebar();
        await ui.tab("订单评价");
        await ui.expectRows(ui.panel("support"), 10);
        evidence.push({
          width: 768,
          section: "support/reviews",
          state: "render-only-long-87-rows",
          ...(await ui.inspect(ui.panel("support"))),
        });
        await ui.capture(output(stamp, "reviews-768-long-pager.png"));
      } finally {
        await release();
      }
      const snapshot = await success<Row>(api.get(apiPath("overview"))),
        pending = snapshot.pending as Row;
      const zero = {
        ...snapshot,
        pending: Object.fromEntries(
          Object.keys(pending).map((key) => [key, 0]),
        ),
        recentOrders: [],
        processes: [],
        otherProcessItems: 0,
        daily: (snapshot.daily as Row[]).map((row) => ({
          ...row,
          orderCount: 0,
          receivedAmountFen: 0,
          refundedAmountFen: 0,
          paidGoodsAmountFen: 0,
          commissionAmountFen: 0,
        })),
        today: {
          orderCount: 0,
          receivedAmountFen: 0,
          refundedAmountFen: 0,
          paidGoodsAmountFen: 0,
          commissionAmountFen: 0,
        },
        last7Days: {
          orderCount: 0,
          receivedAmountFen: 0,
          refundedAmountFen: 0,
          paidGoodsAmountFen: 0,
          commissionAmountFen: 0,
        },
      };
      const restoreZero = await ui.readProjection(apiPath("overview"), zero);
      try {
        await ui.goto("overview");
        await ui.expandedSidebar();
        evidence.push({
          width: 768,
          section: "overview",
          state: "render-only-zero",
          ...(await ui.pendingInset()),
        });
        await ui.capture(output(stamp, "overview-768-zero.png"));
      } finally {
        await restoreZero();
      }
      await ui.visual.theme("dark");
      for (const section of ["overview", "orders", "support"] as const) {
        await ui.goto(section);
        await ui.expandedSidebar();
        evidence.push({
          width: 768,
          section,
          state: "real-dark",
          ...(await ui.inspect(ui.panel(section), section !== "overview")),
        });
        await ui.capture(output(stamp, `${section}-768-dark.png`));
      }
    } finally {
      await writeFile(
        output(stamp, "container-metrics.json"),
        JSON.stringify(
          {
            projectionBoundary:
              "GET projections test layout only; no business success or permission result is mocked",
            evidence,
          },
          null,
          2,
        ),
      );
      await api.dispose();
    }
  });

  test("TC-19d: 真实只读平台角色的九页面和计价原生只读字段，不伪造权限", async ({
    browser,
  }) => {
    test.setTimeout(180000);
    const api = await createAdminApiContext(),
      stamp = Date.now(),
      evidence: Array<Record<string, unknown>> = [];
    await mkdir(path.dirname(output(stamp, "readonly-metrics.json")), {
      recursive: true,
    });
    let userId = 0,
      roleId = 0,
      context: BrowserContext | undefined,
      reader: APIRequestContext | undefined;
    try {
      const menus = await success<{ list: MenuNode[] }>(api.get("menu"));
      const menuIds = [
        ...new Set(
          sections.flatMap((section) =>
            branch(menus.list, l3dpPages[section].permission),
          ),
        ),
      ];
      expect(menuIds.length).toBeGreaterThan(8);
      roleId = (
        await success<{ id: number }>(
          api.post("role", {
            data: {
              name: `布局只读${stamp}`,
              key: `layout_read_${stamp}`,
              menuIds,
              dataScope: 2,
              status: 1,
            },
          }),
        )
      ).id;
      const username = `layout_reader_${stamp}`,
        password = "E2eLayout123";
      userId = (
        await success<{ id: number }>(
          api.post("user", {
            data: {
              username,
              password,
              nickname: "页面布局只读验收",
              roleIds: [roleId],
              status: 1,
            },
          }),
        )
      ).id;
      const login = await success<{ accessToken: string }>(
        api.post("auth/login", {
          data: { username, password, clientType: "web" },
        }),
      );
      reader = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
      });
      const info = await success<{ permissions: string[] }>(
        reader.get("user/info"),
      );
      expect(info.permissions).toEqual(
        expect.arrayContaining(sections.map((s) => l3dpPages[s].permission)),
      );
      expect(
        info.permissions.some((p) => /l3dp:.*:(write|pay|review)$/.test(p)),
      ).toBe(false);
      expect(info.permissions).not.toContain("system:user:query");
      context = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1280, height: 960 },
      });
      const page = await context.newPage(),
        loginPage = new LoginPage(page),
        ui = new L3dpPageContainerStatesPage(page);
      await loginPage.goto();
      await loginPage.loginAndWaitForRedirect(username, password);
      for (const width of [1280, 639]) {
        await page.setViewportSize({ width, height: 960 });
        for (const section of sections) {
          await ui.goto(section);
          if (width >= 768) await ui.expandedSidebar();
          await ui.assertReadonly(section);
          evidence.push({
            width,
            section,
            state: "actual-readonly",
            ...(await ui.inspect(
              ui.panel(section),
              listSections.includes(section),
            )),
          });
          await ui.capture(output(stamp, `${section}-${width}-readonly.png`));
        }
      }
      await page.setViewportSize({ width: 768, height: 960 });
      await ui.goto("pricing");
      await ui.expandedSidebar();
      await ui.assertReadonly("pricing");
      await ui.capture(output(stamp, "pricing-768-readonly.png"));
    } finally {
      if (context) await context.close();
      if (reader) await reader.dispose();
      if (userId) await success(api.delete(`user/${userId}`));
      if (roleId) await success(api.delete(`role/${roleId}`));
      await writeFile(
        output(stamp, "readonly-metrics.json"),
        JSON.stringify(
          {
            userId,
            roleId,
            evidence,
            cleanup: "official exact user/role DELETE",
          },
          null,
          2,
        ),
      );
      await api.dispose();
    }
  });

  test("TC-19e: 独立商户资料、接单码及订单收益公告页面和停用门店提示", async ({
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
      bodyError: unknown;
    try {
      const menus = await success<{ list: MenuNode[] }>(api.get("menu")),
        menuIds = merchantMenuIds(menus.list);
      expect(menuIds.length).toBeGreaterThan(0);
      roleId = (
        await success<{ id: number }>(
          api.post("role", {
            data: {
              name: `布局商户${stamp}`,
              key: `layout_shop_${stamp}`,
              menuIds,
              dataScope: 2,
              status: 1,
            },
          }),
        )
      ).id;
      const username = `layout_merchant_${stamp}`,
        password = "E2eLayout123";
      userId = (
        await success<{ id: number }>(
          api.post("user", {
            data: {
              username,
              password,
              nickname: "独立页面布局商户",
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
              code: `PAGE${stamp}`,
              name: `布局门店${stamp}`,
              contactName: "布局测试联系人",
              contactPhone: "13800000019",
              address: "广东省深圳市南山区只读页面验收",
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
      context = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1280, height: 960 },
      });
      const page = await context.newPage(),
        loginPage = new LoginPage(page),
        ui = new L3dpPageContainerStatesPage(page),
        merchant = new L3dpMerchantPage(page);
      await loginPage.goto();
      await loginPage.loginAndWaitForRedirect(username, password);
      await merchant.goto();
      for (const width of [1280, 768, 639]) {
        await page.setViewportSize({ width, height: 960 });
        for (const section of [
          "orders",
          "settlements",
          "notices",
        ] as MerchantSection[]) {
          await merchant.goto(section);
          evidence.push({
            width,
            state: `own-shop-${section}`,
            ...(await ui.inspect(merchant.shop)),
          });
          await ui.capture(output(stamp, `merchant-${width}-${section}.png`));
        }
        await merchant.goto("profile");
        await ui.capture(output(stamp, `merchant-${width}-profile.png`));
        await merchant.goto("orders");
      }
      const shopList = await success<ListData>(
        api.get(pluginApiPath("l3dp", "platform/shops"), {
          params: { keyword: `布局门店${stamp}` },
        }),
      );
      const original = shopList.items.find((row) => row.id === shopId);
      expect(original).toBeTruthy();
      const release = await ui.readProjection(pluginApiPath("l3dp", "shop"), {
        ...original,
        status: "disabled",
        name: "停用门店只读长文本".repeat(12),
        address: "很长的门店地址".repeat(30),
      });
      try {
        await merchant.goto("profile");
        await expect(
          merchant.shop.getByText(
            "门店已停用，已有客户归属与历史收益仍保留。",
            { exact: true },
          ),
        ).toBeVisible();
        await ui.capture(output(stamp, "merchant-639-disabled-long.png"));
        await ui.visual.pageBounds(merchant.shop);
      } finally {
        await release();
      }
    } catch (error) {
      bodyError = error;
      throw error;
    } finally {
      const cleanupErrors: unknown[] = [];
      const cleanup = async (action: () => Promise<unknown>) => {
        try {
          await action();
        } catch (error) {
          cleanupErrors.push(error);
        }
      };
      if (context) await cleanup(() => context!.close());
      if (shopId && userId)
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
              shopId,
              userId,
              roleId,
              evidence,
              cleanup:
                "exact official mapping/user/role/shop DELETE attempted independently of browser close",
              errors: cleanupErrors.map(String),
            },
            null,
            2,
          ),
        ),
      );
      await cleanup(() => api.dispose());
      if (cleanupErrors.length)
        throw new AggregateError(
          [...(bodyError ? [bodyError] : []), ...cleanupErrors],
          "商户页面测试精确清理失败（保留原始异常）",
        );
    }
  });
});
