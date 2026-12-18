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

test.describe("TC-26 H5稳定页面URL", () => {
  test("TC-26a~d: 入口直接HTML、片段导航刷新、真实登录退出及OAuth失败返回均不暴露版本路径", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    const ui = new L3dpClientPage(page, config.baseURL);
    const artifact = (name: string) =>
      path.join(fixture.output, `${fixture.stamp}-h5-stable-${name}`);
    const demoHash = () =>
      queryPgScalar(
        "SELECT md5(COALESCE(json_agg(row_to_json(o) ORDER BY id)::text,'[]')) FROM plugin_l3dp_order o WHERE order_no LIKE 'L3DP_DEMO_ORDER_%'",
      );
    const before = demoHash();
    const navigation: Array<{ pathname: string; hash: string }> = [];
    const externalRequests: string[] = [];
    const origin = new URL(config.baseURL).origin;
    const blockedExternal = (url: URL) => url.origin !== origin;
    await page.route(blockedExternal, async (route) => {
      externalRequests.push(new URL(route.request().url()).origin);
      await route.abort("blockedbyclient");
    });
    let userId = 0,
      username = "",
      shopId = 0,
      shopCode = "",
      completed = false;
    try {
      const actor = await fixture.actor("stableurl"),
        shop = await fixture.shop("Stable");
      userId = actor.id;
      username = actor.username;
      shopId = shop.id;
      shopCode = shop.code;
      const entry = new URL("/x/l3dp/h5", config.baseURL);
      entry.searchParams.set("shopCode", shop.code);
      const raw = await page.request.get(entry.href, { maxRedirects: 0 });
      expect(raw.status()).toBe(200);
      expect(raw.headers()["content-type"]).toContain("text/html");
      expect(raw.headers()["location"]).toBeUndefined();
      const html = await raw.text();
      expect(html).toContain("<title>闪立造 · 在线3D打印</title>");
      expect(html).toMatch(
        /<script[^>]+src="\/x-assets\/l3dp\/v[^/]+\/client\/assets\/[^\"]+\.js"/,
      );
      expect(html).not.toMatch(/<base\b/i);

      const invalid = new URL("/x/l3dp/h5", config.baseURL);
      invalid.searchParams.set("shopCode", "bad/code");
      const rejected = await page.request.get(invalid.href, {
        maxRedirects: 0,
      });
      expect(rejected.headers()["location"]).toBeUndefined();
      expect(rejected.headers()["content-type"]).not.toContain("text/html");
      const rejection = await rejected.json();
      expect(rejection.code).not.toBe(0);
      expect(rejection.errorCode).toBe("L3DP_INVALID");

      await page.setViewportSize({ width: 390, height: 844 });
      const loaded = await ui.goto("home", shop.code);
      const logo = ui.item("brand-logo");
      await expect(logo).toHaveAccessibleName("闪立造");
      await expect(logo).toHaveJSProperty("naturalWidth", 640);
      await expect(logo).toHaveJSProperty("naturalHeight", 308);
      expect(loaded?.status()).toBe(200);
      expect(loaded?.request().redirectedFrom()).toBeNull();
      expect(new URL(page.url()).searchParams.get("shopCode")).toBe(shop.code);
      navigation.push(await ui.stableURL("home"));
      await ui.bounds();
      await ui.capture(artifact("home-390.png"));
      const bind = (url: URL) => url.pathname === clientPath("customer/shop");
      await page.route(bind, (route) => route.abort("failed"), { times: 1 });
      await ui.login(actor.username, actor.password);
      await expect(
        page.getByRole("button", { name: "我的账号", exact: true }),
      ).toBeVisible();
      navigation.push(await ui.stableURL("home"));
      await expect(page.getByText(/网络连接中断/)).toBeVisible();
      await ui.item("nav-quote").click();
      await expect(page.getByText("门店归属待确认")).toBeVisible();
      await ui.capture(artifact("pending-shop-390.png"));
      const reopened = await page.context().newPage();
      try {
        const retry = reopened.waitForResponse((response) =>
          bind(new URL(response.url())),
        );
        await new L3dpClientPage(reopened, config.baseURL).goto();
        const attribution = await clientSuccess<{ shopId: number }>(retry);
        expect(attribution.shopId).toBe(shop.id);
      } finally {
        await reopened.close();
      }
      await ui.goto();
      const registration = await clientSuccess<{
        registeredAt: number;
        shopId: number;
      }>(actor.api.get(clientPath("customer/registration")));
      expect(registration.registeredAt).toBe(0);
      expect(registration.shopId).toBe(shop.id);
      for (const section of ["orders", "mine"] as const) {
        await ui.nav(section);
        navigation.push(await ui.stableURL(section));
        await ui.reloadPage(section);
        await expect(
          page.getByRole("button", { name: "我的账号", exact: true }),
        ).toBeVisible();
        navigation.push(await ui.stableURL(section));
      }
      await expect(ui.item("registration-state")).toContainText(
        "已绑定合作门店",
      );
      await ui.capture(artifact("mine-bound-390.png"));
      await ui.nav("address");
      navigation.push(await ui.stableURL("address"));
      await ui.reloadPage("address");
      await ui.bounds();
      await ui.capture(artifact("address-refreshed-390.png"));
      await ui.homeLink();
      await ui.nav("mine");
      await ui.nav("support");
      navigation.push(await ui.stableURL("support"));
      await ui.reloadPage("support");
      await ui.homeLink();
      await ui.nav("mine");
      await ui.nav("profile");
      navigation.push(await ui.stableURL("profile"));
      await ui.reloadPage("profile");
      await ui.logout();
      await ui.reloadPage("home");
      navigation.push(await ui.stableURL("home"));
      await ui.capture(artifact("logout-390.png"));

      // No state cookie exists: the real controller rejects before any provider exchange.
      const callback = new URL(
        clientPath("auth/wechat/callback"),
        config.baseURL,
      );
      callback.searchParams.set("code", "local-invalid-oauth-code");
      callback.searchParams.set("state", "0".repeat(32));
      const failed = await page.request.get(callback.href, { maxRedirects: 0 });
      expect(failed.status()).toBe(303);
      const failureURL = new URL(failed.headers()["location"], config.baseURL);
      expect(failureURL.origin).toBe(origin);
      expect(failureURL.pathname).toBe("/x/l3dp/h5");
      expect([...failureURL.searchParams.keys()]).toEqual(["authError"]);
      expect(failureURL.searchParams.get("authError")).toBe(
        "wechat_login_failed",
      );
      expect(failureURL.hash).toBe("#/");
      await ui.failedOAuthReturn();
      navigation.push(await ui.stableURL("home"));
      expect(new URL(page.url()).searchParams.has("authError")).toBe(false);
      expect(new URL(page.url()).searchParams.has("code")).toBe(false);
      expect(new URL(page.url()).searchParams.has("state")).toBe(false);
      await ui.bounds();
      await ui.capture(artifact("oauth-failed-safe-390.png"));
      expect(externalRequests).toEqual([]);
      completed = true;
    } finally {
      await fixture.dispose();
      // Remove only this case's already soft-deleted data, retaining all existing accounts and shops.
      if (shopId)
        execPgSQL(
          `DELETE FROM plugin_l3dp_shop WHERE id=${shopId} AND code='${shopCode}' AND deleted_at IS NOT NULL`,
        );
      if (userId)
        execPgSQL(
          `DELETE FROM sys_user WHERE id=${userId} AND username='${username}' AND deleted_at IS NOT NULL`,
        );
      if (!page.isClosed()) await page.unroute(blockedExternal);
      const after = demoHash();
      const cleanup = {
        users: queryPgScalar(
          `SELECT count(*) FROM sys_user WHERE id=${userId}`,
        ),
        shops: queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_shop WHERE id=${shopId}`,
        ),
        customers: queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_customer WHERE host_user_id='${userId}'`,
        ),
      };
      await writeFile(
        artifact("verification.json"),
        JSON.stringify(
          {
            completed,
            userId,
            shopId,
            navigation,
            externalRequests,
            demoBefore: before,
            demoAfter: after,
            cleanup,
          },
          null,
          2,
        ),
      );
      expect(cleanup).toEqual({ users: "0", shops: "0", customers: "0" });
      expect(after).toBe(before);
    }
  });
});
