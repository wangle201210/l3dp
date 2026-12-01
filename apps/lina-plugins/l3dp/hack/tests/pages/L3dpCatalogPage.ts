import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { waitForDialogReady } from "@host-tests/support/ui";

import { L3dpNavigationPage } from "./L3dpNavigationPage";

/** Plugin-owned locators keep fixed Vxe columns out of row-text matching. */
export class L3dpCatalogPage {
  constructor(readonly page: Page) {}

  get shopPanel() {
    return this.page.getByTestId("l3dp-shop-panel");
  }
  get materialPanel() {
    return this.page.getByTestId("l3dp-material-panel");
  }
  get dialog() {
    return this.page.getByRole("dialog");
  }

  async goto(section: "shops" | "materials") {
    await new L3dpNavigationPage(this.page).goto(section);
  }
  async addShop() {
    await this.shopPanel.getByTestId("l3dp-shop-add").click();
    const dialog = await waitForDialogReady(this.dialog);
    await dialog.getByLabel("商户编码").waitFor({ state: "visible" });
    return dialog;
  }
  async addMaterial() {
    await this.materialPanel.getByTestId("l3dp-material-add").click();
    const dialog = await waitForDialogReady(this.dialog);
    await dialog.getByLabel("材料编码").waitFor({ state: "visible" });
    return dialog;
  }
  async confirm() {
    await this.dialog.getByRole("button", { name: /确\s*认/ }).click();
  }
  async fill(values: Record<string, string>) {
    for (const [label, value] of Object.entries(values))
      await this.dialog.getByLabel(label).fill(value);
  }
  async editShop(id: number) {
    await this.shopPanel
      .getByTestId(`l3dp-shop-edit-${id}`)
      .filter({ visible: true })
      .click();
    return waitForDialogReady(this.dialog);
  }
  async shopMenu(id: number) {
    await this.shopPanel
      .getByTestId(`l3dp-shop-more-${id}`)
      .filter({ visible: true })
      .click();
    await expect(this.page.locator(".ant-dropdown:visible")).toBeVisible();
  }
  async members(id: number) {
    await this.shopMenu(id);
    await this.page.getByTestId(`l3dp-shop-members-${id}`).click();
    return waitForDialogReady(this.dialog);
  }
  async close() {
    await this.dialog.getByRole("button", { name: /取\s*消/ }).click();
    await expect(this.dialog).toBeHidden();
  }
  async qrConfirmation(id: number) {
    await this.shopMenu(id);
    await this.page
      .getByRole("menuitem", { name: "生成接单码", exact: true })
      .click();
    const prompt = this.page.locator(".ant-modal-confirm:visible");
    await expect(prompt).toBeVisible();
    return prompt;
  }
  async cancelQRConfirmation() {
    const prompt = this.page.locator(".ant-modal-confirm:visible");
    await prompt.getByRole("button", { name: /取\s*消/ }).click();
    await expect(prompt).toBeHidden();
  }
  async searchShop(name: string) {
    await this.shopPanel.getByLabel("商户名称").fill(name);
    await this.shopPanel
      .getByRole("button", { name: /搜\s*索|查\s*询/ })
      .first()
      .click();
  }
  async deleteShop(id: number) {
    await this.shopPanel
      .getByTestId(`l3dp-shop-delete-${id}`)
      .filter({ visible: true })
      .click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
  async capture(path: string) {
    await this.page.screenshot({ path, fullPage: true });
  }
}
