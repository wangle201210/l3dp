import type { Page } from "@playwright/test";
import { workspacePath } from "@host-tests/fixtures/config";

export class WechatAlertsPage {
  constructor(readonly page: Page) {}
  async open() {
    await this.page.goto(workspacePath("/l3dp/wechat-alerts"));
  }
  event(kind: string) {
    return this.page.getByTestId("l3dp-wechat-" + kind);
  }
  async select(kind: string, field: string, label: string) {
    await this.event(kind)
      .getByTestId(field)
      .locator(".ant-select-selector")
      .click();
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .filter({ hasText: label })
      .click();
    await this.event(kind).locator(".ant-card-head-title").click();
  }
  async add(name: string, id: string) {
    await this.page.getByRole("button", { name: "添加人员" }).click();
    const dialog = this.page.getByRole("dialog");
    await dialog.getByPlaceholder("工作人员姓名").fill(name);
    await dialog.getByPlaceholder("该员工在本服务号下的 OpenID").fill(id);
    await dialog.getByRole("button", { name: "确认添加" }).click();
  }
  async save() {
    await this.page.getByRole("button", { name: "保存设置" }).click();
  }
}
