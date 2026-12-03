import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { waitForDialogReady, waitForTableReady } from "@host-tests/support/ui";
import { L3dpNavigationPage } from "./L3dpNavigationPage";

export class L3dpReviewsPage {
  constructor(readonly page: Page) {}
  get panel() {
    return this.page.getByTestId("l3dp-review-panel");
  }
  async goto() {
    await new L3dpNavigationPage(this.page).goto("reviews");
  }
  async filterOrder(orderId: number) {
    await this.panel
      .getByLabel("订单编号", { exact: true })
      .fill(String(orderId));
    await this.panel
      .getByRole("button", { name: /搜\s*索/, exact: true })
      .click();
    await waitForTableReady(this.page);
  }
  async moderate(id: number, reply: string) {
    await this.panel.getByTestId(`l3dp-review-edit-${id}`).click();
    const dialog = this.page.getByRole("dialog", {
      name: "处理订单评价",
      exact: true,
    });
    await waitForDialogReady(dialog);
    await dialog.getByLabel("平台回复").fill(reply);
    await dialog.getByLabel("展示状态").press("ArrowDown");
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .filter({ hasText: "隐藏" })
      .click();
    await dialog.getByRole("button", { name: /确\s*认/, exact: true }).click();
    await expect(dialog).toBeHidden();
  }
}
