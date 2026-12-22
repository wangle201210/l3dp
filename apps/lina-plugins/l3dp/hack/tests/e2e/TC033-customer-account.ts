import type { APIResponse } from "@playwright/test";
import { test, expect } from "@host-tests/fixtures/auth";
import { queryPgScalar } from "@host-tests/support/postgres";
import { CustomerAccountPage } from "../pages/CustomerAccountPage";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
} from "../support/l3dp-client-fixture";

const account = (id: number) => clientPath(`platform/customers/${id}/account`);

async function denied(response: APIResponse) {
  if (response.status() === 403) return;
  expect(response.ok()).toBe(true);
  const body = await response.json();
  expect(body.code).not.toBe(0);
  expect(body.data?.version).toBeUndefined();
  expect(body.data?.openId).toBeUndefined();
}

test.describe("TC-33 客户账号绑定管理", () => {
  test("TC-33a: 普通客户无权操作，超级管理员取消后确认释放手机号和邮箱，停用原账号并保留客户", async ({
    adminPage,
  }) => {
    const fixture = await ClientFixture.create();
    const ui = new CustomerAccountPage(adminPage);
    try {
      const email = `tc33-${fixture.stamp}@example.com`;
      const actor = await fixture.actor("释放", email);
      const id = (await fixture.register(actor)).customerId;
      const url = account(id);
      const read = () =>
        clientSuccess<{
          mobile: string;
          version: string;
          wechatBound: boolean;
          released: boolean;
        }>(fixture.admin.get(url));
      const initial = await read();
      expect(initial).toMatchObject({ wechatBound: false, released: false });
      expect(initial.mobile).toContain("*");
      expect(initial.mobile).toContain(actor.username.slice(-4));
      expect(initial.version).toBeTruthy();
      const data = { version: initial.version, releaseMobile: true };
      await denied(await actor.api.get(url));
      await denied(
        await actor.api.get(url + "/openid", {
          params: { version: initial.version },
        }),
      );
      await denied(await actor.api.post(url + "/release", { data }));

      await ui.goto("customers");
      await expect(ui.entry(id)).toHaveText("账号绑定");
      await ui.capture("customers");
      await ui.entry(id).click();
      await expect(ui.modal).toContainText(initial.mobile);
      await expect(ui.modal).not.toContainText(actor.username);
      await expect(ui.action("unbind")).toBeHidden();
      await expect(ui.action("copy")).toBeHidden();
      await ui.capture("unbound");
      await ui.action("release").click();
      await expect(ui.confirmation).toContainText("停用");
      await expect(ui.confirmation).toContainText("邮箱");
      await ui.capture("release-confirm");
      await ui.respond("取消");
      await expect(ui.confirmation).toBeHidden();
      expect(await read()).toEqual(initial);
      expect(
        queryPgScalar(
          `SELECT count(*) FROM sys_user WHERE id=${actor.id} AND email='${email}'`,
        ),
      ).toBe("1");

      await ui.action("release").click();
      const [response] = await Promise.all([
        adminPage.waitForResponse(
          (r) =>
            new URL(r.url()).pathname === url + "/release" &&
            r.request().method() === "POST",
        ),
        ui.respond("确认释放"),
      ]);
      expect(response.request().postDataJSON()).toEqual(data);
      expect((await response.json()).code).toBe(0);
      await expect(ui.modal).toContainText("手机号和邮箱已释放，原账号已停用");
      await expect(ui.action("release")).toBeHidden();
      await ui.capture("released");
      expect(
        (await actor.api.get(clientPath("customer/registration"))).status(),
      ).toBe(401);
      expect(
        queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_account_event WHERE customer_id=${id} AND action='release'`,
        ),
      ).toBe("1");
      await denied(await fixture.admin.post(url + "/release", { data }));
      // Use the H5 registration endpoint, which checks email availability even for disabled users.
      const fresh = await clientSuccess<{ userId: number }>(
        fixture.admin.post("auth/register", {
          data: {
            username: actor.username,
            password: actor.password,
            nickname: "H5重新注册",
            email,
          },
        }),
      );
      fixture.userIds.push(fresh.userId);
      expect(fresh.userId).not.toBe(actor.id);
      expect(
        queryPgScalar(
          `SELECT count(*) FROM sys_user WHERE id=${fresh.userId} AND username='${actor.username}' AND email='${email}' AND status=1`,
        ),
      ).toBe("1");
      expect(
        queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_customer WHERE host_user_id='${fresh.userId}'`,
        ),
      ).toBe("0");
      expect(await read()).toMatchObject({
        released: true,
        wechatBound: false,
      });
      expect(
        queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_customer c JOIN sys_user u ON c.host_user_id=u.id::text WHERE c.id=${id} AND u.id=${actor.id} AND u.status=0 AND u.email='' AND u.username<>'${actor.username}' AND u.deleted_at IS NULL`,
        ),
      ).toBe("1");
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-33b: 微信已绑定时默认脱敏，按需复制，版本冲突后重新核对并只解绑微信", async ({
    adminPage,
  }) => {
    const fixture = await ClientFixture.create();
    const ui = new CustomerAccountPage(adminPage);
    try {
      const actor = await fixture.actor("绑定");
      const { customerId } = await fixture.register(actor);
      const base = "**" + account(customerId);
      const openId = "oTestFixtureOnlyOpenID000001";
      const state = {
        mobile: "139****1000",
        wechatBound: true,
        maskedOpenId: "oTes****0001",
        wechatBoundAt: Date.now(),
        released: false,
        version: "initial",
      };
      const copies: unknown[] = [];
      const releases: unknown[] = [];
      // No real WeChat identity or external service is needed.
      await adminPage.route(base, (r) =>
        r.fulfill({ json: { code: 0, data: state } }),
      );
      await adminPage.route(base + "/openid?*", (r) => {
        expect(r.request().method()).toBe("GET");
        copies.push(
          Object.fromEntries(new URL(r.request().url()).searchParams),
        );
        return r.fulfill({ json: { code: 0, data: { openId } } });
      });
      await adminPage.route(base + "/release", (r) => {
        releases.push(r.request().postDataJSON());
        if (releases.length === 1) {
          Object.assign(state, {
            version: "updated",
            maskedOpenId: "oUpd****0002",
          });
          return r.fulfill({
            json: { code: 1, message: "冲突", errorCode: "L3DP_CONFLICT" },
          });
        }
        Object.assign(state, {
          version: "unbound",
          wechatBound: false,
          maskedOpenId: "",
          wechatBoundAt: 0,
        });
        return r.fulfill({ json: { code: 0, data: {} } });
      });
      await ui.goto("customers");
      await ui.mockClipboard();
      await ui.entry(customerId).click();
      await expect(ui.modal).toContainText(state.maskedOpenId);
      expect(copies).toEqual([]);
      await ui.action("copy").click();
      await expect.poll(() => ui.clipboardText()).toBe(openId);
      expect(copies).toEqual([{ version: "initial" }]);
      await expect(ui.modal).not.toContainText(openId);
      await ui.capture("copied");

      await ui.action("unbind").click();
      await ui.respond("确认解绑");
      await expect(ui.modal).toContainText("oUpd****0002");
      expect(releases).toEqual([{ version: "initial", releaseMobile: false }]);
      await ui.capture("conflict");
      await ui.action("unbind").click();
      await ui.respond("确认解绑");
      await expect(ui.action("unbind")).toBeHidden();
      await expect(ui.action("copy")).toBeHidden();
      await expect(ui.action("release")).toBeEnabled();
      await expect(ui.modal).toContainText(state.mobile);
      expect(releases).toEqual([
        { version: "initial", releaseMobile: false },
        { version: "updated", releaseMobile: false },
      ]);
      await ui.capture("unbind-success");
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-33c: 切换客户后迟到的旧响应不覆盖当前账号", async ({
    adminPage,
  }) => {
    const fixture = await ClientFixture.create();
    const ui = new CustomerAccountPage(adminPage);
    let resume!: () => void;
    const waiting = new Promise<void>((resolve) => {
      resume = resolve;
    });
    try {
      const first = await fixture.register(await fixture.actor("前一位"));
      const second = await fixture.register(await fixture.actor("后一位"));
      const previous = account(first.customerId);
      const current = account(second.customerId);
      const data = {
        mobile: "139****1234",
        wechatBound: true,
        maskedOpenId: "oOld****0012",
        wechatBoundAt: 0,
        released: false,
        version: "previous",
      };
      await adminPage.route("**" + previous, async (route) => {
        await waiting;
        await route.fulfill({ json: { code: 0, data } });
      });
      await adminPage.route("**" + current, (route) =>
        route.fulfill({
          json: {
            code: 0,
            data: {
              ...data,
              mobile: "139****5678",
              maskedOpenId: "oNew****0034",
              version: "current",
            },
          },
        }),
      );
      await ui.goto("customers");
      const [pending] = await Promise.all([
        adminPage.waitForRequest("**" + previous),
        ui.entry(first.customerId).click(),
      ]);
      await expect(ui.modal).toBeVisible();
      await ui.dismiss();
      await ui.entry(second.customerId).click();
      await expect(ui.modal).toContainText("oNew****0034");
      resume();
      const response = await pending.response();
      if (response) await response.finished();
      await ui.capture("switch");
      await expect(ui.modal).toContainText("139****5678");
      await expect(ui.modal).toContainText("oNew****0034");
      await expect(ui.modal).not.toContainText(data.maskedOpenId);
    } finally {
      resume();
      await fixture.dispose();
    }
  });
});
