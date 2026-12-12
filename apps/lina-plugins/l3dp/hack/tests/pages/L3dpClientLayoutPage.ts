import { expect, type Page } from "@playwright/test";
import { L3dpClientAlignmentPage } from "./L3dpClientAlignmentPage";

export class L3dpClientLayoutPage extends L3dpClientAlignmentPage {
  readonly sandboxDiagnostics: Array<{ text: string; url: string }> = [];

  constructor(page: Page, origin?: string) {
    super(page, origin);
    page.on("console", (entry) => {
      const text = entry.text(),
        url = entry.location().url;
      if (
        entry.type() === "error" &&
        text ===
          "Blocked script execution in 'about:srcdoc' because the document's frame is sandboxed and the 'allow-scripts' permission is not set."
      ) {
        this.sandboxDiagnostics.push({ text, url });
        // Chromium may leave the event location empty after a sandboxed frame closes.
        // Classify only the exact rejection text; sandbox/CSP and both sentinel
        // non-execution checks below still prove the rejected script never ran.
        // All unrelated console/page errors retain the zero-error assertion.
        const index = this.browserErrors.lastIndexOf(text);
        if (index >= 0) this.browserErrors.splice(index, 1);
      }
    });
  }

  async sandboxedNotice(marker: string, content: string) {
    const iframe = this.page.locator("iframe.notice-body");
    await expect(iframe).toHaveAttribute("sandbox", "");
    const frame = this.page.frameLocator("iframe.notice-body");
    await expect(frame.getByText(content, { exact: true })).toBeVisible();
    await expect(
      frame.locator('meta[http-equiv="Content-Security-Policy"]'),
    ).toHaveAttribute(
      "content",
      "default-src 'none'; img-src https: http: data:; style-src 'unsafe-inline'",
    );
    expect(
      await this.page.evaluate((key) => Reflect.get(window, key), marker),
      "An untrusted notice cannot execute in the parent window",
    ).toBeUndefined();
    expect(
      await frame.locator("body").evaluate((body, key) => {
        return Reflect.get(body.ownerDocument.defaultView!, key);
      }, marker),
      "An untrusted notice cannot execute even inside its sandbox",
    ).toBeUndefined();
    return { sandbox: "", parentExecuted: false, frameExecuted: false };
  }

  async reselectDuringHistoryRefresh(pathname: string, modelId: number) {
    const selection = this.item(`model-${modelId}`).getByRole("checkbox");
    await selection.uncheck();
    const history = await this.holdRequest(pathname, "GET");
    const recent = (url: URL) =>
      url.pathname === pathname && !url.searchParams.has("ids[]");
    try {
      // Use the empty second page to put both real uploads outside the recent list.
      await this.page.route(
        recent,
        (route) => {
          const url = new URL(route.request().url());
          url.searchParams.set("page", "2");
          return route.continue({ url: url.href });
        },
        { times: 1 },
      );
      await this.page.getByRole("button", { name: "刷新状态" }).click();
      await history.waitUntilHeld();
      await selection.check();
    } finally {
      await history.release();
      await this.page.unroute(recent);
    }
  }

  async applyMaterialToAll(materialName: string, ids: number[]) {
    await this.item("batch-open").click();
    for (const id of ids)
      await expect(this.item(`batch-model-${id}`)).toBeChecked();
    await this.item("batch-replace").click();
    await this.page
      .locator(".ant-select-dropdown:visible .ant-select-item-option")
      .filter({ hasText: materialName })
      .click();
    await this.item("batch-apply").click();
    for (const id of ids)
      await expect(this.item(`material-${id}`)).toContainText(materialName);
  }

  override async selectMaterial(modelId: number, materialName: string) {
    await super.selectMaterial(modelId, materialName);
    await expect(this.page.locator(".ant-select-dropdown:visible")).toHaveCount(
      0,
    );
  }

  async readableRecords() {
    const drawer = this.page.locator(".ant-drawer-content:visible").last();
    const scope = (await drawer.count()) ? drawer : this.page;
    const records = scope
      .locator(".record-list .ant-list-item")
      .filter({ visible: true });
    await expect(
      records.first(),
      "Wait for the real populated list after its owner request completes",
    ).toBeVisible();
    if (await drawer.count())
      await drawer.evaluate(async (element) => {
        const container = element.closest(".ant-drawer") || element;
        await Promise.all(
          container
            .getAnimations({ subtree: true })
            .filter(
              (animation) =>
                animation.playState === "running" &&
                animation.effect?.getComputedTiming().iterations !== Infinity,
            )
            .map((animation) => animation.finished.catch(() => undefined)),
        );
      });
    const rows = await records.evaluateAll((elements) => {
      const rect = (element: Element) => {
        const r = element.getBoundingClientRect();
        return {
          left: r.left,
          top: r.top,
          right: r.right,
          bottom: r.bottom,
          width: r.width,
          height: r.height,
        };
      };
      return elements.map((element) => {
        const meta = element.querySelector(".ant-list-item-meta-content")!;
        const actions = element.querySelector(".ant-list-item-action")!;
        const text: ReturnType<typeof rect>[] = [];
        const walker = document.createTreeWalker(meta, NodeFilter.SHOW_TEXT);
        let node: Node | null;
        while ((node = walker.nextNode())) {
          if (!node.textContent?.trim()) continue;
          const range = document.createRange();
          range.selectNodeContents(node);
          for (const r of range.getClientRects())
            if (r.width && r.height)
              text.push({
                left: r.left,
                top: r.top,
                right: r.right,
                bottom: r.bottom,
                width: r.width,
                height: r.height,
              });
        }
        const action = rect(actions),
          content = rect(meta),
          row = rect(element);
        return {
          row,
          content,
          action,
          text,
          actionButtons: [...actions.querySelectorAll("button")].map(rect),
          overlaps: text.filter(
            (r) =>
              r.left < action.right - 0.5 &&
              r.right > action.left + 0.5 &&
              r.top < action.bottom - 0.5 &&
              r.bottom > action.top + 0.5,
          ),
          clipped: text.filter(
            (r) => r.left < content.left - 1 || r.right > content.right + 1,
          ),
        };
      });
    });
    expect(
      rows.length,
      "The real populated list must be measured",
    ).toBeGreaterThan(0);
    for (const row of rows) {
      expect(
        row.content.width,
        "Metadata needs a readable text column",
      ).toBeGreaterThanOrEqual(160);
      expect(row.overlaps, "Actions must not cover any rendered text").toEqual(
        [],
      );
      expect(
        row.clipped,
        "Wrapping must preserve the full rendered text",
      ).toEqual([]);
      expect(row.action.left).toBeGreaterThanOrEqual(row.row.left - 1);
      expect(row.action.right).toBeLessThanOrEqual(row.row.right + 1);
      for (const button of row.actionButtons)
        expect(
          Math.abs(
            (button.top + button.bottom - row.action.top - row.action.bottom) /
              2,
          ),
          "Native action buttons must be centered in their own action row",
        ).toBeLessThanOrEqual(2);
    }
    return rows;
  }

  async readableProfile() {
    const result = await this.page
      .locator(".profile-banner")
      .evaluate((banner) => {
        const b = banner.getBoundingClientRect(),
          avatar = banner.querySelector(".ant-avatar")!.getBoundingClientRect(),
          name = banner.querySelector("h2")!;
        const range = document.createRange();
        range.selectNodeContents(name);
        return {
          width: avatar.width,
          height: avatar.height,
          nameFits: [...range.getClientRects()].every(
            (r) => r.left >= b.left && r.right <= b.right,
          ),
        };
      });
    expect(
      result.width,
      "Long text cannot collapse the native avatar",
    ).toBeGreaterThan(24);
    expect(Math.abs(result.width - result.height)).toBeLessThanOrEqual(0.5);
    expect(
      result.nameFits,
      "The full nickname must reflow inside its banner",
    ).toBe(true);
    return result;
  }

  async readableAddressInputs() {
    const inputs = await this.page
      .getByRole("dialog")
      .filter({ visible: true })
      .locator('input[data-testid^="l3dp-h5-address-"]:not([type="checkbox"])')
      .evaluateAll((elements) =>
        elements.map((element) => {
          const input = element as HTMLInputElement,
            css = getComputedStyle(input),
            context = document.createElement("canvas").getContext("2d")!;
          context.font = css.font;
          return {
            testId: input.getAttribute("data-testid"),
            value: input.value,
            available:
              input.clientWidth -
              Number.parseFloat(css.paddingLeft) -
              Number.parseFloat(css.paddingRight),
            required: context.measureText(input.value).width,
          };
        }),
      );
    expect(
      inputs.some((input) => input.testId === "l3dp-h5-address-phone"),
    ).toBe(true);
    for (const input of inputs)
      expect(
        input.available + 0.5,
        `${input.testId}: ordinary phone and region values must fit without horizontal input scrolling`,
      ).toBeGreaterThanOrEqual(input.required);
    return inputs;
  }

  async readableDialogTitle() {
    const result = await this.page
      .getByRole("dialog")
      .filter({ visible: true })
      .evaluate((dialog) => {
        const title = dialog.querySelector(".ant-modal-title")!,
          close = dialog.querySelector('button[aria-label="Close"] svg')!,
          closeBox = close.getBoundingClientRect(),
          titleBox = title.getBoundingClientRect(),
          walker = document.createTreeWalker(title, NodeFilter.SHOW_TEXT);
        const overlaps: string[] = [],
          clipped: string[] = [];
        let node: Node | null;
        while ((node = walker.nextNode())) {
          const range = document.createRange();
          range.selectNodeContents(node);
          for (const r of range.getClientRects()) {
            if (
              r.left < closeBox.right &&
              r.right > closeBox.left &&
              r.top < closeBox.bottom &&
              r.bottom > closeBox.top
            )
              overlaps.push(node.textContent || "");
            if (r.left < titleBox.left - 1 || r.right > titleBox.right + 1)
              clipped.push(node.textContent || "");
          }
        }
        return { overlaps, clipped };
      });
    expect(result.overlaps, "The close icon must not cover the title").toEqual(
      [],
    );
    expect(result.clipped, "The full title must stay readable").toEqual([]);
    return result;
  }

  async readableSummaries() {
    const rows = await this.page
      .locator(".summary-line")
      .evaluateAll((elements) =>
        elements.map((element) => {
          const box = element.getBoundingClientRect(),
            range = document.createRange();
          range.selectNodeContents(element);
          return {
            fits: [...range.getClientRects()].every(
              (r) => r.left >= box.left - 1 && r.right <= box.right + 1,
            ),
            amount: element
              .querySelector(":scope > strong")
              ?.textContent?.trim(),
          };
        }),
      );
    expect(
      rows,
      "Two distinct models must reach the real quotation",
    ).toHaveLength(2);
    for (const row of rows) {
      expect(row.fits, "Names and prices must stay in their summary row").toBe(
        true,
      );
      expect(row.amount).toMatch(/^¥\d+\.\d{2}$/);
    }
    return rows;
  }

  async captureBottom(filename: string) {
    const modal = this.page.locator(".ant-modal-wrap:visible").last();
    if (await modal.count()) {
      await modal.evaluate((element) => {
        element.scrollTop = element.scrollHeight;
      });
      await this.capture(filename);
      await modal.evaluate((element) => {
        element.scrollTop = 0;
      });
      return;
    }
    const drawer = this.page.locator(".ant-drawer-body:visible").last();
    if (await drawer.count()) {
      await drawer.evaluate((element) => {
        element.scrollTop = element.scrollHeight;
      });
      await this.capture(filename);
      await drawer.evaluate((element) => {
        element.scrollTop = 0;
      });
      return;
    }
    await this.page.evaluate(() =>
      scrollTo(0, document.documentElement.scrollHeight),
    );
    await this.capture(filename);
    await this.page.evaluate(() => scrollTo(0, 0));
  }
}
