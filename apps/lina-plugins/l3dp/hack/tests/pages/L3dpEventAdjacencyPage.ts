import type { OrderDetail, Shipment } from "../../../frontend/client/types";
import { expect } from "@playwright/test";
import { L3dpClientAlignmentPage } from "./L3dpClientAlignmentPage";

export class L3dpEventAdjacencyPage extends L3dpClientAlignmentPage {
  async projectEvents(
    orderId: number,
    orderEvents: OrderDetail["events"],
    shipmentEvents: Shipment["events"],
    error = "",
  ) {
    const orderPath = `/x/l3dp/api/v1/customer/orders/${orderId}`;
    const orderPattern = (url: URL) => url.pathname === orderPath;
    const shipmentPattern = (url: URL) =>
      url.pathname === `${orderPath}/shipment`;
    await this.page.route(orderPattern, async (route) => {
      const response = await route.fetch();
      const payload = await response.json();
      expect(
        payload.code,
        "The actual owner's customer detail must be visible",
      ).toBe(0);
      payload.data.events = orderEvents;
      await route.fulfill({ response, json: payload });
    });
    await this.page.route(shipmentPattern, async (route) => {
      const response = await route.fetch();
      const payload = await response.json();
      expect(
        payload.code,
        "The real owner must accept this customer's read scope",
      ).toBe(0);
      if (error) {
        await route.fulfill({
          status: 503,
          json: { code: 1, message: error, data: null },
        });
        return;
      }
      // A browser-only read projection exercises layout without claiming provider
      // success, writing a shipment or invoking payment/pickup/notification actions.
      payload.data = {
        shipment: {
          trackingNo: "LAYOUT_ONLY_NOT_A_REAL_WAYBILL",
          status: "created",
          deliveredAt: 0,
        },
        events: shipmentEvents,
      } satisfies Shipment;
      await route.fulfill({ response, json: payload });
    });
    return async () => {
      await this.page.unroute(orderPattern);
      await this.page.unroute(shipmentPattern);
    };
  }

  async inspectEvents(orderNotes: string[], shipmentDescriptions: string[]) {
    const orderItems = this.item("order-events").locator(
      ".ant-timeline-item-content",
    );
    const shipmentItems = this.item("shipment-events").locator(
      ".ant-timeline-item-content",
    );
    await expect(orderItems).toHaveCount(orderNotes.length);
    await expect(shipmentItems).toHaveCount(shipmentDescriptions.length);
    for (const [index, note] of orderNotes.entries())
      await expect(orderItems.nth(index)).toContainText(note);
    for (const [index, description] of shipmentDescriptions.entries())
      await expect(shipmentItems.nth(index)).toContainText(description);
    const facts = await this.page.evaluate(() => {
      const rect = (element: Element) => {
        const r = element.getBoundingClientRect();
        return { left: r.left, top: r.top, right: r.right, bottom: r.bottom };
      };
      return ["shipment-events", "order-events"].map((name) => {
        const timeline = document.querySelector(
          `[data-testid="l3dp-h5-${name}"]`,
        )!;
        const first = timeline.querySelector(".ant-timeline-item-content");
        const previous =
          name === "shipment-events"
            ? document.querySelector(
                '[data-testid="l3dp-h5-shipment-summary"]',
              )!
            : timeline.closest(".ant-card")!.querySelector(".ant-card-head")!;
        const previousBox = rect(previous);
        if (!first)
          return { name, count: 0, previousBox, content: null, glyphs: [] };
        const glyphs: ReturnType<typeof rect>[] = [];
        const walker = document.createTreeWalker(first, NodeFilter.SHOW_TEXT);
        let node: Node | null;
        while ((node = walker.nextNode())) {
          if (!node.textContent?.trim()) continue;
          const range = document.createRange();
          range.selectNodeContents(node);
          for (const r of range.getClientRects())
            if (r.width && r.height)
              glyphs.push({
                left: r.left,
                top: r.top,
                right: r.right,
                bottom: r.bottom,
              });
        }
        const css = getComputedStyle(first);
        return {
          name,
          count: timeline.querySelectorAll(".ant-timeline-item").length,
          previousBox,
          content: rect(first),
          nativePosition: css.position,
          nativeTop: css.top,
          glyphs,
        };
      });
    });
    for (const fact of facts)
      for (const glyph of fact.glyphs)
        expect(
          glyph.top,
          `${fact.name}: the first event's actual glyph must not enter the preceding summary or title`,
        ).toBeGreaterThanOrEqual(fact.previousBox.bottom - 0.5);
    await this.bounds();
    return facts;
  }

  async inspectError(expectedMessage: string) {
    const alert = this.item("order-error");
    await expect(alert).toHaveText(expectedMessage);
    const result = await alert.evaluate((element) => {
      const box = element.getBoundingClientRect();
      const next = element.nextElementSibling!.getBoundingClientRect();
      return {
        alertBottom: box.bottom,
        nextTop: next.top,
        gap: next.top - box.bottom,
      };
    });
    expect(
      result.gap,
      "An error must not cover the next order-content region",
    ).toBeGreaterThanOrEqual(0);
    await this.bounds();
    return result;
  }

  async captureTimelines(filename: (name: string) => string) {
    for (const name of ["shipment-events", "order-events"] as const) {
      await this.item(name).locator("..").scrollIntoViewIfNeeded();
      await this.capture(filename(name));
    }
  }
}
