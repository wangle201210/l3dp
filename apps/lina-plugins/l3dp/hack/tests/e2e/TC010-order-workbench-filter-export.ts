import type { APIResponse, APIRequestContext, Request } from "@playwright/test";
import { request } from "@playwright/test";
import { mkdir, readFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import { L3dpOrderWorkbenchPage } from "../pages/L3dpOrderWorkbenchPage";

async function success<T>(pending: Promise<APIResponse>): Promise<T> {
  const response = await pending;
  expect(response.ok()).toBeTruthy();
  const out = await response.json();
  expect(out.code, out.message).toBe(0);
  return out.data as T;
}

test.describe("TC-10 订单筛选、生产摘要与有界导出", () => {
  test("TC-10a~f: 组合筛选、状态保留、成交摘要、CSV与简洁空状态", async ({
    adminPage,
  }) => {
    test.setTimeout(180000);
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const stamp = Date.now();
    const key = `WB${stamp}`;
    const processCode = `wb${stamp}`;
    const processName = `验收工艺${stamp}`;
    const factoryName = `筛选工厂${stamp}`;
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    let userId = 0,
      customerId = 0,
      factoryId = 0,
      materialId = 0,
      modelId = 0,
      dictId = 0;
    let customerApi: APIRequestContext | null = null;
    try {
      dictId = (
        await success<{ id: number }>(
          api.post("dict/data", {
            data: {
              dictType: "l3dp_print_process",
              label: processName,
              value: processCode,
              sort: 1,
              status: 1,
            },
          }),
        )
      ).id;
      userId = (
        await success<{ id: number }>(
          api.post("user", {
            data: {
              username: `workbench_${stamp}`,
              nickname: `订单工作台测试${stamp}`,
              password: "E2eWorkbench123",
              status: 1,
              roleIds: [],
            },
          }),
        )
      ).id;
      const login = await success<{ accessToken: string }>(
        api.post("auth/login", {
          data: {
            username: `workbench_${stamp}`,
            password: "E2eWorkbench123",
            clientType: "web",
          },
        }),
      );
      customerApi = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
      });
      customerId = (
        await success<{ customerId: number }>(
          customerApi.post(pluginApiPath("l3dp", "customer/registration"), {
            data: {},
          }),
        )
      ).customerId;
      factoryId = (
        await success<{ id: number }>(
          api.post(pluginApiPath("l3dp", "platform/factories"), {
            data: {
              code: key,
              name: factoryName,
              contactName: "fixture",
              contactPhone: "13800000010",
              province: "广东省",
              city: "深圳市",
              address: "测试工厂",
              status: "active",
            },
          }),
        )
      ).id;
      materialId = (
        await success<{ id: number }>(
          api.post(pluginApiPath("l3dp", "platform/materials"), {
            data: {
              code: key,
              name: `原材料${stamp}`,
              processCode,
              densityGCm3: "1",
              pricePerGramFen: "1",
              status: "active",
              pricingParams: { weightFactor: "1" },
            },
          }),
        )
      ).id;
      modelId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_model(customer_id,source_file_id,sha256,extension,size_bytes,parse_status,next_action_at) VALUES(${customerId},'${key}','${String(stamp).padStart(64, "0")}','stl',214,'ready','2099-01-01') RETURNING id`,
        ),
      );
      // Commercial layout facts only: no real provider payment or shipment is claimed by this fixture.
      const orders: number[] = [];
      for (const [i, state, process] of [
        [1, "pending_production", processCode],
        [2, "producing", processCode],
        [3, "pending_production", "excluded"],
      ] as const) {
        const id = Number(
          queryPgScalar(
            `INSERT INTO plugin_l3dp_order(order_no,customer_id,factory_id,assigned_at,production_started_at,status,review_status,reviewed_by,reviewed_at,receiver_snapshot,goods_amount_fen,total_amount_fen,paid_amount_fen,paid_goods_amount_fen,paid_at,idempotency_key,request_hash) VALUES('${key}-${i}',${customerId},${factoryId},CURRENT_TIMESTAMP,${state === "producing" ? "CURRENT_TIMESTAMP" : "NULL"},'${state}','approved','1',CURRENT_TIMESTAMP,'{}',302,302,302,302,CURRENT_TIMESTAMP,'${key}-${i}','${String(stamp).padStart(64, "0")}') RETURNING id`,
          ),
        );
        orders.push(id);
        execPgSQL(
          `INSERT INTO plugin_l3dp_order_item(order_id,model_id,material_id,process_code,material_snapshot,quantity,print_spec,estimated_weight_g,unit_amount_fen,goods_amount_fen,pricing_snapshot) VALUES(${id},${modelId},${materialId},'${process}','{"name":"原材料${stamp}","processCode":"${process}"}',2,'{}',1.25,151,302,'{}')`,
        );
      }
      const ui = new L3dpOrderWorkbenchPage(adminPage);
      const firstQueries: URL[] = [];
      const countInitialQuery = (request: Request) => {
        const url = new URL(request.url());
        if (
          request.method() === "GET" &&
          url.pathname === pluginApiPath("l3dp", "platform/orders")
        )
          firstQueries.push(url);
      };
      adminPage.on("request", countInitialQuery);
      await ui.goto({ status: "producing", keyword: key });
      await expect(
        ui.panel
          .getByTestId(`l3dp-order-open-${orders[1]}`)
          .filter({ visible: true }),
      ).toBeVisible();
      expect(firstQueries).toHaveLength(1);
      await expect(
        ui.panel
          .getByText("下单用户 / 归属商户", { exact: true })
          .filter({ visible: true }),
      ).toBeVisible();
      const ownerCell = ui.panel
        .locator("td")
        .filter({ hasText: `workbench_${stamp}`, visible: true });
      await expect(ownerCell).toContainText("平台直客");
      expect(firstQueries[0]?.searchParams.get("status")).toBe("producing");
      expect(firstQueries[0]?.searchParams.get("keyword")).toBe(key);
      adminPage.off("request", countInitialQuery);
      await ui.capture(
        path.join(captures, `${stamp}-orders-dashboard-prefill.png`),
      );
      await ui.state("");
      await ui.filters({
        keyword: key,
        customerId,
        factory: factoryName,
        process: processName,
      });
      await expect(
        ui.panel
          .getByTestId(`l3dp-order-open-${orders[0]}`)
          .filter({ visible: true }),
      ).toBeVisible();
      await expect(
        ui.panel
          .getByTestId(`l3dp-order-open-${orders[1]}`)
          .filter({ visible: true }),
      ).toBeVisible();
      await expect(
        ui.panel.getByTestId(`l3dp-order-open-${orders[2]}`),
      ).toHaveCount(0);
      await expect(
        ui.panel
          .getByText("1 项 · 2 件 · 预计 2.500000 g", { exact: true })
          .first(),
      ).toBeVisible();
      await expect(
        ui.panel.getByTestId("l3dp-order-state-pending_production"),
      ).toHaveText("待生产 1");
      await ui.capture(path.join(captures, `${stamp}-orders-filtered.png`));
      await ui.state("pending_production");
      await expect(
        ui.panel
          .getByTestId(`l3dp-order-open-${orders[0]}`)
          .filter({ visible: true }),
      ).toBeVisible();
      await expect(
        ui.panel.getByTestId(`l3dp-order-open-${orders[1]}`),
      ).toHaveCount(0);
      const file = await ui.export();
      expect(file.suggestedFilename()).toMatch(/^printing-orders-.*\.csv$/);
      const downloaded = await file.path();
      expect(downloaded).toBeTruthy();
      const csv = await readFile(downloaded!, "utf8");
      expect(csv).toContain(`${key}-1`);
      expect(csv).not.toContain(`${key}-2`);
      expect(csv).not.toContain(`${key}-3`);
      expect(csv).toContain("3.02");
      expect(csv).toContain(processCode);
      await ui.capture(path.join(captures, `${stamp}-orders-state-export.png`));
      // A selected status remains reachable at zero; unrelated zero buckets add no actions.
      await ui.searchKeyword(`${key}-no-matching-order`);
      const shortcuts = ui.panel.getByTestId("l3dp-order-status-shortcuts");
      await expect(
        shortcuts.getByRole("button", { name: "全部 0", exact: true }),
      ).toBeVisible();
      await expect(
        shortcuts.getByTestId("l3dp-order-state-pending_production"),
      ).toHaveText("待生产 0");
      await expect(shortcuts.getByRole("button")).toHaveCount(2);
      await expect(
        ui.panel.getByTestId(`l3dp-order-open-${orders[0]}`),
      ).toHaveCount(0);
      await ui.state("");
      await expect(shortcuts.getByRole("button")).toHaveCount(1);
      await expect(shortcuts.getByRole("button").first()).toHaveText("全部 0");
      await ui.capture(
        path.join(captures, `${stamp}-orders-empty-concise.png`),
      );
    } finally {
      await customerApi?.dispose();
      if (customerId)
        execPgSQL(
          `BEGIN; DELETE FROM plugin_l3dp_order_event WHERE order_id IN(SELECT id FROM plugin_l3dp_order WHERE customer_id=${customerId}); DELETE FROM plugin_l3dp_order_item WHERE order_id IN(SELECT id FROM plugin_l3dp_order WHERE customer_id=${customerId}); DELETE FROM plugin_l3dp_order WHERE customer_id=${customerId}; DELETE FROM plugin_l3dp_model WHERE customer_id=${customerId}; DELETE FROM plugin_l3dp_customer WHERE id=${customerId}; COMMIT;`,
        );
      if (materialId)
        await api.delete(
          pluginApiPath("l3dp", `platform/materials/${materialId}`),
        );
      if (factoryId)
        await api.delete(
          pluginApiPath("l3dp", `platform/factories/${factoryId}`),
        );
      if (userId) await api.delete(`user/${userId}`);
      if (dictId) await api.delete(`dict/data/${dictId}`);
      await api.dispose();
    }
  });
});
