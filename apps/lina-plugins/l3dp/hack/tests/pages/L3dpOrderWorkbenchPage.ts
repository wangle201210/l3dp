import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { waitForTableReady } from "@host-tests/support/ui";
import { workspacePath } from "@host-tests/fixtures/config";
import { L3dpNavigationPage } from "./L3dpNavigationPage";

export class L3dpOrderWorkbenchPage {
  constructor(readonly page: Page) {}
  get panel() {
    return this.page.getByTestId("l3dp-order-panel");
  }
  async goto(query?: { status: string; keyword: string }) {
    if (!query) {
      await new L3dpNavigationPage(this.page).goto("orders");
      return;
    }
    await this.page.goto(
      `${workspacePath("/l3dp/orders")}?${new URLSearchParams(query)}`,
    );
    await expect(this.panel).toBeVisible();
    await waitForTableReady(this.page);
  }
  async filters(input: {
    keyword: string;
    customerId: number;
    factory: string;
    process: string;
  }) {
    const customer = this.panel.getByLabel("客户ID", { exact: true });
    if (!(await customer.isVisible()))
      await this.panel.getByText("展开", { exact: true }).click();
    await expect(customer).toBeVisible();
    await this.panel.getByLabel("订单号", { exact: true }).fill(input.keyword);
    await customer.fill(String(input.customerId));
    await this.panel.getByLabel("承接工厂", { exact: true }).click();
    await this.page
      .locator(".ant-select-dropdown:visible")
      .locator(".ant-select-item-option")
      .filter({ hasText: input.factory })
      .click();
    await this.panel.getByLabel("成交工艺", { exact: true }).click();
    await this.page
      .locator(".ant-select-dropdown:visible")
      .locator(".ant-select-item-option")
      .filter({ hasText: input.process })
      .click();
    await this.panel.getByLabel("成交工艺", { exact: true }).press("Escape");
    await expect(this.page.locator(".ant-select-dropdown:visible")).toHaveCount(
      0,
    );
    await this.panel
      .getByRole("button", { name: /搜\s*索/, exact: true })
      .click();
    await waitForTableReady(this.page);
  }
  async state(status: string) {
    const action = status
      ? this.panel.getByTestId(`l3dp-order-state-${status}`)
      : this.panel.getByRole("button", { name: /^全部 \d+$/ });
    await action.click();
    await waitForTableReady(this.page);
  }
  async searchKeyword(keyword: string) {
    await this.panel.getByLabel("订单号", { exact: true }).fill(keyword);
    await this.panel
      .getByRole("button", { name: /搜\s*索/, exact: true })
      .click();
    await waitForTableReady(this.page);
  }
  async export() {
    const pending = this.page.waitForEvent("download");
    await this.page.getByTestId("l3dp-order-export").click();
    return pending;
  }
  async capture(path: string) {
    await this.page.screenshot({ path, fullPage: false });
  }
}
