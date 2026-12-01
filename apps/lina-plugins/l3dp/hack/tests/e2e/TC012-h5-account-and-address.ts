import { test, expect } from "@host-tests/fixtures/auth";
import { config } from "@host-tests/fixtures/config";
import { L3dpClientPage } from "../pages/l3dp-client";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
  closedCubeOBJ,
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
            name: "before.obj",
            mimeType: "application/octet-stream",
            buffer: closedCubeOBJ,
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
      await expect(ui.item("bound-shop")).toContainText("H5归属门店A");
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
      await ui.nav("address");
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
      await ui.item("logout").click();
      await expect(
        page.getByRole("button", { name: "登录 / 注册", exact: true }),
      ).toBeVisible();
      const username = `h5_signup_${fixture.stamp}`;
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
});
