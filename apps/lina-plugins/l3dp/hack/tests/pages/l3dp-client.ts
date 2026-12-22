import type { Page, Route } from "@playwright/test";
import { expect } from "@playwright/test";
import { config } from "@host-tests/fixtures/config";

export class L3dpClientPage {
  readonly browserErrors: string[] = [];
  constructor(
    readonly page: Page,
    readonly origin = process.env.E2E_BACKEND_BASE_URL || config.apiBaseURL,
  ) {
    page.setDefaultTimeout(15000);
    page.on("pageerror", (error) => this.browserErrors.push(error.message));
    page.on("console", (entry) => {
      if (
        entry.type() === "error" &&
        !entry.text().startsWith("Failed to load resource")
      )
        this.browserErrors.push(entry.text());
    });
  }
  item(suffix: string) {
    // Spin drops its attributes once loading ends. Keep assertions on the persistent page.
    if (suffix === "page-orders") return this.page.locator(".orders-page");
    return this.page.getByTestId(`l3dp-h5-${suffix}`);
  }
  async stableURL(route?: string) {
    await expect
      .poll(() => new URL(this.page.url()).pathname, {
        message: "H5页面地址必须保留稳定入口，不能跳转到版本化资源目录",
      })
      .toBe("/x/l3dp/h5");
    const current = new URL(this.page.url());
    expect(current.pathname).not.toContain("/x-assets/");
    if (route === "home") expect(["", "#/", "#/home"]).toContain(current.hash);
    else if (route) expect(current.hash).toBe(`#/${route}`);
    return { pathname: current.pathname, hash: current.hash };
  }
  async goto(route = "home", shopCode?: string) {
    const url = new URL("/x/l3dp/h5", this.origin);
    if (shopCode) url.searchParams.set("shopCode", shopCode);
    const response = await this.page.goto(url.href);
    await expect(this.item("page-home")).toBeVisible();
    if (route !== "home")
      await this.page.evaluate((route) => {
        location.hash = `/${route}`;
      }, route);
    await expect(this.item(`page-${route.split(/[/?]/)[0]}`)).toBeVisible();
    await this.stableURL(route);
    return response;
  }
  async reloadPage(route: string) {
    await this.page.reload({ waitUntil: "domcontentloaded" });
    await expect(this.item(`page-${route.split(/[/?]/)[0]}`)).toBeVisible();
    await this.stableURL(route);
  }
  async homeLink() {
    await this.page
      .getByRole("link", { name: "闪立造首页", exact: true })
      .click();
    await expect(this.item("page-home")).toHaveCount(1);
    await expect(this.item("page-home")).toBeVisible();
    await this.stableURL("home");
  }
  async logout() {
    await this.item("logout").click();
    await expect(this.item("page-home")).toBeVisible();
    await expect(
      this.page.getByRole("button", { name: "登录 / 注册", exact: true }),
    ).toBeVisible();
    await this.stableURL("home");
  }
  async backToMine() {
    await this.page.getByRole("button", { name: "返回", exact: true }).click();
    await expect(this.item("page-mine")).toBeVisible();
    await this.stableURL("mine");
  }
  async orderSummary(status: string) {
    await this.item(`order-summary-${status}`).click();
    await expect(this.item("page-orders")).toBeVisible();
    await this.stableURL(`orders?status=${status}`);
  }
  async chooseOrderStatus(option: string) {
    await this.page.getByRole("tab", { name: option, exact: true }).click();
  }
  async failedOAuthReturn() {
    const url = new URL("/x/l3dp/api/v1/auth/wechat/callback", this.origin);
    url.searchParams.set("code", "local-invalid-oauth-code");
    url.searchParams.set("state", "0".repeat(32));
    await this.page.goto(url.href);
    await expect(this.item("page-home")).toBeVisible();
    await expect(
      this.page.getByText("微信授权未完成，请重新登录。", { exact: true }),
    ).toBeVisible();
    await this.stableURL("home");
  }
  async nav(route: string) {
    await this.item(`nav-${route}`).filter({ visible: true }).last().click();
    if (route === "quote")
      await expect(
        this.item("page-quote").or(this.item("registration-state")),
      ).toBeVisible();
    else await expect(this.item(`page-${route}`)).toBeVisible();
  }
  async openLogin() {
    await this.page
      .getByRole("button", { name: "登录 / 注册", exact: true })
      .click();
    await expect(this.page.getByRole("dialog")).toBeVisible();
  }
  async useAccountLogin() {
    await this.item("login-account-mode").click();
    await expect(this.item("login-username")).toBeVisible();
  }
  async useWechatLogin() {
    await this.item("login-wechat-mode").click();
    await expect(
      this.page
        .getByRole("dialog")
        .getByRole("button", { name: "微信授权登录", exact: true }),
    ).toBeVisible();
    await expect(this.item("login-username")).toBeHidden();
  }
  async openAccountRegistration() {
    await this.page
      .getByRole("dialog")
      .getByRole("button", { name: "还没有账号？注册", exact: true })
      .click();
    await expect(
      this.page.getByRole("dialog").getByLabel("邮箱"),
    ).toBeVisible();
  }
  async login(username: string, password: string, success = true) {
    if (!(await this.item("login-username").isVisible()))
      await this.page
        .getByRole("button", { name: "登录 / 注册", exact: true })
        .click();
    await this.item("login-username").fill(username);
    await this.item("login-password").fill(password);
    await this.item("login-submit").click();
    if (success) await expect(this.item("login-username")).toBeHidden();
  }
  async signup(username: string, password: string, email: string) {
    await this.page
      .getByRole("button", { name: "登录 / 注册", exact: true })
      .click();
    await this.page
      .getByRole("button", { name: "还没有账号？注册", exact: true })
      .click();
    await this.item("login-username").fill(username);
    await this.item("login-password").fill(password);
    await this.page.getByRole("dialog").getByLabel("邮箱").fill(email);
    await this.item("login-submit").click();
  }
  async confirmRegistration() {
    await this.nav("quote");
    await this.item("registration-agreement").check();
    await this.item("registration-confirm").click();
    await expect(this.item("model-input")).toBeVisible();
  }
  async profile(nickname: string) {
    if (!(await this.item("page-profile").isVisible()))
      await this.nav("profile");
    await this.item("profile-nickname").fill(nickname);
    await this.item("profile-save").click();
  }
  async address(input: {
    name: string;
    phone: string;
    province: string;
    city: string;
    district: string;
    detail: string;
  }) {
    await this.item("address-add").click();
    for (const [key, value] of Object.entries(input))
      await this.item(`address-${key}`).fill(value);
    await this.item("address-default").check();
  }
  async saveAddress() {
    await this.item("address-save").click();
  }
  async deleteAddress(id: number) {
    await this.item(`address-delete-${id}`).click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
  async tourAction(label: "下一步" | "上一步" | "知道了" | "跳过") {
    if (label === "跳过") await this.item("tour-skip").click();
    else
      await this.page.getByRole("button", { name: label, exact: true }).click();
  }
  async uploadFromTour(name: string, buffer: Buffer) {
    const chooser = this.page.waitForEvent("filechooser");
    await this.item("model-input").click();
    await (
      await chooser
    ).setFiles({ name, mimeType: "application/octet-stream", buffer });
  }
  async upload(name: string, buffer: Buffer) {
    await this.item("model-input").locator('input[type="file"]').setInputFiles({
      name,
      mimeType: "application/octet-stream",
      buffer,
    });
  }
  async selectMaterial(modelId: number, materialName: string) {
    const control = this.item(`material-${modelId}`);
    await control.click();
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .filter({ hasText: materialName })
      .click();
  }
  async quantity(modelId: number, value: number) {
    await this.item(`quantity-${modelId}`).fill(String(value));
    await this.item(`quantity-${modelId}`).blur();
  }
  async next() {
    await this.item("quote-next").click();
  }
  async checkout(addressId: number) {
    await this.item("address-select")
      .locator(`input[type="radio"][value="${addressId}"]`)
      .check();
    await this.item("order-submit").click();
  }
  async order(id: number) {
    await this.item(`order-${id}`).getByRole("button").click();
    await expect(this.item("detail-status")).toBeVisible();
  }
  async orderDirect(id: number) {
    await this.goto(`orders/${id}`);
  }
  async openPayment() {
    await this.item("detail-payment").click();
    await expect(
      this.page.getByRole("dialog", { name: "支付订单", exact: true }),
    ).toBeVisible();
  }
  async payChannel(channel: "wx_native") {
    await this.item(`payment-${channel.replaceAll("_", "-")}`).click();
  }
  async queryPayment(inModal = true) {
    await this.item(inModal ? "payment-query" : "detail-payment-query").click();
  }
  async cancelOrder() {
    await this.page
      .getByRole("button", { name: "取消订单", exact: true })
      .click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
  async review(content: string) {
    await this.openReview(content);
    await this.submitReview();
  }
  async openReview(content: string) {
    await this.item("detail-review").click();
    const modal = this.page.getByRole("dialog");
    await expect(modal).toBeVisible();
    await modal.locator(".ant-rate-star").last().click();
    await modal.locator("textarea").fill(content);
  }
  async submitReview() {
    const modal = this.page.getByRole("dialog");
    await modal.getByRole("button", { name: /提交评价/ }).click();
  }
  async failReviewNetwork(pathname: string) {
    const matcher = (url: URL) => url.pathname === pathname;
    const handler = (route: Route) => route.abort("failed");
    await this.page.route(matcher, handler);
    return () => this.page.unroute(matcher, handler);
  }
  async reloadOrder() {
    await this.page.reload({ waitUntil: "domcontentloaded" });
    await expect(this.item("detail-status")).toBeVisible();
  }
  async consultation(title: string, content: string) {
    await this.item("support-new").click();
    await this.item("support-title").fill(title);
    await this.item("support-content").fill(content);
    await this.item("support-create").click();
  }
  async message(content: string) {
    await this.item("message-input").fill(content);
    await this.item("message-send").click();
  }
  async ticket(id: number) {
    await this.item(`ticket-${id}`)
      .getByRole("button", { name: "查看沟通", exact: true })
      .click();
    await expect(this.page.getByRole("dialog")).toBeVisible();
  }
  async closeModal() {
    await this.page
      .getByRole("dialog")
      .filter({ visible: true })
      .last()
      .getByRole("button", { name: "Close", exact: true })
      .click();
    await expect(this.page.locator(".ant-modal-wrap:visible")).toHaveCount(0);
  }
  async complete() {
    await this.item("detail-complete").click();
    await this.page
      .locator(".ant-popconfirm:visible")
      .getByRole("button", { name: /确\s*定/ })
      .click();
  }
  async requestReprint(itemIds: number[]) {
    await this.item("reprint").click();
    for (const id of itemIds) await this.item(`reprint-item-${id}`).check();
  }
  async damageQuantity(id: number, count: number) {
    const field = this.page
      .getByRole("spinbutton", { name: "受损件数" })
      .and(this.item(`reprint-quantity-${id}`));
    await field.fill(String(count));
    await field.blur();
  }
  async orderSupport() {
    await this.page
      .getByRole("button", { name: "联系客服", exact: true })
      .click();
    await expect(this.item("page-support")).toBeVisible();
  }
  async capture(filename: string) {
    await this.page.screenshot({
      path: filename,
      fullPage: false,
      animations: "disabled",
    });
  }
  async bounds() {
    expect(
      this.browserErrors,
      "客户页不能存在未处理JS异常或组件console errors",
    ).toEqual([]);
    const result = await this.page.evaluate(() => ({
      viewport: innerWidth,
      root: document.documentElement.scrollWidth,
      body: document.body.scrollWidth,
    }));
    expect(result.root).toBeLessThanOrEqual(result.viewport + 1);
    expect(result.body).toBeLessThanOrEqual(result.viewport + 1);
    return result;
  }
}
