import type { Page } from "@playwright/test";
import { workspacePath } from "@host-tests/fixtures/config";
import { waitForDialogReady, waitForTableReady } from "@host-tests/support/ui";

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

  async goto(tab: "商户" | "材料与价格") {
    await this.page.goto(workspacePath("/l3dp/platform"));
    await this.page.getByRole("tab", { name: tab, exact: true }).click();
    await waitForTableReady(this.page);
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
