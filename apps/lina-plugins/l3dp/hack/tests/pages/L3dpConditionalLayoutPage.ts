import type { Locator, Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { L3dpOrderPage } from "./L3dpOrderPage";

// Inspect the actual action controls and their border container, not just text inside a button.
export class L3dpConditionalLayoutPage extends L3dpOrderPage {
  constructor(page: Page) {
    super(page);
  }
  async closeDetail() {
    await this.detail
      .getByRole("button", { name: /取\s*消|关\s*闭/, exact: true })
      .last()
      .click();
    await expect(this.detail).toBeHidden();
  }
  actionBar(): Locator {
    return this.detail.getByTestId("l3dp-order-actions");
  }
  async inspectSections() {
    const layout = this.detail.locator(".ant-flex-vertical").first();
    await expect(layout).toBeVisible();
    return layout.evaluate((root) => {
      const blocks = [...root.children].filter((node) => {
        const r = node.getBoundingClientRect();
        return r.width > 0 && r.height > 0;
      });
      return blocks.slice(1).map((node, index) => {
        const previous = blocks[index],
          a = previous.getBoundingClientRect(),
          b = node.getBoundingClientRect();
        return {
          before: previous.className,
          after: node.className,
          gap: b.top - a.bottom,
        };
      });
    });
  }
  async inspectActions() {
    await expect
      .poll(() =>
        this.detail.evaluate((el) => {
          for (
            let node: HTMLElement | null = el as HTMLElement;
            node;
            node = node.parentElement
          ) {
            if (
              node
                .getAnimations()
                .some((animation) => animation.playState === "running")
            )
              return false;
          }
          return true;
        }),
      )
      .toBe(true);
    return this.actionBar().evaluate((bar) => {
      const outer = bar.getBoundingClientRect(),
        css = getComputedStyle(bar);
      const controls = [
        ...bar.querySelectorAll<HTMLButtonElement>("button"),
      ].filter((b) => b.getClientRects().length > 0);
      const label = bar.querySelector("span")!.getBoundingClientRect();
      const boxes = controls.map((b) => {
        const r = b.getBoundingClientRect();
        return {
          label: b.textContent?.trim(),
          top: r.top,
          bottom: r.bottom,
          left: r.left,
          right: r.right,
          height: r.height,
        };
      });
      const top = Math.min(...boxes.map((b) => b.top)),
        bottom = Math.max(...boxes.map((b) => b.bottom));
      const innerTop = outer.top + parseFloat(css.borderTopWidth),
        innerBottom = outer.bottom - parseFloat(css.borderBottomWidth);
      return {
        height: outer.height,
        paddingTop: css.paddingTop,
        paddingBottom: css.paddingBottom,
        display: css.display,
        alignItems: css.alignItems,
        topGap: top - innerTop,
        bottomGap: innerBottom - bottom,
        left: outer.left,
        right: outer.right,
        centerDelta: (top + bottom - outer.top - outer.bottom) / 2,
        labelCenterDelta:
          (label.top + label.bottom - outer.top - outer.bottom) / 2,
        boxes,
        layoutNodes: [
          ...bar.querySelectorAll<HTMLElement>('[class*="ant-space"]'),
        ].map((el) => {
          const r = el.getBoundingClientRect(),
            c = getComputedStyle(el);
          return {
            tag: el.tagName,
            cls: el.className,
            top: r.top,
            bottom: r.bottom,
            height: r.height,
            display: c.display,
            cssHeight: c.height,
            lineHeight: c.lineHeight,
            overflow: c.overflow,
            flex: c.flex,
            alignSelf: c.alignSelf,
            alignItems: c.alignItems,
            padding: c.padding,
            boxSizing: c.boxSizing,
            html: el.outerHTML.slice(0, 1500),
          };
        }),
      };
    });
  }
}
