import type { Page, Route } from "@playwright/test";
import { expect } from "@playwright/test";
import { L3dpClientPage } from "./l3dp-client";

export interface ControlAlignment {
  name: string;
  testId: string;
  classes: string;
  disabled: boolean;
  loading: boolean;
  nativeClose: boolean;
  icons: number;
  lines: number;
  stacked: boolean;
  height: number;
  fontSize: number;
  lineHeight: number;
  paddingTop: number;
  paddingBottom: number;
  textOffset: number | null;
  contentOffset: number;
  topSpace: number;
  bottomSpace: number;
  clipped: boolean;
}
export interface AlignmentScene {
  name: string;
  width: number;
  controls: ControlAlignment[];
  problems: string[];
}

// This POM measures rendered native content, without prescribing flex, token values or one common control height.
export class L3dpClientAlignmentPage extends L3dpClientPage {
  constructor(page: Page, origin?: string) {
    super(page, origin);
  }
  // Desktop navigation has native labelled buttons; mobile and service actions retain their own test IDs.
  override async nav(route: string) {
    const visible = this.item(`nav-${route}`).filter({ visible: true }).last();
    if (await visible.count()) await visible.click();
    else {
      const names: Record<string, string> = {
        home: "首页",
        quote: "在线打印",
        orders: "订单",
        mine: "我的",
      };
      expect(
        names[route],
        `A real navigation entry must exist for ${route}`,
      ).toBeTruthy();
      await this.page
        .getByRole("navigation", { name: "主导航", exact: true })
        .getByRole("button", { name: names[route], exact: true })
        .click();
    }
    if (route === "quote")
      await expect(
        this.item("page-quote").or(this.item("registration-state")),
      ).toBeVisible();
    else await expect(this.item(`page-${route}`)).toBeVisible();
  }
  async openLogin() {
    await this.page
      .getByRole("button", { name: "登录 / 注册", exact: true })
      .click();
    await expect(this.item("login-username")).toBeVisible();
  }
  async openAddressForm() {
    await this.item("address-add").click();
    await expect(this.item("address-save")).toBeVisible();
  }
  async openSupportForm() {
    await this.item("support-new").click();
    await expect(this.item("support-create")).toBeVisible();
  }
  async beginLogin(username: string, password: string) {
    await this.item("login-username").fill(username);
    await this.item("login-password").fill(password);
    await this.item("login-submit").click();
  }
  async agreeToRegistration() {
    await this.page
      .getByRole("checkbox", { name: /我确认开通打印服务/ })
      .check();
    await this.item("registration-confirm").click();
    await expect(this.item("model-input")).toBeVisible();
  }
  // Pause the real request only to make a transient loading state observable; release always continues to the actual backend.
  async holdRequest(pathname: string, method = "POST") {
    let resume!: () => void;
    let finished!: () => void;
    let seen = false;
    const gate = new Promise<void>((resolve) => (resume = resolve));
    const handled = new Promise<void>((resolve) => (finished = resolve));
    const pattern = (url: URL) => url.pathname === pathname;
    const handler = async (route: Route) => {
      if (route.request().method() !== method) return route.continue();
      seen = true;
      await gate;
      try {
        await route.continue();
      } finally {
        finished();
      }
    };
    await this.page.route(pattern, handler);
    return {
      waitUntilHeld: async () => {
        await expect
          .poll(() => seen, {
            timeout: 15000,
            message: `Real ${method} ${pathname} must enter loading`,
          })
          .toBe(true);
      },
      release: async () => {
        resume();
        if (seen) await handled;
        await this.page.unroute(pattern, handler);
      },
    };
  }
  async checkHomeServices() {
    const banner = this.page.locator(".home-hero");
    await expect(banner).toBeVisible();
    const ready = await banner.evaluate(async (node) => {
      const url = getComputedStyle(node).backgroundImage.match(
        /url\(["']?(.+?)["']?\)/,
      )?.[1];
      if (!url) return false;
      const image = new Image();
      image.src = url;
      await image.decode();
      return image.naturalWidth > 0;
    });
    expect(ready).toBe(true);
    for (const route of ["quote", "orders", "address", "support"]) {
      const link = this.item(`home-quick-${route}`);
      await expect(link).toBeVisible();
      await expect(link).toHaveAttribute("href", `#/${route}`);
    }
  }
  // A native Card must contain its actual body; no fixed card height is prescribed.
  async materialCards() {
    const cards = this.page.locator(".home-material-card");
    await expect(cards.first()).toBeVisible();
    await cards
      .first()
      .evaluate((card) => card.scrollIntoView({ block: "center" }));
    return cards.evaluateAll((nodes) =>
      nodes.map((card) => {
        const box = card.getBoundingClientRect();
        const column = card.closest(".ant-col")!.getBoundingClientRect();
        const body = card
          .querySelector(".ant-card-body")
          ?.getBoundingClientRect();
        return {
          width: box.width,
          height: box.height,
          fillsRow: Math.abs(box.bottom - column.bottom) <= 1,
          bodyWidth: body?.width || 0,
          bodyHeight: body?.height || 0,
          contained:
            !!body &&
            body.left >= box.left - 1 &&
            body.right <= box.right + 1 &&
            body.top >= box.top - 1 &&
            body.bottom <= box.bottom + 1,
        };
      }),
    );
  }
  async inspect(
    name: string,
    width: number,
    target?: string,
  ): Promise<AlignmentScene> {
    if (target) {
      await expect(this.item(target)).toBeVisible();
      await this.item(target).scrollIntoViewIfNeeded();
    }
    await this.page.evaluate(async () => {
      await document.fonts.ready;
      await Promise.all(
        document
          .getAnimations()
          .filter((animation) => {
            const timing = animation.effect?.getComputedTiming();
            return timing && timing.iterations !== Infinity;
          })
          .map((animation) => animation.finished.catch(() => undefined)),
      );
      await new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      );
    });
    const controls = await this.page
      .locator("button, a.ant-btn")
      .evaluateAll((buttons) => {
        const visible = (element: Element) => {
          const css = getComputedStyle(element);
          const box = element.getBoundingClientRect();
          return (
            css.display !== "none" &&
            css.visibility !== "hidden" &&
            box.width > 0 &&
            box.height > 0
          );
        };
        const union = (rects: DOMRect[]) => ({
          top: Math.min(...rects.map((r) => r.top)),
          bottom: Math.max(...rects.map((r) => r.bottom)),
          left: Math.min(...rects.map((r) => r.left)),
          right: Math.max(...rects.map((r) => r.right)),
        });
        const result = [];
        for (const button of buttons) {
          if (!visible(button)) continue;
          const css = getComputedStyle(button);
          const box = button.getBoundingClientRect();
          const top = box.top + Number.parseFloat(css.borderTopWidth || "0");
          const bottom =
            box.bottom - Number.parseFloat(css.borderBottomWidth || "0");
          const left = box.left + Number.parseFloat(css.borderLeftWidth || "0");
          const right =
            box.right - Number.parseFloat(css.borderRightWidth || "0");
          const text: DOMRect[] = [];
          const walker = document.createTreeWalker(
            button,
            NodeFilter.SHOW_TEXT,
          );
          let node: Node | null;
          while ((node = walker.nextNode())) {
            const value = node.textContent || "";
            if (
              !value.trim() ||
              !node.parentElement ||
              !visible(node.parentElement) ||
              node.parentElement.closest(".sr-only")
            )
              continue;
            const start = value.search(/\S/),
              end = value.search(/\s*$/);
            const range = document.createRange();
            range.setStart(node, start);
            range.setEnd(node, end);
            for (const rect of range.getClientRects())
              if (rect.width && rect.height) text.push(rect);
          }
          const nativeClose = button.matches(
            ".ant-modal-close,.ant-drawer-close",
          );
          const icons = [
            ...button.querySelectorAll(
              nativeClose ? ".anticon svg" : ".anticon",
            ),
          ]
            .filter(visible)
            .map((icon) => icon.getBoundingClientRect());
          const contents = [...text, ...icons];
          if (!contents.length) continue;
          const content = union(contents),
            textBox = text.length ? union(text) : null;
          const centers: number[] = [];
          for (const rect of text) {
            const center = (rect.top + rect.bottom) / 2;
            if (!centers.some((value) => Math.abs(value - center) < 6))
              centers.push(center);
          }
          result.push({
            name: (
              button.textContent ||
              button.getAttribute("aria-label") ||
              "icon"
            )
              .trim()
              .replace(/\s+/g, " ")
              .slice(0, 90),
            testId: button.getAttribute("data-testid") || "",
            classes: button.className,
            disabled:
              button.hasAttribute("disabled") ||
              button.getAttribute("aria-disabled") === "true",
            loading: button.classList.contains("ant-btn-loading"),
            nativeClose,
            icons: icons.length,
            lines: centers.length,
            stacked: !!button.closest(".bottom-nav") || centers.length > 1,
            height: box.height,
            fontSize: Number.parseFloat(css.fontSize),
            lineHeight:
              Number.parseFloat(css.lineHeight) ||
              Number.parseFloat(css.fontSize) * 1.2,
            paddingTop: Number.parseFloat(css.paddingTop),
            paddingBottom: Number.parseFloat(css.paddingBottom),
            textOffset: textBox
              ? (textBox.top + textBox.bottom - top - bottom) / 2
              : null,
            contentOffset: (content.top + content.bottom - top - bottom) / 2,
            topSpace: content.top - top,
            bottomSpace: bottom - content.bottom,
            clipped:
              content.top < top - 0.75 ||
              content.bottom > bottom + 0.75 ||
              content.left < left - 0.75 ||
              content.right > right + 0.75,
          });
        }
        return result;
      });
    expect(
      controls.length,
      `${name}: native controls must actually be rendered`,
    ).toBeGreaterThan(0);
    if (target)
      expect(
        controls.some((control) => control.testId === `l3dp-h5-${target}`),
        `${name}: target must be measured`,
      ).toBe(true);
    const problems = controls.flatMap((control) => {
      const tolerance = control.icons || control.stacked ? 2 : 1.5;
      const offset =
        control.icons || control.stacked
          ? control.contentOffset
          : (control.textOffset ?? control.contentOffset);
      const summary = `${name}/${control.testId || control.name}: offset=${offset.toFixed(2)}px, spaces=${control.topSpace.toFixed(2)}/${control.bottomSpace.toFixed(2)}, h=${control.height.toFixed(2)}, line=${control.lineHeight.toFixed(2)}, pad=${control.paddingTop.toFixed(2)}/${control.paddingBottom.toFixed(2)}`;
      return [
        ...(!control.nativeClose && Math.abs(offset) > tolerance
          ? [`${summary}; not vertically centered`]
          : []),
        ...(control.clipped ? [`${summary}; content clipped by control`] : []),
      ];
    });
    return { name, width, controls, problems };
  }
}
