import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { L3dpOrderPage } from "./L3dpOrderPage";

// Compare visible glyphs and native markers with neighbouring component borders.
export class L3dpAdjacentBlocksPage extends L3dpOrderPage {
  constructor(page: Page) {
    super(page);
  }
  get shipping() {
    return this.detail.getByTestId("l3dp-order-shipment");
  }
  async close() {
    await this.detail
      .getByRole("button", { name: /取\s*消/, exact: true })
      .click();
    await expect(this.detail).toBeHidden();
  }
  async reloadShipping() {
    await this.shipping
      .getByRole("button", { name: "刷新物流", exact: true })
      .click();
  }
  async warningSeparated(expected: string, timeline: boolean) {
    const alert = this.shipping.locator(".ant-alert");
    await expect(alert).toContainText(expected);
    await expect
      .poll(() =>
        this.detail.evaluate((el) => {
          for (
            let n: HTMLElement | null = el as HTMLElement;
            n;
            n = n.parentElement
          ) {
            if (n.getAnimations().some((a) => a.playState === "running"))
              return false;
          }
          return true;
        }),
      )
      .toBe(true);
    const result = await this.shipping.evaluate((root, withTimeline) => {
      const alert = root.querySelector(".ant-alert")!;
      const warning = alert.getBoundingClientRect();
      const target = withTimeline
        ? root.querySelector(".ant-timeline-item")!
        : alert.parentElement!.lastElementChild!;
      const text: Array<{
        text: string;
        top: number;
        bottom: number;
        left: number;
        right: number;
      }> = [];
      const walker = document.createTreeWalker(target, NodeFilter.SHOW_TEXT);
      while (walker.nextNode()) {
        const node = walker.currentNode;
        if (!node.textContent?.trim()) continue;
        const range = document.createRange();
        range.selectNodeContents(node);
        for (const r of range.getClientRects())
          if (r.width && r.height)
            text.push({
              text: node.textContent.trim(),
              top: r.top,
              bottom: r.bottom,
              left: r.left,
              right: r.right,
            });
      }
      const marker = target
        .querySelector(".ant-timeline-item-head")
        ?.getBoundingClientRect();
      const timelineRoot = root
        .querySelector(".ant-timeline")
        ?.getBoundingClientRect();
      return {
        warning: {
          top: warning.top,
          bottom: warning.bottom,
          height: warning.height,
        },
        text,
        marker: marker ? { top: marker.top, bottom: marker.bottom } : null,
        timelineTop: timelineRoot?.top,
      };
    }, timeline);
    expect(result.text.length).toBeGreaterThan(0);
    for (const range of result.text)
      expect(
        range.top - result.warning.bottom,
        JSON.stringify(result),
      ).toBeGreaterThanOrEqual(8);
    if (result.marker)
      expect(
        result.marker.top - result.warning.bottom,
        JSON.stringify(result),
      ).toBeGreaterThanOrEqual(8);
    return result;
  }
}
