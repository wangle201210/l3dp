import type { Page } from "@playwright/test";
import { waitForDialogReady } from "@host-tests/support/ui";

import { L3dpNavigationPage } from "./L3dpNavigationPage";

export class L3dpOperationsPage {
  constructor(readonly page: Page) {}
  get dialog() {
    return this.page.getByRole("dialog");
  }
  get supportShortcut() {
    return this.page.getByTestId("l3dp-support-shortcut");
  }
  ticketDot(id: number) {
    return this.page.getByTestId(`l3dp-ticket-unread-${id}`);
  }
  ticketEntry(id: number) {
    return this.page
      .getByTestId(`l3dp-ticket-open-${id}`)
      .filter({ visible: true });
  }
  async ticketPage(index: number) {
    await this.page
      .getByTestId("l3dp-support-panel")
      .locator(".vxe-pager--num-btn:visible")
      .filter({ hasText: new RegExp(`^${index}$`) })
      .click();
  }
  async openSupportFromOverview() {
    await this.supportShortcut.click();
    await new L3dpNavigationPage(this.page).ready("support");
  }
  async goto(section: "settlements" | "support" | "overview") {
    await new L3dpNavigationPage(this.page).goto(section);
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
  async draftReply(content: string) {
    await this.dialog.getByLabel("回复客户").fill(content);
  }
  async loadEarlierMessages() {
    await this.dialog.getByRole("button", { name: "加载更早消息" }).click();
  }
  async readConversation() {
    const messages = this.dialog.locator("[data-message-id]");
    const count = await messages.count();
    for (let i = 0; i < count; i++) {
      await messages.nth(i).scrollIntoViewIfNeeded();
      await messages
        .nth(i)
        .evaluate(
          () =>
            new Promise<void>((resolve) =>
              requestAnimationFrame(() =>
                requestAnimationFrame(() => resolve()),
              ),
            ),
        );
    }
  }
  async revealMessage(content: string) {
    await this.dialog
      .getByText(content, { exact: true })
      .scrollIntoViewIfNeeded();
  }
  async prepareConversationBacktrack() {
    const nav = new L3dpNavigationPage(this.page);
    await nav.clickSidebar("settlements");
    await nav.clickSidebar("support");
  }
  async leaveConversationViaBack() {
    await this.page.goBack();
    await new L3dpNavigationPage(this.page).ready("settlements");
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
  async claimAction(action: "approve" | "reject" | "ready", reason?: string) {
    if (reason)
      await this.dialog
        .getByPlaceholder("审核说明，驳回时必填，客户可见")
        .fill(reason);
    await this.dialog.getByTestId(`l3dp-claim-${action}`).click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
  async openReprintBooking() {
    await this.dialog.getByRole("button", { name: "预约取件" }).click();
    return this.dialog.filter({ hasText: "预约顺丰上门取件" });
  }
  async reloadDraft() {
    await this.dialog.getByRole("button", { name: "重新读取" }).click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
}
