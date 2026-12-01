import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { workspacePath } from "@host-tests/fixtures/config";
import { waitForDialogReady, waitForTableReady } from "@host-tests/support/ui";

export class L3dpMerchantPage {
  constructor(readonly page: Page) {}
  get shop() {
    return this.page.getByTestId("l3dp-my-shop");
  }
  get dialog() {
    return this.page.getByRole("dialog").first();
  }
  get informationToggle() {
    return this.shop
      .locator(".ant-collapse-header")
      .filter({ hasText: "门店资料与接单码" });
  }
  async information(expanded: boolean) {
    if (
      (await this.informationToggle.getAttribute("aria-expanded")) !==
      String(expanded)
    )
      await this.informationToggle.click();
    await expect(this.informationToggle).toHaveAttribute(
      "aria-expanded",
      String(expanded),
    );
  }
  async login(username: string, password: string) {
    const login = new LoginPage(this.page);
    await login.goto();
    await login.loginAndWaitForRedirect(username, password);
    await this.goto();
  }
  async goto() {
    await this.page.goto(workspacePath("/l3dp/shop"));
    await this.shop.waitFor({ state: "visible" });
    await waitForTableReady(this.page);
  }
  async tab(name: string) {
    await this.shop.getByRole("tab", { name, exact: true }).click();
    await waitForTableReady(this.page);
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
