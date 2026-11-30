import type { Page } from "@playwright/test";
import { workspacePath } from "@host-tests/fixtures/config";
import { waitForDialogReady, waitForTableReady } from "@host-tests/support/ui";

export class L3dpOrderPage {
  constructor(readonly page: Page) {}
  get detail() {
    return this.page.getByRole("dialog").first();
  }
  get dialog() {
    return this.page.getByRole("dialog").last();
  }
  async goto(id: number) {
    await this.page.goto(workspacePath("/l3dp/platform"));
    await this.page.getByRole("tab", { name: "打印订单", exact: true }).click();
    await waitForTableReady(this.page);
    await this.page
      .getByTestId(`l3dp-order-open-${id}`)
      .filter({ visible: true })
      .click();
    return waitForDialogReady(this.detail);
  }
  async approve() {
    await this.detail.getByRole("button", { name: "人工审图" }).click();
    await waitForDialogReady(this.dialog);
    await this.dialog
      .locator(".ant-radio-button-wrapper")
      .filter({ hasText: /^通过$/ })
      .click();
    await this.dialog.getByLabel("审图说明").fill("模型及材料可制作，测试验证");
    await this.dialog
      .getByRole("button", { name: /确\s*认/, exact: true })
      .click();
  }
  async factory(name: string) {
    await this.detail
      .getByRole("button", { name: "分配工厂", exact: true })
      .click();
    await waitForDialogReady(this.dialog);
    await this.dialog.getByLabel("承接工厂").fill(name);
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .filter({ hasText: name })
      .click();
    await this.dialog
      .getByRole("button", { name: /确\s*认/, exact: true })
      .click();
  }
  async confirmAction(name: string) {
    await this.detail.getByRole("button", { name, exact: true }).click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
  async refresh() {
    await this.detail
      .getByRole("button", { name: "刷新详情", exact: true })
      .click();
  }
  async moderateReview(id: number, reply: string) {
    await this.detail.getByRole("button", { name: /取\s*消/ }).click();
    await this.page
      .getByRole("tab", { name: "客服与评价", exact: true })
      .click();
    await this.page.getByRole("tab", { name: "订单评价", exact: true }).click();
    await this.page
      .getByTestId(`l3dp-review-edit-${id}`)
      .filter({ visible: true })
      .click();
    const dialog = await waitForDialogReady(this.dialog);
    await dialog.getByLabel("平台回复").fill(reply);
    await dialog.getByLabel("展示状态").press("ArrowDown");
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .filter({ hasText: "隐藏" })
      .click();
    await dialog.getByRole("button", { name: /确\s*认/, exact: true }).click();
  }
}
