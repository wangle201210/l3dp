import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { waitForDialogReady } from "@host-tests/support/ui";
import { L3dpOrderWorkbenchPage } from "./L3dpOrderWorkbenchPage";

/** Platform shipment controls use the real order detail and native form. */
export class L3dpShipmentPage {
  constructor(readonly page: Page) {}

  get detail() {
    return this.page.getByRole("dialog").filter({ visible: true }).first();
  }
  get section() {
    return this.detail.getByTestId("l3dp-order-shipment");
  }
  get form() {
    return this.page.getByRole("dialog", {
      name: "预约顺丰上门取件",
      exact: true,
    });
  }
  async goto(orderId: number, orderNo: string) {
    await new L3dpOrderWorkbenchPage(this.page).goto({
      status: "pending_shipment",
      keyword: orderNo,
    });
    await this.page
      .getByTestId(`l3dp-order-open-${orderId}`)
      .filter({ visible: true })
      .click();
    await waitForDialogReady(this.detail);
    await expect(
      this.section.getByText("尚未预约寄件", { exact: true }),
    ).toBeVisible();
  }
  async openAppointment() {
    await this.section
      .getByRole("button", { name: "预约取件", exact: true })
      .click();
    await waitForDialogReady(this.form);
    await expect(this.form.getByLabel("顺丰产品编码")).toBeVisible();
  }
  async field(label: string, value: string) {
    const input = this.form.getByLabel(label);
    await input.fill(value);
    await input.blur();
  }
  async product(name: string) {
    await this.form
      .locator(".ant-select")
      .filter({
        has: this.form.getByRole("combobox", { name: "顺丰产品编码" }),
      })
      .locator(".ant-select-selector")
      .click();
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .getByText(name, { exact: true })
      .click();
  }
  async pickup(value: string) {
    const input = this.form.getByPlaceholder("选择预约取件时间");
    const [date, time] = value.split(" ");
    const [hour, minute] = time.split(":");
    await input.click();
    const popup = this.page.locator(".ant-picker-dropdown:visible");
    const day = popup.locator(`.ant-picker-cell[title="${date}"]`);
    await expect(day).toBeVisible();
    await day.click();
    const columns = popup.locator(".ant-picker-time-panel-column");
    await columns
      .nth(0)
      .locator(".ant-picker-time-panel-cell-inner")
      .getByText(hour, { exact: true })
      .click();
    await columns
      .nth(1)
      .locator(".ant-picker-time-panel-cell-inner")
      .getByText(minute, { exact: true })
      .click();
    await popup.locator(".ant-picker-ok button").click();
    await expect(popup).toHaveCount(0);
    await expect(input).toHaveValue(value);
  }
  async submit() {
    await this.form
      .getByRole("button", { name: "提交寄件预约", exact: true })
      .click();
  }
  async refresh() {
    await this.section
      .getByRole("button", { name: "刷新物流", exact: true })
      .click();
  }
  async retry() {
    await this.section
      .getByRole("button", { name: "核对受理 / 重试", exact: true })
      .click();
  }
  async cancel(confirm: boolean) {
    const popup = this.page.locator(".ant-popconfirm:visible");
    // Ant keeps the confirmation open after an asynchronous rejection so users can retry.
    if (!(await popup.isVisible()))
      await this.section
        .getByRole("button", { name: "取消寄件", exact: true })
        .click();
    await expect(popup).toContainText("须顺丰确认后方可重新预约");
    await popup
      .getByRole("button", {
        name: confirm ? /确\s*定/ : /取\s*消/,
        exact: true,
      })
      .click();
    if (!confirm) await expect(popup).toHaveCount(0);
  }
  async capture(filename: string, form = false) {
    await (form ? this.form : this.section).scrollIntoViewIfNeeded();
    await this.page.screenshot({
      path: filename,
      fullPage: false,
      animations: "disabled",
    });
  }
}
