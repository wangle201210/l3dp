import type { Locator, Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { MainLayout } from "@host-tests/pages/MainLayout";
import { waitForDialogReady } from "@host-tests/support/ui";

import type { L3dpSection } from "./L3dpNavigationPage";
import { L3dpNavigationPage } from "./L3dpNavigationPage";

export class L3dpVisualPage {
  constructor(readonly page: Page) {}

  get root() {
    return new L3dpNavigationPage(this.page).root;
  }
  async goto(section: L3dpSection = "orders") {
    await new L3dpNavigationPage(this.page).goto(section);
  }
  async concise(section: L3dpSection) {
    return new L3dpNavigationPage(this.page).concise(section);
  }
  async statistic(testId: string, expectedValue: string) {
    await new L3dpNavigationPage(this.page).statistic(testId, expectedValue);
  }

  async theme(mode: "light" | "dark") {
    await new MainLayout(this.page).prepareThemeModeWithoutAnimation(mode);
  }

  async capture(filename: string) {
    await expect(
      this.page
        .locator(".ant-message-notice")
        .filter({ hasText: "加载菜单中" }),
    ).toHaveCount(0);
    await this.page.screenshot({
      path: filename,
      fullPage: false,
      animations: "disabled",
    });
  }

  async pageBounds(scope: Locator) {
    const dimensions = await this.page.evaluate(() => ({
      viewport: innerWidth,
      root: document.documentElement.scrollWidth,
      body: document.body.scrollWidth,
    }));
    expect(
      dimensions.root,
      "页面根节点不可产生横向滚动；表格内部可以横滚",
    ).toBeLessThanOrEqual(dimensions.viewport + 1);
    expect(dimensions.body, "页面body不可横向溢出").toBeLessThanOrEqual(
      dimensions.viewport + 1,
    );
    const bounds = await scope.boundingBox();
    expect(bounds).not.toBeNull();
    expect(bounds!.x).toBeGreaterThanOrEqual(0);
    expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(
      dimensions.viewport + 1,
    );
    return { ...dimensions, scope: bounds };
  }

  async openByID(testID: string) {
    await this.page.getByTestId(testID).filter({ visible: true }).click();
    const dialog = await waitForDialogReady(
      this.page.getByRole("dialog").last(),
    );
    const titleID = await dialog.getAttribute("aria-labelledby");
    return this.page.locator(`[role="dialog"][aria-labelledby="${titleID}"]`);
  }

  async openButton(name: string) {
    await this.page
      .getByRole("dialog")
      .last()
      .getByRole("button", { name, exact: true })
      .click();
    const dialog = await waitForDialogReady(
      this.page.getByRole("dialog").last(),
    );
    const titleID = await dialog.getAttribute("aria-labelledby");
    return this.page.locator(`[role="dialog"][aria-labelledby="${titleID}"]`);
  }

  async modalBounds(dialog: Locator) {
    const viewport = this.page.viewportSize()!;
    await expect
      .poll(
        async () => {
          const position = await dialog.boundingBox();
          return (
            !!position &&
            position.x >= 0 &&
            position.y >= 0 &&
            position.x + position.width <= viewport.width + 1 &&
            position.y + position.height <= viewport.height + 1
          );
        },
        { message: "弹窗动画结束后必须完整位于视口内，长内容在内部滚动" },
      )
      .toBe(true);
    const box = await dialog.boundingBox();
    const escapedInputs = await dialog
      .locator("input, textarea, select")
      .evaluateAll((elements) =>
        elements.flatMap((element) => {
          const rect = element.getBoundingClientRect();
          if (
            !rect.width ||
            !rect.height ||
            getComputedStyle(element).opacity === "0"
          )
            return [];
          return rect.left < 0 || rect.right > innerWidth + 1
            ? [{ id: element.id, left: rect.left, right: rect.right }]
            : [];
        }),
      );
    expect(escapedInputs, "表单控件不可横向超出弹窗视口").toEqual([]);
    return box;
  }

  async paginationInsideCard(scope: Locator) {
    const pager = scope.locator(".vxe-pager:visible").first();
    const grid = scope.locator(".l3dp-grid").first();
    await expect(pager).toBeVisible();
    await expect
      .poll(
        async () => {
          const pageBox = await pager.boundingBox(),
            gridBox = await grid.boundingBox();
          return (
            !!pageBox &&
            !!gridBox &&
            pageBox.height >= 28 &&
            pageBox.y >= gridBox.y - 1 &&
            pageBox.y + pageBox.height <= gridBox.y + gridBox.height + 1
          );
        },
        { message: "分页必须完整位于所属固定高度表格卡片内，不可只露页码顶边" },
      )
      .toBe(true);
    const pagerBox = await pager.boundingBox(),
      gridBox = await grid.boundingBox();
    return { pager: pagerBox, grid: gridBox };
  }

  async filterToggleLayout(scope: Locator, expandedScreenshot: string) {
    const toggle = scope
      .locator(".vxe-grid--form-wrapper")
      .getByText(/^(收起|展开)$/)
      .filter({ visible: true })
      .first();
    await expect(
      toggle,
      "窄屏使用真实筛选展开收起入口，不能跳过该交互",
    ).toBeVisible();
    const frames: Array<Record<string, unknown>> = [];
    for (let index = 0; index < 2; index++) {
      await toggle.click();
      await this.paginationInsideCard(scope);
      const heights = await scope
        .locator(".vxe-table:visible")
        .first()
        .evaluate(async (element) => {
          const result: number[] = [];
          for (let sample = 0; sample < 3; sample++) {
            for (let frame = 0; frame < 6; frame++)
              await new Promise<void>((resolve) =>
                requestAnimationFrame(() => resolve()),
              );
            result.push(element.getBoundingClientRect().height);
          }
          return result;
        });
      expect(
        Math.max(...heights) - Math.min(...heights),
        "筛选展开收起后的表体不得持续增长或振荡",
      ).toBeLessThanOrEqual(1);
      const grid = await scope.locator(".l3dp-grid").first().boundingBox();
      expect(grid).not.toBeNull();
      expect(Math.max(...heights)).toBeLessThanOrEqual(grid!.height);
      frames.push({
        index,
        heights,
        orderContent: await this.orderRowsReadable(scope),
        ...(await this.paginationInsideCard(scope)),
      });
      if ((await toggle.textContent())?.trim() === "收起")
        await this.capture(expandedScreenshot);
    }
    return { toggleAvailable: true, frames };
  }

  async orderRowsReadable(scope: Locator) {
    const rows = scope.locator(
      ".vxe-table--main-wrapper .vxe-table--body-wrapper .vxe-body--row",
    );
    const first = rows.first();
    await expect(first).toBeVisible();
    const number = first.getByTestId("l3dp-order-number");
    const summary = first.getByTestId("l3dp-order-line-summary");
    await expect(number).toBeVisible();
    await expect(summary).toBeVisible();
    const measure = () =>
      number.evaluate((element) => {
        const column = element.closest(".vxe-body--column")!;
        const cell = element.closest(".vxe-cell")!;
        const body = element.closest(".vxe-table--body-wrapper")!;
        const row = element.closest(".vxe-body--row")!;
        const rect = (node: Element) => {
          const box = node.getBoundingClientRect();
          return { top: box.top, bottom: box.bottom, height: box.height };
        };
        return {
          column: rect(column),
          cell: rect(cell),
          body: rect(body),
          row: rect(row),
          lines: [
            ...cell.querySelectorAll("[data-testid], .l3dp-cell-meta"),
          ].map(rect),
        };
      });
    await expect
      .poll(
        async () => {
          const facts = await measure();
          const top = Math.max(facts.column.top, facts.cell.top);
          const bottom = Math.min(facts.column.bottom, facts.cell.bottom);
          const readable =
            facts.lines.length >= 3 &&
            facts.lines.every(
              (line) => line.top >= top - 1 && line.bottom <= bottom + 1,
            ) &&
            facts.body.height >= facts.row.height - 1 &&
            facts.row.top >= facts.body.top - 1 &&
            facts.row.bottom <= facts.body.bottom + 1;
          return readable ? "readable" : JSON.stringify(facts);
        },
        {
          message:
            "订单号、下单时间与数量克重三行须完整可读，展开筛选后表体仍须容纳至少一条完整订单",
        },
      )
      .toBe("readable");
    return measure();
  }

  async firstScreenCell(scope: Locator, className: string, text: string) {
    const cell = scope
      .locator(`.vxe-table--main-wrapper .${className}`)
      .filter({ hasText: text, visible: true })
      .first();
    await expect(cell).toBeVisible();
    const box = await cell.boundingBox();
    const viewport = await scope
      .locator(".vxe-table--viewport-wrapper")
      .first()
      .boundingBox();
    const fixed = scope
      .locator(".vxe-table--fixed-right-wrapper:visible")
      .first();
    const fixedBox = (await fixed.count()) ? await fixed.boundingBox() : null;
    expect(box).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(box!.x, "关键金额或状态不可在左侧被裁切").toBeGreaterThanOrEqual(
      viewport!.x - 1,
    );
    expect(
      box!.x + box!.width,
      "关键金额或状态不可被固定操作列覆盖，也不应依赖横滚",
    ).toBeLessThanOrEqual((fixedBox?.x ?? viewport!.x + viewport!.width) + 1);
    return {
      text,
      box,
      availableRight: fixedBox?.x ?? viewport!.x + viewport!.width,
    };
  }

  async close(dialog = this.page.getByRole("dialog").last()) {
    await dialog.getByRole("button", { name: /取\s*消/ }).click();
    await expect(dialog).toBeHidden();
  }
}
