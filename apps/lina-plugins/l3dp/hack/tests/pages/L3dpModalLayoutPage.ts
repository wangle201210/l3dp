import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { L3dpCatalogPage } from "./L3dpCatalogPage";

// Modal geometry is measured from actual native containers, not a fixed height or a required CSS class.
export class L3dpModalLayoutPage extends L3dpCatalogPage {
  constructor(page: Page) {
    super(page);
  }
  async postSwitchBounds() {
    const toggle = this.dialog.getByRole("switch");
    await expect(toggle).toBeVisible();
    const metric = await toggle.evaluate((element) => {
      const rect = (node: Element) =>
        JSON.parse(JSON.stringify(node.getBoundingClientRect()));
      const parent = element.parentElement!;
      return {
        control: rect(element),
        column: rect(parent),
        checked: element.getAttribute("aria-checked"),
      };
    });
    expect(
      metric.control.width,
      "A native toggle must size to its content, not stretch across the entire input column",
    ).toBeLessThan(metric.column.width / 2);
    expect(metric.control.left).toBeGreaterThanOrEqual(metric.column.left - 1);
    expect(metric.control.right).toBeLessThanOrEqual(metric.column.right + 1);
    return metric;
  }
  async frame() {
    const grid = this.dialog.locator(".vxe-grid");
    await expect(grid).toBeVisible();
    return grid.evaluate((element) => {
      const frame = element.parentElement!;
      const dialog = element.closest('[role="dialog"]')!;
      const body = dialog.querySelector(":scope > .overflow-y-auto")!;
      const footer = [...dialog.querySelectorAll(":scope > div")].at(-1)!;
      const rect = (node: Element) =>
        JSON.parse(JSON.stringify(node.getBoundingClientRect()));
      const css = getComputedStyle(frame);
      const f = frame.getBoundingClientRect(),
        g = element.getBoundingClientRect();
      return {
        frame: rect(frame),
        grid: rect(element),
        body: rect(body),
        footer: rect(footer),
        bodyScroll: body.scrollHeight,
        bodyClient: body.clientHeight,
        unusedBottom:
          f.bottom -
          g.bottom -
          Number.parseFloat(css.paddingBottom) -
          Number.parseFloat(css.borderBottomWidth),
        unusedTop:
          g.top -
          f.top -
          Number.parseFloat(css.paddingTop) -
          Number.parseFloat(css.borderTopWidth),
      };
    });
  }
  async pagerBounds() {
    const pager = this.dialog.locator(".vxe-grid--pager-wrapper");
    await expect(pager).toBeVisible();
    return pager.evaluate((element) => {
      const outer = element.getBoundingClientRect();
      return {
        outer: JSON.parse(JSON.stringify(outer)),
        controls: [
          ...element.querySelectorAll(
            "button,input,.vxe-pager--sizes,.vxe-pager--num-btn",
          ),
        ]
          .filter((e) => e.getBoundingClientRect().width > 0)
          .map((e) => ({
            text: e.textContent,
            rect: JSON.parse(JSON.stringify(e.getBoundingClientRect())),
          })),
      };
    });
  }
  async checkFrame() {
    const result = await this.frame();
    expect(
      result.unusedBottom,
      "Grid border must follow its actual content, not inherit a page-sized percentage height",
    ).toBeLessThanOrEqual(2);
    expect(result.unusedTop).toBeGreaterThanOrEqual(-2);
    await this.dialog.locator(":scope > .overflow-y-auto").evaluate((body) => {
      body.scrollTop = body.scrollHeight;
    });
    const visible = await this.frame();
    expect(
      visible.frame.bottom,
      "The grid and pager must be reachable above the fixed modal footer",
    ).toBeLessThanOrEqual(visible.footer.top + 1);
    const pager = await this.pagerBounds();
    for (const control of pager.controls) {
      expect(
        control.rect.top,
        "Pager controls must stay inside their native row",
      ).toBeGreaterThanOrEqual(pager.outer.top - 1);
      expect(control.rect.bottom).toBeLessThanOrEqual(pager.outer.bottom + 1);
    }
    const box = await this.dialog.boundingBox();
    const viewport = this.page.viewportSize()!;
    expect(box!.x).toBeGreaterThanOrEqual(0);
    expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width + 1);
    return { initial: result, scrolled: visible, pager };
  }
}
