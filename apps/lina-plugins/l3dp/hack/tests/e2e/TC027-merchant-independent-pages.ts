import type { BrowserContext, Request } from "@playwright/test";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { MainLayout } from "@host-tests/pages/MainLayout";
import {
  L3dpMerchantPage,
  merchantPages,
  type MerchantSection,
} from "../pages/L3dpMerchantPage";
import { L3dpNavigationPage } from "../pages/L3dpNavigationPage";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";
import { MerchantFixture } from "../support/merchant-fixture";
import {
  merchantMenuIds,
  merchantMenuPaths,
  type MerchantMenuNode,
} from "../support/merchant-menu";

test.describe("TC-27 商户独立菜单页面", () => {
  test("TC-27a~e: 四个一级页面点击直达刷新、资料接单码同页、本店隔离和公告停用恢复", async ({
    browser,
  }) => {
    test.setTimeout(180000);
    const api = await createAdminApiContext(),
      fixture = new MerchantFixture(api);
    const output = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(output, { recursive: true });
    const evidence: Array<Record<string, unknown>> = [];
    let context: BrowserContext | undefined,
      noticeDisabled = false,
      bodyCompleted = false,
      bodyError: unknown;
    try {
      expect(
        (await findPlugin(api, "linapro-content-notice"))?.enabled,
      ).toBeTruthy();
      await fixture.create();
      const ownApi = fixture.userApi!;
      const nav = await fixture.success<{
        list: MerchantMenuNode[];
      }>(ownApi.get("menus/all"));
      expect(nav.list.map((node) => node.path)).toEqual([...merchantMenuPaths]);
      expect(merchantMenuIds(nav.list)).toHaveLength(4);
      const own = await fixture.success<{ id: number }>(
        ownApi.get(pluginApiPath("l3dp", "shop"), {
          params: { shopId: fixture.otherShopId },
        }),
      );
      expect(own.id).toBe(fixture.shopId);
      const foreign = await ownApi.get(
        pluginApiPath("l3dp", `shop/orders/${fixture.otherOrderId}`),
      );
      expect((await foreign.json()).code).not.toBe(0);
      context = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1440, height: 960 },
      });
      const page = await context.newPage(),
        ui = new L3dpMerchantPage(page),
        visual = new L3dpVisualPage(page);
      const calls: string[] = [];
      const track = (request: Request) => {
        const p = new URL(request.url()).pathname;
        if (
          p.startsWith(pluginApiPath("l3dp")) ||
          p.includes("published-notices")
        )
          calls.push(p);
      };
      page.on("request", track);
      await ui.login(fixture.username, fixture.password);
      await expect(
        new MainLayout(page).sidebar.getByRole("menuitem"),
      ).toHaveCount(4);
      for (const group of ["门店业务", "我的门店"])
        await expect(
          new MainLayout(page).sidebar.getByText(group, { exact: true }),
        ).toHaveCount(0);
      await expect(
        new MainLayout(page).sidebar.getByText("订单与服务", { exact: true }),
      ).toHaveCount(0);
      for (const section of Object.keys(merchantPages) as MerchantSection[]) {
        const before = calls.length;
        await ui.clickSidebar(section);
        await ui.refresh(section);
        await ui.goto(section);
        await expect(ui.shop.locator(".ant-collapse, .ant-tabs")).toHaveCount(
          0,
        );
        await expect(
          ui.shop
            .locator(".vxe-toolbar")
            .getByText(merchantPages[section].title, { exact: true }),
        ).toHaveCount(0);
        await visual.pageBounds(ui.shop);
        if (section === "orders") {
          await expect(
            ui.shop.getByText(fixture.ownNumber, { exact: true }).first(),
          ).toBeVisible();
          await expect(
            ui.shop.getByText(fixture.otherNumber, { exact: true }),
          ).toHaveCount(0);
          await visual.paginationInsideCard(ui.shop);
        } else if (section === "profile") {
          await expect(
            ui.shop.getByRole("heading", { name: fixture.name, exact: true }),
          ).toBeVisible();
          await expect(
            ui.shop.getByText("独立页面联系人", { exact: true }),
          ).toBeVisible();

          await expect(
            ui.shop.getByText("接单码尚未生成", { exact: true }),
          ).toBeVisible();
          await expect(
            ui.shop.getByRole("button", { name: "下载接单码" }),
          ).toHaveCount(0);
        } else if (section === "settlements")
          await visual.paginationInsideCard(ui.shop);
        const pageCalls = calls.slice(before);
        expect(pageCalls.some((p) => p.includes("/platform/"))).toBe(false);
        if (section !== "notices")
          expect(pageCalls.some((p) => p.includes("published-notices"))).toBe(
            false,
          );
        if (section === "profile")
          expect(
            pageCalls.some(
              (p) =>
                p.endsWith("/shop/orders") || p.endsWith("/shop/settlements"),
            ),
          ).toBe(false);
        await page.screenshot({
          path: path.join(
            output,
            `${fixture.stamp}-merchant-pages-${section}.png`,
          ),
          fullPage: false,
          animations: "disabled",
        });
        evidence.push({
          section,
          path: new URL(page.url()).pathname,
          sidebarClick: true,
          refreshed: true,
          directEntry: true,
          ownScope: true,
          noUnrelatedCalls: true,
        });
      }
      await new L3dpNavigationPage(page).denied("orders");
      noticeDisabled = true;
      await fixture.success(api.put("plugins/linapro-content-notice/disable"));
      const disabledNav = await fixture.success<{
        list: MerchantMenuNode[];
      }>(ownApi.get("menus/all"));
      const flatten = (nodes: typeof disabledNav.list): string[] =>
        nodes.flatMap((node) => [node.path, ...flatten(node.children || [])]);
      expect(flatten(disabledNav.list)).not.toContain("/l3dp/shop/notices");
      await ui.goto("profile");
      await expect(
        new MainLayout(page).sidebar.getByText("平台公告", { exact: true }),
      ).toHaveCount(0);
      await page.screenshot({
        path: path.join(
          output,
          `${fixture.stamp}-merchant-pages-notice-disabled.png`,
        ),
        fullPage: false,
        animations: "disabled",
      });
      // Raw grants remain available while optional-owner navigation is hidden.
      const raw = await fixture.success<{
        list: MerchantMenuNode[];
      }>(api.get("menu"));
      expect(merchantMenuIds(raw.list)).toHaveLength(4);
      await fixture.success(api.put("plugins/linapro-content-notice/enable"));
      noticeDisabled = false;
      await ui.goto("notices");
      const restored = await fixture.success<{
        list: MerchantMenuNode[];
      }>(ownApi.get("menus/all"));
      expect(merchantMenuIds(restored.list)).toHaveLength(4);
      bodyCompleted = true;
    } catch (error) {
      bodyError = error;
      throw error;
    } finally {
      try {
        if (noticeDisabled)
          await fixture.success(
            api.put("plugins/linapro-content-notice/enable"),
          );
        await context?.close();
        try {
          await fixture.cleanup();
        } catch (cleanupError) {
          if (bodyError)
            throw new AggregateError(
              [bodyError, cleanupError],
              "Merchant pages failed and fixture cleanup also failed",
            );
          throw cleanupError;
        }
        await writeFile(
          path.join(
            output,
            `${fixture.stamp}-merchant-pages-verification.json`,
          ),
          JSON.stringify(
            { bodyCompleted, evidence, fixtureCleaned: true },
            null,
            2,
          ),
        );
      } finally {
        await api.dispose();
      }
    }
  });
});
