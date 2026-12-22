import path from "node:path";
import { L3dpNavigationPage } from "./L3dpNavigationPage";

export class CustomerAccountPage extends L3dpNavigationPage {
  entry(id: number) {
    return this.page.getByTestId(`l3dp-customer-account-${id}`);
  }
  get modal() {
    return this.page
      .getByRole("dialog")
      .filter({ has: this.action("refresh") });
  }
  action(name: "refresh" | "copy" | "unbind" | "release") {
    return this.page.getByTestId("l3dp-customer-account-" + name);
  }
  get confirmation() {
    return this.page.locator(".ant-popconfirm:visible");
  }
  async respond(name: "取消" | "确认解绑" | "确认释放") {
    await this.confirmation
      .getByRole("button", { name: name === "取消" ? /^取\s*消$/ : name })
      .click();
  }
  async dismiss() {
    await this.page.keyboard.press("Escape");
    await this.modal.waitFor({ state: "hidden" });
  }
  async mockClipboard() {
    // Never send even a synthetic OpenID to the real system clipboard.
    await this.page.evaluate(() => {
      let value = "";
      Object.defineProperty(navigator, "clipboard", {
        configurable: true,
        value: {
          writeText: async (text: string) => {
            value = text;
          },
          readText: async () => value,
        },
      });
    });
  }
  clipboardText() {
    return this.page.evaluate(() => navigator.clipboard.readText());
  }
  async capture(label: string) {
    const now = new Date();
    const day = now.toLocaleDateString("sv-SE").replaceAll("-", "");
    const time = now.toTimeString().slice(0, 8).replaceAll(":", "");
    await this.page.screenshot({
      path: path.resolve(
        process.cwd(),
        "../../temp",
        day,
        `${time}-tc033-${label}.png`,
      ),
      animations: "disabled",
    });
  }
}
