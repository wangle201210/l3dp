import type {
  APIRequestContext,
  APIResponse,
  BrowserContext,
  Request,
} from "@playwright/test";
import { request } from "@playwright/test";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import {
  config,
  pluginApiPath,
  workspacePath,
} from "@host-tests/fixtures/config";
import { createAdminApiContext } from "@host-tests/fixtures/plugin";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { waitForRouteReady } from "@host-tests/support/ui";
import { L3dpNavigationPage, l3dpPages } from "../pages/L3dpNavigationPage";
import type { L3dpSection } from "../pages/L3dpNavigationPage";

interface MenuNode {
  name: string;
  id: number;
  type: string;
  path: string;
  perms: string;
  children?: MenuNode[];
}
function menuBranch(
  nodes: MenuNode[],
  permission: string,
  parents: number[] = [],
): number[] {
  for (const node of nodes) {
    const current = [...parents, node.id];
    if (node.perms === permission) return current;
    const found = menuBranch(node.children || [], permission, current);
    if (found.length) return found;
  }
  return [];
}
function flatten(nodes: MenuNode[]): MenuNode[] {
  return nodes.flatMap((node) => [node, ...flatten(node.children || [])]);
}
async function success<T>(pending: Promise<APIResponse>): Promise<T> {
  const response = await pending;
  expect(response.ok()).toBeTruthy();
  const result = await response.json();
  expect(result.code, result.message).toBe(0);
  return result.data as T;
}
async function denied(pending: Promise<APIResponse>) {
  const response = await pending;
  if (response.ok()) expect((await response.json()).code).not.toBe(0);
  else expect(response.status()).toBe(403);
}

test.describe("TC-9 l3dp 业务侧栏与独立页面权限", () => {
  test("TC-9a~d: 十个独立菜单可点击直达刷新，单读角色仅见授权页面且跨页被拒绝", async ({
    adminPage,
    browser,
  }) => {
    test.setTimeout(180000);
    adminPage.setDefaultTimeout(15000);
    await adminPage.setViewportSize({ width: 1440, height: 960 });
    const api = await createAdminApiContext();
    const stamp = Date.now();
    const output = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(output, { recursive: true });
    const sections = Object.keys(l3dpPages) as L3dpSection[];
    const routePaths = sections.map((section) => `/l3dp/${section}`);
    const evidence: Array<Record<string, unknown>> = [];
    const nav = new L3dpNavigationPage(adminPage);
    let roleId = 0,
      userId = 0,
      materialId = 0;
    let limitedContext: BrowserContext | null = null,
      limitedAPI: APIRequestContext | null = null;
    try {
      const menus = await success<{ list: MenuNode[] }>(api.get("menu"));
      const businessPages = flatten(menus.list).filter((menu) =>
        routePaths.includes(menu.path),
      );
      expect(businessPages).toHaveLength(sections.length);
      for (const section of sections) {
        expect(
          businessPages.find((menu) => menu.path === `/l3dp/${section}`),
        ).toMatchObject({ type: "M", perms: l3dpPages[section].permission });
      }
      const directory = flatten(menus.list).find((menu) =>
        menu.children?.some((child) => child.path === "/l3dp/orders"),
      );
      expect(directory?.type).toBe("D");
      const requiredRoots = [
        { path: "/l3dp/overview", name: "经营看板", type: "M" },
        { path: "/l3dp", name: "订单与服务", type: "D" },
        { path: "/l3dp-production", name: "生产与材料", type: "D" },
        { path: "/l3dp-merchants", name: "商户与财务", type: "D" },
        { path: "/l3dp/pricing", name: "计价配置", type: "M" },
      ];
      expect(
        flatten(menus.list).find((menu) => menu.path === "/l3dp/shop"),
        "原始授权树保留商户菜单，管理员可为独立商户角色授权",
      ).toMatchObject({ type: "M", perms: "l3dp:shop:view" });
      for (const expected of requiredRoots)
        expect(
          menus.list.find((menu) => menu.path === expected.path),
        ).toMatchObject(expected);

      expect(
        menus.list.slice(0, requiredRoots.length).map((menu) => menu.path),
      ).toEqual(requiredRoots.map((menu) => menu.path));
      const dashboard = await success<{
        generatedAt: number;
        timeZone: string;
        today: { orderCount: number; receivedAmountFen: number };
      }>(api.get(pluginApiPath("l3dp", "platform/insights")));
      expect(dashboard.generatedAt).toBeGreaterThan(0);
      expect(dashboard.timeZone).toBe("Asia/Shanghai");
      await nav.goto("orders");
      for (const group of ["门店资料", "客户订单", "结算收益", "平台公告"])
        await expect(nav.sidebar.getByText(group, { exact: true })).toHaveCount(
          0,
        );
      const adminRoutes = await success<{ list: MenuNode[] }>(
        api.get("menus/all"),
      );
      expect(
        flatten(adminRoutes.list).some(
          (menu) =>
            menu.path === "/l3dp/shop" ||
            menu.path.startsWith("/l3dp/shop/") ||
            ["/l3dp-shop-business", "/l3dp-my-shop"].includes(menu.path),
        ),
      ).toBe(false);
      const ownBusinessRequests: string[] = [];
      const trackOwnedRequest = (request: Request) => {
        if (
          new URL(request.url()).pathname.startsWith(
            pluginApiPath("l3dp", "shop"),
          )
        )
          ownBusinessRequests.push(request.url());
      };
      adminPage.on("request", trackOwnedRequest);
      try {
        await adminPage.goto(workspacePath("/l3dp/shop"));
        await waitForRouteReady(adminPage);
        await expect(adminPage.locator(".l3dp-my-shop")).toHaveCount(0);
        expect(
          ownBusinessRequests,
          "管理员直达商户URL也不加载本店业务API",
        ).toEqual([]);
      } finally {
        adminPage.off("request", trackOwnedRequest);
      }
      await denied(api.get(pluginApiPath("l3dp", "shop")));
      await nav.goto("orders");
      await expect(
        nav.sidebar.getByText("打印业务管理", { exact: true }),
      ).toHaveCount(0);
      const rootBoxes = [];
      for (const root of requiredRoots) {
        const item = nav.sidebar.getByText(root.name, { exact: true }).first();
        await expect(item).toBeVisible();
        rootBoxes.push((await item.boundingBox())!);
      }
      for (let index = 1; index < rootBoxes.length; index++)
        expect(rootBoxes[index]!.y).toBeGreaterThan(rootBoxes[index - 1]!.y);
      const hostWorkbench = await nav.sidebar
        .getByText("工作台", { exact: true })
        .first()
        .boundingBox();
      expect(hostWorkbench).not.toBeNull();
      expect(
        hostWorkbench!.y,
        "l3dp所有一级菜单应在宿主工作台之前",
      ).toBeGreaterThan(rootBoxes[rootBoxes.length - 1]!.y);

      for (const section of sections) {
        // Sidebar clicks must change the route and mounted business page, not an inner aggregation tab.
        await nav.clickSidebar(section);
        await expect(adminPage.getByTestId("l3dp-platform-tabs")).toHaveCount(
          0,
        );
        await nav.refresh(section);
        await nav.goto(section);
        const concise = await nav.concise(section);
        if (section === "overview") {
          await nav.statistic(
            "l3dp-today-orders",
            `${dashboard.today.orderCount}单`,
          );
          await nav.statistic(
            "l3dp-today-received",
            `¥${(dashboard.today.receivedAmountFen / 100).toFixed(2)}`,
          );
        }
        await adminPage.screenshot({
          path: path.join(output, `${stamp}-sidebar-${section}.png`),
          fullPage: false,
          animations: "disabled",
        });
        evidence.push({
          section,
          title: l3dpPages[section].title,
          path: new URL(adminPage.url()).pathname,
          sidebarClick: true,
          refreshed: true,
          directEntry: true,
          concise,
        });
      }
      // The old aggregation route is deliberately removed instead of retained as a hidden second entry.
      await adminPage.goto(workspacePath("/l3dp/platform"));
      await waitForRouteReady(adminPage);
      await expect(adminPage.getByTestId("l3dp-platform-tabs")).toHaveCount(0);
      await expect(
        adminPage.getByText("抱歉，我们无法找到您要找的页面。", {
          exact: true,
        }),
      ).toBeVisible();

      const readMenuIds = menuBranch(menus.list, "l3dp:materials:read");
      expect(readMenuIds.length).toBeGreaterThan(0);
      roleId = (
        await success<{ id: number }>(
          api.post("role", {
            data: {
              name: `材料只读${stamp}`,
              key: `material_read_${stamp}`,
              dataScope: 2,
              menuIds: readMenuIds,
              status: 1,
            },
          }),
        )
      ).id;
      userId = (
        await success<{ id: number }>(
          api.post("user", {
            data: {
              username: `material_read_${stamp}`,
              nickname: "材料只读验收账号",
              password: "E2eReadOnly123",
              status: 1,
              roleIds: [roleId],
            },
          }),
        )
      ).id;
      materialId = (
        await success<{ id: number }>(
          api.post(pluginApiPath("l3dp", "platform/materials"), {
            data: {
              code: `READ${stamp}`,
              name: `侧栏权限材料${stamp}`,
              status: "active",
              densityGCm3: "1.24",
              pricePerGramFen: "20",
              pricingParams: { weightFactor: "1" },
            },
          }),
        )
      ).id;
      const login = await success<{ accessToken: string }>(
        api.post("auth/login", {
          data: {
            username: `material_read_${stamp}`,
            password: "E2eReadOnly123",
            clientType: "web",
          },
        }),
      );
      limitedAPI = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
      });
      const info = await success<{ permissions: string[]; menus: MenuNode[] }>(
        limitedAPI.get("user/info"),
      );
      expect(info.permissions).toContain("l3dp:materials:read");
      expect(info.permissions).not.toContain("l3dp:materials:write");
      for (const section of sections.filter(
        (section) => section !== "materials",
      ))
        expect(info.permissions).not.toContain(l3dpPages[section].permission);
      const visibleBusinessPaths = flatten(info.menus)
        .filter((menu) => routePaths.includes(menu.path))
        .map((menu) => menu.path);
      expect(visibleBusinessPaths).toEqual(["/l3dp/materials"]);

      limitedContext = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1440, height: 960 },
      });
      const limitedPage = await limitedContext.newPage();
      limitedPage.setDefaultTimeout(15000);
      const loginPage = new LoginPage(limitedPage);
      await loginPage.goto();
      await loginPage.loginAndWaitForRedirect(
        `material_read_${stamp}`,
        "E2eReadOnly123",
      );
      const limitedNav = new L3dpNavigationPage(limitedPage);
      await limitedNav.goto("materials");
      await limitedNav.clickSidebar("materials");
      await expect(
        limitedPage.getByText(`侧栏权限材料${stamp}`, { exact: true }).first(),
      ).toBeVisible();
      await expect(limitedPage.getByTestId("l3dp-material-add")).toHaveCount(0);
      await expect(
        limitedPage
          .getByTestId("l3dp-material-panel")
          .getByRole("button", { name: /编\s*辑|删\s*除/ }),
      ).toHaveCount(0);
      for (const section of sections.filter(
        (section) => section !== "materials",
      )) {
        await expect(
          limitedNav.sidebar.getByText(l3dpPages[section].title, {
            exact: true,
          }),
        ).toHaveCount(0);
      }
      await limitedPage.screenshot({
        path: path.join(output, `${stamp}-sidebar-material-readonly.png`),
        fullPage: false,
        animations: "disabled",
      });
      await limitedNav.refresh("materials");
      const readable = await success<{ items: Array<{ id: number }> }>(
        limitedAPI.get(pluginApiPath("l3dp", "platform/materials"), {
          params: { page: 1, pageSize: 20, keyword: `侧栏权限材料${stamp}` },
        }),
      );
      expect(readable.items.map((item) => item.id)).toContain(materialId);
      await denied(
        limitedAPI.post(pluginApiPath("l3dp", "platform/materials"), {
          data: {},
        }),
      );
      for (const section of sections.filter(
        (section) => section !== "materials",
      )) {
        const resourceAPI = l3dpPages[section].api;
        await denied(
          limitedAPI.get(pluginApiPath("l3dp", resourceAPI), {
            params: { page: 1, pageSize: 20 },
          }),
        );
        await limitedNav.denied(section);
        evidence.push({
          section,
          readOnlyRole: "materials",
          deniedUI: true,
          deniedAPI: true,
        });
      }
      await limitedPage.screenshot({
        path: path.join(output, `${stamp}-sidebar-cross-page-denied.png`),
        fullPage: false,
        animations: "disabled",
      });
      await writeFile(
        path.join(output, `${stamp}-business-sidebar-verification.json`),
        JSON.stringify(evidence, null, 2),
      );
    } finally {
      await limitedContext?.close();
      await limitedAPI?.dispose();
      if (materialId)
        await api.delete(
          pluginApiPath("l3dp", `platform/materials/${materialId}`),
        );
      if (userId) await api.delete(`user/${userId}`);
      if (roleId) await api.delete(`role/${roleId}`);
      await api.dispose();
    }
  });
});
