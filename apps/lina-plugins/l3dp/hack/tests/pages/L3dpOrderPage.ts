import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { waitForDialogReady } from "@host-tests/support/ui";

import { L3dpNavigationPage } from "./L3dpNavigationPage";
import { L3dpOrderWorkbenchPage } from "./L3dpOrderWorkbenchPage";
import { L3dpReviewsPage } from "./L3dpReviewsPage";

export class L3dpOrderPage {
  constructor(readonly page: Page) {}
  get detail() {
    return this.page.getByRole("dialog").first();
  }
  get dialog() {
    return this.page.getByRole("dialog").last();
  }
  async goto(id: number, orderNo?: string) {
    await new L3dpNavigationPage(this.page).goto("orders");
    if (orderNo)
      await new L3dpOrderWorkbenchPage(this.page).searchKeyword(orderNo);
    await this.page
      .getByTestId(`l3dp-order-open-${id}`)
      .filter({ visible: true })
      .click();
    return waitForDialogReady(this.detail);
  }
  get estimateEditor() {
    return this.page.getByRole("dialog", { name: "预计发货时间", exact: true });
  }
  async openEstimate(previous: string) {
    await this.detail.getByTestId("l3dp-expected-ship-edit").click();
    await waitForDialogReady(this.estimateEditor);
    await expect(
      this.estimateEditor.getByPlaceholder("请选择预计发货时间"),
    ).toHaveValue(previous);
  }
  async saveEstimate(id: number, value: string) {
    const editor = this.estimateEditor;
    if (value) {
      const input = editor.getByPlaceholder("请选择预计发货时间");
      await input.click();
      await input.fill(value);
      await input.press("Enter");
      await expect(
        this.page.locator(".ant-picker-dropdown:visible"),
      ).toHaveCount(0);
      await expect(input).toHaveValue(value);
    } else {
      await editor.getByTestId("l3dp-expected-ship-clear").click();
    }
    const saved = this.page.waitForResponse(
      (r) =>
        r.url().includes(`/orders/${id}/expected-shipment`) &&
        r.request().method() === "PUT",
    );
    if (value) await editor.getByRole("button", { name: "保存时间" }).click();
    else
      await this.page
        .locator(".ant-popconfirm:visible")
        .getByRole("button", { name: /确\s*定/ })
        .click();
    const response = await saved;
    expect((await response.json()).code).toBe(0);
    await expect(editor).toHaveCount(0);
    return response.request().postDataJSON();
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
    const reviews = new L3dpReviewsPage(this.page);
    await reviews.goto();
    await reviews.moderate(id, reply);
  }
}
