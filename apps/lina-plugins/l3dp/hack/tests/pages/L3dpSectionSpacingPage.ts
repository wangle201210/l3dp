import type { Locator, Page, Route } from "@playwright/test";
import { expect } from "@playwright/test";
import { pluginApiPath } from "@host-tests/fixtures/config";
import { L3dpNavigationPage } from "./L3dpNavigationPage";
import { L3dpMerchantPage } from "./L3dpMerchantPage";
import { L3dpVisualPage } from "./L3dpVisualPage";

/** Independent bordered notices and business blocks retain native layout spacing. */
export class L3dpSectionSpacingPage {
  readonly visual: L3dpVisualPage;
  readonly merchant: L3dpMerchantPage;
  constructor(readonly page: Page) {
    this.visual = new L3dpVisualPage(page);
    this.merchant = new L3dpMerchantPage(page);
  }
  get pricing() {
    return this.page.locator(".l3dp-pricing-panel");
  }
  async pricingReady() {
    await new L3dpNavigationPage(this.page).goto("pricing");
    await expect(this.pricing.getByTestId("l3dp-pricing-save")).toBeEnabled();
  }
  async pricingReadFailure() {
    const pathname = pluginApiPath("l3dp", "platform/pricing"),
      matcher = (url: URL) => url.pathname === pathname;
    const handler = async (route: Route) => {
      expect(route.request().method()).toBe("GET");
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          code: 1,
          message: "测试专用读取失败：仅验证提示与业务区块布局",
        }),
      });
    };
    await this.page.route(matcher, handler);
    await this.pricing
      .getByRole("button", { name: "重新读取", exact: true })
      .click();
    await expect(this.pricing.locator(".ant-alert")).toContainText(
      "计价规则读取失败",
    );
    await expect(this.pricing.getByTestId("l3dp-pricing-save")).toBeDisabled();
    await this.stable();
    return () => this.page.unroute(matcher, handler);
  }
  async recoverPricing() {
    await this.pricing
      .getByRole("button", { name: "重新加载", exact: true })
      .click();
    await expect(this.pricing.locator(".ant-alert")).toHaveCount(0);
    await expect(this.pricing.getByTestId("l3dp-pricing-save")).toBeEnabled();
    await this.stable();
  }
  async disabledShop(data: Record<string, unknown>) {
    const pathname = pluginApiPath("l3dp", "shop"),
      matcher = (url: URL) => url.pathname === pathname;
    const handler = async (route: Route) => {
      expect(route.request().method()).toBe("GET");
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          code: 0,
          message: "仅UI状态投影，真实账号与商户范围不变",
          data: { ...data, status: "disabled" },
        }),
      });
    };
    await this.page.route(matcher, handler);
    return () => this.page.unroute(matcher, handler);
  }
  async stable() {
    await expect(
      this.page
        .locator(".ant-message-notice")
        .filter({ hasText: "加载菜单中" }),
    ).toHaveCount(0);
    await expect
      .poll(() =>
        this.page.evaluate(
          () =>
            document
              .getAnimations()
              .filter(
                (a) =>
                  a.playState === "running" &&
                  a.effect?.getTiming().iterations !== Infinity,
              ).length,
        ),
      )
      .toBe(0);
  }
  async gap(before: Locator, after: Locator) {
    await expect(before).toBeVisible();
    await expect(after).toBeVisible();
    await this.stable();
    const value = await before.evaluate(
      (element, selector) => {
        const next = element.parentElement!.querySelector(selector)!;
        const a = element.getBoundingClientRect(),
          b = next.getBoundingClientRect();
        const textBox = (root: Element) => {
          const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT),
            rects: DOMRect[] = [];
          while (walker.nextNode()) {
            const n = walker.currentNode;
            if (
              !n.textContent?.trim() ||
              !n.parentElement?.getBoundingClientRect().height
            )
              continue;
            const range = document.createRange();
            range.selectNodeContents(n);
            for (const r of range.getClientRects())
              if (r.height && r.width) rects.push(r);
          }
          return rects;
        };
        const aText = textBox(element),
          bText = textBox(next);
        return {
          before: { top: a.top, bottom: a.bottom },
          after: { top: b.top, bottom: b.bottom },
          gap: b.top - a.bottom,
          textGap:
            aText.length && bText.length
              ? Math.min(...bText.map((r) => r.top)) -
                Math.max(...aText.map((r) => r.bottom))
              : null,
        };
      },
      await after.evaluate((e) =>
        e.classList.contains("ant-collapse")
          ? ".ant-collapse"
          : e.classList.contains("l3dp-merchant-content")
            ? ".l3dp-merchant-content"
            : ".l3dp-pricing-content",
      ),
    );
    expect(
      value.gap,
      "独立区块按原生middle至少留16px，不能仅文字不重叠",
    ).toBeGreaterThanOrEqual(15.5);
    if (value.textGap !== null)
      expect(
        value.textGap,
        "相邻独立区块的实际文字不能交叠",
      ).toBeGreaterThanOrEqual(0);
    return value;
  }
  async pricingGeometry() {
    const gap = await this.gap(
      this.pricing.locator(".ant-alert"),
      this.pricing.locator(".l3dp-pricing-content"),
    );
    await this.visual.pageBounds(this.pricing);
    const body = await this.pricing
      .locator(".vxe-table--main-wrapper .vxe-table--body-wrapper")
      .boundingBox();
    expect(
      body!.height,
      "读取失败仍保持可读表体，不人为固定整页高度",
    ).toBeGreaterThanOrEqual(80);
    await this.pricing
      .getByTestId("l3dp-pricing-footer")
      .scrollIntoViewIfNeeded();
    await expect(this.pricing.getByTestId("l3dp-pricing-save")).toBeVisible();
    return { gap, body };
  }
  async merchantGeometry() {
    const root = this.merchant.shop,
      alert = root.locator(".ant-alert-warning"),
      collapse = root.locator(".ant-collapse"),
      content = root.locator(".l3dp-merchant-content");
    await expect(alert).toContainText(
      "门店已停用，已有客户归属与历史收益仍保留。",
    );
    const noticeGap = await this.gap(alert, collapse),
      contentGap = await this.gap(collapse, content);
    await this.visual.pageBounds(root);
    const body = await root
      .locator(".vxe-table:visible")
      .first()
      .locator(".vxe-table--main-wrapper .vxe-table--body-wrapper")
      .boundingBox();
    expect(
      body!.height,
      "窄屏保留最小可读空态表体，超出部分由Page滚动",
    ).toBeGreaterThanOrEqual(80);
    await this.visual.paginationInsideCard(root);
    await root.locator(".vxe-pager:visible").first().scrollIntoViewIfNeeded();
    const pager = await root
      .locator(".vxe-pager:visible")
      .first()
      .boundingBox();
    expect(pager!.y).toBeGreaterThanOrEqual(0);
    expect(
      pager!.y + pager!.height,
      "分页可通过原生Page滚动完整到达",
    ).toBeLessThanOrEqual(this.page.viewportSize()!.height + 1);
    return { noticeGap, contentGap, body, pager };
  }
  async capture(path: string) {
    await this.visual.capture(path);
  }
}
