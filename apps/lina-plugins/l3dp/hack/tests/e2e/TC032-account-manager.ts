import { readFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { AccountManagerPage } from "../pages/AccountManagerPage";
import { L3dpClientPage } from "../pages/l3dp-client";
import { ClientFixture, clientPath } from "../support/l3dp-client-fixture";

test("TC-32a: 头像与二维码独立，手机和邮箱按后台开关展示", async ({
  authenticatedPage: admin,
  browser,
}) => {
  const fixture = await ClientFixture.create();
  const ui = new AccountManagerPage(admin);
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
  });
  const page = await context.newPage(),
    client = new L3dpClientPage(page);
  const png = await readFile(
    path.resolve(
      process.cwd(),
      "../../apps/lina-plugins/l3dp/frontend/client/images/logo.png",
    ),
  );
  const platform = "**" + clientPath("platform/account-manager");
  const customer = "**" + clientPath("customer/account-manager");
  const image = { contentType: "image/png", body: png };
  let failNextRead = false;
  let manager = {
    version: 3,
    name: "小闪",
    position: "客服",
    phone: "13800000001",
    email: "hello@example.test",
    hidePhone: false,
    hideEmail: true,
    avatarFileId: "",
    qrcodeFileId: "42",
  };
  try {
    // Isolate publication from the shared contact card and file center.
    await admin.route(platform, async (route) => {
      if (route.request().method() === "PUT") {
        const next = route.request().postDataJSON();
        expect(next.version).toBe(manager.version);
        manager = { ...next, version: manager.version + 1 };
      } else if (failNextRead) {
        failNextRead = false;
        return route.fulfill({ json: { code: 1, message: "读取失败" } });
      }
      return route.fulfill({ json: { code: 0, data: manager } });
    });
    await admin.route(platform + "/qrcode", (r) => r.fulfill(image));
    await admin.route(platform + "/avatar", (r) =>
      r.request().method() === "POST"
        ? r.fulfill({ json: { code: 0, data: { fileId: "43" } } })
        : r.fulfill(image),
    );
    await ui.open();
    await expect(ui.visibility("Phone")).toHaveAttribute(
      "aria-checked",
      "true",
      { timeout: 20000 },
    );
    await expect(ui.visibility("Email")).toHaveAttribute(
      "aria-checked",
      "false",
    );
    await ui.visibility("Phone").click();
    await ui.visibility("Email").click();
    await ui.uploadAvatar(png);
    const avatar = admin.getByAltText("客户经理头像");
    const qr = admin.getByAltText("客户经理微信二维码");
    await expect(avatar).toBeVisible();
    await expect(qr).toBeVisible();
    const avatarUrl = await avatar.getAttribute("src");
    const qrUrl = await qr.getAttribute("src");
    failNextRead = true;
    await ui.reload();
    await expect(admin.getByText("客户经理资料读取失败，请重试")).toBeVisible();
    await expect(avatar).toHaveAttribute("src", avatarUrl!);
    await expect(qr).toHaveAttribute("src", qrUrl!);
    await admin.screenshot({
      path: fixture.image("manager-reload-failed"),
      animations: "disabled",
      fullPage: true,
    });
    expect(manager.avatarFileId).toBe("");
    await ui.save();
    await expect.poll(() => manager.version).toBe(4);
    expect(manager).toMatchObject({
      hidePhone: true,
      hideEmail: false,
      avatarFileId: "43",
      qrcodeFileId: "42",
      phone: "13800000001",
    });
    await admin.screenshot({
      path: fixture.image("manager-form"),
      animations: "disabled",
      fullPage: true,
    });
    const actor = await fixture.actor("manager");
    await page.route(customer, (r) =>
      r.fulfill({
        json: {
          code: 0,
          data: {
            configured: true,
            name: manager.name,
            position: manager.position,
            hasAvatar: !!manager.avatarFileId,
            hasQrcode: !!manager.qrcodeFileId,
            phone: manager.hidePhone ? undefined : manager.phone,
            email: manager.hideEmail ? undefined : manager.email,
          },
        },
      }),
    );
    await page.route(customer + "/avatar", (r) => r.fulfill(image));
    await page.route(customer + "/qrcode", (r) => r.fulfill(image));
    await client.goto();
    await client.login(actor.username, actor.password);
    await client.nav("mine");
    const card = page.getByRole("dialog");
    await client.item("account-manager-open").click();
    await expect(card.getByAltText("客户经理头像")).toBeVisible();
    await expect(card.getByAltText("客户经理微信二维码")).toBeVisible();
    await expect(card).toContainText(manager.email);
    await expect(card).not.toContainText("手机");
    await expect(card.locator('a[href^="tel:"]')).toHaveCount(0);
    await client.capture(fixture.image("manager-contact"));
    await ui.visibility("Email").click();
    await ui.removeAvatar();
    await ui.save();
    await expect.poll(() => manager.version).toBe(5);
    expect(manager).toMatchObject({
      hidePhone: true,
      hideEmail: true,
      email: "hello@example.test",
      avatarFileId: "",
      qrcodeFileId: "42",
    });
    await client.reloadPage("mine");
    await client.item("account-manager-open").click();
    await expect(card.getByAltText("客户经理微信二维码")).toBeVisible();
    await expect(card.getByAltText("客户经理头像")).toHaveCount(0);
    await expect(card).not.toContainText("邮箱");
    await expect(card.locator('a[href^="mailto:"]')).toHaveCount(0);
    await client.capture(fixture.image("manager-qr-only"));
    expect(client.browserErrors).toEqual([]);
  } finally {
    await context.close();
    await fixture.dispose();
  }
});
