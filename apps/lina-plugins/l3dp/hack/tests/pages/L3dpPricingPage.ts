import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { waitForDialogReady } from "@host-tests/support/ui";
import { L3dpNavigationPage } from "./L3dpNavigationPage";

export class L3dpPricingPage {
  constructor(readonly page: Page) {}
  get panel() {
    return this.page.getByTestId("l3dp-pricing-panel");
  }
  async goto() {
    const nav = new L3dpNavigationPage(this.page);
    await nav.goto("pricing");
    await nav.concise("pricing");
  }
  async fees(minimum: string, start: string, expedited: string) {
    await this.panel.getByLabel("单件最低材料费（元）").fill(minimum);
    await this.panel.getByLabel("每件开机费（元）").fill(start);
    await this.panel.getByLabel("加急费率（%）").fill(expedited);
  }
  get shipping() {
    return this.page.getByRole("dialog", { name: "顺丰配送计价", exact: true });
  }
  async openShipping() {
    await this.panel.getByTestId("l3dp-shipping-edit").click();
    await waitForDialogReady(this.shipping);
  }
  async applyRates(shipping: string, extraWeight: string) {
    for (const [label, value] of [
      ["标快首重（克）", "1000"],
      ["标快首重费（元）", shipping],
      ["标快续重单位（克）", extraWeight],
      ["标快续重费（元）", "2.01"],
      ["特快首重（克）", "1100"],
      ["特快首重费（元）", "12.99"],
      ["特快续重单位（克）", "500"],
      ["特快续重费（元）", "3.10"],
      ["包装预留（克）", "150"],
    ] as const)
      await this.shipping.getByLabel(label).fill(value);
    await this.shipping.getByRole("button", { name: "应用到计价规则" }).click();
  }
  async layout(write: boolean) {
    const measure = () =>
      this.panel.evaluate((panel) => {
        const box = (node: Element | null) => {
          if (!node) return null;
          const rect = node.getBoundingClientRect();
          return {
            top: rect.top,
            bottom: rect.bottom,
            height: rect.height,
            width: rect.width,
          };
        };
        let content = panel.parentElement;
        while (
          content &&
          !content.style.height.includes("--vben-content-height")
        )
          content = content.parentElement;
        const grid = panel.querySelector(".l3dp-pricing-grid")!;
        const body = grid.querySelector(
          ".vxe-table--main-wrapper .vxe-table--body-wrapper",
        )!;
        return {
          viewport: { width: innerWidth, height: innerHeight },
          panel: box(panel),
          content: box(content),
          paddingBottom: Number.parseFloat(
            getComputedStyle(panel).paddingBottom,
          ),
          grid: box(grid),
          body: box(body),
          horizontalScrollbar: box(
            grid.querySelector(".vxe-table--scroll-x-virtual"),
          ),
          hostFooter: box(
            Array.from(document.querySelectorAll("footer")).find(
              (element) => element.getBoundingClientRect().height > 0,
            ) || null,
          ),
          footer: box(
            panel.querySelector('[data-testid="l3dp-pricing-footer"]'),
          ),
          save: box(panel.querySelector('[data-testid="l3dp-pricing-save"]')),
          descriptions: box(panel.querySelector(".ant-descriptions")),
        };
      });
    let settled: Awaited<ReturnType<typeof measure>> | undefined;
    await expect
      .poll(
        async () => {
          const out = await measure();
          if (
            !out.content ||
            !out.panel ||
            !out.footer ||
            !out.body ||
            !out.grid
          )
            return JSON.stringify(out);
          if (
            out.grid.bottom > out.footer.top + 1 ||
            out.body.bottom > out.footer.top + 1
          )
            return JSON.stringify(out);
          if (
            Math.abs(
              out.grid.bottom -
                out.body.bottom -
                (out.horizontalScrollbar?.height || 0),
            ) > 2
          )
            return JSON.stringify({
              issue: "VXE body has not filled the resized grid budget",
              ...out,
            });
          if (
            Math.abs(out.panel.bottom - out.paddingBottom - out.footer.bottom) >
            2
          )
            return JSON.stringify(out);
          if (out.viewport.width >= 1280 && out.viewport.height >= 720) {
            if (
              Math.abs(
                out.content.bottom -
                  (out.viewport.height - (out.hostFooter?.height || 0)),
              ) > 2 ||
              (out.hostFooter &&
                Math.abs(out.hostFooter.bottom - out.viewport.height) > 2)
            )
              return JSON.stringify({
                issue:
                  "Framework Page content has not caught up with viewport and host footer",
                ...out,
              });
            if (Math.abs(out.panel.bottom - (out.content.bottom - 16)) > 3)
              return JSON.stringify(out);
            if (
              out.footer.bottom > out.viewport.height - 16 ||
              out.footer.top < 0
            )
              return JSON.stringify(out);
          }
          if (
            write
              ? !out.save || out.save.height < 30
              : !!out.save || !out.descriptions
          )
            return JSON.stringify(out);
          settled = out;
          return "table-and-footer-fit";
        },
        {
          message:
            "计价表占据剩余空间，保存区完整位于表格外、页面可见底部，读写布局分别可用",
        },
      )
      .toBe("table-and-footer-fit");
    return settled!;
  }
  async heightSeries(write: boolean, screenshotPrefix: string) {
    const readings = [];
    for (const height of [720, 960, 1200, 720]) {
      await this.page.setViewportSize({ width: 1440, height });
      const facts = await this.layout(write);
      readings.push(facts);
      await this.page.screenshot({
        path: `${screenshotPrefix}-1440x${height}.png`,
        fullPage: false,
        animations: "disabled",
      });
    }
    expect(
      readings[1]!.body!.height - readings[0]!.body!.height,
      "计价表体应使用新增240px窗口高度",
    ).toBeGreaterThanOrEqual(220);
    expect(
      readings[2]!.body!.height - readings[1]!.body!.height,
      "高屏不再受500px表格上限限制",
    ).toBeGreaterThanOrEqual(220);
    expect(
      Math.abs(readings[3]!.body!.height - readings[0]!.body!.height),
      "缩回原窗口后表体不累加",
    ).toBeLessThanOrEqual(1);
    return readings;
  }
  async scrollPostsToEnd(lastName: string, write: boolean) {
    // A viewport resize returns before the framework Page applies its new height.
    // Capture the scroll baseline only after the existing full layout contract holds.
    const before = await this.layout(write);
    const body = this.panel.locator(
      ".vxe-table--main-wrapper .vxe-table--body-wrapper",
    );
    const footerBefore = before.footer!;
    const scroller = this.panel.locator(".vxe-table--scroll-y-handle");
    const scroll = await scroller.evaluate((element) => {
      return {
        scrollHeight: element.scrollHeight,
        clientHeight: element.clientHeight,
      };
    });
    expect(scroll.scrollHeight, "50条后处理在表体内部滚动").toBeGreaterThan(
      scroll.clientHeight + 500,
    );
    await body.hover();
    for (let step = 0; step < 8; step++) {
      const position = await scroller.evaluate((element) => ({
        top: element.scrollTop,
        max: element.scrollHeight - element.clientHeight,
      }));
      if (position.top >= position.max - 1) break;
      // VXE bounds each wheel event; use real repeated wheel actions until its native handle reaches the end.
      await this.page.mouse.wheel(0, scroll.scrollHeight);
      await expect
        .poll(async () => scroller.evaluate((element) => element.scrollTop))
        .toBeGreaterThan(position.top);
    }
    await expect
      .poll(async () =>
        scroller.evaluate(
          (element) =>
            element.scrollHeight - element.clientHeight - element.scrollTop,
        ),
      )
      .toBeLessThanOrEqual(1);
    await expect(body.getByText(lastName, { exact: true })).toBeInViewport();
    const layout = await this.layout(write);
    expect(
      Math.abs(layout.footer!.top - footerBefore.top),
      "滚表体不能移动或遮挡保存区",
    ).toBeLessThanOrEqual(1);
    return { ...layout, scroll };
  }
  async revealFooter(write: boolean) {
    const footer = this.panel.getByTestId("l3dp-pricing-footer");
    await footer.scrollIntoViewIfNeeded();
    await expect(footer).toBeInViewport();
    if (write)
      await expect(
        this.panel.getByTestId("l3dp-pricing-save"),
      ).toBeInViewport();
    return this.layout(write);
  }
  async save() {
    await this.panel.getByTestId("l3dp-pricing-save").click();
  }
  async addPostProcess(code: string, name: string, rate: string) {
    await this.panel.getByTestId("l3dp-pricing-post-add").click();
    const dialog = await waitForDialogReady(
      this.page.getByRole("dialog").last(),
    );
    const label = await dialog.getAttribute("aria-labelledby");
    const stable = this.page.locator(
      `[role="dialog"][aria-labelledby="${label}"]`,
    );
    await stable.getByLabel("服务代码").fill(code);
    await stable.getByLabel("服务名称").fill(name);
    await stable.getByLabel("费率（%）").fill(rate);
    await stable.getByRole("button", { name: /确\s*认/, exact: true }).click();
    await expect(stable).toBeHidden();
  }
  async factoryDialog(orderId: number) {
    await new L3dpNavigationPage(this.page).goto("orders");
    await this.page
      .getByTestId(`l3dp-order-open-${orderId}`)
      .filter({ visible: true })
      .click();
    const detail = await waitForDialogReady(
      this.page.getByRole("dialog").last(),
    );
    await detail.getByRole("button", { name: "分配工厂", exact: true }).click();
    const dialog = await waitForDialogReady(
      this.page.getByRole("dialog").last(),
    );
    const label = await dialog.getAttribute("aria-labelledby");
    return this.page.locator(`[role="dialog"][aria-labelledby="${label}"]`);
  }
}
