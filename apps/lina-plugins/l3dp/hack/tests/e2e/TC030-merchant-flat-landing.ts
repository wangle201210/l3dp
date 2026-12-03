import type { BrowserContext } from "@playwright/test";
import { createHash } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import {
  config,
  pluginApiPath,
  workspacePath,
} from "@host-tests/fixtures/config";
import { queryPgScalar } from "@host-tests/support/postgres";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { MainLayout } from "@host-tests/pages/MainLayout";
import {
  L3dpMerchantPage,
  merchantPages,
  type MerchantSection,
} from "../pages/L3dpMerchantPage";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";
import { MerchantFixture } from "../support/merchant-fixture";
import {
  merchantMenuPaths,
  type MerchantMenuNode,
} from "../support/merchant-menu";

test.describe("TC-30 商户四个一级菜单及默认资料页", () => {
  test("TC-30a~f: 干净登录与页头退出重登默认资料、同页真二维码、四页直达刷新和合法redirect", async ({
    browser,
  }) => {
    test.setTimeout(120000);
    const api = await createAdminApiContext(),
      fixture = new MerchantFixture(api);
    const output = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(output, { recursive: true });
    const artifact = (name: string) =>
      path.join(output, `${fixture.stamp}-merchant-flat-${name}`);
    const demoHash = () =>
      queryPgScalar(
        "SELECT md5(COALESCE(json_agg(row_to_json(o) ORDER BY id)::text,'[]')) FROM plugin_l3dp_order o WHERE order_no LIKE 'L3DP_DEMO_ORDER_%'",
      );
    const before = demoHash(),
      contexts: BrowserContext[] = [],
      evidence: Array<Record<string, unknown>> = [];
    let completed = false,
      bodyError: unknown;
    const flatten = (nodes: MerchantMenuNode[]): MerchantMenuNode[] =>
      nodes.flatMap((node) => [node, ...flatten(node.children || [])]);
    try {
      expect(
        (await findPlugin(api, "linapro-content-notice"))?.enabled,
      ).toBeTruthy();
      await fixture.create();
      await fixture.generateQRCode();
      const ownApi = fixture.userApi!;
      const info = await fixture.success<{ homePath: string }>(
        ownApi.get("user/info"),
      );
      expect(info.homePath).toBe("/l3dp/shop");
      const nav = await fixture.success<{ list: MerchantMenuNode[] }>(
        ownApi.get("menus/all"),
      );
      expect(nav.list.map((node) => node.path)).toEqual([...merchantMenuPaths]);
      expect(
        nav.list.every((node) => !node.parentId && !node.children?.length),
      ).toBe(true);
      const administrator = await fixture.success<{ list: MerchantMenuNode[] }>(
        api.get("menus/all"),
      );
      expect(
        flatten(administrator.list).some((node) =>
          merchantMenuPaths.includes(
            node.path as (typeof merchantMenuPaths)[number],
          ),
        ),
      ).toBe(false);
      const own = await fixture.success<{ id: number }>(
        ownApi.get(pluginApiPath("l3dp", "shop"), {
          params: { shopId: fixture.otherShopId },
        }),
      );
      expect(own.id).toBe(fixture.shopId);
      const denied = await ownApi.get(
        pluginApiPath("l3dp", `shop/orders/${fixture.otherOrderId}`),
      );
      expect((await denied.json()).code).not.toBe(0);
      const qr = await ownApi.get(pluginApiPath("l3dp", "shop/qrcode"));
      expect(qr.ok()).toBe(true);
      expect(qr.headers()["content-type"]).toContain("image/png");
      const qrBytes = await qr.body();
      expect([...qrBytes.subarray(0, 8)]).toEqual([
        137, 80, 78, 71, 13, 10, 26, 10,
      ]);

      const context = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1440, height: 960 },
      });
      contexts.push(context);
      const page = await context.newPage(),
        login = new LoginPage(page),
        ui = new L3dpMerchantPage(page),
        visual = new L3dpVisualPage(page);
      // No business target is visited before submitting the ordinary login form.
      await login.goto();
      await page.evaluate(() => localStorage.clear());
      await page.reload({ waitUntil: "domcontentloaded" });
      await expect(login.usernameInput).toBeVisible();
      expect(new URL(page.url()).pathname).toBe(workspacePath("/auth/login"));
      expect(new URL(page.url()).searchParams.has("redirect")).toBe(false);
      await login.loginAndWaitForRedirect(fixture.username, fixture.password);
      await expect(page).toHaveURL(new RegExp(`${ui.path("profile")}$`));
      await ui.ready("profile");
      evidence.push({
        phase: "clean-login",
        path: new URL(page.url()).pathname,
        noExplicitRedirect: true,
        homePath: info.homePath,
      });
      const sidebar = new MainLayout(page).sidebar;
      await expect(sidebar.getByRole("menuitem")).toHaveCount(4);
      for (const group of ["门店业务", "我的门店"])
        await expect(sidebar.getByText(group, { exact: true })).toHaveCount(0);
      await expect(ui.shop.getByTestId("l3dp-shop-profile")).toBeVisible();
      await expect(ui.shop.getByTestId("l3dp-shop-qrcode")).toBeVisible();
      const image = ui.shop.getByRole("img", { name: "本店专属H5接单二维码" });
      await expect
        .poll(() =>
          image.evaluate((node) => (node as HTMLImageElement).naturalWidth),
        )
        .toBeGreaterThan(0);
      await expect(ui.shop.locator(".ant-collapse, .ant-tabs")).toHaveCount(0);
      for (const width of [1440, 639]) {
        await page.setViewportSize({ width, height: 960 });
        await visual.pageBounds(ui.shop);
        await page.screenshot({
          path: artifact(`profile-qrcode-${width}.png`),
          fullPage: false,
          animations: "disabled",
        });
      }
      await page.setViewportSize({ width: 1440, height: 960 });
      await ui.previewQRCode();
      await page.screenshot({
        path: artifact("qrcode-preview.png"),
        fullPage: false,
        animations: "disabled",
      });
      await ui.closeQRCodePreview();
      const download = await ui.downloadQRCode(),
        saved = artifact("qrcode-download.png");
      expect(download.suggestedFilename()).toBe(
        `MPP${fixture.stamp}-接单码.png`,
      );
      await download.saveAs(saved);
      expect(
        createHash("sha256")
          .update(await readFile(saved))
          .digest("hex"),
      ).toBe(createHash("sha256").update(qrBytes).digest("hex"));

      for (const section of Object.keys(merchantPages) as MerchantSection[]) {
        await ui.clickSidebar(section);
        await ui.refresh(section);
        await expect(page).toHaveURL(new RegExp(`${ui.path(section)}$`));
        if (section === "orders") {
          await expect(
            ui.shop.getByText(fixture.ownNumber, { exact: true }),
          ).toBeVisible();
          await expect(
            ui.shop.getByText(fixture.otherNumber, { exact: true }),
          ).toHaveCount(0);
        }
        evidence.push({
          phase: "sidebar-refresh",
          section,
          path: new URL(page.url()).pathname,
        });
      }
      await page.goto(workspacePath("/"));
      await ui.ready("profile");
      evidence.push({
        phase: "workspace-root",
        path: new URL(page.url()).pathname,
      });
      await ui.clickSidebar("orders");
      await ui.logoutFromHeader();
      expect(new URL(page.url()).searchParams.has("redirect")).toBe(false);
      await login.loginAndWaitForRedirect(fixture.username, fixture.password);
      await ui.ready("profile");
      evidence.push({
        phase: "header-logout-relogin",
        path: new URL(page.url()).pathname,
        noExplicitRedirect: true,
      });

      const explicit = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1280, height: 960 },
      });
      contexts.push(explicit);
      const explicitPage = await explicit.newPage(),
        explicitLogin = new LoginPage(explicitPage),
        explicitUI = new L3dpMerchantPage(explicitPage);
      await explicitLogin.gotoPath(
        `${workspacePath("/auth/login")}?redirect=${encodeURIComponent(
          merchantPages.orders.path,
        )}`,
      );
      expect(new URL(explicitPage.url()).searchParams.get("redirect")).toBe(
        merchantPages.orders.path,
      );
      await explicitLogin.loginAndWaitForRedirect(
        fixture.username,
        fixture.password,
      );
      await explicitUI.ready("orders");
      evidence.push({
        phase: "valid-explicit-redirect",
        path: new URL(explicitPage.url()).pathname,
        redirect: merchantPages.orders.path,
      });
      completed = true;
    } catch (error) {
      bodyError = error;
    } finally {
      const errors: unknown[] = bodyError === undefined ? [] : [bodyError];
      const describeError = (error: unknown) =>
        error instanceof Error
          ? { name: error.name, message: error.message, stack: error.stack }
          : { name: "NonError", message: String(error) };
      const clean = async (action: () => Promise<unknown>) => {
        try {
          await action();
        } catch (error) {
          errors.push(error);
        }
      };
      const closed = await Promise.allSettled(
        contexts.map((context) => context.close()),
      );
      for (const outcome of closed)
        if (outcome.status === "rejected") errors.push(outcome.reason);
      let fixtureCleaned = false,
        after: string | undefined;
      await clean(async () => {
        await fixture.cleanup();
        fixtureCleaned = true;
      });
      await clean(async () => {
        after = demoHash();
        expect(after).toBe(before);
      });
      await clean(() => api.dispose());
      await clean(async () => {
        await writeFile(
          artifact("verification.json"),
          JSON.stringify(
            {
              completed,
              evidence,
              primaryError:
                bodyError === undefined ? undefined : describeError(bodyError),
              errors: errors.map(describeError),
              fixtureCleaned,
              qrFileId: fixture.qrFileId,
              userId: fixture.userId,
              shopId: fixture.shopId,
              roleId: fixture.roleId,
              demoBefore: before,
              demoAfter: after,
            },
            null,
            2,
          ),
        );
      });
      if (errors.length)
        throw new AggregateError(
          errors,
          "Merchant flat landing or cleanup failed",
        );
    }
  });
});
