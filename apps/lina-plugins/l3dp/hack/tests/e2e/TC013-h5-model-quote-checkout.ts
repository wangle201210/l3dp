import type { Page } from "@playwright/test";
import { test, expect } from "@host-tests/fixtures/auth";
import { L3dpNavigationPage } from "../pages/L3dpNavigationPage";
import { L3dpClientPage } from "../pages/l3dp-client";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
  clientDenied,
  closedCubeSTL,
  boxSTL,
} from "../support/l3dp-client-fixture";

test.describe("TC-13 H5真实模型三步报价下单", () => {
  test("TC-13a~f: 误标格式纠正后复用原模型，SDK报价下单并保持本人隔离", async ({
    page,
  }) => {
    test.setTimeout(360000);
    const fixture = await ClientFixture.create();
    let releaseRefresh: (() => void) | undefined;
    try {
      const actor = await fixture.actor("quote"),
        other = await fixture.actor("other");
      const direct = await fixture.register(actor);
      expect(direct.registeredAt).toBeGreaterThan(0);
      expect(direct.shopId).toBe(0);
      await fixture.register(other);
      const material = await fixture.material(),
        address = await fixture.address(actor);
      const ui = new L3dpClientPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.item("home-print-guide").click();
      const guide = ui.item("page-print-guide");
      await expect(guide).toBeVisible();
      await expect(guide.locator("section")).toHaveCount(7);
      await expect(guide.getByText("一、文件格式与上传要求")).toBeInViewport();
      await ui.capture(fixture.image("guide-overview"));
      await expect(guide).toContainText("知识产权");
      await expect(guide).toContainText("禁止在一个文件内放置多个独立模型");
      await expect(guide).toContainText("审图不通过，平台会自动发起全额退款");
      await guide.getByText("七、其他说明").scrollIntoViewIfNeeded();
      await expect(
        guide.getByText("安全与合规", { exact: true }),
      ).toBeInViewport();
      await expect(ui.item("guide-done")).toBeInViewport();
      await ui.item("guide-done").click();
      await expect(guide).toBeHidden();
      await ui.login(actor.username, actor.password);
      await ui.nav("quote");
      await expect(ui.item("quote-step")).toContainText("1");
      await expect(
        ui.item("model-input").locator('input[type="file"]'),
      ).toHaveAttribute("accept", ".stl,.stp,.step");
      await expect(
        ui.item("model-input").locator('input[type="file"]'),
      ).not.toHaveAttribute("accept", /obj|3mf|matpart/);
      const uploaded = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/files") &&
          r.request().method() === "POST",
      );
      const registered = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/models") &&
          r.request().method() === "POST",
      );
      // The bytes are a valid STL. Mislabeling them as STEP must genuinely fail before correcting the format.
      await ui.upload(`h5-cube-${fixture.stamp}.step`, closedCubeSTL);
      const file = await clientSuccess<{ fileId: string; sizeBytes: number }>(
        uploaded,
      );
      fixture.files.add(file.fileId);
      expect(file.sizeBytes).toBe(closedCubeSTL.length);
      const mistaken = await clientSuccess<{ id: number }>(registered);
      await expect(ui.item(`model-status-${mistaken.id}`)).toContainText(
        "解析失败",
        { timeout: 100000 },
      );
      await ui.capture(fixture.image("model-wrong-extension-failed"));
      const correctedUpload = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/files") &&
          r.request().method() === "POST",
      );
      const correctedRegistration = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/models") &&
          r.request().method() === "POST",
      );
      await ui.upload(`h5-cube-${fixture.stamp}.stl`, closedCubeSTL);
      const correctedFile = await clientSuccess<{ fileId: string }>(
        correctedUpload,
      );
      fixture.files.add(correctedFile.fileId);
      const model = await clientSuccess<{ id: number; extension: string }>(
        correctedRegistration,
      );
      expect(model.id).toBe(mistaken.id);
      expect(model.extension).toBe("stl");
      await expect(ui.item(`model-status-${model.id}`)).toContainText(
        "解析完成",
        { timeout: 100000 },
      );
      const parsed = await clientSuccess<{
        status: string;
        metrics: { volumeCm3: string };
      }>(actor.api.get(clientPath(`customer/models/${model.id}`)));
      expect(parsed.status).toBe("ready");
      expect(Number(parsed.metrics.volumeCm3)).toBe(1);
      const ownedModels = await clientSuccess<{ total: number }>(
        actor.api.get(clientPath("customer/models"), {
          params: { page: 1, pageSize: 100 },
        }),
      );
      expect(ownedModels.total).toBe(1);
      await clientDenied(
        other.api.get(clientPath(`customer/models/${model.id}`)),
      );
      await clientDenied(
        other.api.post(clientPath("customer/models"), {
          data: { fileId: file.fileId },
        }),
      );
      // The in-flow action card must leave the model selection reachable on a phone.
      const modelSelection = ui.item(`model-${model.id}`).getByRole("checkbox");
      await modelSelection.uncheck();
      await expect(ui.item("quote-next")).toBeDisabled();
      await modelSelection.check();
      await expect(ui.item("quote-next")).toBeEnabled();
      await ui.capture(fixture.image("quote-model-ready"));
      await ui.item("upload-instructions").click();
      const instructions = ui.item("upload-guide");
      await instructions.getByText("选中打印", { exact: true }).click();
      await expect(instructions).toContainText("获取报价");
      await page.goBack();
      await expect(instructions).toBeHidden();
      await expect(modelSelection).toBeChecked();
      await page.getByRole("link", { name: "模型设计", exact: true }).click();
      await expect(
        guide.getByText("壁厚标准", { exact: true }),
      ).toBeInViewport();
      await page.goBack();
      await expect(guide).toBeHidden();
      await expect(modelSelection).toBeChecked();
      await page.getByRole("link", { name: "售后说明", exact: true }).click();
      await expect(
        guide.getByText("取消及退款", { exact: true }),
      ).toBeInViewport();
      await expect(guide).toContainText("72 小时");
      await ui.item("guide-done").click();
      await expect(guide).toBeHidden();
      await expect(modelSelection).toBeChecked();
      const listURL = (url: URL) =>
        url.pathname === clientPath("customer/models") &&
        url.searchParams.get("pageSize") === "100";
      // Exercise the estimate disclosure without changing any persisted measurements.
      const modelRow = ui.item(`model-${model.id}`);
      await expect(modelRow).not.toContainText("估算体积");
      await page.route(
        listURL,
        async (route) => {
          const response = await route.fetch();
          const result = await response.json();
          result.data.items[0].metrics.estimated = true;
          await route.fulfill({ response, json: result });
        },
        { times: 1 },
      );
      await ui.item("refresh-models").click();
      await expect(modelRow).toContainText(
        "模型检测有部分缺陷，目前按估算体积计价，付款后会人工审图",
      );
      await expect(modelSelection).toBeChecked();
      await ui.capture(fixture.image("estimated-model"));
      // Deliver a concurrent upload's list update only after the checkout response is lost.
      const gate = new Promise<void>((resolve) => {
        releaseRefresh = resolve;
      });
      // Keep interception active until the delayed response is fulfilled. A one-shot
      // route can disable interception while the user changes shipping options.
      let holdingList = false;
      const holdList = async (route: import("@playwright/test").Route) => {
        if (holdingList) return route.continue();
        holdingList = true;
        const response = await route.fetch();
        const result = await response.json();
        result.data.items.push({
          id: model.id + 1,
          status: "pending",
          extension: "stl",
          sizeBytes: 684,
        });
        result.data.total++;
        await gate;
        await route.fulfill({ response, json: result });
      };
      await page.route(listURL, holdList);
      const refreshStarted = page.waitForRequest((r) =>
        listURL(new URL(r.url())),
      );
      await ui.item("refresh-models").click();
      const refresh = await refreshStarted;
      await ui.next();
      await expect(ui.item("quote-step")).toContainText("2");
      await ui.selectMaterial(model.id, `H5真实计价材料${fixture.stamp}`);
      await ui.quantity(model.id, 2);
      const delivery = ui.item("shipping-product");
      const parcel = ui.item("shipping-weight");
      await expect(parcel).toHaveText(/预计寄件\s*\d+\s*g（含包装\s*\d+\s*g）/);
      const subtotal = ui.item("print-subtotal");
      await expect(subtotal).toContainText("¥");
      await expect(subtotal.locator("[aria-busy]")).toHaveAttribute(
        "aria-busy",
        "false",
      );
      await expect(
        delivery.getByRole("radio", { name: "顺丰标快" }),
      ).toBeChecked();
      const parcelText = await parcel.innerText();
      const previous = await subtotal.innerText();
      let resumeDelivery!: () => void;
      const deliveryGate = new Promise<void>((resolve) => {
        resumeDelivery = resolve;
      });
      const expressQuote = (url: URL) =>
        url.pathname === clientPath("customer/quotation") &&
        url.searchParams.get("shippingProduct") === "1";
      await page.route(
        expressQuote,
        async (route) => {
          await deliveryGate;
          await route.continue();
        },
        { times: 1 },
      );
      try {
        const started = page.waitForRequest((r) =>
          expressQuote(new URL(r.url())),
        );
        await delivery.getByText("顺丰特快").click();
        await started;
        await expect(subtotal.locator("[aria-busy]")).toHaveAttribute(
          "aria-busy",
          "true",
        );
        expect(await subtotal.innerText()).toBe(previous);
        expect(await parcel.innerText()).toBe(parcelText);
        expect(await ui.item("shipping-price").innerText()).toContain("¥");
        await ui.capture(fixture.image("delivery-price-pending"));
      } finally {
        resumeDelivery();
      }
      await expect(subtotal.locator("[aria-busy]")).toHaveAttribute(
        "aria-busy",
        "false",
      );
      await ui.item("expedited").check();
      await expect(parcel).toHaveText(parcelText);
      await expect(
        delivery.getByRole("radio", { name: "顺丰特快" }),
      ).toBeChecked();
      const pricing = await clientSuccess<{
        minimumMaterialFen: number;
        postProcesses: Array<{
          code: string;
          enabled: boolean;
          name: string;
        }>;
      }>(actor.api.get(clientPath("pricing")));
      const process = pricing.postProcesses.find((p) => p.enabled);
      if (pricing.minimumMaterialFen > 0)
        await expect(ui.item("minimum-material")).toContainText(
          `¥${(pricing.minimumMaterialFen / 100).toFixed(2)}`,
        );
      else await expect(ui.item("minimum-material")).toHaveCount(0);
      for (const name of [
        "加急制作",
        ...pricing.postProcesses.filter((p) => p.enabled).map((p) => p.name),
      ]) {
        await expect(
          page.getByRole("checkbox", { name, exact: true }),
        ).toBeVisible();
      }
      await ui.capture(fixture.image("service-options"));
      if (process) await ui.item(`post-process-${process.code}`).check();
      const quote = await clientSuccess<{
        quoteDigest: string;
        pricingSnapshot: {
          basePrintingFen: number;
          postProcesses: Array<{ code: string; amountFen: number }>;
        };
        goodsAmountFen: number;
        shippingAmountFen: number;
        rushAmountFen: number;
        totalAmountFen: number;
      }>(
        actor.api.get(clientPath("customer/quotation"), {
          params: {
            "modelIds[]": String(model.id),
            "materialIds[]": String(material.id),
            "quantities[]": "2",
            expedited: "true",
            shippingProduct: "1",
            ...(process ? { "postProcessCodes[]": process.code } : {}),
          },
        }),
      );
      const fee = (fen: number) => `¥${(fen / 100).toFixed(2)}`;
      await expect(ui.item("preview-base")).toHaveText(
        fee(quote.pricingSnapshot.basePrintingFen),
      );
      await expect(ui.item("preview-rush")).toHaveText(
        fee(quote.rushAmountFen),
      );
      await expect(ui.item("print-subtotal")).toContainText(
        fee(quote.totalAmountFen),
      );
      if (process) {
        const line = quote.pricingSnapshot.postProcesses.find(
          (p) => p.code === process.code,
        )!;
        await expect(ui.item(`preview-post-${process.code}`)).toHaveText(
          fee(line.amountFen),
        );
      }
      await page.route(
        (url) => url.pathname === clientPath("customer/quotation"),
        async (route) => {
          const response = await route.fetch();
          const result = await response.json();
          result.data.items[0].printSpec.metrics.estimated = true;
          await route.fulfill({ response, json: result });
        },
        { times: 1 },
      );
      await ui.next();
      await expect(ui.item("quote-step")).toContainText("3");
      await expect(ui.item("page-quote")).toContainText("按估算体积计价");
      const fees = ui
        .item("quote-fees")
        .getByRole("button", { name: "费用明细" });
      await expect(fees).toHaveAttribute("aria-expanded", "false");
      await expect(ui.item("quote-goods")).toBeHidden();
      await expect(ui.item("quote-total")).toBeVisible();
      await expect(ui.item("quote-total")).toHaveText(
        `¥${(quote.totalAmountFen / 100).toFixed(2)}`,
      );
      await fees.click();
      await expect(ui.item("quote-fees")).not.toContainText("%");
      await expect(fees).toHaveAttribute("aria-expanded", "true");
      for (const [field, fen] of [
        ["base", quote.pricingSnapshot.basePrintingFen],
        ["goods", quote.goodsAmountFen],
        ["shipping", quote.shippingAmountFen],
        ["rush", quote.rushAmountFen],
      ] as const)
        await expect(ui.item(`quote-${field}`)).toHaveText(
          `¥${(fen / 100).toFixed(2)}`,
        );
      for (const line of quote.pricingSnapshot.postProcesses)
        await expect(ui.item(`quote-post-${line.code}`)).toHaveText(
          fee(line.amountFen),
        );
      await ui.bounds();
      await ui.capture(fixture.image("quote-server-fees"));
      const read = ui.item("guide-read");
      await expect(read).toBeChecked();
      await expect(ui.item("order-submit")).toBeEnabled();
      await read.uncheck();
      await expect(ui.item("order-submit")).toBeDisabled();
      const note = page.getByPlaceholder("可填写包装、装配等需求");
      await note.fill("请保留配合公差");
      await ui.item("checkout-print-guide").click();
      await expect(guide).toBeVisible();
      await ui.item("guide-done").click();
      await expect(guide).toBeHidden();
      await expect(read).not.toBeChecked();
      await expect(ui.item("quote-step")).toHaveText("3");
      await expect(note).toHaveValue("请保留配合公差");
      await expect(ui.item("quote-total")).toHaveText(
        `¥${(quote.totalAmountFen / 100).toFixed(2)}`,
      );
      await expect(
        ui.item("address-select").locator('input[type="radio"]:checked'),
      ).toHaveValue(String(address.id));
      await note.clear();
      // Painting is opt-in and never changes the provisional print price.
      await ui.item("painting-toggle").check();
      await expect(ui.item("painting")).toContainText(
        "下单后请添加专属客服微信",
      );
      await expect(ui.item("order-submit")).toContainText("等待上色报价");
      await expect(ui.item("order-submit")).toBeDisabled();
      await ui.capture(fixture.image("guide-unchecked"));
      await read.check();
      await expect(ui.item("order-submit")).toBeEnabled();
      await expect(ui.item("quote-total")).toHaveText(
        `¥${(quote.totalAmountFen / 100).toFixed(2)}`,
      );
      await ui.item("painting-toggle").uncheck();
      await expect(ui.item("painting-upload")).toHaveCount(0);
      await expect(ui.item("order-submit")).toContainText("继续支付");
      const orderEndpoint = "**/x/l3dp/api/v1/customer/orders";
      // Simulate a rejection between confirmation and submission. Reloading the fixture
      // catalog makes the material available again, but selection must remain explicit.
      for (const [errorCode, reason] of [
        ["L3DP_CONFLICT", "报价或打印规格已变化"],
        ["L3DP_INVALID", "请重新检查材料与服务"],
        ["L3DP_NOT_FOUND", "部分材料已停用"],
      ] as const) {
        await page.route(
          orderEndpoint,
          (route) =>
            route.fulfill({
              json: {
                code: 51,
                errorCode,
                data: null,
                messageParams:
                  errorCode === "L3DP_NOT_FOUND"
                    ? { unavailableMaterialIds: [material.id] }
                    : {},
              },
            }),
          { times: 1 },
        );
        await ui.checkout(address.id);
        await expect(ui.item("quote-step")).toContainText("2");
        await expect(ui.item("quote-total")).toHaveCount(0);
        await expect(ui.item("order-submit")).toHaveCount(0);
        await expect(ui.item("checkout-error")).toContainText(reason);
        await expect(ui.item(`quantity-${model.id}`)).toHaveValue("2");
        if (errorCode === "L3DP_NOT_FOUND") {
          await expect(ui.item(`material-${model.id}`)).toContainText(
            "请选择打印材料",
          );
          await expect(ui.item(`material-price-${model.id}`)).toHaveText(
            "待报价",
          );
          await ui.selectMaterial(model.id, `H5真实计价材料${fixture.stamp}`);
        }
        await ui.next();
        await expect(ui.item("quote-step")).toContainText("3");
        await expect(ui.item("page-quote")).not.toContainText("按估算体积计价");
      }
      const submittedBodies: unknown[] = [];
      let firstRealOrderId = 0;
      await page.route(orderEndpoint, async (route) => {
        if (route.request().method() !== "POST") return route.continue();
        submittedBodies.push(route.request().postDataJSON());
        if (submittedBodies.length === 2)
          return route.fulfill({
            json: { code: 51, errorCode: "L3DP_DATABASE", data: null },
          });
        if (submittedBodies.length !== 1) return route.continue();
        // The first order is genuinely persisted; only its response is truncated in transit.
        const response = await route.fetch();
        const result = await response.json();
        expect(result.code).toBe(0);
        firstRealOrderId = Number(result.data.id);
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: "{",
        });
      });
      // Scanning a shop in a second tab cannot move a direct customer or block checkout.
      const shop = await fixture.shop("Cross");
      const scanPage = await page.context().newPage();
      const scanner = new L3dpClientPage(scanPage);
      let bindingRequests = 0;
      scanPage.on("request", (request) => {
        if (new URL(request.url()).pathname === clientPath("customer/shop"))
          bindingRequests++;
      });
      try {
        const registration = scanPage.waitForResponse(
          (response) =>
            new URL(response.url()).pathname ===
            clientPath("customer/registration"),
        );
        await scanner.goto("home", shop.code);
        expect(await clientSuccess<typeof direct>(registration)).toEqual(
          direct,
        );
        await expect(scanPage).not.toHaveURL(/shopCode=/);
        expect(bindingRequests).toBe(0);
        // An older client can still send the PUT. It must receive the same direct attribution.
        const unchanged = await clientSuccess<{
          id: number;
          shopId: number;
          boundAt: number;
        }>(
          actor.api.put(clientPath("customer/shop"), {
            data: { shopCode: shop.code },
          }),
        );
        expect(unchanged).toMatchObject({
          id: direct.customerId,
          shopId: 0,
          boundAt: 0,
        });
        expect(
          await clientSuccess<typeof direct>(
            actor.api.get(clientPath("customer/registration")),
          ),
        ).toEqual(direct);
      } finally {
        await scanPage.close();
      }
      await ui.checkout(address.id);
      await expect(ui.item("checkout-error")).toContainText(/响应.*完整/);
      releaseRefresh?.();
      const lateList = await refresh.response();
      await page.unroute(listURL, holdList);
      expect((await lateList?.json()).data.total).toBe(2);
      await expect(ui.item("quote-total")).toHaveText(
        `¥${(quote.totalAmountFen / 100).toFixed(2)}`,
      );
      await expect(
        page.locator(".ant-message-notice").filter({ hasText: /响应.*完整/ }),
      ).toBeInViewport();
      await expect(ui.item("quote-back")).toBeDisabled();
      await expect(
        ui.item("address-select").locator('input[type="radio"]').first(),
      ).toBeDisabled();
      await ui.capture(fixture.image("checkout-truncated-response"));
      await ui.item("order-submit").click();
      await expect(ui.item("checkout-error")).toContainText("数据处理暂未完成");
      await expect(ui.item("quote-back")).toBeDisabled();
      await expect(
        ui.item("address-select").locator('input[type="radio"]').first(),
      ).toBeDisabled();
      await ui.nav("orders");
      await ui.nav("quote");
      await expect(ui.item("order-submit")).toHaveText(/按原提交重试/);
      await page.reload();
      await expect(ui.item("order-submit")).toHaveText(/按原提交重试/);
      await expect(ui.item("quote-next")).toHaveCount(0);
      expect(submittedBodies).toHaveLength(2);
      await ui.capture(fixture.image("checkout-retry-after-navigation"));
      const placed = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/orders") &&
          r.request().method() === "POST",
      );
      await ui.item("order-submit").click();
      const order = await clientSuccess<{
        id: number;
        status: string;
        totalAmountFen: number;
      }>(placed);
      expect(order.id).toBe(firstRealOrderId);
      expect(submittedBodies).toHaveLength(3);
      expect(submittedBodies[0]).toMatchObject({
        quoteDigest: quote.quoteDigest,
        shippingProduct: "1",
        expedited: true,
      });
      expect(submittedBodies[0]).not.toHaveProperty("paintingFileIds");
      expect(submittedBodies[0]).not.toHaveProperty("painting", true);
      expect(submittedBodies[1]).toEqual(submittedBodies[0]);
      expect(submittedBodies[2]).toEqual(submittedBodies[0]);
      await page.unroute(orderEndpoint);
      const persisted = await clientSuccess<{
        total: number;
        items: Array<{ id: number }>;
      }>(actor.api.get(clientPath("customer/orders")));
      expect(persisted.total).toBe(1);
      expect(persisted.items[0]!.id).toBe(order.id);
      expect(order.status).toBe("pending_payment");
      expect(order.totalAmountFen).toBe(quote.totalAmountFen);
      await expect(ui.item("detail-status")).toHaveText("待支付");
      await expect(ui.item("order-shipping")).toHaveText("顺丰特快");
      await expect(ui.item("page-orders")).toContainText(
        `h5-cube-${fixture.stamp}.stl`,
      );
      await expect(ui.item("detail-total")).toHaveText(
        `¥${(quote.totalAmountFen / 100).toFixed(2)}`,
      );
      const details = await clientSuccess<{
        order: { status: string; paidAmountFen: number; shopId: number };
        items: Array<{ modelId: number; quantity: number }>;
      }>(actor.api.get(clientPath(`customer/orders/${order.id}`)));
      expect(details.order.status).toBe("pending_payment");
      expect(details.order.paidAmountFen).toBe(0);
      expect(details.order.shopId).toBe(0);
      expect(details.items).toEqual([
        expect.objectContaining({ modelId: model.id, quantity: 2 }),
      ]);
      await clientDenied(
        other.api.get(clientPath(`customer/orders/${order.id}`)),
      );
      const paying = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname ===
            clientPath(`customer/orders/${order.id}/payment`) &&
          r.request().method() === "POST",
      );
      // Exercise the payment error UI without sending this fixture order to the live provider.
      const paymentEndpoint = `**${clientPath(`customer/orders/${order.id}/payment`)}`;
      await page.route(paymentEndpoint, (route) =>
        route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({ code: 1, message: "本地验证不发起真实支付" }),
        }),
      );
      await ui.openPayment();
      await ui.payChannel("wx_native");
      expect((await (await paying).json()).code).not.toBe(0);
      await expect(ui.item("payment-error")).toBeVisible();
      await expect(ui.item("payment-error")).toBeInViewport();
      await expect(ui.item("detail-status")).toHaveText("待支付");
      await expect(ui.item("order-shipping")).toHaveText("顺丰特快");
      const stillUnpaid = await clientSuccess<{
        order: { status: string; paidAmountFen: number };
      }>(actor.api.get(clientPath(`customer/orders/${order.id}`)));
      expect(stillUnpaid.order).toMatchObject({
        status: "pending_payment",
        paidAmountFen: 0,
      });
      await ui.capture(fixture.image("checkout-awaiting-payment"));
      await page.unroute(paymentEndpoint);
    } finally {
      releaseRefresh?.();
      await fixture.dispose();
    }
  });

  test("TC-13g: SDK已解析的极小模型明确提示核对单位尺寸，不生成报价或订单", async ({
    page,
  }) => {
    test.setTimeout(240000);
    const fixture = await ClientFixture.create();
    try {
      const actor = await fixture.actor("tiny");
      await fixture.register(actor);
      await fixture.material();
      const tinySource = boxSTL(
        `thin-${fixture.stamp}`,
        [0.0002, 0.003, 0.004],
      );
      const ui = new L3dpClientPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(actor.username, actor.password);
      await ui.nav("quote");
      const uploading = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/files") &&
          r.request().method() === "POST",
      );
      const registering = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/models") &&
          r.request().method() === "POST",
      );
      await ui.upload(`thin-${fixture.stamp}.stl`, tinySource);
      fixture.files.add(
        (await clientSuccess<{ fileId: string }>(uploading)).fileId,
      );
      const model = await clientSuccess<{ id: number }>(registering);
      await expect(ui.item(`model-status-${model.id}`)).toContainText(
        "解析完成",
        { timeout: 100000 },
      );
      await ui.next();
      await ui.selectMaterial(model.id, `H5真实计价材料${fixture.stamp}`);
      const quotation = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/quotation") &&
          r.request().method() === "GET",
      );
      await ui.next();
      const rejected = await (await quotation).json();
      expect(rejected.code).not.toBe(0);
      expect(rejected.errorCode).toBe("L3DP_MODEL_TOO_SMALL");
      await expect(ui.item("price-error")).toContainText(
        /模型过小，请核对文件单位和尺寸后重新上传。/,
      );
      await expect(ui.item(`material-price-${model.id}`)).toHaveText("待报价");
      await expect(ui.item("quote-step")).toHaveText("2");
      await expect(ui.item("order-submit")).toHaveCount(0);
      const orders = await clientSuccess<{ total: number }>(
        actor.api.get(clientPath("customer/orders")),
      );
      expect(orders.total).toBe(0);
      await ui.bounds();
      await ui.capture(fixture.image("model-too-small-actionable-error"));
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-13h: 本人确认删除模型，取消和越权请求不影响原件", async ({
    page,
  }) => {
    const fixture = await ClientFixture.create();
    try {
      const actor = await fixture.actor("delete"),
        other = await fixture.actor("other");
      const { customerId } = await fixture.register(actor);
      await fixture.register(other);
      await fixture.material();
      const ui = new L3dpClientPage(page);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(actor.username, actor.password);
      await ui.nav("quote");
      const uploaded = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/files") &&
          r.request().method() === "POST",
      );
      const registered = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === clientPath("customer/models") &&
          r.request().method() === "POST",
      );
      const name = `remove-${fixture.stamp}.stl`;
      await expect(ui.item("tour-progress")).toHaveText("1/3");
      await ui.uploadFromTour(name, closedCubeSTL);
      await expect(ui.item("tour-progress")).toHaveCount(0);
      fixture.files.add(
        (await clientSuccess<{ fileId: string }>(uploaded)).fileId,
      );
      const { id } = await clientSuccess<{ id: number }>(registered);
      const row = ui.item(`model-${id}`),
        remove = ui.item(`model-delete-${id}`);
      await expect(ui.item(`model-status-${id}`)).toContainText("解析完成", {
        timeout: 100000,
      });
      await expect.poll(() => cachedSources(page)).toBe(1);
      await page.getByTestId(`l3dp-thumbnail-${id}`).scrollIntoViewIfNeeded();
      await expect
        .poll(() => cachedSources(page, "thumbnails"), { timeout: 30000 })
        .toBe(1);
      // Simulate a fresh browser with no local marker but an existing model.
      await page.evaluate(
        (id) => localStorage.removeItem(`l3dp.h5.uploadTour.${id}`),
        customerId,
      );
      await ui.reloadPage("quote");
      await expect(row).toBeVisible();
      await expect(ui.item("tour-progress")).toHaveCount(0);
      await row.getByRole("checkbox").check();
      const url = clientPath(`customer/models/${id}`);
      const { version } = await clientSuccess<{ version: number }>(
        actor.api.get(url),
      );
      await clientDenied(other.api.delete(url, { params: { version } }));
      await remove.click();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toContainText(name);
      await ui.capture(fixture.image("delete-confirm"));
      await dialog.getByRole("button", { name: /取\s*消/ }).click();
      await expect(row.getByRole("checkbox")).toBeChecked();
      await expect(dialog).toBeHidden();
      await remove.click();
      await dialog.getByRole("button", { name: "确认删除" }).click();
      await expect(row).toHaveCount(0);
      await expect(ui.item("tour-progress")).toHaveCount(0);
      await expect(ui.item("quote-next")).toBeDisabled();
      await clientDenied(actor.api.get(url));
      await expect.poll(() => cachedSources(page)).toBe(0);
      await expect.poll(() => cachedSources(page, "thumbnails")).toBe(0);
      await ui.capture(fixture.image("delete-removed"));
    } finally {
      await fixture.dispose();
    }
  });

  test("TC-13i: 首次上传逐步引导、跳过、账号切换和再次访问", async ({
    page,
  }) => {
    const fixture = await ClientFixture.create();
    try {
      const ui = new L3dpClientPage(page);
      const first = await fixture.actor("tour1"),
        second = await fixture.actor("tour2");
      await fixture.register(first);
      await fixture.register(second);
      await page.setViewportSize({ width: 390, height: 844 });
      await ui.goto();
      await ui.login(first.username, first.password);
      await ui.nav("quote");
      const progress = ui.item("tour-progress");
      const check = async (step: number, title: string) => {
        await expect(progress).toHaveText(step + "/3");
        await expect(page.getByText(title, { exact: true })).toBeInViewport({
          ratio: 1,
        });
        await expect(ui.item("tour-skip")).toBeInViewport({ ratio: 1 });
        await ui.capture(fixture.image("tour-" + step));
      };
      await check(1, "选择模型文件");
      await ui.tourAction("下一步");
      await check(2, "查看解析结果");
      await ui.tourAction("上一步");
      await expect(progress).toHaveText("1/3");
      await ui.tourAction("下一步");
      await ui.tourAction("下一步");
      await check(3, "选择材料和数量");
      await ui.tourAction("知道了");
      await expect(progress).toHaveCount(0);
      await expect(ui.item("model-input")).toBeInViewport();
      await expect(ui.item("quote-next")).toBeDisabled();
      const revisit = async () => {
        const ready = page.waitForResponse(
          (r) => new URL(r.url()).pathname === clientPath("customer/models"),
        );
        await ui.reloadPage("quote");
        await ready;
        await expect(ui.item("model-input")).toBeVisible();
        await expect(
          page.getByText("还没有模型，上传第一份图纸吧"),
        ).toBeVisible();
        await ui.item("upload-print-guide").click({ timeout: 3000 });
        await expect(ui.item("page-print-guide")).toBeVisible();
        await expect(progress).toHaveCount(0);
        await ui.item("guide-done").click();
        await expect(ui.item("page-print-guide")).toBeHidden();
      };
      const openGuide = async () => {
        const entry = ui.item("upload-instructions");
        await expect(entry).toHaveText("操作说明");
        await expect(entry).toBeVisible();
        await entry.click();
        await expect(ui.item("upload-guide")).toBeVisible();
        await expect(ui.item("instruction-step")).toHaveText("1 / 8");
      };
      const guide = ui.item("upload-guide");
      const checkPicture = async (step: number, title: string) => {
        await expect(ui.item("instruction-step")).toHaveText(`${step} / 8`);
        const image = guide.getByRole("img", { name: title, exact: true });
        await expect
          .poll(() =>
            image.evaluate((el) => (el as HTMLImageElement).naturalWidth),
          )
          .toBeGreaterThan(1000);
        await expect(image).toBeInViewport({ ratio: 0.98 });
      };
      await ui.capture(fixture.image("instructions-entry"));
      await openGuide();
      const dialog = page.locator(".ant-drawer-content").filter({ has: guide });
      await checkPicture(1, "打开微信里的模型文件");
      await ui.capture(fixture.image("instructions-first"));
      await guide.getByRole("img", { name: "打开微信里的模型文件" }).click();
      await expect(page.locator(".ant-image-preview-img")).toBeVisible();
      await ui.capture(fixture.image("instructions-zoom"));
      await page
        .locator(".ant-image-preview-operations")
        .getByRole("img", { name: "close" })
        .click();
      await expect(page.locator(".ant-image-preview-img")).toBeHidden();
      for (const [i, title] of [
        "把文件保存到手机",
        "进入在线打印",
        "点击上传区域",
        "搜索保存的文件",
        "选择要上传的模型",
        "等待上传和解析",
        "勾选模型，确认下单",
      ].entries()) {
        await dialog.getByRole("button", { name: /下一步/ }).click();
        await checkPicture(i + 2, title);
      }
      await ui.capture(fixture.image("instructions-last"));
      await dialog.getByRole("button", { name: "返回上传" }).click();
      await expect(guide).toBeHidden();
      await ui.stableURL("quote");
      await revisit();
      await ui.nav("mine");
      await ui.logout();
      await page.setViewportSize({ width: 320, height: 568 });
      await ui.login(second.username, second.password);
      await ui.nav("quote");
      await expect(progress).toHaveText("1/3");
      await ui.capture(fixture.image("tour-narrow"));
      await ui.tourAction("下一步");
      await expect(progress).toHaveText("2/3");
      await ui.capture(fixture.image("tour-narrow-models"));
      await ui.tourAction("下一步");
      await expect(progress).toHaveText("3/3");
      await expect(ui.item("tour-skip")).toBeInViewport({ ratio: 1 });
      await ui.capture(fixture.image("tour-narrow-confirm"));
      await ui.tourAction("跳过");
      await revisit();
      await ui.capture(fixture.image("instructions-entry-narrow"));
      await openGuide();
      await guide.getByText("上传模型", { exact: true }).click();
      await checkPicture(3, "进入在线打印");
      await dialog.getByRole("button", { name: /上一步/ }).click();
      await checkPicture(2, "把文件保存到手机");
      await guide.getByText("选中打印", { exact: true }).click();
      await checkPicture(8, "勾选模型，确认下单");
      await ui.capture(fixture.image("instructions-narrow"));
      await page.goBack();
      await expect(guide).toBeHidden();
      await ui.bounds();
    } finally {
      await fixture.dispose();
    }
  });
});

// Only inspect the entry count in this test's isolated browser context.
async function cachedSources(
  page: Page,
  table: "sources" | "thumbnails" = "sources",
) {
  return page.evaluate(
    (name) =>
      new Promise<number>((resolve, reject) => {
        const open = indexedDB.open("l3dp.h5.preview");
        open.onerror = () => reject(open.error);
        open.onsuccess = () => {
          const db = open.result;
          if (!db.objectStoreNames.contains(name)) {
            db.close();
            reject(new Error("Missing preview store"));
            return;
          }
          const count = db.transaction(name).objectStore(name).count();
          count.onsuccess = () => resolve(count.result);
          count.onerror = () => reject(count.error);
          db.close();
        };
      }),
    table,
  );
}

// Use the real upload and authorized preview stream. The optional local file exercises
// phone-sized rendering with customer-provided large models without committing originals.
test("TC-13j: 大模型本地生成缩略图，刷新免解析，预览保留打印选择", async ({
  page,
  adminPage,
}) => {
  test.setTimeout(180000);
  const fixture = await ClientFixture.create();
  const ui = new L3dpClientPage(page);
  try {
    const actor = await fixture.actor("largePreview");
    const { customerId } = await fixture.register(actor);
    await page.setViewportSize({ width: 390, height: 844 });
    await ui.goto();
    await ui.login(actor.username, actor.password);
    await ui.nav("quote");
    await ui.tourAction("跳过");
    const registered = page.waitForResponse(
      (r) =>
        new URL(r.url()).pathname === clientPath("customer/models") &&
        r.request().method() === "POST",
      { timeout: 90000 },
    );
    const file = process.env.L3DP_PREVIEW_SAMPLE;
    const previewStatuses: number[] = [];
    page.on("response", (r) => {
      if (new URL(r.url()).pathname.endsWith("/preview"))
        previewStatuses.push(r.status());
    });
    if (file) {
      await ui
        .item("model-input")
        .locator('input[type="file"]')
        .setInputFiles(file, { timeout: 90000 });
    } else {
      // A closed cube tiled with 256 x 256 cells per face exceeds both former limits.
      await ui.upload("large-cube.stl", largePreviewCube());
    }
    const { id, sizeBytes } = await clientSuccess<{
      id: number;
      sizeBytes: number;
    }>(registered);
    await expect(ui.item(`model-status-${id}`)).toContainText("解析完成", {
      timeout: 95000,
    });
    const selection = ui.item(`model-${id}`).getByRole("checkbox");
    await expect(selection).toBeChecked();
    const thumbnail = page.getByTestId(`l3dp-thumbnail-${id}`);
    const readyImage = async () => {
      await thumbnail.scrollIntoViewIfNeeded();
      await expect(thumbnail.locator("img")).toHaveJSProperty(
        "naturalWidth",
        256,
        { timeout: 75000 },
      );
      await expect.poll(() => cachedSources(page, "thumbnails")).toBe(1);
    };
    await readyImage();
    expect(previewStatuses).toEqual([304]);
    await ui.capture(fixture.image("generated-thumbnail"));
    const previewPath = clientPath(`customer/models/${id}/preview`);
    const nextPreview = () =>
      page.waitForResponse((r) => new URL(r.url()).pathname === previewPath, {
        timeout: 30000,
      });
    const stream = nextPreview();
    await ui.item(`preview-${id}`).click();
    const response = await stream;
    const tag = response.request().headers()["if-none-match"];
    expect(tag).toMatch(/^"[0-9a-f]{64}"$/);
    expect(response.status()).toBe(304);
    expect(response.headers()["etag"]).toBe(tag);
    const stage = page.getByTestId("l3dp-model-preview-stage");
    const canvas = stage.locator("canvas").first();
    await expect(canvas).toBeVisible({ timeout: 75000 });
    await page.getByRole("button", { name: "放大", exact: true }).click();
    await page.getByRole("button", { name: "回到原点", exact: true }).click();
    await page.evaluate(
      () =>
        new Promise<void>((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
        ),
    );
    await ui.capture(fixture.image("large-preview"));
    await page
      .locator(".ant-drawer-content")
      .filter({ has: stage })
      .locator(".ant-drawer-close")
      .click();
    await expect(canvas).toHaveCount(0);
    await expect(selection).toBeChecked();
    await ui.bounds();

    if (sizeBytes > 32 * 1024 * 1024) {
      // Reload destroys the in-memory Blob. A miss must download once and refill IndexedDB.
      const reopen = async (status: 200 | 304) => {
        const requests = previewStatuses.length;
        const workers: string[] = [];
        const onWorker = (worker: { url(): string }) =>
          workers.push(worker.url());
        page.on("worker", onWorker);
        await ui.reloadPage("quote");
        await expect(ui.item(`model-status-${id}`)).toContainText("解析完成");
        if (status === 304) {
          await readyImage();
          expect(
            workers.filter((url) => url.includes("model-preview-worker")),
          ).toEqual([]);
          await ui.capture(fixture.image("cached-thumbnail"));
        } else {
          await thumbnail.scrollIntoViewIfNeeded();
          await expect(thumbnail.locator("img")).toHaveCount(0);
        }
        page.off("worker", onWorker);
        expect(previewStatuses).toHaveLength(requests);
        const next = nextPreview();
        await ui.item(`preview-${id}`).click();
        const response = await next;
        expect(response.status()).toBe(status);
        expect(response.headers()["etag"]).toBe(tag);
        if (status === 200) {
          expect(response.request().headers()["if-none-match"]).toBeUndefined();
          expect(Number(response.headers()["content-length"])).toBe(sizeBytes);
        } else expect(response.request().headers()["if-none-match"]).toBe(tag);
        await expect(canvas).toBeVisible({ timeout: 75000 });
        await page
          .locator(".ant-drawer-content")
          .filter({ has: stage })
          .locator(".ant-drawer-close")
          .click();
        await expect(canvas).toHaveCount(0);
        if (status === 200) await readyImage();
      };
      await reopen(304);
      await page.evaluate(
        () =>
          new Promise<void>((resolve, reject) => {
            const drop = indexedDB.deleteDatabase("l3dp.h5.preview");
            drop.onsuccess = () => resolve();
            drop.onerror = () => reject(drop.error);
          }),
      );
      await reopen(200);
      await reopen(304);
      await ui.nav("mine");
      await ui.logout();
      await expect.poll(() => cachedSources(page)).toBe(0);
      await expect.poll(() => cachedSources(page, "thumbnails")).toBe(0);
    }
    await new L3dpNavigationPage(adminPage).goto("customers");
    const actions = adminPage
      .getByTestId(`l3dp-customer-account-${customerId}`)
      .locator("xpath=ancestor::td[1]");
    await actions.getByRole("button", { name: /模\s*型/ }).click();
    const adminStream = adminPage.waitForResponse(
      (r) =>
        new URL(r.url()).pathname ===
        clientPath(`platform/models/${id}/preview`),
      { timeout: 30000 },
    );
    await adminPage.getByTestId(`l3dp-platform-preview-${id}`).click();
    expect((await adminStream).status()).toBe(200);
    await expect(
      adminPage
        .getByTestId("l3dp-model-preview-stage")
        .locator("canvas")
        .first(),
    ).toBeVisible({ timeout: 75000 });
    await expect(
      adminPage.getByRole("button", { name: "放大", exact: true }),
    ).toBeEnabled();
    await adminPage.screenshot({ path: fixture.image("admin-large-preview") });
  } finally {
    await fixture.dispose();
  }
});

function largePreviewCube() {
  const n = 256;
  const data = Buffer.alloc(84 + 12 * n * n * 50);
  data.writeUInt32LE(12 * n * n, 80);
  let offset = 84;
  for (let axis = 0; axis < 3; axis++)
    for (const side of [0, 1]) {
      for (let x = 0; x < n; x++)
        for (let y = 0; y < n; y++) {
          const order = side ? [0, 1, 3, 0, 3, 2] : [0, 3, 1, 0, 2, 3];
          for (let i = 0; i < 6; i++) {
            const k = order[i]!;
            const base = offset + 12 + (i % 3) * 12;
            data.writeFloatLE(side * 16, base + axis * 4);
            data.writeFloatLE((x + (k & 1)) / 16, base + ((axis + 1) % 3) * 4);
            data.writeFloatLE((y + (k >> 1)) / 16, base + ((axis + 2) % 3) * 4);
            if (i % 3 === 2) offset += 50;
          }
        }
    }
  return data;
}
