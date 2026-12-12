import { writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config } from "@host-tests/fixtures/config";
import { queryPgScalar } from "@host-tests/support/postgres";
import {
  L3dpClientAlignmentPage,
  type AlignmentScene,
} from "../pages/L3dpClientAlignmentPage";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
  closedCubeSTL,
} from "../support/l3dp-client-fixture";

test.describe("TC-15 H5原生控件内容垂直对齐", () => {
  test("TC-15a~d: 三步下单及所有客户页面在390/768/1280不偏移、不裁切，包含真实loading/disabled", async ({
    browser,
  }) => {
    test.setTimeout(360000);
    const fixture = await ClientFixture.create();
    const scenes: AlignmentScene[] = [];
    const materialCards: unknown[] = [];
    const demoCount = () =>
      Number(
        queryPgScalar(
          "SELECT count(*) FROM plugin_l3dp_order WHERE order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$'",
        ),
      );
    const before = demoCount();
    const categories = new Set<string>();
    try {
      const material = await fixture.material();
      for (const width of [390, 768, 1280]) {
        const actor = await fixture.actor(`align${width}`);
        const context = await browser.newContext({
          viewport: { width, height: width === 390 ? 844 : 960 },
          locale: "zh-CN",
        });
        try {
          const page = await context.newPage();
          const ui = new L3dpClientAlignmentPage(page, config.baseURL);
          const audit = async (name: string, target?: string) => {
            const scene = await ui.inspect(`${width}-${name}`, width, target);
            scenes.push(scene);
            await ui.bounds();
            for (const control of scene.controls) {
              if (
                control.classes.split(" ").includes("ant-btn") &&
                !/ant-btn-(lg|sm)/.test(control.classes)
              )
                categories.add("normal");
              if (control.classes.includes("ant-btn-lg"))
                categories.add("large");
              if (
                control.icons &&
                control.classes.split(" ").includes("ant-btn")
              )
                categories.add("icon");
              if (control.disabled) categories.add("disabled");
              if (control.loading) categories.add("loading");
            }
            await ui.capture(fixture.image(`controls-${width}-${name}`));
          };
          await ui.goto();
          await ui.checkHomeServices();
          await audit("home");
          await ui.openLogin();
          await audit("auth", "login-submit");
          const login = await ui.holdRequest("/api/v1/auth/login");
          try {
            await ui.beginLogin(actor.username, actor.password);
            await login.waitUntilHeld();
            await expect(ui.item("login-submit")).toHaveClass(
              /ant-btn-loading/,
            );
            await audit("auth-loading", "login-submit");
          } finally {
            await login.release();
          }
          await expect(ui.item("login-username")).toBeHidden();
          const cards = await ui.materialCards();
          materialCards.push({ width, cards });
          expect(
            cards.every((card) => card.fillsRow),
            "Material cards should end at the same edge even when descriptions wrap",
          ).toBe(true);
          expect
            .soft(
              cards.every((card) => card.contained),
              "Material cards must enclose their real body instead of collapsing to the glyph size",
            )
            .toBe(true);
          await audit("home-signed-in");
          await ui.nav("quote");
          await expect(ui.item("registration-confirm")).toBeDisabled();
          await audit("registration-disabled", "registration-confirm");
          await ui.agreeToRegistration();
          await expect(ui.item("quote-next")).toBeDisabled();
          await audit("model-empty-disabled", "quote-next");
          const uploaded = page.waitForResponse(
            (response) =>
              new URL(response.url()).pathname ===
                clientPath("customer/files") &&
              response.request().method() === "POST",
          );
          const registered = page.waitForResponse(
            (response) =>
              new URL(response.url()).pathname ===
                clientPath("customer/models") &&
              response.request().method() === "POST",
          );
          await ui.upload(
            `alignment-${width}-${fixture.stamp}.stl`,
            closedCubeSTL,
          );
          fixture.files.add(
            (await clientSuccess<{ fileId: string }>(uploaded)).fileId,
          );
          const model = await clientSuccess<{ id: number }>(registered);
          await expect(ui.item(`model-status-${model.id}`)).toContainText(
            "解析完成",
            { timeout: 100000 },
          );
          await audit("model-ready", "quote-next");
          await ui.next();
          await expect(ui.item("quote-step")).toHaveText("2");
          await ui.selectMaterial(model.id, `H5真实计价材料${fixture.stamp}`);
          await audit("material", "quote-next");
          const quoting = await ui.holdRequest(
            clientPath("customer/quotation"),
            "GET",
          );
          try {
            await ui.next();
            await quoting.waitUntilHeld();
            await expect(ui.item("quote-next")).toHaveClass(/ant-btn-loading/);
            await audit("quotation-loading", "quote-next");
          } finally {
            await quoting.release();
          }
          await expect(ui.item("quote-step")).toHaveText("3");
          await expect(ui.item("order-submit")).toBeDisabled();
          await audit("checkout-no-address", "order-submit");
          // Create only current-test address data; the checkout itself remains the real three-step client flow.
          await fixture.address(actor);
          await ui.item("quote-back").click();
          await ui.next();
          await expect(ui.item("quote-step")).toHaveText("3");
          await expect(ui.item("order-submit")).toBeEnabled();
          await audit("checkout", "order-submit");
          const placing = await ui.holdRequest(clientPath("customer/orders"));
          try {
            await ui.item("order-submit").click();
            await placing.waitUntilHeld();
            await expect(ui.item("order-submit")).toHaveClass(
              /ant-btn-loading/,
            );
            await expect(ui.item("quote-back")).toBeDisabled();
            await audit("checkout-loading", "order-submit");
          } finally {
            await placing.release();
          }
          await expect(ui.item("detail-status")).toHaveText("待支付");
          // Never invoke the payment action: this case verifies controls, not live financial integration.
          await audit("order", "detail-payment");
          await ui.nav("mine");
          await ui.nav("profile");
          await audit("profile", "profile-save");
          await ui.backToMine();
          await ui.nav("address");
          await audit("address", "address-add");
          await ui.openAddressForm();
          await audit("address-modal", "address-save");
          await ui.closeModal();
          await ui.nav("mine");
          await ui.nav("support");
          await audit("support", "support-new");
          await ui.openSupportForm();
          await audit("support-modal", "support-create");
          await ui.closeModal();
          await ui.bounds();
          await expect(page.locator(".bottom-nav")).toHaveCount(1);
          if (width < 900) {
            await expect(page.locator(".bottom-nav")).toBeVisible();
            expect(
              scenes
                .filter((scene) => scene.width === width)
                .some((scene) =>
                  scene.controls.some(
                    (control) =>
                      control.stacked &&
                      control.testId.startsWith("l3dp-h5-nav-"),
                  ),
                ),
            ).toBe(true);
          } else await expect(page.locator(".bottom-nav")).toBeHidden();
        } finally {
          await context.close();
        }
      }
      expect([...categories].sort()).toEqual([
        "disabled",
        "icon",
        "large",
        "loading",
        "normal",
      ]);
      const issues = scenes.flatMap((scene) => scene.problems);
      expect(
        issues,
        "Actual rendered text/icon content must be centered; a height-only assertion cannot catch the original +3.67px checkout offset",
      ).toEqual([]);
    } finally {
      await writeFile(
        path.join(
          fixture.output,
          `${fixture.stamp}-h5-control-alignment-metrics.json`,
        ),
        JSON.stringify(
          {
            scenes,
            materialCards,
            categories: [...categories],
            demoBefore: before,
          },
          null,
          2,
        ),
      );
      await fixture.dispose();
      expect(
        demoCount(),
        "Demo orders must survive alignment fixtures unchanged",
      ).toBe(before);
    }
  });
});
