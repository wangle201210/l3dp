import type { Page } from "@playwright/test";
import { workspacePath } from "@host-tests/fixtures/config";
import { waitForDialogReady, waitForTableReady } from "@host-tests/support/ui";

export class L3dpOperationsPage {
  constructor(readonly page: Page) {}
  get dialog() {
    return this.page.getByRole("dialog");
  }
  async goto(tab: "商户周结" | "客服与评价") {
    await this.page.goto(workspacePath("/l3dp/platform"));
    await this.page.getByRole("tab", { name: tab, exact: true }).click();
    await waitForTableReady(this.page);
  }
  async generate(shopName: string) {
    await this.page.getByTestId("l3dp-generate-settlement").click();
    const dialog = await waitForDialogReady(this.dialog);
    await dialog.getByLabel("结算商户").fill(shopName);
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .filter({ hasText: shopName })
      .click();
    return dialog;
  }
  async confirm() {
    await this.dialog
      .getByRole("button", { name: /确\s*认/, exact: true })
      .click();
  }
  async statement(id: number, mode: "detail" | "pay") {
    await this.page
      .getByTestId(`l3dp-settlement-${mode}-${id}`)
      .filter({ visible: true })
      .click();
    return waitForDialogReady(this.dialog);
  }
  async dismiss() {
    await this.dialog.getByRole("button", { name: /取\s*消/ }).click();
  }
  async payment(reference: string) {
    await this.dialog.getByLabel("打款流水 / 凭证").fill(reference);
  }
  async confirmPayment() {
    await this.dialog.getByRole("button", { name: "确认已打款" }).click();
  }
  async ticket(id: number) {
    await this.page
      .getByTestId(`l3dp-ticket-open-${id}`)
      .filter({ visible: true })
      .click();
    return waitForDialogReady(this.dialog);
  }
  async reply(content: string) {
    await this.dialog.getByLabel("回复客户").fill(content);
    await this.dialog.getByRole("button", { name: "发送回复" }).click();
  }
  async state(label: string) {
    await this.dialog.getByLabel("处理状态").press("ArrowDown");
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .filter({ hasText: label })
      .click();
  }
  async resolution(content: string) {
    await this.dialog.getByLabel("处理结果").fill(content);
  }
  async saveState() {
    await this.dialog.getByRole("button", { name: "保存处理结果" }).click();
  }
}
