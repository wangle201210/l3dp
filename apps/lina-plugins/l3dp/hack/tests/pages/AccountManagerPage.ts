import type { Page } from "@playwright/test";
import { workspacePath } from "@host-tests/fixtures/config";

export class AccountManagerPage {
  constructor(readonly page: Page) {}
  async open() {
    await this.page.goto(workspacePath("/l3dp/account-manager"));
  }
  visibility(field: "Phone" | "Email") {
    return this.page.getByTestId("l3dp-manager-show" + field);
  }
  async reload() {
    await this.page.getByTestId("l3dp-account-manager-reload").click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
  async uploadAvatar(buffer: Buffer) {
    await this.page
      .getByTestId("l3dp-account-manager-avatar-upload")
      .locator('input[type="file"]')
      .setInputFiles({ name: "avatar.png", mimeType: "image/png", buffer });
  }
  async removeAvatar() {
    await this.page.getByTestId("l3dp-account-manager-avatar-clear").click();
  }
  async save() {
    await this.page.getByTestId("l3dp-account-manager-save").click();
  }
}
