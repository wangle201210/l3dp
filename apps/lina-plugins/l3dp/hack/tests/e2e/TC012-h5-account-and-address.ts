import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config } from "@host-tests/fixtures/config";
import { L3dpClientPage } from "../pages/l3dp-client";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
  closedCubeSTL,
} from "../support/l3dp-client-fixture";

test.describe("TC-12 H5普通账号、注册确认与个人资料", () => {
  test("TC-12a~e: 登录错误、主动注册、永久归属和本人地址CRUD在手机页面闭环", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    page.on("dialog", (dialog) => dialog.accept());
    try {
      const actor = await fixture.actor("profile"),
        first = await fixture.shop("A"),
        second = await fixture.shop("B");
      const ui = new L3dpClientPage(page, config.baseURL);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto("home", first.code);
      await ui.login("old_account", "WrongPassword123", false);
      await expect(page.getByText("请输入正确的11位手机号")).toBeVisible();
      await ui.login(actor.username, "WrongPassword123", false);
      await expect(ui.item("login-error")).toBeVisible();
      await ui.capture(fixture.image("account-invalid"));
      await ui.login(actor.username, actor.password);
      await ui.nav("quote");
      await expect(ui.item("registration-confirm")).toBeVisible();
      const before = await clientSuccess<{
        registeredAt: number;
        shopId: number;
      }>(actor.api.get(clientPath("customer/registration")));
      expect(before.registeredAt).toBe(0);
      expect(before.shopId).toBe(first.id);
      const rejected = await actor.api.post(clientPath("customer/files"), {
        multipart: {
          file: {
            name: "before.stl",
            mimeType: "application/octet-stream",
            buffer: closedCubeSTL,
          },
        },
      });
      expect((await rejected.json()).errorCode).toBe(
        "L3DP_REGISTRATION_REQUIRED",
      );
      await ui.confirmRegistration();
      const registration = await clientSuccess<{
        registeredAt: number;
        shopId: number;
      }>(actor.api.get(clientPath("customer/registration")));
      expect(registration.registeredAt).toBeGreaterThan(0);
      expect((await fixture.register(actor)).registeredAt).toBe(
        registration.registeredAt,
      );
      await ui.goto("home", second.code);
      await ui.nav("mine");
      await expect(ui.item("page-mine")).toContainText("已绑定合作门店");
      expect(
        (
          await clientSuccess<{ shopId: number }>(
            actor.api.get(clientPath("customer/registration")),
          )
        ).shopId,
      ).toBe(first.id);
      await ui.nav("mine");
      await ui.profile(`H5新昵称${fixture.stamp}`);
      await expect
        .poll(
          async () =>
            (
              await clientSuccess<{ nickname: string }>(
                actor.api.get("user/profile"),
              )
            ).nickname,
        )
        .toBe(`H5新昵称${fixture.stamp}`);
      await ui.backToMine();
      await ui.item("nav-address").click();
      await expect(ui.item("address-add")).toBeVisible();
      await ui.address({
        name: "H5收件人",
        phone: "13800000012",
        province: "广东省",
        city: "深圳市",
        district: "南山区",
        detail: `H5界面地址${fixture.stamp}`,
      });
      const creating = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/addresses") &&
          r.request().method() === "POST",
      );
      await ui.saveAddress();
      const address = await clientSuccess<{ id: number }>(creating);
      await expect(ui.item(`address-${address.id}`)).toContainText(
        `H5界面地址${fixture.stamp}`,
      );
      await ui.item(`address-edit-${address.id}`).click();
      await ui.item("address-detail").fill(`H5已编辑地址${fixture.stamp}`);
      await ui.saveAddress();
      await expect(ui.item(`address-${address.id}`)).toContainText(
        "已编辑地址",
      );
      const addresses = await clientSuccess<{
        items: Array<{ id: number; address: string; isDefault: boolean }>;
      }>(actor.api.get(clientPath("customer/addresses")));
      expect(addresses.items).toEqual([
        expect.objectContaining({
          id: address.id,
          address: `H5已编辑地址${fixture.stamp}`,
          isDefault: true,
        }),
      ]);
      await ui.bounds();
      await ui.capture(fixture.image("account-address"));
      for (const width of [390, 768, 1280]) {
        await page.setViewportSize({ width, height: 900 });
        await ui.bounds();
        await ui.capture(fixture.image(`address-layout-${width}`));
      }
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.deleteAddress(address.id);
      await expect(ui.item(`address-${address.id}`)).toHaveCount(0);
      expect(
        (
          await clientSuccess<{ items: unknown[] }>(
            actor.api.get(clientPath("customer/addresses")),
          )
        ).items,
      ).toHaveLength(0);
      await ui.nav("mine");
      await ui.nav("profile");
      await ui.logout();
      await expect(
        page.getByRole("button", { name: "登录 / 注册", exact: true }),
      ).toBeVisible();
      const username = `138${String(fixture.stamp).slice(-8)}`;
      const registering = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === "/api/v1/auth/register" &&
          r.request().method() === "POST",
      );
      await ui.signup(username, "E2eSignup123", `${username}@example.test`);
      const response = await registering,
        payload = await response.json();
      if (payload.code === 0) {
        fixture.userIds.push(Number(payload.data.userId));
        await expect(ui.item("login-username")).toBeHidden();
        await ui.confirmRegistration();
        await ui.capture(fixture.image("public-signup-confirmed"));
      } else {
        expect(
          payload.errorCode,
          "关闭公开注册时必须明确拒绝，不能为测试打开配置",
        ).toMatch(/REGISTER|REGISTRATION|DISABLED/i);
        await expect(ui.item("login-error")).toBeVisible();
        await ui.capture(fixture.image("public-signup-disabled"));
      }
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-12f: 微信内手动切换账号及注册入口，失败后清错并保留注册前置和永久归属", async ({
    browser,
  }) => {
    test.setTimeout(120000);
    const fixture = await ClientFixture.create();
    const context = await browser.newContext({
      viewport: { width: 390, height: 844 },
      userAgent:
        "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 MicroMessenger/8.0.49",
    });
    try {
      const actor = await fixture.actor("wechatmode"),
        first = await fixture.shop("WXFirst"),
        second = await fixture.shop("WXSecond"),
        page = await context.newPage(),
        ui = new L3dpClientPage(page, config.baseURL),
        authenticationRequests: string[] = [];
      page.on("request", (request) => {
        const pathname = new URL(request.url()).pathname;
        if (
          [
            "/api/v1/auth/login",
            "/api/v1/auth/register",
            clientPath("auth/wechat/authorize"),
          ].includes(pathname)
        )
          authenticationRequests.push(pathname);
      });
      await ui.goto("home", first.code);
      await ui.openLogin();
      await expect(
        page.getByRole("button", { name: "微信授权登录", exact: true }),
      ).toBeVisible();
      await expect(ui.item("login-account-mode")).toHaveText("使用手机号登录");
      await expect(ui.item("login-username")).toBeHidden();
      await ui.capture(fixture.image("wechat-default-login"));

      await ui.useAccountLogin();
      await expect(ui.item("login-wechat-mode")).toHaveText("使用微信登录");
      await expect(ui.item("login-submit")).toHaveText(/^登\s*录$/);
      await ui.openAccountRegistration();
      await expect(ui.item("login-submit")).toHaveText("创建账号并登录");
      await ui.capture(fixture.image("wechat-account-registration"));
      await ui.useWechatLogin();
      await ui.useAccountLogin();
      await expect(page.getByRole("dialog").getByLabel("邮箱")).toBeHidden();
      await expect(ui.item("login-submit")).toHaveText(/^登\s*录$/);
      await expect(ui.item("login-password")).toHaveValue("");
      expect(
        authenticationRequests,
        "切换登录方式及打开注册表单不能触发账号注册、登录或微信授权请求",
      ).toEqual([]);

      const failedLogin = page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === "/api/v1/auth/login" &&
          response.request().method() === "POST",
      );
      await ui.login(actor.username, "WrongPassword123", false);
      expect((await (await failedLogin).json()).code).not.toBe(0);
      await expect(ui.item("login-error")).toBeVisible();
      await expect(ui.item("login-error")).toContainText("手机号或密码错误");
      await ui.capture(fixture.image("wechat-account-invalid"));
      await ui.useWechatLogin();
      await expect(ui.item("login-error")).toBeHidden();
      await ui.useAccountLogin();
      await expect(ui.item("login-password")).toHaveValue("");
      await expect(ui.item("login-username")).toHaveValue(actor.username);
      await expect(ui.item("login-error")).toBeHidden();
      await expect(ui.item("login-submit")).toHaveText(/^登\s*录$/);
      expect(authenticationRequests).toEqual(["/api/v1/auth/login"]);
      await ui.capture(fixture.image("wechat-account-error-cleared"));

      await ui.login(actor.username, actor.password);
      expect(authenticationRequests).toEqual([
        "/api/v1/auth/login",
        "/api/v1/auth/login",
      ]);
      await ui.nav("quote");
      await expect(ui.item("registration-confirm")).toBeVisible();
      await expect(ui.item("model-input")).toBeHidden();
      const before = await clientSuccess<{
        registeredAt: number;
        shopId: number;
        boundAt: number;
      }>(actor.api.get(clientPath("customer/registration")));
      expect(before.registeredAt).toBe(0);
      expect(before.shopId).toBe(first.id);
      expect(before.boundAt).toBeGreaterThan(0);
      const rejected = await actor.api.post(clientPath("customer/files"), {
        multipart: {
          file: {
            name: "before-wechat-account-confirmation.stl",
            mimeType: "application/octet-stream",
            buffer: closedCubeSTL,
          },
        },
      });
      expect((await rejected.json()).errorCode).toBe(
        "L3DP_REGISTRATION_REQUIRED",
      );
      await ui.confirmRegistration();
      const registered = await clientSuccess<{
        registeredAt: number;
        shopId: number;
        boundAt: number;
      }>(actor.api.get(clientPath("customer/registration")));
      expect(registered.registeredAt).toBeGreaterThan(0);
      expect(registered.shopId).toBe(first.id);
      expect(registered.boundAt).toBe(before.boundAt);
      await ui.goto("home", second.code);
      await ui.nav("mine");
      await expect(ui.item("page-mine")).toContainText("已绑定合作门店");
      await expect(ui.item("page-mine")).not.toContainText("WXSecond");
      expect(
        await clientSuccess(actor.api.get(clientPath("customer/registration"))),
      ).toEqual(expect.objectContaining(registered));
      await ui.nav("quote");
      await expect(ui.item("model-input")).toBeVisible();
      await expect(ui.item("registration-confirm")).toBeHidden();
      await ui.bounds();
      await ui.capture(fixture.image("wechat-account-registered"));
    } finally {
      try {
        await context.close();
      } finally {
        await fixture.dispose();
      }
    }
  });

  test("TC-12g: 微信登录完成后回到打印入口，首次使用仍须确认注册", async ({
    page,
  }) => {
    const fixture = await ClientFixture.create();
    try {
      const actor = await fixture.actor("wxback"),
        ui = new L3dpClientPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      await page.addInitScript(() =>
        Object.defineProperty(navigator, "userAgent", {
          value: "MicroMessenger",
        }),
      );
      await page.route(
        (url) => url.pathname === clientPath("auth/wechat/authorize"),
        (route) =>
          route.fulfill({
            status: 302,
            headers: { Location: "/x/l3dp/h5?handoff=test-login#/" },
          }),
      );
      let exchanges = 0;
      await page.route(
        "**/linapro-extlogin-core/api/v1/handoff/exchange",
        async (route) => {
          expect(route.request().postDataJSON()).toEqual({
            handoff: "test-login",
          });
          exchanges++;
          const login = await fixture.admin.post("auth/login", {
            data: {
              username: actor.username,
              password: actor.password,
              clientType: "mobile",
            },
          });
          await route.fulfill({ json: await login.json() });
        },
      );
      await ui.goto();
      await ui.item("nav-quote").filter({ visible: true }).last().click();
      await ui.item("open-login").click();
      await page
        .getByRole("button", { name: "微信授权登录", exact: true })
        .click();
      await expect(ui.item("registration-confirm")).toBeVisible();
      await ui.stableURL("quote");
      expect(new URL(page.url()).search).toBe("");
      const agreement = ui.item("registration-agreement");
      const confirm = ui.item("registration-confirm");
      const guide = ui.item("page-print-guide");
      const link = ui.item("registration-guide");
      await expect(agreement).toHaveAccessibleName(
        /^已阅读并知晓打印须知，\s*确认开通3D打印服务。$/,
      );
      await expect(agreement).not.toBeChecked();
      await expect(confirm).toBeDisabled();
      await page.setViewportSize({ width: 320, height: 720 });
      await ui.bounds();
      await ui.capture(fixture.image("registration-narrow"));
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.capture(fixture.image("wechat-return-quote"));
      await link.click();
      await expect(guide).toBeVisible();
      await expect(guide.locator("section")).toHaveCount(7);
      await ui.capture(fixture.image("registration-guide"));
      await ui.item("guide-done").click();
      await expect(guide).toBeHidden();
      await ui.stableURL("quote");
      await expect(agreement).not.toBeChecked();
      await expect(confirm).toBeDisabled();
      await agreement.check();
      await link.click();
      await expect(guide).toBeVisible();
      await page.goBack();
      await expect(guide).toBeHidden();
      await ui.stableURL("quote");
      await expect(agreement).toBeChecked();
      await expect(confirm).toBeEnabled();
      await ui.capture(fixture.image("registration-agreed"));
      await ui.confirmRegistration();
      await page.reload();
      await expect(ui.item("model-input")).toBeVisible();
      expect(exchanges).toBe(1);
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-12h: 首次或删号后重新授权微信必须绑定手机号，密码错误不绑定；成功后继续使用手机号账号", async ({
    page,
  }) => {
    const fixture = await ClientFixture.create();
    try {
      const actor = await fixture.actor("首次绑定");
      const ui = new L3dpClientPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      const state = "a".repeat(64);
      let binds = 0;
      await page.addInitScript(() => {
        Object.defineProperty(navigator, "userAgent", {
          value: "MicroMessenger",
        });
      });
      await page.route(
        (url) => url.pathname === clientPath("customer/wechat"),
        async (route) => {
          binds++;
          expect(route.request().postDataJSON()).toEqual({ state });
          expect(
            route.request().headers().authorization?.startsWith("Bearer "),
          ).toBe(true);
          await route.fulfill({ json: { code: 0, data: {} } });
        },
      );
      // The server also returns the normal first-login choice after retiring a deleted account.
      await page.route(
        (url) => url.pathname === clientPath("auth/wechat/authorize"),
        (route) =>
          route.fulfill({
            status: 302,
            headers: { Location: "/x/l3dp/h5#/wechat?choice=" + state },
          }),
      );
      await ui.goto();
      await ui.item("nav-quote").filter({ visible: true }).last().click();
      await ui.item("open-login").click();
      await page
        .getByRole("button", { name: "微信授权登录", exact: true })
        .click();
      await expect(ui.item("wechat-continue")).toHaveCount(0);
      await expect(ui.item("login-submit")).toHaveText("注册并绑定微信");
      await expect(page.getByText("微信授权未完成，请重新登录。")).toHaveCount(
        0,
      );
      await ui.capture(fixture.image("wechat-rebind"));
      await ui.item("login-toggle-registration").click();
      await expect(ui.item("login-submit")).toHaveText("验证并绑定微信");
      await ui.login(actor.username, "wrong-pass", false);
      await expect(ui.item("login-error")).toContainText("手机号或密码错误");
      expect(binds).toBe(0);
      await ui.capture(fixture.image("wechat-binding-rejected"));
      await ui.login(actor.username, actor.password);
      await ui.nav("mine");
      await expect(ui.item("page-mine")).toContainText("H5客户首次绑定");
      expect(binds).toBe(1);
      await ui.capture(fixture.image("wechat-binding-confirmed"));
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-12i: 新手机号注册必须设置密码，绑定失败清除临时会话", async ({
    page,
  }) => {
    const ui = new L3dpClientPage(page);
    const state = "b".repeat(64);
    const username = "13800000001";
    const password = "Example123";
    const email = "mobile@example.test";
    const calls: string[] = [];
    const sessionKey = "l3dp.h5.session";
    await page.setViewportSize({ width: 390, height: 844 });
    await page.route("**/api/v1/auth/register", async (route) => {
      expect(route.request().postDataJSON()).toMatchObject({
        username,
        password,
        email,
      });
      if (!calls.length) {
        calls.push("rejected");
        return route.fulfill({
          json: {
            code: 50,
            message:
              "INSERT INTO sys_user VALUES ('private-hash', 'private@example.test')",
          },
        });
      }
      calls.push("register");
      await route.fulfill({ json: { code: 0, data: { userId: 3 } } });
    });
    await page.route("**/api/v1/auth/login", async (route) => {
      expect(route.request().postDataJSON()).toEqual({
        username,
        password,
        clientType: "mobile",
      });
      calls.push("login");
      await route.fulfill({
        json: {
          code: 0,
          data: { accessToken: "temporary", refreshToken: "fixture" },
        },
      });
    });
    await page.route("**/api/v1/auth/logout", async (route) => {
      expect(route.request().headers().authorization).toBe("Bearer temporary");
      calls.push("logout");
      await route.fulfill({ json: { code: 0 } });
    });
    await page.route("**/api/v1/customer/wechat", async (route) => {
      expect(route.request().headers().authorization).toBe("Bearer temporary");
      expect(route.request().postDataJSON()).toEqual({ state });
      calls.push("bind");
      await route.fulfill({ json: { code: 51, errorCode: "L3DP_DENIED" } });
    });
    await page.goto(
      new URL("/x/l3dp/h5#/wechat?choice=" + state, ui.origin).href,
    );
    await ui.item("login-submit").click();
    await expect(page.getByText("请输入手机号", { exact: true })).toBeVisible();
    await expect(page.getByText("请输入密码", { exact: true })).toBeVisible();
    expect(calls).toEqual([]);
    await page.getByRole("dialog").getByLabel("邮箱").fill(email);
    await ui.login(username, "123", false);
    await expect(
      page.getByText("请设置6至32位密码", { exact: true }),
    ).toBeVisible();
    expect(calls).toEqual([]);
    await ui.login(username, password, false);
    await expect(ui.item("login-error")).toHaveText(
      "注册失败，请换个手机号或联系客服。",
    );
    await expect(page.getByRole("dialog")).not.toContainText(
      /INSERT INTO|sys_user|private-hash|private@example/,
    );
    await expect(ui.item("login-submit")).toHaveText("注册并绑定微信");
    await expect(ui.item("login-password")).toHaveValue("");
    expect(calls).toEqual(["rejected"]);
    await ui.capture(
      path.join(
        process.cwd(),
        "../../temp",
        new Date().toISOString().slice(0, 10).replaceAll("-", ""),
        Date.now() + "-h5-registration-safe-error.png",
      ),
    );
    await ui.login(username, password, false);
    await expect(ui.item("login-error")).toContainText("请重新授权微信");
    await expect
      .poll(() => calls)
      .toEqual(["rejected", "register", "login", "bind", "logout"]);
    expect(
      await page.evaluate((key) => localStorage.getItem(key), sessionKey),
    ).toBeNull();
    await expect(ui.item("login-password")).toHaveValue("");
  });

  test("TC-12j: 微信地址仅回填当前表单，取消和失败保留草稿，确认才保存", async ({
    page,
  }) => {
    const ui = new L3dpClientPage(page);
    const output = path.resolve(
      process.cwd(),
      "../../temp",
      new Date()
        .toLocaleDateString("sv-SE", { timeZone: "Asia/Shanghai" })
        .replaceAll("-", ""),
    );
    await mkdir(output, { recursive: true });
    const writes: unknown[] = [];
    const signed: string[] = [];
    const saved: unknown[] = [];
    await page.setViewportSize({ width: 390, height: 844 });
    await page.addInitScript(() => {
      localStorage.setItem(
        "l3dp.h5.session",
        JSON.stringify({ accessToken: "mock", refreshToken: "mock-r" }),
      );
      if (location.hash !== "#/plain")
        Object.defineProperty(navigator, "userAgent", {
          value: "iPhone MicroMessenger/8.0.49",
        });
    });
    await page.route(
      "https://res.wx.qq.com/open/js/jweixin-1.6.0.js",
      (route) =>
        route.fulfill({
          contentType: "application/javascript",
          body: `
      let n=0,verified=false,ready;
      window.wx={
        config(c){
          if(!c.jsApiList.includes("updateAppMessageShareData")||!c.jsApiList.includes("updateTimelineShareData")||c.timestamp!==1234567890)throw Error("bad config");
          window.configCount=(window.configCount||0)+1;
          setTimeout(()=>{
            this.address=c.jsApiList.includes("openAddress");
            verified=true;
            ready?.();
          },40);
        },
        ready(cb){if(verified)cb();else ready=cb}, error(){},
        openAddress(o){
          if(!this.address)throw Error("address not enabled");
          if(++n===1)return o.cancel();
          if(n===2)return o.fail({errMsg:"openAddress:permission denied private-data"});
          if(n===3){window.finishPicker=()=>o.success({userName:"旧请求",telNumber:"13800000000",provinceName:"A",cityName:"B",detailInfo:"C"});return;}
          o.success({userName:"张先生",telNumber:"+86 138-0000-0001",provinceName:"四川省",cityName:"成都市",countryName:"青羊区",detailInfo:"青羊街1号",postalCode:"610000"});
        }
      }`,
        }),
    );
    await page.route("**/api/v1/**", async (route) => {
      const req = route.request(),
        p = new URL(req.url()).pathname;
      let data: unknown = { items: [], list: [] };
      if (p.endsWith("/user/profile"))
        data = { id: 1, username: "13900000000", nickname: "小张" };
      if (p.endsWith("/customer/registration"))
        data = { customerId: 1, registeredAt: 1, shopId: 0 };
      if (
        p.endsWith("/customer/wechat/address-signatures") ||
        p.endsWith("/auth/wechat/share-signatures")
      ) {
        expect(p).toBe(clientPath("customer/wechat/address-signatures"));
        expect(req.headers().authorization).toBe("Bearer mock");
        signed.push(req.postDataJSON().pageUrl);
        data = {
          appId: "wx-mock",
          signature: "mock",
          nonceStr: "mock",
          timestamp: 1234567890000,
        };
      }
      if (p.endsWith("/customer/addresses")) {
        if (req.method() === "POST") {
          const input = req.postDataJSON();
          writes.push(input);
          saved.push({ ...input, id: 7, digest: "mock" });
          data = { id: 7 };
        } else data = { items: saved };
      }
      return route.fulfill({ json: { code: 0, data } });
    });
    await page.goto(
      new URL("/x/l3dp/h5?from=wx%2Btest#/address", ui.origin).href,
    );
    await ui.item("address-add").click();
    const choose = ui.item("address-wechat");
    await page.waitForFunction(
      () =>
        (window as Window & { wx?: { address?: boolean } }).wx?.address ===
        true,
    );
    await ui.item("address-name").fill("手填草稿");
    await choose.click();
    await expect.poll(() => signed.length).toBe(1);
    await expect(choose).not.toHaveClass(/loading/);
    await expect(ui.item("address-name")).toHaveValue("手填草稿");
    await choose.click();
    await expect(page.getByText(/微信未授权使用收货地址/)).toBeVisible();
    await expect(page.getByText(/private-data/)).toHaveCount(0);
    expect(
      await page.evaluate(
        () => (window as Window & { configCount?: number }).configCount,
      ),
    ).toBe(1);
    await expect(ui.item("address-name")).toHaveValue("手填草稿");
    await ui.capture(
      path.join(output, Date.now() + "-wechat-address-failure.png"),
    );
    await choose.click();
    await page.waitForFunction(() => "finishPicker" in window);
    await page.keyboard.press("Escape");
    await expect(choose).toBeHidden();
    await ui.item("address-add").click();
    await page.evaluate(() =>
      (window as Window & { finishPicker?: () => void }).finishPicker?.(),
    );
    await expect(ui.item("address-name")).toHaveValue("");
    await choose.click();
    await expect(ui.item("address-name")).toHaveValue("张先生");
    await expect(ui.item("address-district")).toHaveValue("青羊区");
    await expect(ui.item("address-phone")).toHaveValue("13800000001");
    expect(writes).toHaveLength(0);
    expect(signed).toEqual([
      new URL("/x/l3dp/h5?from=wx%2Btest", ui.origin).href,
    ]);
    await ui.capture(
      path.join(output, Date.now() + "-wechat-address-selected.png"),
    );
    await ui.item("address-detail").fill("青羊街1号2栋");
    await ui.saveAddress();
    await expect(ui.item("address-7")).toContainText("青羊街1号2栋");
    expect(writes).toEqual([
      {
        receiverName: "张先生",
        receiverPhone: "13800000001",
        province: "四川省",
        city: "成都市",
        district: "青羊区",
        address: "青羊街1号2栋",
        isDefault: true,
      },
    ]);
    await ui.item("address-edit-7").click();
    await expect(choose).toHaveCount(0);
    await page.goto(new URL("/x/l3dp/h5?mode=plain#/plain", ui.origin).href);
    await page.evaluate(() => {
      location.hash = "/address";
    });
    await ui.item("address-add").click();
    await expect(ui.item("address-name")).toBeVisible();
    await expect(choose).toHaveCount(0);
    expect(signed).toHaveLength(1);
  });

  test("TC-12k: 微信分享使用公开 Logo，只传递商户码，签名失败不阻塞首页", async ({
    page,
  }) => {
    const ui = new L3dpClientPage(page);
    const output = path.resolve(
      process.cwd(),
      "../../temp",
      new Date()
        .toLocaleDateString("sv-SE", { timeZone: "Asia/Shanghai" })
        .replaceAll("-", ""),
    );
    await mkdir(output, { recursive: true });
    await page.setViewportSize({ width: 390, height: 844 });
    const entry = new URL("/x/l3dp/h5", ui.origin);
    const signed: string[] = [];
    const cards: unknown[] = [];
    await page.exposeFunction("captureShareCard", (card: unknown) =>
      cards.push(card),
    );
    await page.addInitScript(() => {
      if (location.search !== "?from=plain")
        Object.defineProperty(navigator, "userAgent", {
          value: "Android MicroMessenger/8.0.49",
        });
    });
    await page.route("https://res.wx.qq.com/open/js/jweixin-1.6.0.js", (r) =>
      r.fulfill({
        contentType: "application/javascript",
        body: `window.wx={
        config(c){if(c.debug||c.jsApiList.includes("openAddress")||c.timestamp!==1234567890||c.jsApiList.length!==2)throw Error("unexpected SDK configuration");},
        ready(cb){cb()},error(){},
        updateAppMessageShareData(card){window.captureShareCard({target:"friend",...card})},
        updateTimelineShareData(card){window.captureShareCard({target:"timeline",...card})}
      }`,
      }),
    );
    await page.route("**/auth/wechat/share-signatures", async (route) => {
      const req = route.request();
      expect(req.method()).toBe("POST");
      expect(req.headers().authorization).toBeUndefined();
      const pageUrl = req.postDataJSON().pageUrl;
      signed.push(pageUrl);
      await route.fulfill({
        json: pageUrl.includes("from=offline")
          ? { code: 51, errorCode: "L3DP_UNAVAILABLE" }
          : {
              code: 0,
              data: {
                appId: "wx-mock",
                signature: "mock",
                nonceStr: "mock",
                timestamp: 1234567890000,
              },
            },
      });
    });
    const guest = entry.href + "?from=wx%2Btest&shopCode=SHOP_1&scene=2";
    await page.goto(guest + "#/orders/42");
    await expect.poll(() => cards.length).toBe(2);
    expect(signed).toEqual([guest]);
    const expected = {
      title: "闪立造 · 在线3D打印",
      link: entry.href + "?shopCode=SHOP_1",
      imgUrl: entry.origin + "/x/l3dp/h5-share.png",
    };
    expect(cards).toEqual([
      {
        target: "friend",
        ...expected,
        desc: "上传模型，在线选材。\n实时报价，顺丰配送。",
      },
      { target: "timeline", ...expected },
    ]);
    for (const selector of [
      'meta[name="description"]',
      'meta[property="og:description"]',
    ]) {
      await expect(page.locator(selector)).toHaveAttribute(
        "content",
        "上传模型，在线选材。实时报价，顺丰配送。",
      );
    }
    await ui.nav("home");
    expect(signed).toHaveLength(1);
    await ui.capture(path.join(output, Date.now() + "-wechat-share-home.png"));
    await page.goto(
      entry.href +
        "?from=singlemessage&isappinstalled=0#/wechat?choice=" +
        "b".repeat(64),
    );
    await expect.poll(() => cards.length).toBe(4);
    expect(cards[2]).toMatchObject({ ...expected, link: entry.href });
    await page.goto(entry.href + "?from=offline");
    await expect.poll(() => signed.length).toBe(3);
    await expect(ui.item("page-home")).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);
    await ui.capture(
      path.join(output, Date.now() + "-wechat-share-fallback.png"),
    );
    await page.goto(entry.href + "?from=plain");
    await expect(ui.item("page-home")).toBeVisible();
    expect(signed).toHaveLength(3);
    expect(cards).toHaveLength(4);
    await ui.bounds();
  });
});
