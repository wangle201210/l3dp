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

  async gridAlignment(scope: Locator, requireRows = true) {
    await this.controlsAligned(scope);
    const table = scope.locator(".vxe-table:visible").first();
    await expect(table).toBeVisible();
    if (requireRows)
      await expect(
        table.locator(".vxe-table--main-wrapper .vxe-body--row").first(),
      ).toBeVisible();
    const facts = await table.evaluate((element) => {
      const issues: string[] = [];
      const visible = (node: Element) => {
        const rect = node.getBoundingClientRect(),
          style = getComputedStyle(node);
        return (
          rect.width > 0 &&
          rect.height > 0 &&
          style.visibility !== "hidden" &&
          style.display !== "none"
        );
      };
      const rect = (node: Element) => {
        const value = node.getBoundingClientRect();
        return {
          left: value.left,
          right: value.right,
          top: value.top,
          bottom: value.bottom,
          width: value.width,
          height: value.height,
        };
      };
      const textRect = (node: Element) => {
        const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
        const boxes: DOMRect[] = [];
        let part: Node | null;
        while ((part = walker.nextNode())) {
          if (
            !part.textContent?.trim() ||
            !part.parentElement ||
            !visible(part.parentElement)
          )
            continue;
          const range = document.createRange();
          range.selectNodeContents(part);
          boxes.push(
            ...Array.from(range.getClientRects()).filter(
              (box) => box.width > 0 && box.height > 0,
            ),
          );
        }
        if (!boxes.length) return null;
        return {
          top: Math.min(...boxes.map((box) => box.top)),
          bottom: Math.max(...boxes.map((box) => box.bottom)),
        };
      };
      const alignment = (title: string) => {
        if (/状态|^操作$|^类型$/.test(title)) return "center";
        if (
          /金额|实付|佣金|收益|密度|克价|系数|数量|订单数|单价|小计|分成比例|消费记录|排产负载|评分|每件费用|克重|估重|重量/.test(
            title,
          )
        )
          return "right";
        if (/(编号|ID)$|^客户$/.test(title)) return "center";
        return "left";
      };
      const normalizeAlign = (value: string) =>
        value === "start" ? "left" : value === "end" ? "right" : value;
      const columns: Array<Record<string, unknown>> = [];
      for (const header of element.querySelectorAll(".vxe-header--column")) {
        if (!visible(header) || header.classList.contains("fixed--hidden"))
          continue;
        const columnId = header.getAttribute("colid");
        if (!columnId) continue;
        const title = (
          header.querySelector(".vxe-cell--title")?.textContent ||
          header.textContent ||
          ""
        ).trim();
        const expected = alignment(title);
        const headCell = header.querySelector(".vxe-cell") || header;
        const headAlign = normalizeAlign(getComputedStyle(headCell).textAlign);
        if (headAlign !== expected)
          issues.push(`${title}: header ${headAlign}, expected ${expected}`);
        const wrapper =
          header.closest(
            ".vxe-table--fixed-right-wrapper, .vxe-table--fixed-left-wrapper, .vxe-table--main-wrapper",
          ) || element;
        const body = Array.from(
          wrapper.querySelectorAll(`.vxe-body--column[colid="${columnId}"]`),
        ).find(visible);
        const headerBox = rect(header);
        if (!body) {
          columns.push({
            title,
            expected,
            headAlign,
            header: headerBox,
            empty: true,
          });
          continue;
        }
        const bodyBox = rect(body),
          cell = body.querySelector(".vxe-cell") || body;
        const cellBox = rect(cell),
          bodyAlign = normalizeAlign(getComputedStyle(cell).textAlign);
        if (bodyAlign !== expected || bodyAlign !== headAlign)
          issues.push(
            `${title}: body ${bodyAlign}, header ${headAlign}, expected ${expected}`,
          );
        if (
          Math.abs(headerBox.left - bodyBox.left) > 1 ||
          Math.abs(headerBox.width - bodyBox.width) > 1
        )
          issues.push(
            `${title}: header/body column edges differ ${JSON.stringify({ header: headerBox, body: bodyBox })}`,
          );
        const verticalAlign = getComputedStyle(body).verticalAlign;
        if (verticalAlign !== "middle")
          issues.push(`${title}: vertical-align ${verticalAlign}`);
        const text = textRect(cell);
        if (text) {
          if (
            text.top < Math.max(cellBox.top, bodyBox.top) - 1 ||
            text.bottom > Math.min(cellBox.bottom, bodyBox.bottom) + 1
          )
            issues.push(
              `${title}: multiline text is clipped ${JSON.stringify({ text, cell: cellBox, body: bodyBox })}`,
            );
          if (
            Math.abs(
              (text.top + text.bottom - bodyBox.top - bodyBox.bottom) / 2,
            ) > 4
          )
            issues.push(
              `${title}: text is not vertically centered ${JSON.stringify({ text, body: bodyBox })}`,
            );
        }
        const buttons =
          title === "操作"
            ? Array.from(body.querySelectorAll("button"))
                .filter(visible)
                .map(rect)
            : [];
        for (const button of buttons)
          if (
            button.left < bodyBox.left + 4 ||
            button.right > bodyBox.right - 4 ||
            button.top < bodyBox.top - 1 ||
            button.bottom > bodyBox.bottom + 1
          )
            issues.push(
              `${title}: action escapes its column ${JSON.stringify({ button, body: bodyBox })}`,
            );
        for (let index = 1; index < buttons.length; index++)
          if (buttons[index]!.left - buttons[index - 1]!.right < 7)
            issues.push(
              `${title}: adjacent actions have less than 8px spacing ${JSON.stringify(buttons)}`,
            );
        columns.push({
          title,
          expected,
          headAlign,
          bodyAlign,
          verticalAlign,
          header: headerBox,
          body: bodyBox,
          cell: cellBox,
          text,
          buttons,
        });
      }
      return { classes: element.className, columns, issues };
    });
    expect(facts.columns.length, "表格必须实际存在可检查的列").toBeGreaterThan(
      0,
    );
    expect(
      facts.issues,
      "表头与单元格应同向对齐、列边界一致、垂直居中且无裁切或操作重叠",
    ).toEqual([]);
    return facts;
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
    await this.controlsAligned(dialog);
    return box;
  }

  async controlsAligned(scope: Locator) {
    const measurements = await scope
      .locator("button:visible")
      .evaluateAll((buttons) =>
        buttons.flatMap((button) => {
          const rect = button.getBoundingClientRect();
          if (!rect.width || !rect.height) return [];
          const walker = document.createTreeWalker(
            button,
            NodeFilter.SHOW_TEXT,
          );
          const lines: DOMRect[] = [];
          while (walker.nextNode()) {
            const node = walker.currentNode;
            if (!node.textContent?.trim()) continue;
            const parent = node.parentElement!;
            if (!parent.getBoundingClientRect().height) continue;
            const range = document.createRange();
            range.selectNodeContents(node);
            const line = range.getBoundingClientRect();
            if (line.height && line.width) lines.push(line);
          }
          if (!lines.length) return [];
          const top = Math.min(...lines.map((line) => line.top)),
            bottom = Math.max(...lines.map((line) => line.bottom));
          return [
            {
              text: button.textContent?.trim(),
              height: rect.height,
              centerDelta: (top + bottom - rect.top - rect.bottom) / 2,
              clipped: top < rect.top - 1 || bottom > rect.bottom + 1,
            },
          ];
        }),
      );
    expect(
      measurements.filter(
        (item) => Math.abs(item.centerDelta) > 2.5 || item.clipped,
      ),
      "按钮文字应在组件原生尺寸内垂直居中，不能靠全局固定行高修正或裁切文字",
    ).toEqual([]);
    return measurements;
  }

  async paginationInsideCard(scope: Locator) {
    const pager = scope.locator(".vxe-pager:visible").first();
    const grid = scope.locator(".l3dp-grid:visible").first();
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
    const numberRows = await pager
      .locator(".vxe-pager--num-btn:visible")
      .evaluateAll((buttons) =>
        buttons.map((button) => button.getBoundingClientRect().top),
      );
    if (numberRows.length > 1)
      expect(
        Math.max(...numberRows) - Math.min(...numberRows),
        "分页数字组不可单独折为两行",
      ).toBeLessThanOrEqual(1);
    return { pager: pagerBox, grid: gridBox, numberRows };
  }

  async availableHeight(scope: Locator) {
    const grid = scope.locator(".l3dp-grid:visible").first();
    await expect(grid).toBeVisible();
    const measure = () =>
      grid.evaluate((element) => {
        const box = (node: Element) => {
          const rect = node.getBoundingClientRect();
          return {
            top: rect.top,
            bottom: rect.bottom,
            height: rect.height,
            width: rect.width,
          };
        };
        let pageContent: HTMLElement | null = element.parentElement;
        while (
          pageContent &&
          !pageContent.style.height.includes("--vben-content-height")
        )
          pageContent = pageContent.parentElement;
        const table = element.querySelector(".vxe-table")!;
        const body = element.querySelector(
          ".vxe-table--main-wrapper .vxe-table--body-wrapper",
        )!;
        const pager = element.querySelector(".vxe-pager")!;
        const content = pageContent ? box(pageContent) : null;
        return {
          viewport: { width: innerWidth, height: innerHeight },
          grid: box(element),
          table: box(table),
          body: box(body),
          pager: box(pager),
          content,
          contentPaddingBottom: pageContent
            ? Number.parseFloat(getComputedStyle(pageContent).paddingBottom)
            : 0,
        };
      });
    await expect
      .poll(
        async () => {
          const result = await measure();
          if (!result.content)
            return "missing framework Page auto-content-height";
          const availableBottom =
            result.content.bottom - result.contentPaddingBottom;
          const gap = availableBottom - result.grid.bottom;
          if (gap < -1 || gap > 32) return JSON.stringify({ gap, ...result });
          if (
            result.content.bottom < result.viewport.height - 80 ||
            result.content.bottom > result.viewport.height + 1
          )
            return JSON.stringify({
              issue: "Page content must follow viewport height",
              ...result,
            });
          return "fills-available-height";
        },
        { message: "主表应伸展至框架页面内容底部，不保留固定高度的大块空白" },
      )
      .toBe("fills-available-height");
    await this.paginationInsideCard(scope);
    const stability = await grid.evaluate(async (element) => {
      const heights: number[] = [];
      for (let index = 0; index < 3; index++) {
        for (let frame = 0; frame < 6; frame++)
          await new Promise<void>((resolve) =>
            requestAnimationFrame(() => resolve()),
          );
        heights.push(element.getBoundingClientRect().height);
      }
      return heights;
    });
    expect(
      Math.max(...stability) - Math.min(...stability),
      "高度变化完成后不应持续增长或振荡",
    ).toBeLessThanOrEqual(1);
    return { ...(await measure()), stability };
  }

  async viewportHeightSeries(
    scope: Locator,
    screenshotPrefix: string,
    orderRows = false,
  ) {
    const readings = [];
    for (const size of [
      { width: 1440, height: 960 },
      { width: 1440, height: 1200 },
      { width: 1440, height: 720 },
      { width: 1280, height: 720 },
      { width: 1440, height: 960 },
    ]) {
      // Keep the same mounted table: height-only resize must update without route reload.
      await this.page.setViewportSize(size);
      const reading = await this.availableHeight(scope);
      await this.pageBounds(scope);
      if (orderRows) await this.orderRowsReadable(scope);
      await this.gridAlignment(scope);
      readings.push(reading);
      await this.capture(
        `${screenshotPrefix}-${size.width}x${size.height}.png`,
      );
    }
    expect(
      readings[1]!.body.height - readings[0]!.body.height,
      "窗口加高240px后表体应使用新增空间",
    ).toBeGreaterThanOrEqual(200);
    expect(
      readings[0]!.body.height - readings[2]!.body.height,
      "窗口降低240px后表体应收缩，分页仍可见",
    ).toBeGreaterThanOrEqual(200);
    expect(
      Math.abs(readings[4]!.grid.height - readings[0]!.grid.height),
      "恢复原窗口尺寸后高度不累加",
    ).toBeLessThanOrEqual(1);
    return readings;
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
