import type { Locator, Page, Route } from "@playwright/test";
import { expect } from "@playwright/test";
import {
  L3dpNavigationPage,
  l3dpPages,
  type L3dpSection,
} from "./L3dpNavigationPage";
import { L3dpVisualPage } from "./L3dpVisualPage";

export class L3dpPageContainerStatesPage {
  readonly nav: L3dpNavigationPage;
  readonly visual: L3dpVisualPage;
  constructor(readonly page: Page) {
    this.nav = new L3dpNavigationPage(page);
    this.visual = new L3dpVisualPage(page);
  }
  panel(section: L3dpSection) {
    return this.page.getByTestId(l3dpPages[section].panel);
  }
  async goto(section: L3dpSection) {
    await this.nav.goto(section);
  }
  async expandedSidebar() {
    const menu = this.page
      .locator("div.absolute.bottom-2.left-3.cursor-pointer")
      .first();
    const root = this.nav.root;
    if (
      (await root.boundingBox())!.x < 1 &&
      this.page.viewportSize()!.width >= 768
    ) {
      await this.page
        .locator("header")
        .first()
        .getByRole("button")
        .first()
        .click();
      await expect
        .poll(async () => (await root.boundingBox())?.x || 0)
        .toBeGreaterThan(1);
    }
    if ((await root.boundingBox())!.x < 200 && (await menu.isVisible()))
      await menu.click();
    if (this.page.viewportSize()!.width >= 768)
      await expect
        .poll(async () => (await root.boundingBox())?.x || 0, {
          message: "768及以上必须覆盖侧栏展开时较窄的真实内容区",
        })
        .toBeGreaterThanOrEqual(200);
  }
  async tab(name: string) {
    await this.page.getByRole("tab", { name, exact: true }).click();
    await expect(
      this.page.getByRole("tabpanel", { name, exact: true }),
    ).toBeVisible();
  }
  async expandFilters(scope: Locator) {
    const toggle = scope.getByText("展开", { exact: true });
    if (await toggle.isVisible()) {
      await toggle.click();
      await expect(scope.getByText("收起", { exact: true })).toBeVisible();
    }
  }
  async readProjection(pathname: string, data: unknown) {
    // A rendering-only read projection, never a fake write, permission result or business success.
    const matcher = (url: URL) => url.pathname === pathname;
    const handler = async (route: Route) => {
      if (route.request().method() !== "GET")
        throw new Error("UI projection may only intercept GET");
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          code: 0,
          message: "Rendering-only UI state projection",
          data,
        }),
      });
    };
    await this.page.route(matcher, handler);
    return async () => this.page.unroute(matcher, handler);
  }
  async expectRows(scope: Locator, count: number) {
    if (count === 0) {
      await expect(
        scope
          .locator(".vxe-table:visible")
          .first()
          .locator(".vxe-table--main-wrapper .vxe-body--row"),
      ).toHaveCount(0);
      await expect(
        scope.locator(".vxe-table--empty-content:visible").first(),
      ).toBeVisible();
    } else
      await expect(
        scope
          .locator(".vxe-table:visible")
          .first()
          .locator(".vxe-table--main-wrapper .vxe-body--row"),
      ).toHaveCount(count);
  }
  async inspect(scope: Locator, paged = true) {
    await this.visual.pageBounds(scope);
    await this.visual.controlsAligned(scope);
    const readings = await scope.evaluate((root) => {
      const visible = (e: Element) => {
        const b = e.getBoundingClientRect(),
          s = getComputedStyle(e);
        return (
          b.width > 0 &&
          b.height > 0 &&
          s.display !== "none" &&
          s.visibility !== "hidden"
        );
      };
      const box = (e: Element) => {
        const b = e.getBoundingClientRect();
        return {
          left: b.left,
          right: b.right,
          top: b.top,
          bottom: b.bottom,
          width: b.width,
          height: b.height,
        };
      };
      const groups = [];
      for (const selector of [".vxe-toolbar", ".vxe-pager", ".ant-tabs-nav"])
        for (const e of root.querySelectorAll(selector)) {
          if (!visible(e)) continue;
          const b = box(e),
            s = getComputedStyle(e),
            buttons = [
              ...e.querySelectorAll(
                "button,[role=tab],.vxe-pager--total,.vxe-pager--sizes",
              ),
            ]
              .filter(visible)
              .map(box);
          if (!buttons.length) continue;
          const top = Math.min(...buttons.map((x) => x.top)),
            bottom = Math.max(...buttons.map((x) => x.bottom));
          groups.push({
            selector,
            box: b,
            topGap:
              top -
              b.top -
              parseFloat(s.paddingTop) -
              parseFloat(s.borderTopWidth),
            bottomGap:
              b.bottom -
              bottom -
              parseFloat(s.paddingBottom) -
              parseFloat(s.borderBottomWidth),
          });
        }
      const labels = [...root.querySelectorAll("label[for]")]
        .filter(visible)
        .flatMap((label) => {
          const input = document.getElementById(label.getAttribute("for")!),
            control =
              input?.closest(".ant-select,.ant-input-number,.ant-picker") ||
              input;
          if (!control || !visible(control) || input?.tagName === "TEXTAREA")
            return [];
          const a = box(label),
            b = box(control);
          return [
            {
              label: label.textContent,
              centerDelta: (a.top + a.bottom - b.top - b.bottom) / 2,
            },
          ];
        });
      const textIssues: string[] = [];
      // Ellipsized horizontal text is intentional; its line box must still fit vertically in a full row.
      for (const row of root.querySelectorAll(
        ".vxe-table--main-wrapper .vxe-body--row:first-child",
      ))
        for (const cell of row.querySelectorAll(".vxe-body--column")) {
          if (!visible(cell) || cell.classList.contains("fixed--hidden"))
            continue;
          const bounds = box(cell),
            walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
          while (walker.nextNode()) {
            const n = walker.currentNode;
            if (!n.textContent?.trim() || !visible(n.parentElement!)) continue;
            const r = document.createRange();
            r.selectNodeContents(n);
            for (const line of r.getClientRects())
              if (
                line.height &&
                (line.top < bounds.top - 1 || line.bottom > bounds.bottom + 1)
              )
                textIssues.push(
                  `${n.textContent.slice(0, 35)} ${line.top}..${line.bottom} outside ${bounds.top}..${bounds.bottom}`,
                );
          }
        }
      return { groups, labels, textIssues };
    });
    for (const row of readings.groups) {
      expect(row.topGap, JSON.stringify(row)).toBeGreaterThanOrEqual(-1);
      expect(row.bottomGap, JSON.stringify(row)).toBeGreaterThanOrEqual(-1);
      expect(
        Math.abs(row.topGap - row.bottomGap),
        JSON.stringify(row),
      ).toBeLessThanOrEqual(2);
    }
    expect(
      readings.labels.filter((x) => Math.abs(x.centerDelta) > 4),
      "单行筛选标签与控件纵向居中",
    ).toEqual([]);
    expect(readings.textIssues, "固定行高不得裁切业务多行文本").toEqual([]);
    if (paged) await this.visual.paginationInsideCard(scope);
    return readings;
  }
  async pendingInset() {
    const panel = this.panel("overview");
    const state = await panel
      .getByRole("heading", { name: "当前待办", exact: true })
      .evaluate((heading) => {
        const section = heading.parentElement!,
          s = getComputedStyle(section),
          b = section.getBoundingClientRect();
        const group = [...section.children].find((e) => e !== heading)!,
          r = group.getBoundingClientRect();
        return {
          paddingBottom: parseFloat(s.paddingBottom),
          bottomInset: b.bottom - parseFloat(s.borderBottomWidth) - r.bottom,
          groupHeight: r.height,
        };
      });
    expect(
      state.bottomInset,
      "待办wrap末行仍保留外框原生底内边距",
    ).toBeGreaterThanOrEqual(state.paddingBottom - 1);
    expect(state.bottomInset).toBeLessThanOrEqual(state.paddingBottom + 1);
    return state;
  }
  async assertReadonly(section: L3dpSection) {
    const p = this.panel(section);
    await expect(
      p.locator(
        '[data-testid$="-add"],[data-testid*="-edit-"],[data-testid*="-delete-"],[data-testid^="l3dp-shop-more-"],[data-testid^="l3dp-settlement-pay-"],[data-testid="l3dp-generate-settlement"],[data-testid="l3dp-pricing-save"]',
      ),
    ).toHaveCount(0);
    if (section === "pricing")
      await expect(p.locator(".ant-descriptions")).toBeVisible();
  }
  async capture(filename: string) {
    await this.visual.capture(filename);
  }
}
