import type {
  APIRequestContext,
  APIResponse,
  BrowserContext,
} from "@playwright/test";
import { request } from "@playwright/test";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { createAdminApiContext } from "@host-tests/fixtures/plugin";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";
import { ClientFixture, boxSTL } from "../support/l3dp-client-fixture";
import { L3dpPricingPage } from "../pages/L3dpPricingPage";

interface Policy {
  version: number;
  startFeePerPieceFen: number;
  minimumMaterialFen: number;
  shippingFeeFen: number;
  standardFirstWeightG: number;
  standardExtraWeightG: number;
  standardExtraFeeFen: number;
  expressFirstWeightG: number;
  expressFirstFeeFen: number;
  expressExtraWeightG: number;
  expressExtraFeeFen: number;
  packagingWeightG: number;
  expeditedRateBps: number;
  postProcesses: Array<{
    code: string;
    name: string;
    rateBps: number;
    enabled: boolean;
  }>;
}
interface MenuNode {
  id: number;
  perms: string;
  children?: MenuNode[];
}
interface Quote {
  quoteDigest: string;
  items: Array<{
    modelId: number;
    materialId: number;
    quantity: number;
    unitAmountFen: number;
    goodsAmountFen: number;
  }>;
  goodsAmountFen: number;
  shippingAmountFen: number;
  rushAmountFen: number;
  totalAmountFen: number;
  pricingSnapshot: unknown;
}
interface Suggestions {
  reason: string;
  candidates: Array<{
    factory: { id: number; name: string };
    sameCity: boolean;
    queueCount: number;
  }>;
}
async function success<T>(pending: Promise<APIResponse>): Promise<T> {
  const response = await pending;
  expect(response.ok()).toBeTruthy();
  const body = await response.json();
  expect(body.code, body.message).toBe(0);
  return body.data as T;
}
function branch(
  nodes: MenuNode[],
  perms: string,
  parents: number[] = [],
): number[] {
  for (const node of nodes) {
    const next = [...parents, node.id];
    if (node.perms === perms) return next;
    const found = branch(node.children || [], perms, next);
    if (found.length) return found;
  }
  return [];
}
function policyValues(policy: Policy) {
  const { version, ...values } = policy;
  return values;
}

test.describe("TC-11 非零计价配置、只读权限与工厂推荐", () => {
  test("TC-11a~f: UI精确保存费用、报价与成交快照、只读拒写、工艺和排单候选不自动派单", async ({
    adminPage,
    browser,
  }) => {
    test.setTimeout(240000);
    adminPage.setDefaultTimeout(15000);
    const admin = await createAdminApiContext();
    const stamp = Date.now();
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    const pricingPath = pluginApiPath("l3dp", "platform/pricing");
    let original: Policy | undefined,
      policyMayHaveChanged = false;
    let roleId = 0,
      readerId = 0,
      materialId = 0,
      orderId = 0;
    const factoryIDs: number[] = [],
      dictIDs: number[] = [];
    let readerAPI: APIRequestContext | null = null,
      fixture: ClientFixture | undefined,
      readerContext: BrowserContext | null = null;
    const processCode = `fee${stamp}`,
      otherProcess = `other${stamp}`,
      postCode = `post_${stamp}`;
    const evidence: Record<string, unknown> = { stamp };
    async function actor(
      username: string,
      password: string,
      roleIds: number[],
    ) {
      const user = await success<{ id: number }>(
        admin.post("user", {
          data: { username, password, nickname: username, status: 1, roleIds },
        }),
      );
      const login = await success<{ accessToken: string }>(
        admin.post("auth/login", {
          data: { username, password, clientType: "web" },
        }),
      );
      return {
        id: user.id,
        api: await request.newContext({
          baseURL: config.apiBaseURL,
          extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
        }),
      };
    }
    try {
      original = await success<Policy>(admin.get(pricingPath));
      expect(original.postProcesses.length).toBeLessThan(50);
      const ui = new L3dpPricingPage(adminPage);
      await ui.goto();
      const visual = new L3dpVisualPage(adminPage);
      for (const width of [1440, 768, 639]) {
        await adminPage.setViewportSize({ width, height: 960 });
        await ui.goto();
        await visual.pageBounds(ui.panel);
        for (const label of [
          "单件最低材料费（元）",
          "每件开机费（元）",
          "加急费率（%）",
        ]) {
          const lines = await ui.panel.getByLabel(label).evaluate((element) => {
            const labels = (element as HTMLInputElement).labels;
            if (!labels?.[0]) return -1;
            const walker = document.createTreeWalker(
              labels[0],
              NodeFilter.SHOW_TEXT,
            );
            const rows: number[] = [];
            let text: Node | null;
            while ((text = walker.nextNode())) {
              if (!text.textContent?.trim()) continue;
              const range = document.createRange();
              range.selectNodeContents(text);
              for (const rect of range.getClientRects())
                if (rect.width > 0) rows.push(Math.round(rect.y));
            }
            return new Set(rows).size;
          });
          expect(lines, `${label}在${width}px应单行显示`).toBe(1);
        }
        await visual.capture(
          path.join(captures, `${stamp}-pricing-${width}-layout.png`),
        );
        if (width === 639) {
          evidence.narrowFooter = await ui.revealFooter(true);
          await visual.capture(
            path.join(captures, `${stamp}-pricing-639-footer.png`),
          );
        }
      }
      await adminPage.setViewportSize({ width: 1440, height: 720 });
      await ui.goto();
      evidence.editorHeightSeries = await ui.heightSeries(
        true,
        path.join(captures, `${stamp}-pricing-editor-height`),
      );
      await adminPage.setViewportSize({ width: 1440, height: 960 });
      await ui.goto();
      await ui.fees("-1", "1.25", "100.01");
      await ui.save();
      await expect(ui.panel.getByText("限0至100%")).toBeVisible();
      await expect(ui.panel.getByText("限0至1000万元")).toBeVisible();
      await ui.fees("1.00", "1.25", "20");
      await ui.openShipping();
      await ui.applyRates("7.999", "0");
      await expect(ui.shipping.getByText("限1至1000000整数克")).toBeVisible();
      await expect(
        ui.shipping.getByText("0至1000万元，最多2位小数", { exact: true }),
      ).toBeVisible();
      expect((await success<Policy>(admin.get(pricingPath))).version).toBe(
        original.version,
      );
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-pricing-invalid.png`),
        fullPage: false,
        animations: "disabled",
      });
      await ui.applyRates("7.99", "250");
      await expect(ui.shipping).toBeHidden();
      await expect(ui.panel.getByTestId("l3dp-shipping-summary")).toContainText(
        "¥7.99",
      );
      expect((await success<Policy>(admin.get(pricingPath))).version).toBe(
        original.version,
      );
      await ui.addPostProcess(postCode, `验收精细打磨${stamp}`, "3.50");
      policyMayHaveChanged = true;
      const [savedResponse] = await Promise.all([
        adminPage.waitForResponse(
          (r) =>
            new URL(r.url()).pathname === pricingPath &&
            r.request().method() === "PUT",
        ),
        ui.save(),
      ]);
      expect((await savedResponse.json()).code).toBe(0);
      let configured = await success<Policy>(admin.get(pricingPath));
      expect(configured).toMatchObject({
        startFeePerPieceFen: 125,
        minimumMaterialFen: 100,
        shippingFeeFen: 799,
        standardFirstWeightG: 1000,
        standardExtraWeightG: 250,
        standardExtraFeeFen: 201,
        expressFirstWeightG: 1100,
        expressFirstFeeFen: 1299,
        expressExtraWeightG: 500,
        expressExtraFeeFen: 310,
        packagingWeightG: 150,
        expeditedRateBps: 2000,
        version: original.version + 1,
      });
      expect(
        configured.postProcesses.find((item) => item.code === postCode),
      ).toMatchObject({ rateBps: 350, enabled: true });
      await expect(
        ui.panel.getByText("3.5%", { exact: true }).first(),
      ).toBeVisible();
      await visual.gridAlignment(ui.panel);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-pricing-configured.png`),
        fullPage: false,
        animations: "disabled",
      });
      const stale = await admin.put(pricingPath, {
        data: { ...configured, version: original.version },
      });
      expect((await stale.json()).code).not.toBe(0);

      const configuredValues = policyValues(configured);
      const fiftyPosts = [...configured.postProcesses];
      while (fiftyPosts.length < 50) {
        const index = fiftyPosts.length;
        fiftyPosts.push({
          code: `height_${stamp}_${index}`,
          name: `高度验收后处理${stamp}-${index}`,
          rateBps: 100 + index,
          enabled: true,
        });
      }
      const lastPostName = fiftyPosts.at(-1)!.name;
      const fiftyPolicy = await success<Policy>(
        admin.put(pricingPath, {
          data: { ...configured, postProcesses: fiftyPosts },
        }),
      );
      expect(fiftyPolicy.postProcesses).toHaveLength(50);
      await adminPage.setViewportSize({ width: 1440, height: 960 });
      await ui.goto();
      evidence.fiftyRowsEditor = await ui.scrollPostsToEnd(lastPostName, true);
      await visual.capture(
        path.join(captures, `${stamp}-pricing-50-last-editor.png`),
      );

      const menus = await success<{ list: MenuNode[] }>(admin.get("menu"));
      const menuIds = branch(menus.list, "l3dp:pricing:read");
      expect(menuIds.length).toBeGreaterThan(0);
      roleId = (
        await success<{ id: number }>(
          admin.post("role", {
            data: {
              name: `计价只读${stamp}`,
              key: `fee_read_${stamp}`,
              menuIds,
              dataScope: 2,
              status: 1,
            },
          }),
        )
      ).id;
      const reader = await actor(`fee_reader_${stamp}`, "E2ePricing123", [
        roleId,
      ]);
      readerId = reader.id;
      readerAPI = reader.api;
      await success<Policy>(readerAPI.get(pricingPath));
      expect(
        (await readerAPI.put(pricingPath, { data: configured })).status(),
      ).toBe(403);
      readerContext = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1440, height: 960 },
      });
      const readerPage = await readerContext.newPage();
      const login = new LoginPage(readerPage);
      await login.goto();
      await login.loginAndWaitForRedirect(
        `fee_reader_${stamp}`,
        "E2ePricing123",
      );
      const readonly = new L3dpPricingPage(readerPage);
      await readonly.goto();
      await expect(readonly.panel.getByTestId("l3dp-pricing-save")).toHaveCount(
        0,
      );
      await expect(
        readonly.panel.getByTestId("l3dp-pricing-post-add"),
      ).toHaveCount(0);
      await expect(readonly.panel.getByLabel("每件开机费（元）")).toBeHidden();
      await expect(
        readonly.panel
          .locator(".ant-descriptions")
          .getByText("20%", { exact: true }),
      ).toBeVisible();
      await expect(
        readonly.panel.getByTestId("l3dp-shipping-edit"),
      ).toHaveCount(0);
      await expect(
        readonly.panel.getByTestId("l3dp-shipping-summary"),
      ).toContainText("¥12.99");
      await expect(
        readonly.panel
          .locator(".ant-descriptions")
          .getByText("¥1.25", { exact: true }),
      ).toBeVisible();
      await expect(
        readonly.panel
          .getByText(`验收精细打磨${stamp}`, { exact: true })
          .first(),
      ).toBeVisible();
      await readerPage.screenshot({
        path: path.join(captures, `${stamp}-pricing-readonly.png`),
        fullPage: false,
        animations: "disabled",
      });
      evidence.readonlyHeightSeries = await readonly.heightSeries(
        false,
        path.join(captures, `${stamp}-pricing-readonly-height`),
      );
      await readerPage.setViewportSize({ width: 1440, height: 960 });
      evidence.fiftyRowsReadonly = await readonly.scrollPostsToEnd(
        lastPostName,
        false,
      );
      await readerPage.screenshot({
        path: path.join(captures, `${stamp}-pricing-50-last-readonly.png`),
        fullPage: false,
        animations: "disabled",
      });
      // Restore the configured business values with a fresh CAS version before quote/order tests.
      const latestFifty = await success<Policy>(admin.get(pricingPath));
      configured = await success<Policy>(
        admin.put(pricingPath, {
          data: { ...configured, version: latestFifty.version },
        }),
      );
      expect(policyValues(configured)).toEqual(configuredValues);

      fixture = await ClientFixture.create();
      const customer = await fixture.actor("pricing");
      const customerAPI = customer.api;
      const { customerId } = await fixture.register(customer);
      for (const code of [processCode, otherProcess])
        dictIDs.push(
          (
            await success<{ id: number }>(
              admin.post("dict/data", {
                data: {
                  dictType: "l3dp_print_process",
                  label: `计价工艺${code}`,
                  value: code,
                  sort: 1,
                  status: 1,
                },
              }),
            )
          ).id,
        );
      materialId = (
        await success<{ id: number }>(
          admin.post(pluginApiPath("l3dp", "platform/materials"), {
            data: {
              code: `FEE${stamp}`,
              name: `计价材料${stamp}`,
              processCode,
              status: "active",
              densityGCm3: "1.24",
              pricePerGramFen: "20",
              pricingParams: { weightFactor: "1" },
            },
          }),
        )
      ).id;
      // New orders require an owned, archived model; 10 mm cubed is exactly 1 cm³.
      const upload = await success<{ fileId: string }>(
        customerAPI.post(pluginApiPath("l3dp", "customer/files"), {
          multipart: {
            file: {
              name: `pricing-${stamp}.stl`,
              mimeType: "application/octet-stream",
              buffer: boxSTL(`pricing-${stamp}`),
            },
          },
        }),
      );
      fixture.files.add(upload.fileId);
      const { id: modelId } = await success<{ id: number }>(
        customerAPI.post(pluginApiPath("l3dp", "customer/models"), {
          data: { fileId: upload.fileId },
        }),
      );
      await expect
        .poll(
          async () =>
            (
              await success<{ status: string }>(
                customerAPI.get(
                  pluginApiPath("l3dp", `customer/models/${modelId}`),
                ),
              )
            ).status,
          { timeout: 90000 },
        )
        .toBe("ready");
      const query = {
        "modelIds[]": String(modelId),
        "materialIds[]": String(materialId),
        "quantities[]": "2",
        "postProcessCodes[]": postCode,
        expedited: true,
      };
      const quote = await success<Quote>(
        customerAPI.get(pluginApiPath("l3dp", "customer/quotation"), {
          params: query,
        }),
      );
      // (max(25, 100) + 125) × 2 = 450 fen. Round 3.5% and 20% independently to 50 and 100 fen.
      expect(quote).toMatchObject({
        pricingSnapshot: {
          basePrintingFen: 450,
          expeditedRateBps: 2000,
          postProcesses: [{ code: postCode, rateBps: 350, amountFen: 50 }],
        },
        goodsAmountFen: 500,
        shippingAmountFen: 799,
        rushAmountFen: 100,
        totalAmountFen: 1399,
      });
      expect(quote.items[0]).toMatchObject({
        unitAmountFen: 225,
        goodsAmountFen: 450,
      });
      const address = (
        await success<{ id: number }>(
          customerAPI.post(pluginApiPath("l3dp", "customer/addresses"), {
            data: {
              receiverName: "计价验收",
              receiverPhone: "13800000011",
              province: "广东省",
              city: "深圳市",
              district: "南山区",
              address: "独立验收地址",
              isDefault: true,
            },
          }),
        )
      ).id;
      const addressBook = await success<{
        items: Array<{ id: number; digest: string }>;
      }>(customerAPI.get(pluginApiPath("l3dp", "customer/addresses")));
      const place = {
        quoteDigest: quote.quoteDigest,
        items: quote.items.map((item) => ({
          ...item,
          postProcessCodes: [postCode],
        })),
        addressId: address,
        addressDigest: addressBook.items.find((item) => item.id === address)!
          .digest,
        goodsAmountFen: quote.goodsAmountFen,
        shippingAmountFen: quote.shippingAmountFen,
        rushAmountFen: quote.rushAmountFen,
        totalAmountFen: quote.totalAmountFen,
        expedited: true,
        idempotencyKey: `fees-${stamp}`,
      };
      const order = await success<{ id: number; feesSnapshot: unknown }>(
        customerAPI.post(pluginApiPath("l3dp", "customer/orders"), {
          data: place,
        }),
      );
      orderId = order.id;
      const changed = await success<Policy>(
        admin.put(pricingPath, {
          data: { ...configured, startFeePerPieceFen: 250 },
        }),
      );
      const retained = await success<{
        items: Array<{ postProcesses: Array<{ code: string; name: string }> }>;
        order: {
          goodsAmountFen: number;
          shippingAmountFen: number;
          rushAmountFen: number;
          totalAmountFen: number;
          feesSnapshot: unknown;
        };
      }>(customerAPI.get(pluginApiPath("l3dp", `customer/orders/${orderId}`)));
      expect(retained.order).toMatchObject({
        goodsAmountFen: 500,
        shippingAmountFen: 799,
        rushAmountFen: 100,
        totalAmountFen: 1399,
      });
      expect(retained.order.feesSnapshot).toEqual(order.feesSnapshot);
      expect(retained.items[0]!.postProcesses).toMatchObject([
        { code: postCode, name: `验收精细打磨${stamp}` },
      ]);
      const requote = await success<Quote>(
        customerAPI.get(pluginApiPath("l3dp", "customer/quotation"), {
          params: query,
        }),
      );
      expect(requote.goodsAmountFen).toBe(750);
      expect(requote.rushAmountFen).toBe(150);
      const oldPrice = await customerAPI.post(
        pluginApiPath("l3dp", "customer/orders"),
        { data: { ...place, idempotencyKey: `stale-fee-${stamp}` } },
      );
      expect((await oldPrice.json()).code).not.toBe(0);

      const modes = [
        {
          name: "同城匹配",
          city: "深圳市",
          codes: [processCode],
          limit: 2,
          status: "active",
        },
        {
          name: "异城匹配",
          city: "东莞市",
          codes: [processCode],
          limit: 0,
          status: "active",
        },
        {
          name: "同城满载",
          city: "深圳市",
          codes: [processCode],
          limit: 1,
          status: "active",
        },
        {
          name: "工艺不符",
          city: "深圳市",
          codes: [otherProcess],
          limit: 0,
          status: "active",
        },
        {
          name: "停用工厂",
          city: "深圳市",
          codes: [processCode],
          limit: 0,
          status: "disabled",
        },
      ];
      for (const [index, mode] of modes.entries())
        factoryIDs.push(
          (
            await success<{ id: number }>(
              admin.post(pluginApiPath("l3dp", "platform/factories"), {
                data: {
                  code: `PF${index}${stamp}`,
                  name: `${mode.name}${stamp}`,
                  contactName: "验收工厂",
                  contactPhone: "13800000012",
                  province: "广东省",
                  city: mode.city,
                  address: "仅测试夹具地址",
                  status: mode.status,
                  supportedProcessCodes: mode.codes,
                  maxConcurrentOrders: mode.limit,
                },
              }),
            )
          ).id,
        );
      for (const [index, factoryId] of [
        [0, factoryIDs[0]],
        [2, factoryIDs[2]],
      ] as const)
        queryPgScalar(
          `INSERT INTO plugin_l3dp_order(order_no,customer_id,factory_id,assigned_at,status,review_status,reviewed_by,reviewed_at,receiver_snapshot,goods_amount_fen,total_amount_fen,paid_amount_fen,paid_goods_amount_fen,paid_at,idempotency_key,request_hash) VALUES('FEEQUEUE${index}${stamp}',${customerId},${factoryId},CURRENT_TIMESTAMP,'pending_production','approved','1',CURRENT_TIMESTAMP,'{}',25,25,25,25,CURRENT_TIMESTAMP,'fee-queue-${index}-${stamp}','${String(stamp).padStart(64, "0")}') RETURNING id`,
        );
      execPgSQL(
        `UPDATE plugin_l3dp_order SET status='pending_production',review_status='approved',reviewed_by='1',reviewed_at=CURRENT_TIMESTAMP,paid_at=CURRENT_TIMESTAMP,paid_amount_fen=total_amount_fen,paid_goods_amount_fen=goods_amount_fen,version=version+1 WHERE id=${orderId}`,
      );
      const suggested = await success<Suggestions>(
        admin.get(
          pluginApiPath(
            "l3dp",
            `platform/orders/${orderId}/factory-suggestions`,
          ),
        ),
      );
      expect(
        suggested.candidates.map((candidate) => candidate.factory.id),
      ).toEqual(factoryIDs.slice(0, 2));
      expect(suggested.candidates[0]).toMatchObject({
        sameCity: true,
        queueCount: 1,
      });
      expect(
        Number(
          queryPgScalar(
            `SELECT coalesce(factory_id,0) FROM plugin_l3dp_order WHERE id=${orderId}`,
          ),
        ),
      ).toBe(0);
      const factoryDialog = await ui.factoryDialog(orderId);
      const candidates = factoryDialog.getByTestId("l3dp-factory-suggestions");
      await expect(
        candidates.getByTestId(`l3dp-use-factory-${factoryIDs[0]}`),
      ).toBeVisible();
      await expect(
        candidates.getByTestId(`l3dp-use-factory-${factoryIDs[1]}`),
      ).toBeVisible();
      for (const id of factoryIDs.slice(2))
        await expect(
          candidates.getByTestId(`l3dp-use-factory-${id}`),
        ).toHaveCount(0);
      await candidates.getByTestId(`l3dp-use-factory-${factoryIDs[0]}`).click();
      expect(
        Number(
          queryPgScalar(
            `SELECT coalesce(factory_id,0) FROM plugin_l3dp_order WHERE id=${orderId}`,
          ),
        ),
      ).toBe(0);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-factory-suggestions.png`),
        fullPage: false,
        animations: "disabled",
      });
      const [assigned] = await Promise.all([
        adminPage.waitForResponse(
          (r) =>
            r.url().includes(`/orders/${orderId}/factory`) &&
            r.request().method() === "PUT",
        ),
        factoryDialog
          .getByRole("button", { name: /确\s*认/, exact: true })
          .click(),
      ]);
      expect((await assigned.json()).code).toBe(0);
      const assignedOrder = await success<{
        order: { factoryId: number; status: string };
      }>(admin.get(pluginApiPath("l3dp", `platform/orders/${orderId}`)));
      expect(assignedOrder.order).toMatchObject({
        factoryId: factoryIDs[0],
        status: "pending_production",
      });
      Object.assign(evidence, {
        configured,
        changedVersion: changed.version,
        quote,
        requoteGoodsFen: requote.goodsAmountFen,
        frozenFees: retained.order,
        suggestions: suggested,
        assigned: assignedOrder.order,
      });
    } finally {
      try {
        if (original && policyMayHaveChanged) {
          const latest = await success<Policy>(admin.get(pricingPath));
          const restored = await success<Policy>(
            admin.put(pricingPath, {
              data: { ...original, version: latest.version },
            }),
          );
          expect(policyValues(restored)).toEqual(policyValues(original));
          evidence.restored = {
            version: restored.version,
            valuesMatchOriginal: true,
          };
        }
      } finally {
        await readerContext?.close();
        await readerAPI?.dispose();
        if (orderId)
          execPgSQL(
            `DELETE FROM plugin_l3dp_order_read WHERE order_id=${orderId}`,
          );
        await fixture?.dispose();
        for (const id of factoryIDs)
          await admin.delete(pluginApiPath("l3dp", `platform/factories/${id}`));
        if (materialId)
          await admin.delete(
            pluginApiPath("l3dp", `platform/materials/${materialId}`),
          );
        for (const id of dictIDs) await admin.delete(`dict/data/${id}`);
        if (readerId) await admin.delete(`user/${readerId}`);
        if (roleId) await admin.delete(`role/${roleId}`);
        await writeFile(
          path.join(captures, `${stamp}-pricing-factory-verification.json`),
          JSON.stringify(evidence, null, 2),
        );
        await admin.dispose();
      }
    }
  });
});
