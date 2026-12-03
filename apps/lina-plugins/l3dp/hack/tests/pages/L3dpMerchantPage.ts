import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { workspacePath } from "@host-tests/fixtures/config";
import {
  waitForDialogReady,
  waitForRouteReady,
  waitForTableReady,
} from "@host-tests/support/ui";

import { MainLayout } from "@host-tests/pages/MainLayout";

export const merchantPages = {
  profile: {
    path: "/l3dp/shop",
    title: "门店资料",
    panel: "l3dp-shop-profile",
  },
  orders: {
    path: "/l3dp/shop/orders",
    title: "客户订单",
    panel: "l3dp-order-panel",
  },
  settlements: {
    path: "/l3dp/shop/settlements",
    title: "结算收益",
    panel: "l3dp-settlement-panel",
  },
  notices: {
    path: "/l3dp/shop/notices",
    title: "平台公告",
    panel: "l3dp-shop-notices",
  },
} as const;
export type MerchantSection = keyof typeof merchantPages;

export class L3dpMerchantPage {
  constructor(readonly page: Page) {}
  get shop() {
    return this.page.locator(".l3dp-my-shop");
  }
  get dialog() {
    return this.page.getByRole("dialog").first();
  }
  async login(username: string, password: string) {
    const login = new LoginPage(this.page);
    await login.goto();
    await login.loginAndWaitForRedirect(username, password);
    await this.ready("profile");
  }
  path(section: MerchantSection) {
    return workspacePath(merchantPages[section].path);
  }
  async goto(section: MerchantSection = "profile") {
    await this.page.goto(this.path(section));
    await this.ready(section);
  }
  async ready(section: MerchantSection) {
    await waitForRouteReady(this.page);
    await expect(this.page).toHaveURL(
      new RegExp(`${this.path(section)}(?:[?#].*)?$`),
    );
    await expect(this.shop).toBeVisible();
    await expect(
      this.shop.getByTestId(merchantPages[section].panel),
    ).toBeVisible();
    if (
      section === "orders" ||
      section === "settlements" ||
      section === "notices"
    )
      await waitForTableReady(this.page);
    await expect(
      this.page
        .locator(".ant-message-notice")
        .filter({ hasText: "加载菜单中" }),
    ).toHaveCount(0);
  }
  async clickSidebar(section: MerchantSection) {
    const layout = new MainLayout(this.page),
      item = layout.sidebar.getByRole("menuitem").filter({
        hasText: new RegExp(`^${merchantPages[section].title}$`),
      });
    await expect(item).toHaveCount(1);
    await expect(item).toBeVisible();
    await item.click();
    await this.ready(section);
  }
  async refresh(section: MerchantSection) {
    await this.page.reload({ waitUntil: "domcontentloaded" });
    await this.ready(section);
  }
  async qrcode() {
    await this.goto("profile");
    const code = this.shop.getByTestId("l3dp-shop-qrcode");
    await expect(code).toBeVisible();
    await code.scrollIntoViewIfNeeded();
  }
  async previewQRCode() {
    await this.shop
      .getByTestId("l3dp-shop-qrcode")
      .locator(".ant-image-mask")
      .click();
    const preview = this.page.locator(".ant-image-preview-wrap:visible");
    await expect(preview).toBeVisible();
    return preview;
  }
  async closeQRCodePreview() {
    await this.page.keyboard.press("Escape");
    await expect(
      this.page.locator(".ant-image-preview-wrap:visible"),
    ).toHaveCount(0);
  }
  async downloadQRCode() {
    const pending = this.page.waitForEvent("download");
    await this.shop
      .getByRole("button", { name: "下载接单码", exact: true })
      .click();
    return pending;
  }
  async logoutFromHeader() {
    const layout = new MainLayout(this.page);
    await layout.openUserDropdown();
    await layout.userDropdownMenu
      .getByRole("menuitem", { name: /退出登录/ })
      .click();
    const confirm = this.page.getByRole("button", { name: /确\s*认/ });
    await expect(confirm).toBeVisible();
    await confirm.click();
    await this.page.waitForURL(/auth\/login/);
  }
  async order(id: number) {
    await this.shop
      .getByTestId(`l3dp-order-open-${id}`)
      .filter({ visible: true })
      .click();
    return waitForDialogReady(this.dialog);
  }
  async close() {
    await this.dialog.getByRole("button", { name: /取\s*消/ }).click();
    await expect(this.dialog).toBeHidden();
  }
  async statement(id: number) {
    await this.shop
      .getByTestId(`l3dp-settlement-detail-${id}`)
      .filter({ visible: true })
      .click();
    return waitForDialogReady(this.dialog);
  }
  async notice(id: number) {
    await this.shop
      .getByTestId(`l3dp-notice-read-${id}`)
      .filter({ visible: true })
      .click();
    return waitForDialogReady(this.dialog);
  }
  async confirmStatement(id: number) {
    await this.shop
      .getByTestId(`l3dp-settlement-confirm-${id}`)
      .filter({ visible: true })
      .click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
}
