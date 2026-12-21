import type { APIRequestContext } from "@playwright/test";
import { request } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import { L3dpOrderPage } from "../pages/L3dpOrderPage";
import { L3dpShipmentPage } from "../pages/L3dpShipmentPage";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";

test.describe("TC-5 l3dp 订单审核与生产完成", () => {
  test.beforeAll(async () => {
    const baseline = await createAdminApiContext();
    try {
      for (const id of ["linapro-extlogin-core", "l3dp"]) {
        const state = await findPlugin(baseline, id);
        expect(state?.installed, `${id} must be installed`).toBeTruthy();
        expect(state?.enabled, `${id} must be enabled`).toBeTruthy();
      }
    } finally {
      await baseline.dispose();
    }
  });
  test("TC-5a~g: 预计发货时间、审图后拒退、生产签收完成与评价回复保留原文", async ({
    adminPage,
  }) => {
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const ui = new L3dpOrderPage(adminPage);
    const stamp = Date.now();
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    let customerApi: APIRequestContext | null = null;
    let userId = 0,
      customerId = 0,
      orderId = 0,
      modelId = 0,
      factoryId = 0,
      materialId = 0;
    try {
      const account = await api.post("user", {
        data: {
          username: `139${String(stamp).slice(-8)}`,
          password: "E2eOrder123",
          nickname: "订单隔离测试客户",
          status: 1,
          roleIds: [],
        },
      });
      const accountPayload = await account.json();
      expect(accountPayload.code).toBe(0);
      userId = Number(accountPayload.data.id);
      expect(userId).toBeGreaterThan(0);
      const login = await api.post("auth/login", {
        data: {
          username: `139${String(stamp).slice(-8)}`,
          password: "E2eOrder123",
          clientType: "mobile",
        },
      });
      const loginPayload = await login.json();
      expect(loginPayload.code).toBe(0);
      customerApi = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: {
          Authorization: `Bearer ${loginPayload.data.accessToken}`,
        },
      });
      const factory = await api.post(
        pluginApiPath("l3dp", "platform/factories"),
        {
          data: {
            code: `FACT${stamp}`,
            name: `订单测试工厂${stamp}`,
            status: "active",
            contactName: "工厂联系人",
            contactPhone: "13800000001",
            province: "广东省",
            city: "深圳市",
            district: "南山区",
            address: "隔离测试地址",
          },
        },
      );
      const factoryPayload = await factory.json();
      expect(factoryPayload.code).toBe(0);
      factoryId = Number(factoryPayload.data.id);
      expect(factoryId).toBeGreaterThan(0);
      const material = await api.post(
        pluginApiPath("l3dp", "platform/materials"),
        {
          data: {
            code: `OMAT${stamp}`,
            name: `订单材料${stamp}`,
            status: "active",
            densityGCm3: "1.24",
            pricePerGramFen: "20",
            pricingParams: { weightFactor: "1" },
          },
        },
      );
      const materialPayload = await material.json();
      expect(materialPayload.code).toBe(0);
      materialId = Number(materialPayload.data.id);
      expect(materialId).toBeGreaterThan(0);
      // Only this test's new records bypass external payment/geometry. Signed protocols and parser correctness have separate backend coverage.
      customerId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_customer(host_user_id) VALUES ('${userId}') RETURNING id`,
        ),
      );
      expect(customerId).toBeGreaterThan(0);
      modelId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_model(customer_id,source_file_id,sha256,extension,size_bytes,parse_status,parse_version,base_metrics,parsed_at,next_action_at) VALUES (${customerId},'E2E-${stamp}','${String(stamp).padStart(64, "0")}','stl',214,'ready','fixture','{"volumeCm3":"1","dimensionsMm":["10","10","10"],"unit":"mm","watertight":true}',CURRENT_TIMESTAMP,'2099-01-01') RETURNING id`,
        ),
      );
      expect(modelId).toBeGreaterThan(0);
      orderId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_order(order_no,customer_id,status,receiver_snapshot,goods_amount_fen,total_amount_fen,paid_amount_fen,paid_goods_amount_fen,paid_at,idempotency_key,request_hash) VALUES ('E2EORDER${stamp}',${customerId},'pending_review','{"name":"隔离客户","phone":"13800000002","province":"广东省","city":"深圳市","district":"南山区","address":"隔离测试收件地址"}',10000,10000,10000,10000,CURRENT_TIMESTAMP,'e2e-${stamp}','${String(stamp).padStart(64, "0")}') RETURNING id`,
        ),
      );
      expect(orderId).toBeGreaterThan(0);
      execPgSQL(
        `INSERT INTO plugin_l3dp_order_item(order_id,model_id,material_id,material_snapshot,quantity,print_spec,estimated_weight_g,unit_amount_fen,goods_amount_fen,pricing_snapshot) VALUES (${orderId},${modelId},${materialId},'{"name":"订单测试PLA","color":"白色"}',1,'{"metrics":{"dimensionsMm":["10","10","10"],"volumeCm3":"1","estimated":true}}',1.24,10000,10000,'{}')`,
      );
      const detail = await ui.goto(orderId, `E2EORDER${stamp}`);
      const actions = detail.getByTestId("l3dp-order-actions");
      await expect(actions).toContainText("含估算体积，请核对模型原件");
      await expect(detail.getByText("估算体积 1 cm³")).toBeVisible();
      // A transport mapping that omitted the decision must never select a commercial branch.
      const missingDecision = await api.put(
        pluginApiPath("l3dp", `platform/orders/${orderId}/review`),
        { data: { version: 0, note: "缺少结论" } },
      );
      expect((await missingDecision.json()).errorCode).toBe("L3DP_INVALID");
      expect(
        queryPgScalar(
          `SELECT status FROM plugin_l3dp_order WHERE id=${orderId}`,
        ),
      ).toBe("pending_review");
      await expect(
        detail.getByText(`E2EORDER${stamp}`, { exact: true }),
      ).toBeVisible();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-order-paid-review.png`),
        fullPage: true,
        animations: "disabled",
      });
      // TC-5g: exercise the platform editor on this exact paid order before any production transitions.
      const endpoint = pluginApiPath(
        "l3dp",
        `platform/orders/${orderId}/expected-shipment`,
      );
      const tomorrow = new Date(stamp + (24 + 8) * 3600000)
        .toISOString()
        .slice(0, 10);
      const [year, month, day] = tomorrow.split("-").map(Number);
      const currentYear = new Date(stamp + 8 * 3600000).getUTCFullYear();
      const prefix = `预计${year === currentYear ? "" : year + "年"}${month}月${day}日`;
      const firstTime = Date.parse(`${tomorrow}T23:00:00+08:00`);
      const denied = await customerApi.put(endpoint, {
        data: { version: 0, expectedShipAt: firstTime },
      });
      expect(denied.status()).toBe(403);
      const estimate = detail.getByTestId("l3dp-expected-ship-detail");
      const rowEstimate = adminPage
        .getByTestId(`l3dp-expected-ship-${orderId}`)
        .filter({ visible: true });
      await expect(estimate).toHaveCount(0);
      const steps = [
        {
          value: `${tomorrow} 23:00`,
          text: `${prefix}23点前发出`,
          expectedShipAt: firstTime,
        },
        {
          value: `${tomorrow} 23:30`,
          text: `${prefix}23点30分前发出`,
          expectedShipAt: firstTime + 30 * 60000,
        },
        { value: "", text: "", expectedShipAt: 0 },
      ];
      for (const [version, step] of steps.entries()) {
        await ui.openEstimate(steps[version - 1]?.value ?? "");
        await adminPage.screenshot({
          path: path.join(
            captures,
            `${stamp}-order-estimate-${version}-form.png`,
          ),
          animations: "disabled",
        });
        expect(await ui.saveEstimate(orderId, step.value)).toEqual({
          version,
          expectedShipAt: step.expectedShipAt,
        });
        for (const marker of [estimate, rowEstimate]) {
          if (step.text) await expect(marker).toHaveText(step.text);
          else await expect(marker).toHaveCount(0);
        }
        const customerDetail = await customerApi.get(
          pluginApiPath("l3dp", `customer/orders/${orderId}`),
        );
        const result = await customerDetail.json();
        expect(result.code, result.message).toBe(0);
        expect(result.data.order).toMatchObject({
          status: "pending_review",
          expectedShipAt: step.expectedShipAt,
          totalAmountFen: 10000,
        });
        await adminPage.screenshot({
          path: path.join(
            captures,
            `${stamp}-order-estimate-${version}-result.png`,
          ),
          animations: "disabled",
        });
      }
      const stale = await api.put(endpoint, {
        data: { version: 0, expectedShipAt: firstTime },
      });
      expect((await stale.json()).errorCode).toBe("L3DP_CONFLICT");
      const reviewed = adminPage.waitForResponse(
        (r) =>
          r.url().includes(`/orders/${orderId}/review`) &&
          r.request().method() === "PUT",
      );
      await ui.approve();
      expect((await (await reviewed).json()).code).toBe(0);
      await expect(
        detail.getByRole("button", { name: "分配工厂", exact: true }),
      ).toBeVisible();
      await expect(actions).not.toContainText("含估算体积，请核对模型原件");
      await expect(detail.getByText("估算体积 1 cm³")).toBeVisible();
      const refused = await customerApi.post(
        pluginApiPath("l3dp", `customer/orders/${orderId}/refund`),
        { data: { note: "审核后应拒绝" } },
      );
      expect((await refused.json()).code).not.toBe(0);
      await ui.factory(`订单测试工厂${stamp}`);
      await expect(
        detail.getByRole("button", { name: "记录开始生产", exact: true }),
      ).toBeVisible();
      expect(
        JSON.parse(
          queryPgScalar(
            `SELECT detail::text FROM plugin_l3dp_order_event WHERE order_id=${orderId} AND event_type='assigned'`,
          ),
        ),
      ).toEqual({ fromFactoryId: 0, toFactoryId: factoryId });
      await ui.confirmAction("记录开始生产");
      await expect(
        detail.getByRole("button", { name: "记录生产完成", exact: true }),
      ).toBeVisible();
      await ui.confirmAction("记录生产完成");
      await expect(
        detail.getByText("待发货", { exact: true }).first(),
      ).toBeVisible();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-order-production-finished.png`),
        fullPage: true,
        animations: "disabled",
      });
      // Carrier pickup/delivery facts are simulated only on this isolated order, without contacting SF.
      execPgSQL(
        `INSERT INTO plugin_l3dp_shipment(order_id,factory_id,request_no,carrier_product,tracking_no,sender_snapshot,receiver_snapshot,package_snapshot,status,picked_up_at,next_action_at) VALUES (${orderId},${factoryId},'E2ESF${stamp}','1','E2ETRACK${stamp}','{}','{}','{}','picked_up',CURRENT_TIMESTAMP,'2099-01-01'); UPDATE plugin_l3dp_order SET status='shipped',version=version+1 WHERE id=${orderId}`,
      );
      await ui.refresh();
      await expect(
        detail.getByText("已发货", { exact: true }).first(),
      ).toBeVisible();
      await expect(detail.getByTestId("l3dp-expected-ship-edit")).toHaveCount(
        0,
      );
      await expect(
        detail.getByRole("button", { name: "确认订单完成", exact: true }),
      ).toHaveCount(0);
      await ui.confirmAction("平台登记工厂已交件");
      await expect(
        detail.getByRole("button", { name: "平台登记工厂已交件", exact: true }),
      ).toHaveCount(0);
      const shipping = await api.get(
        pluginApiPath("l3dp", `platform/orders/${orderId}/shipment`),
      );
      const shippingData = (await shipping.json()).data;
      expect(shippingData.shipment.handedOverAt).toBeGreaterThan(0);
      expect(shippingData.shipment.status).toBe("picked_up");
      let result = await api.get(
        pluginApiPath("l3dp", `platform/orders/${orderId}`),
      );
      let order = (await result.json()).data.order;
      const tooLate = await api.put(endpoint, {
        data: { version: order.version, expectedShipAt: firstTime },
      });
      expect((await tooLate.json()).errorCode).toBe("L3DP_CONFLICT");
      const premature = await api.put(
        pluginApiPath("l3dp", `platform/orders/${orderId}/completion`),
        { data: { version: order.version } },
      );
      expect((await premature.json()).code).not.toBe(0);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-order-await-signature.png`),
        fullPage: true,
        animations: "disabled",
      });
      execPgSQL(
        `UPDATE plugin_l3dp_shipment SET status='delivered',delivered_at=CURRENT_TIMESTAMP,version=version+1 WHERE order_id=${orderId}; UPDATE plugin_l3dp_order SET delivered_at=CURRENT_TIMESTAMP,version=version+1 WHERE id=${orderId}`,
      );
      // The logistics refresh alone must also refresh the commercial order version.
      await new L3dpShipmentPage(adminPage).refresh();
      await expect(
        detail.getByRole("button", { name: "确认订单完成", exact: true }),
      ).toBeVisible();
      await expect(detail.getByText("尚未签收", { exact: true })).toHaveCount(
        0,
      );
      await ui.confirmAction("确认订单完成");
      await expect(
        detail.getByText("已完成", { exact: true }).first(),
      ).toBeVisible();
      result = await api.get(
        pluginApiPath("l3dp", `platform/orders/${orderId}`),
      );
      order = (await result.json()).data.order;
      expect(order.status).toBe("completed");
      expect(order.completedAt).toBeGreaterThan(0);
      expect(order.reviewStatus).toBe("approved");
      expect(order.paidGoodsAmountFen).toBe(10000);
      expect(
        queryPgScalar(
          `SELECT status FROM plugin_l3dp_order WHERE id=${orderId}`,
        ),
      ).toBe("completed");
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-order-completed.png`),
        fullPage: true,
        animations: "disabled",
      });
      const reviewContent = `完成后客户原始评价${stamp}`;
      const reviewedOrder = await (
        await customerApi.post(
          pluginApiPath("l3dp", `customer/orders/${orderId}/review`),
          { data: { score: 5, content: reviewContent } },
        )
      ).json();
      expect(reviewedOrder.code).toBe(0);
      const reviewId = Number(reviewedOrder.data.id);
      const moderation = adminPage.waitForResponse(
        (r) =>
          r.url().includes(`/platform/reviews/${reviewId}`) &&
          r.request().method() === "PUT",
        { timeout: 30000 },
      );
      await ui.moderateReview(reviewId, `感谢客户反馈${stamp}`);
      expect((await (await moderation).json()).code).toBe(0);
      const reviewList = (
        await (
          await api.get(pluginApiPath("l3dp", "platform/reviews"), {
            params: { orderNo: `E2EORDER${stamp}`, page: 1, pageSize: 20 },
          })
        ).json()
      ).data.items;
      expect(reviewList).toHaveLength(1);
      expect(reviewList[0]).toMatchObject({
        score: 5,
        content: reviewContent,
        reply: `感谢客户反馈${stamp}`,
        visibility: "hidden",
      });
      await expect(
        adminPage.getByText(`感谢客户反馈${stamp}`, { exact: true }).first(),
      ).toBeVisible();
      await new L3dpVisualPage(adminPage).gridAlignment(
        adminPage.getByTestId("l3dp-review-panel"),
      );
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-review-replied.png`),
        fullPage: false,
        animations: "disabled",
      });
    } finally {
      if (Number.isSafeInteger(orderId) && orderId > 0)
        execPgSQL(
          `DELETE FROM plugin_l3dp_order_review WHERE order_id=${orderId}; DELETE FROM plugin_l3dp_shipment_event WHERE shipment_id IN (SELECT id FROM plugin_l3dp_shipment WHERE order_id=${orderId}); DELETE FROM plugin_l3dp_shipment WHERE order_id=${orderId}; DELETE FROM plugin_l3dp_order_event WHERE order_id=${orderId}; DELETE FROM plugin_l3dp_order_item WHERE order_id=${orderId}; DELETE FROM plugin_l3dp_order WHERE id=${orderId};`,
        );
      if (Number.isSafeInteger(modelId) && modelId > 0)
        execPgSQL(`DELETE FROM plugin_l3dp_model WHERE id=${modelId};`);
      if (Number.isSafeInteger(customerId) && customerId > 0)
        execPgSQL(`DELETE FROM plugin_l3dp_customer WHERE id=${customerId};`);
      if (customerApi) await customerApi.dispose();
      if (userId) await api.delete(`user/${userId}`);
      if (materialId)
        await api.delete(
          pluginApiPath("l3dp", `platform/materials/${materialId}`),
        );
      if (factoryId)
        await api.delete(
          pluginApiPath("l3dp", `platform/factories/${factoryId}`),
        );
      await api.dispose();
    }
  });
});
