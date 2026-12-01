import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { waitForDialogReady } from "@host-tests/support/ui";
import { L3dpNavigationPage } from "./L3dpNavigationPage";

export class L3dpPricingPage {
  constructor(readonly page: Page) {}
  get panel() {
    return this.page.getByTestId("l3dp-pricing-panel");
  }
  async goto() {
    const nav = new L3dpNavigationPage(this.page);
    await nav.goto("pricing");
    await nav.concise("pricing");
  }
  async fees(start: string, shipping: string, expedited: string) {
    await this.panel.getByLabel("每件开机费（元）").fill(start);
    await this.panel.getByLabel("每单运费（元）").fill(shipping);
    await this.panel.getByLabel("每单加急费（元）").fill(expedited);
  }
  async save() {
    await this.panel.getByTestId("l3dp-pricing-save").click();
  }
  async addPostProcess(code: string, name: string, price: string) {
    await this.panel.getByTestId("l3dp-pricing-post-add").click();
    const dialog = await waitForDialogReady(
      this.page.getByRole("dialog").last(),
    );
    const label = await dialog.getAttribute("aria-labelledby");
    const stable = this.page.locator(
      `[role="dialog"][aria-labelledby="${label}"]`,
    );
    await stable.getByLabel("服务代码").fill(code);
    await stable.getByLabel("服务名称").fill(name);
    await stable.getByLabel("每件费用（元）").fill(price);
    await stable.getByRole("button", { name: /确\s*认/, exact: true }).click();
    await expect(stable).toBeHidden();
  }
  async factoryDialog(orderId: number) {
    await new L3dpNavigationPage(this.page).goto("orders");
    await this.page
      .getByTestId(`l3dp-order-open-${orderId}`)
      .filter({ visible: true })
      .click();
    const detail = await waitForDialogReady(
      this.page.getByRole("dialog").last(),
    );
    await detail.getByRole("button", { name: "分配工厂", exact: true }).click();
    const dialog = await waitForDialogReady(
      this.page.getByRole("dialog").last(),
    );
    const label = await dialog.getAttribute("aria-labelledby");
    return this.page.locator(`[role="dialog"][aria-labelledby="${label}"]`);
  }
}
