import type { Route } from "@playwright/test";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext } from "@host-tests/fixtures/plugin";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import { L3dpShipmentPage } from "../pages/L3dpShipmentPage";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
} from "../support/l3dp-client-fixture";

// Test-owned wire projections match backend/api/logistics/v1 and never import the Vben runtime.
interface Shipment {
  id: number;
  orderId: number;
  requestNo: string;
  product: string;
  trackingNo: string;
  status: string;
  lastError: string;
  handedOverAt: number;
  pickedUpAt: number;
  deliveredAt: number;
  version: number;
}
interface ShipmentDetail {
  shipment: Shipment;
  events: Array<{ type: string; at: number; description: string }>;
}
interface ShipmentInput {
  product: string;
  package: { weightKg: string; parcelQty: number; cargoName: string };
  pickupStart: number;
  pickupEnd: number;
}

// UI protocol projection only: the browser never forwards shipment reads or actions to SF.
// Real provider signing, acceptance and cancellation have separate protocol/sandbox evidence.
test.describe("TC-25 顺丰预约表单与物流界面契约（不调用承运商）", () => {
  test("TC-25a~g: 包裹校验、固定预约请求、同号核对、确认取消、重约与超时回读", async ({
    adminPage,
  }) => {
    test.setTimeout(120000);
    adminPage.setDefaultTimeout(15000);
    const fixture = await ClientFixture.create();
    const output = fixture.output;
    await mkdir(output, { recursive: true });
    const artifact = (suffix: string) =>
      path.join(output, `${fixture.stamp}-sf-ui-${suffix}`);
    const demoHash = () =>
      queryPgScalar(
        "SELECT md5(COALESCE(json_agg(row_to_json(o) ORDER BY id)::text,'[]')) FROM plugin_l3dp_order o WHERE order_no LIKE 'L3DP_DEMO_ORDER_%'",
      );
    const demoBefore = demoHash();
    const ui = new L3dpShipmentPage(adminPage);
    const submitted: ShipmentInput[] = [];
    const actions: Array<{
      method: string;
      path: string;
      body: string | null;
    }> = [];
    const unexpected: string[] = [];
    const screenshots: string[] = [];
    let orderId = 0,
      customerId = 0,
      factoryId = 0,
      materialId = 0,
      userId = 0;
    let state: ShipmentDetail | undefined;
    let cancellationConfirmed = false,
      checkSubmissionFailure = false,
      queryCount = 0,
      bodyCompleted = false;
    const shipmentId = 9_000_000 + (fixture.stamp % 1_000_000);
    const refusal =
      "顺丰确认不可收派，本次预约已结束。请核对收寄地址和顺丰产品后重新预约。";
    const routeMatch = (url: URL) =>
      url.pathname.startsWith(clientPath("platform/")) &&
      (/\/orders\/\d+\/shipment(?:\/|$)/.test(url.pathname) ||
        /\/shipments(?:\/|$)/.test(url.pathname));
    const project = async (route: Route) => {
      const request = route.request(),
        pathname = new URL(request.url()).pathname;
      const orderPath = clientPath(`platform/orders/${orderId}/shipment`);
      const carrierPath = clientPath(`platform/shipments/${shipmentId}`);
      if (pathname === orderPath && request.method() === "GET" && state) {
        queryCount++;
        await route.fulfill({ json: { code: 0, data: state } });
        return;
      }
      actions.push({
        method: request.method(),
        path: pathname,
        body: request.postData(),
      });
      if (pathname === orderPath && request.method() === "POST" && state) {
        submitted.push(request.postDataJSON());
        if (checkSubmissionFailure) {
          if (submitted.length === 3) {
            await route.fulfill({
              status: 400,
              json: { code: 51, errorCode: "L3DP_INVALID", data: null },
            });
            return;
          }
          // The reservation was committed before the carrier timed out.
          state = {
            shipment: {
              ...state.shipment,
              id: shipmentId + 2,
              requestNo: `UI_TIMEOUT_${fixture.stamp}`,
              status: "unknown",
              lastError: "",
            },
            events: [],
          };
          await route.fulfill({
            status: 503,
            json: { code: 56, errorCode: "L3DP_UNAVAILABLE", data: null },
          });
          return;
        }
        if (cancellationConfirmed) {
          state = {
            shipment: {
              ...state.shipment,
              id: shipmentId + 1,
              requestNo: `UI_REFUSED_${fixture.stamp}`,
              trackingNo: "",
              status: "cancelled",
              lastError: refusal,
            },
            events: [],
          };
          await route.fulfill({ json: { code: 0, data: state.shipment } });
          return;
        }
        state = {
          shipment: {
            ...state.shipment,
            id: shipmentId,
            status: "unknown",
            lastError: "界面受控投影：受理结果待核对，不代表真实顺丰请求",
            version: 1,
          },
          events: [],
        };
        await route.fulfill({ json: { code: 0, data: state.shipment } });
        return;
      }
      if (
        pathname === `${carrierPath}/retry` &&
        request.method() === "POST" &&
        state
      ) {
        state = {
          shipment: {
            ...state.shipment,
            status: "ordered",
            trackingNo: `SF_UI_ONLY_${fixture.stamp}`,
            lastError: "",
            version: 2,
          },
          events: [],
        };
        // The backend retained the mother waybill even though route lookup failed.
        if (
          actions.filter((action) => action.path.endsWith("/retry")).length > 1
        ) {
          await route.fulfill({ json: { code: 0, data: state.shipment } });
          return;
        }
        await route.fulfill({
          status: 503,
          json: { code: 56, errorCode: "L3DP_UNAVAILABLE", data: null },
        });
        return;
      }
      if (pathname === carrierPath && request.method() === "DELETE" && state) {
        if (!cancellationConfirmed) {
          await route.fulfill({
            status: 503,
            json: {
              code: 56,
              message: "顺丰尚未确认取消（界面受控投影）",
              errorCode: "L3DP_UNAVAILABLE",
              data: null,
            },
          });
        } else {
          state = {
            shipment: { ...state.shipment, status: "cancelled", version: 3 },
            events: [],
          };
          await route.fulfill({ json: { code: 0, data: {} } });
        }
        return;
      }
      // Fail closed: a changed URL or unexpected action cannot accidentally book a real parcel.
      unexpected.push(`${request.method()} ${pathname}`);
      await route.fulfill({
        status: 403,
        json: {
          code: 51,
          message: "物流界面测试禁止透传承运商请求",
          data: null,
        },
      });
    };
    await adminPage.route(routeMatch, project);
    try {
      const actor = await fixture.actor("sfui");
      userId = actor.id;
      customerId = (await fixture.register(actor)).customerId;
      materialId = (await fixture.material()).id;
      factoryId = (await fixture.factory()).id;
      orderId = fixture.commercialOrder(
        customerId,
        "SFUI",
        "pending_production",
        materialId,
        factoryId,
      );
      execPgSQL(
        `UPDATE plugin_l3dp_order SET status='pending_shipment',factory_id=${factoryId},assigned_at=CURRENT_TIMESTAMP,production_started_at=CURRENT_TIMESTAMP,production_finished_at=CURRENT_TIMESTAMP WHERE id=${orderId} AND customer_id=${customerId}`,
      );
      const orderNo = queryPgScalar(
        `SELECT order_no FROM plugin_l3dp_order WHERE id=${orderId}`,
      );
      const empty: Shipment = {
        id: 0,
        orderId,
        requestNo: `UI_ONLY_${fixture.stamp}`,
        product: "1",
        trackingNo: "",
        status: "",
        lastError: "",
        handedOverAt: 0,
        pickedUpAt: 0,
        deliveredAt: 0,
        version: 0,
      };
      state = { shipment: empty, events: [] };
      await adminPage.setViewportSize({ width: 1280, height: 960 });
      await ui.goto(orderId, orderNo);
      const capture = async (name: string, form = false) => {
        const filename = artifact(`${name}.png`);
        await ui.capture(filename, form);
        screenshots.push(filename);
      };
      await capture("unbooked");
      await ui.openAppointment();
      await expect(ui.form).toContainText(
        "寄件地址使用承接工厂资料，收件地址使用订单快照。运单由顺丰返回。",
      );
      const labels = await ui.form.locator("label").allTextContents();
      expect(labels.map((value) => value.replace(/[\s*]/g, ""))).toEqual([
        "顺丰产品编码",
        "包裹重量（kg）",
        "托寄物名称",
        "预约取件时间",
      ]);
      for (const forbidden of [
        "寄件地址",
        "收件地址",
        "运单号",
        "月结账号",
        "支付方式",
        "付款账号",
      ])
        await expect(
          ui.form.getByLabel(forbidden, { exact: true }),
        ).toHaveCount(0);
      await ui.field("托寄物名称", "");
      await ui.submit();
      await expect(ui.form.locator(".form-valid-error")).toHaveCount(4);
      expect(submitted).toHaveLength(0);
      await capture("required-errors", true);
      await ui.product("顺丰标快");
      await expect(
        ui.form.getByText("顺丰标快", { exact: true }),
      ).toBeVisible();
      await ui.field("包裹重量（kg）", "0");
      await ui.submit();
      await expect(
        ui.form.getByText("重量必须大于0", { exact: true }),
      ).toBeVisible();
      expect(submitted).toHaveLength(0);
      await ui.field("包裹重量（kg）", "0.1234");
      await ui.submit();
      await expect(
        ui.form.getByText("请输入最多3位小数的重量", { exact: true }),
      ).toBeVisible();
      expect(submitted).toHaveLength(0);
      await capture("invalid-product-weight", true);
      const pickup = new Date();
      pickup.setDate(pickup.getDate() + 1);
      pickup.setHours(14, 30, 0, 0);
      const pad = (value: number) => String(value).padStart(2, "0");
      const pickupText = `${pickup.getFullYear()}-${pad(pickup.getMonth() + 1)}-${pad(pickup.getDate())} 14:30`;
      await ui.product("顺丰特快");
      await expect(
        ui.form.getByText("顺丰特快", { exact: true }),
      ).toBeVisible();
      await ui.field("包裹重量（kg）", "0.125");
      await ui.pickup(pickupText);
      await ui.field("托寄物名称", "件".repeat(43));
      await ui.submit();
      await expect(ui.form).toContainText("托寄物名称不能超过128字节");
      expect(submitted).toHaveLength(0);
      await capture("invalid-cargo-bytes", true);
      await ui.field("托寄物名称", "  3D打印模型  ");
      await capture("valid-appointment", true);
      const created = adminPage.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            clientPath(`platform/orders/${orderId}/shipment`) &&
          response.request().method() === "POST",
      );
      await ui.submit();
      expect((await (await created).json()).code).toBe(0);
      await expect(ui.form).toHaveCount(0);
      expect(submitted).toEqual([
        {
          product: "1",
          package: { weightKg: "0.125", parcelQty: 1, cargoName: "3D打印模型" },
          pickupStart: expect.any(Number),
          pickupEnd: 0,
        },
      ]);
      // The native picker displays HH:mm and may retain seconds/milliseconds internally.
      // Verify its observable minute without inventing an unpromised truncation contract.
      expect(Number.isSafeInteger(submitted[0]!.pickupStart)).toBe(true);
      expect(submitted[0]!.pickupStart).toBeGreaterThanOrEqual(
        pickup.getTime(),
      );
      expect(submitted[0]!.pickupStart).toBeLessThan(pickup.getTime() + 60_000);
      await expect(ui.section).toContainText(empty.requestNo);
      await expect(ui.section).toContainText("等待顺丰返回运单号");
      await expect(
        ui.section.getByText("确认中", { exact: true }),
      ).toBeVisible();
      await expect(
        ui.section.getByRole("button", { name: "预约取件", exact: true }),
      ).toHaveCount(0);
      await expect(
        ui.section.getByRole("button", {
          name: "核对受理 / 重试",
          exact: true,
        }),
      ).toBeVisible();
      await capture("unknown-recoverable");
      const queriesBefore = queryCount;
      await ui.refresh();
      await expect.poll(() => queryCount).toBeGreaterThan(queriesBefore);
      expect(submitted).toHaveLength(1);
      await ui.retry();
      await expect(ui.section).toContainText(`SF_UI_ONLY_${fixture.stamp}`);
      const recovered = adminPage.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
          clientPath(`platform/shipments/${shipmentId}/retry`),
      );
      await ui.retry();
      expect((await (await recovered).json()).code).toBe(0);
      await expect(ui.section).toContainText(`SF_UI_ONLY_${fixture.stamp}`);
      await expect(ui.section).toContainText(empty.requestNo);
      await expect(
        ui.section.getByText("已预约", { exact: true }),
      ).toBeVisible();
      await expect(ui.section).not.toContainText("受理结果待核对");
      await expect(
        ui.section.getByRole("button", { name: "取消寄件", exact: true }),
      ).toBeVisible();
      await capture("ordered-same-request");
      await ui.cancel(false);
      expect(
        actions.filter((action) => action.method === "DELETE"),
      ).toHaveLength(0);
      const refreshedOrder = adminPage.waitForResponse(
        (response) =>
          actions.some((action) => action.method === "DELETE") &&
          response.request().method() === "GET" &&
          new URL(response.url()).pathname ===
            clientPath(`platform/orders/${orderId}`),
      );
      const refused = adminPage.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            clientPath(`platform/shipments/${shipmentId}`) &&
          response.request().method() === "DELETE",
      );
      await ui.cancel(true);
      expect((await (await refused).json()).code).not.toBe(0);
      expect((await (await refreshedOrder).json()).data.order.id).toBe(orderId);
      await expect(
        adminPage
          .getByText("顺丰尚未确认取消（界面受控投影）", { exact: true })
          .filter({ visible: true }),
      ).toBeVisible();
      await expect(ui.section).toContainText(`SF_UI_ONLY_${fixture.stamp}`);
      await expect(
        ui.section.getByRole("button", { name: "预约取件", exact: true }),
      ).toHaveCount(0);
      await capture("cancel-refused-no-rebook");
      // The first booking covered a legacy order. Exercise a locked checkout snapshot on rebooking.
      execPgSQL(
        `UPDATE plugin_l3dp_order SET pricing_snapshot = pricing_snapshot || '{"shippingProduct":"2","shippingWeightG":345}'::jsonb WHERE id=${orderId} AND customer_id=${customerId}`,
      );
      cancellationConfirmed = true;
      await ui.cancel(true);
      await expect(
        ui.section.getByRole("button", { name: "预约取件", exact: true }),
      ).toBeVisible();
      await expect(
        ui.section.getByText("已取消", { exact: true }),
      ).toBeVisible();
      await expect(
        ui.section.getByRole("button", { name: "取消寄件", exact: true }),
      ).toHaveCount(0);
      await expect(
        ui.section.getByRole("button", {
          name: "核对受理 / 重试",
          exact: true,
        }),
      ).toHaveCount(0);
      const retries = actions.filter((action) =>
        action.path.endsWith("/retry"),
      );
      expect(retries).toHaveLength(2);
      for (const retry of retries)
        expect(retry).toEqual({
          method: "POST",
          path: clientPath(`platform/shipments/${shipmentId}/retry`),
          body: null,
        });
      expect(
        actions.filter((action) => action.method === "DELETE"),
      ).toHaveLength(2);
      expect(unexpected).toEqual([]);
      expect(
        queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_shipment WHERE order_id=${orderId}`,
        ),
      ).toBe("0");
      expect(
        queryPgScalar(
          `SELECT status FROM plugin_l3dp_order WHERE id=${orderId}`,
        ),
      ).toBe("pending_shipment");
      await capture("cancelled-rebook-enabled");
      await ui.openAppointment();
      await expect(ui.form.locator(".ant-select-disabled")).toContainText(
        "顺丰标快",
      );
      await expect(ui.form.getByLabel("包裹重量（kg）")).toHaveValue("0.345");
      await ui.field("包裹重量（kg）", "0.25");
      await ui.field("托寄物名称", "件".repeat(42) + "AB");
      await ui.pickup(pickupText);
      await ui.submit();
      await expect(ui.form).toHaveCount(0);
      await expect(ui.section).toContainText(refusal);
      await expect(ui.section).not.toContainText("等待顺丰返回运单号");
      await expect(
        ui.section.getByRole("button", { name: "预约取件", exact: true }),
      ).toBeVisible();
      await expect(
        ui.section.getByRole("button", { name: "核对受理 / 重试" }),
      ).toHaveCount(0);
      expect(submitted).toHaveLength(2);
      expect(submitted[1]?.product).toBe("2");
      expect(submitted[1]?.package.weightKg).toBe("0.25");
      expect(submitted[1]?.package.cargoName).toBe("件".repeat(42) + "AB");
      expect(unexpected).toEqual([]);
      await capture("unserviceable-rebook-enabled");
      checkSubmissionFailure = true;
      await ui.openAppointment();
      await expect(ui.form.locator(".ant-select-disabled")).toContainText(
        "顺丰标快",
      );
      await expect(ui.form.getByLabel("包裹重量（kg）")).toHaveValue("0.345");
      await ui.field("包裹重量（kg）", "0.5");
      await ui.field("托寄物名称", "保留原始输入");
      await ui.pickup(pickupText);
      const invalid = adminPage.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            clientPath(`platform/orders/${orderId}/shipment`) &&
          response.request().method() === "POST",
      );
      await ui.submit();
      expect((await (await invalid).json()).errorCode).toBe("L3DP_INVALID");
      await expect(ui.form.getByLabel("托寄物名称")).toHaveValue(
        "保留原始输入",
      );
      await ui.field("托寄物名称", "核实原预约");
      const beforeTimeout = queryCount;
      await ui.submit();
      await expect(ui.form).toHaveCount(0);
      await expect(ui.section).toContainText(`UI_TIMEOUT_${fixture.stamp}`);
      await expect(
        ui.section.getByRole("button", { name: "预约取件" }),
      ).toHaveCount(0);
      await expect(
        ui.section.getByRole("button", { name: "核对受理 / 重试" }),
      ).toBeVisible();
      expect(queryCount).toBeGreaterThan(beforeTimeout);
      expect(submitted).toHaveLength(4);
      expect(submitted[3]?.package.cargoName).toBe("核实原预约");
      expect(unexpected).toEqual([]);
      await capture("timeout-read-original");
      bodyCompleted = true;
    } finally {
      // Keep interception installed through cleanup so a late UI request can never reach SF.
      await fixture.dispose();
      if (!adminPage.isClosed()) await adminPage.unroute(routeMatch, project);
      const ownRows = {
        orders: queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_order WHERE id=${orderId}`,
        ),
        customers: queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_customer WHERE id=${customerId}`,
        ),
        materials: queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_material WHERE id=${materialId} AND deleted_at IS NULL`,
        ),
        factories: queryPgScalar(
          `SELECT count(*) FROM plugin_l3dp_factory WHERE id=${factoryId} AND deleted_at IS NULL`,
        ),
      };
      const after = demoHash();
      await writeFile(
        artifact("verification.json"),
        JSON.stringify(
          {
            bodyCompleted,
            projectionOnly: true,
            realCarrierCalls: 0,
            ownIds: { userId, customerId, factoryId, materialId, orderId },
            submitted,
            actions,
            unexpected,
            queryCount,
            screenshots,
            cleanup: ownRows,
            demoBefore,
            demoAfter: after,
          },
          null,
          2,
        ),
      );
      expect(ownRows).toEqual({
        orders: "0",
        customers: "0",
        materials: "0",
        factories: "0",
      });
      expect(after).toBe(demoBefore);
      const audit = await createAdminApiContext();
      try {
        const user = await audit.get(`user/${userId}`);
        expect((await user.json()).code).not.toBe(0);
      } finally {
        await audit.dispose();
      }
    }
  });
});
