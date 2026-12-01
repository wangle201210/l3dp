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
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import { L3dpMerchantPage } from "../pages/L3dpMerchantPage";
import { l3dpPages } from "../pages/L3dpNavigationPage";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";

interface MenuNode {
  id: number;
  perms: string;
  children?: MenuNode[];
}
function branch(
  nodes: MenuNode[],
  permission: string,
  parents: number[] = [],
): number[] {
  for (const node of nodes) {
    const current = [...parents, node.id];
    if (node.perms === permission) return current;
    const found = branch(node.children || [], permission, current);
    if (found.length) return found;
  }
  return [];
}
async function success<T>(pending: Promise<APIResponse>): Promise<T> {
  const response = await pending;
  expect(response.ok()).toBeTruthy();
  const result = await response.json();
  expect(result.code, result.message).toBe(0);
  return result.data as T;
}

test.describe("TC-8 l3dp 平台与商户响应式视觉布局", () => {
  test("TC-8a~e: 多尺寸无页面横向溢出、主要弹窗与深色模式保留业务信息和权限", async ({
    adminPage,
    browser,
  }) => {
    test.setTimeout(300000);
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const stamp = Date.now();
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    const metrics: Array<Record<string, unknown>> = [];
    const ui = new L3dpVisualPage(adminPage);
    let merchantAPI: APIRequestContext | null = null,
      merchantContext: BrowserContext | null = null;
    let userId = 0,
      roleId = 0,
      shopId = 0,
      customerId = 0,
      factoryId = 0,
      materialId = 0,
      modelId = 0,
      orderId = 0,
      completedId = 0,
      ticketId = 0,
      statementId = 0;
    const merchantName = `视觉验收打印店${stamp}`;
    try {
      expect((await findPlugin(api, "l3dp"))?.enabled).toBeTruthy();
      const menus = await success<{ list: MenuNode[] }>(api.get("menu"));
      const menuIds = branch(menus.list, "l3dp:shop:view");
      expect(menuIds.length).toBeGreaterThan(0);
      roleId = (
        await success<{ id: number }>(
          api.post("role", {
            data: {
              name: `视觉角色${stamp}`,
              key: `visual_${stamp}`,
              menuIds,
              dataScope: 2,
              status: 1,
            },
          }),
        )
      ).id;
      userId = (
        await success<{ id: number }>(
          api.post("user", {
            data: {
              username: `visual_${stamp}`,
              nickname: "视觉验收商户",
              password: "E2eVisual123",
              status: 1,
              roleIds: [roleId],
            },
          }),
        )
      ).id;
      shopId = (
        await success<{ id: number }>(
          api.post(pluginApiPath("l3dp", "platform/shops"), {
            data: {
              code: `VIS${stamp}`,
              name: merchantName,
              contactName: "林女士",
              contactPhone: "13800000008",
              address: "深圳市南山区学府路 8 号 · 创客服务中心",
              commissionRateBps: 1000,
              status: "active",
              payee: {
                name: "视觉验收打印店",
                account: "E2E-NO-TRANSFER",
                note: "测试夹具，不执行转账",
              },
            },
          }),
        )
      ).id;
      await success(
        api.put(pluginApiPath("l3dp", `platform/shops/${shopId}/members`), {
          data: { hostUserId: String(userId), status: "active" },
        }),
      );
      const login = await success<{ accessToken: string }>(
        api.post("auth/login", {
          data: {
            username: `visual_${stamp}`,
            password: "E2eVisual123",
            clientType: "web",
          },
        }),
      );
      merchantAPI = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
      });
      customerId = (
        await success<{ customerId: number }>(
          merchantAPI.post(pluginApiPath("l3dp", "customer/registration"), {
            data: {},
          }),
        )
      ).customerId;
      await success(
        merchantAPI.put(pluginApiPath("l3dp", "customer/shop"), {
          data: { shopCode: `VIS${stamp}` },
        }),
      );
      factoryId = (
        await success<{ id: number }>(
          api.post(pluginApiPath("l3dp", "platform/factories"), {
            data: {
              code: `VF${stamp}`,
              name: "视觉验收精密制造工厂",
              contactName: "工厂联系人",
              contactPhone: "13800000009",
              province: "广东省",
              city: "深圳市",
              district: "南山区",
              address: "制造园区 3 栋",
              status: "active",
            },
          }),
        )
      ).id;
      materialId = (
        await success<{ id: number }>(
          api.post(pluginApiPath("l3dp", "platform/materials"), {
            data: {
              code: `VM${stamp}`,
              name: "哑光白 PLA · 精细原型",
              color: "哑光白",
              status: "active",
              densityGCm3: "1.24",
              pricePerGramFen: "20.5",
              pricingParams: { weightFactor: "1" },
            },
          }),
        )
      ).id;
      modelId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_model(customer_id,source_file_id,sha256,extension,size_bytes,parse_status,parse_version,base_metrics,next_action_at) VALUES (${customerId},'visual-${stamp}','${String(stamp).padStart(64, "0")}','obj',214,'ready','visual-fixture','{"volumeCm3":"80","dimensionsMm":["120","80","35"],"watertight":true}','2099-01-01') RETURNING id`,
        ),
      );
      // Paid/review states are isolated layout fixtures, never external payment claims.
      orderId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_order(order_no,customer_id,shop_id,status,receiver_snapshot,goods_amount_fen,shipping_amount_fen,total_amount_fen,paid_amount_fen,paid_goods_amount_fen,commission_rate_bps,commission_amount_fen,paid_at,idempotency_key,request_hash,remark) VALUES ('VISORDER${stamp}',${customerId},${shopId},'pending_review','{"name":"视觉验收收件人","phone":"13800000008","province":"广东省","city":"深圳市","district":"南山区","address":"大学城创客中心 203 室"}',250000,1000,251000,251000,250000,1000,25000,CURRENT_TIMESTAMP,'visual-${stamp}','${String(stamp).padStart(64, "0")}','请核对薄壁结构与材料，制作完成后妥善包装。') RETURNING id`,
        ),
      );
      execPgSQL(
        `INSERT INTO plugin_l3dp_order_item(order_id,model_id,material_id,material_snapshot,quantity,print_spec,estimated_weight_g,unit_amount_fen,goods_amount_fen,pricing_snapshot) VALUES (${orderId},${modelId},${materialId},'{"name":"哑光白 PLA · 精细原型","color":"哑光白"}',2,'{"metrics":{"dimensionsMm":["120","80","35"],"volumeCm3":"80","unitAssumed":true}}',99.2,125000,250000,'{}')`,
      );
      completedId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_order(order_no,customer_id,shop_id,factory_id,assigned_at,production_started_at,production_finished_at,status,review_status,reviewed_by,reviewed_at,receiver_snapshot,goods_amount_fen,total_amount_fen,paid_amount_fen,paid_goods_amount_fen,commission_rate_bps,commission_amount_fen,paid_at,delivered_at,completed_at,idempotency_key,request_hash) VALUES ('VISDONE${stamp}',${customerId},${shopId},${factoryId},CURRENT_TIMESTAMP-INTERVAL '10 days',CURRENT_TIMESTAMP-INTERVAL '9 days',CURRENT_TIMESTAMP-INTERVAL '8 days','completed','approved','1',CURRENT_TIMESTAMP-INTERVAL '10 days','{}',80000,80000,80000,80000,1000,8000,CURRENT_TIMESTAMP-INTERVAL '11 days',CURRENT_TIMESTAMP-INTERVAL '8 days',CURRENT_TIMESTAMP-INTERVAL '8 days','visual-done-${stamp}','${String(stamp).padStart(64, "0")}') RETURNING id`,
        ),
      );
      statementId = (
        await success<{ id: number }>(
          api.post(pluginApiPath("l3dp", "platform/settlements"), {
            data: { shopId },
          }),
        )
      ).id;
      ticketId = (
        await success<{ id: number }>(
          merchantAPI.post(pluginApiPath("l3dp", "customer/tickets"), {
            data: {
              title: `材料与制作工艺咨询${stamp}`,
              kind: "consultation",
              content: "模型用于课堂展示，希望表面平整，请推荐合适材料。",
              clientMessageKey: `visual-ticket-${stamp}`,
            },
          }),
        )
      ).id;

      const insights = await success<{
        today: { orderCount: number; receivedAmountFen: number };
      }>(api.get(pluginApiPath("l3dp", "platform/insights")));
      expect(insights.today.orderCount).toBeGreaterThanOrEqual(2);
      await adminPage.setViewportSize({ width: 1440, height: 960 });
      await ui.goto("overview");
      await ui.theme("light");
      await ui.statistic("l3dp-today-orders", `${insights.today.orderCount}单`);
      await ui.statistic(
        "l3dp-today-received",
        `¥${(insights.today.receivedAmountFen / 100).toFixed(2)}`,
      );
      await ui.pageBounds(ui.root);
      await ui.concise("overview");
      await ui.capture(path.join(captures, `${stamp}-overview-1440-light.png`));
      metrics.push({ surface: "overview-live-values", today: insights.today });
      await ui.goto("orders");
      await ui.theme("light");
      metrics.push({
        surface: "platform-order-height-series",
        readings: await ui.viewportHeightSeries(
          adminPage.getByTestId("l3dp-order-panel"),
          path.join(captures, `${stamp}-platform-height`),
          true,
        ),
      });
      for (const width of [1440, 1280, 768, 639]) {
        await adminPage.setViewportSize({ width, height: 960 });
        await ui.goto("orders");
        await expect(
          adminPage.getByText(`VISORDER${stamp}`, { exact: true }).first(),
        ).toBeVisible();
        metrics.push({
          surface: "platform",
          width,
          theme: "light",
          ...(await ui.pageBounds(ui.root)),
          concise: await ui.concise("orders"),
        });
        await expect(
          adminPage
            .getByTestId("l3dp-order-panel")
            .locator(".vxe-header--column:visible")
            .filter({ hasText: "商户佣金（元）" }),
          "平台主列表聚焦订单；佣金仍由订单详情提供",
        ).toHaveCount(0);
        const quickLabels = await adminPage
          .getByTestId("l3dp-order-status-shortcuts")
          .locator('[data-testid^="l3dp-order-state-"]')
          .allTextContents();
        expect(quickLabels.length).toBeGreaterThanOrEqual(2);
        expect(
          quickLabels.every(
            (label) => Number(label.trim().match(/(\d+)$/)?.[1]) > 0,
          ),
          "全部状态下不显示没有订单的零状态按钮",
        ).toBe(true);
        metrics.push({
          surface: "platform-pagination",
          width,
          ...(await ui.paginationInsideCard(
            adminPage.getByTestId("l3dp-order-panel"),
          )),
        });
        metrics.push({
          surface: "platform-order-content",
          width,
          ...(await ui.orderRowsReadable(
            adminPage.getByTestId("l3dp-order-panel"),
          )),
        });
        metrics.push({
          surface: "platform-grid-alignment",
          width,
          ...(await ui.gridAlignment(
            adminPage.getByTestId("l3dp-order-panel"),
          )),
        });
        if (width <= 768)
          metrics.push({
            surface: "platform-filter-toggle",
            width,
            ...(await ui.filterToggleLayout(
              adminPage.getByTestId("l3dp-order-panel"),
              path.join(
                captures,
                `${stamp}-platform-${width}-filters-expanded.png`,
              ),
            )),
          });
        await ui.capture(
          path.join(captures, `${stamp}-platform-${width}-light.png`),
        );
      }
      await adminPage.setViewportSize({ width: 1440, height: 960 });
      for (const section of [
        "shops",
        "factories",
        "materials",
        "customers",
        "settlements",
        "support",
      ] as const) {
        await ui.goto(section);
        metrics.push({
          surface: "business-page",
          section,
          ...(await ui.pageBounds(ui.root)),
          concise: await ui.concise(section),
          grid: await ui.gridAlignment(
            adminPage.getByTestId(l3dpPages[section].panel),
          ),
          height: await ui.availableHeight(
            adminPage.getByTestId(l3dpPages[section].panel),
          ),
        });
        await ui.capture(
          path.join(captures, `${stamp}-business-${section}-light.png`),
        );
      }

      // Real dialogs are opened without submitting writes or invoking external services.
      for (const width of [1440, 768, 639]) {
        await adminPage.setViewportSize({ width, height: 960 });
        await ui.goto("shops");
        const shopDialog = await ui.openByID("l3dp-shop-add");
        await expect(shopDialog.getByLabel("商户编码")).toBeVisible();
        metrics.push({
          surface: "shop-editor",
          width,
          ...(await ui.modalBounds(shopDialog)),
        });
        await ui.capture(
          path.join(captures, `${stamp}-shop-modal-${width}.png`),
        );
        await ui.close(shopDialog);
        await ui.goto("orders");
        const detail = await ui.openByID(`l3dp-order-open-${orderId}`);
        await expect(
          detail.getByRole("button", { name: "人工审图", exact: true }),
        ).toBeVisible();
        await expect(
          detail.getByText("¥250.00", { exact: true }).first(),
          "列表隐藏的平台佣金仍可在详情准确查看",
        ).toBeVisible();
        await expect(
          detail.getByText("商户佣金", { exact: true }),
        ).toBeVisible();
        metrics.push({
          surface: "order-detail",
          width,
          ...(await ui.modalBounds(detail)),
          grid: await ui.gridAlignment(detail),
        });
        await ui.capture(
          path.join(captures, `${stamp}-order-detail-${width}.png`),
        );
        const review = await ui.openButton("人工审图");
        await expect(review.getByLabel("审图说明")).toBeVisible();
        await ui.modalBounds(review);
        await ui.capture(
          path.join(captures, `${stamp}-review-modal-${width}.png`),
        );
        await ui.close(review);
        await ui.close(detail);
        await ui.goto("support");
        const ticket = await ui.openByID(`l3dp-ticket-open-${ticketId}`);
        await expect(
          ticket.getByText("模型用于课堂展示，希望表面平整，请推荐合适材料。", {
            exact: true,
          }),
        ).toBeVisible();
        await ui.modalBounds(ticket);
        await ui.capture(
          path.join(captures, `${stamp}-ticket-detail-${width}.png`),
        );
        await ui.close(ticket);
      }
      await adminPage.setViewportSize({ width: 1440, height: 960 });
      await ui.goto("settlements");
      const settlement = await ui.openByID(
        `l3dp-settlement-detail-${statementId}`,
      );
      await expect(
        settlement.getByText("¥80.00", { exact: true }).first(),
      ).toBeVisible();
      await ui.modalBounds(settlement);
      metrics.push({
        surface: "settlement-detail-grid",
        ...(await ui.gridAlignment(settlement)),
      });
      await ui.capture(
        path.join(captures, `${stamp}-settlement-detail-1440.png`),
      );
      await ui.close(settlement);
      const payment = await ui.openByID(`l3dp-settlement-pay-${statementId}`);
      await expect(payment.getByLabel("打款流水 / 凭证")).toBeVisible();
      await ui.modalBounds(payment);
      await ui.capture(
        path.join(captures, `${stamp}-settlement-payment-1440.png`),
      );
      await ui.close(payment);
      await ui.theme("dark");
      await ui.capture(path.join(captures, `${stamp}-platform-1440-dark.png`));
      const darkPayment = await ui.openByID(
        `l3dp-settlement-pay-${statementId}`,
      );
      await ui.modalBounds(darkPayment);
      await ui.capture(path.join(captures, `${stamp}-payment-modal-dark.png`));
      await ui.close(darkPayment);
      await ui.goto("overview");
      await ui.pageBounds(ui.root);
      await ui.capture(path.join(captures, `${stamp}-overview-1440-dark.png`));
      await adminPage.setViewportSize({ width: 639, height: 960 });
      await ui.goto("overview");
      await ui.pageBounds(ui.root);
      await ui.capture(path.join(captures, `${stamp}-overview-639-dark.png`));
      await ui.goto("support");
      const darkTicket = await ui.openByID(`l3dp-ticket-open-${ticketId}`);
      await ui.modalBounds(darkTicket);
      await ui.capture(
        path.join(captures, `${stamp}-ticket-detail-639-dark.png`),
      );
      await ui.close(darkTicket);

      merchantContext = await browser.newContext({ baseURL: config.baseURL });
      const merchantPage = await merchantContext.newPage();
      merchantPage.setDefaultTimeout(15000);
      const merchantPlatformRequests: string[] = [];
      merchantPage.on("request", (request) => {
        const pathname = new URL(request.url()).pathname;
        if (pathname.startsWith(pluginApiPath("l3dp", "platform/")))
          merchantPlatformRequests.push(pathname);
      });
      const merchant = new L3dpMerchantPage(merchantPage);
      const merchantVisual = new L3dpVisualPage(merchantPage);
      await merchant.login(`visual_${stamp}`, "E2eVisual123");
      await merchantVisual.theme("light");
      metrics.push({
        surface: "merchant-order-height-series",
        readings: await merchantVisual.viewportHeightSeries(
          merchant.shop,
          path.join(captures, `${stamp}-merchant-order-height`),
          true,
        ),
      });
      await merchant.tab("结算与收益");
      metrics.push({
        surface: "merchant-settlement-height-series",
        readings: await merchantVisual.viewportHeightSeries(
          merchant.shop,
          path.join(captures, `${stamp}-merchant-settlement-height`),
        ),
      });
      await merchant.tab("客户订单");
      for (const width of [1440, 1280, 768, 639]) {
        await merchantPage.setViewportSize({ width, height: 960 });
        await merchant.goto();
        await expect(
          merchant.shop.getByRole("heading", {
            name: merchantName,
            exact: true,
          }),
        ).toBeVisible();
        await expect(merchant.informationToggle).toHaveAttribute(
          "aria-expanded",
          "false",
        );
        await expect(
          merchant.shop.getByText("接单码尚未生成", { exact: true }),
        ).toBeHidden();
        await expect(
          merchant.shop.getByText("林女士", { exact: true }),
        ).toBeHidden();
        await merchant.information(true);
        await expect(
          merchant.shop.getByText("林女士", { exact: true }),
        ).toBeVisible();
        await expect(
          merchant.shop.getByText("接单码尚未生成", { exact: true }),
        ).toBeVisible();
        await merchantVisual.pageBounds(merchant.shop);
        await merchantVisual.capture(
          path.join(captures, `${stamp}-merchant-information-${width}.png`),
        );
        await merchant.information(false);
        await expect(
          merchant.shop.getByText("林女士", { exact: true }),
        ).toBeHidden();
        metrics.push({
          surface: "merchant",
          width,
          theme: "light",
          ...(await merchantVisual.pageBounds(merchant.shop)),
        });
        if (width >= 1280)
          metrics.push({
            surface: "merchant-order-commission",
            width,
            ...(await merchantVisual.firstScreenCell(
              merchant.shop,
              "l3dp-commission-cell",
              "¥250.00",
            )),
          });
        metrics.push({
          surface: "merchant-order-pagination",
          width,
          ...(await merchantVisual.paginationInsideCard(merchant.shop)),
        });
        metrics.push({
          surface: "merchant-order-content",
          width,
          ...(await merchantVisual.orderRowsReadable(merchant.shop)),
        });
        metrics.push({
          surface: "merchant-order-grid-alignment",
          width,
          ...(await merchantVisual.gridAlignment(merchant.shop)),
        });
        if (width <= 768)
          metrics.push({
            surface: "merchant-filter-toggle",
            width,
            ...(await merchantVisual.filterToggleLayout(
              merchant.shop,
              path.join(
                captures,
                `${stamp}-merchant-${width}-filters-expanded.png`,
              ),
            )),
          });
        await expect(
          merchant.shop.getByLabel("承接工厂", { exact: true }),
          "商户不能显示需要平台权限的工厂候选筛选",
        ).toHaveCount(0);
        expect(merchantPlatformRequests).toEqual([]);
        await merchantVisual.capture(
          path.join(captures, `${stamp}-merchant-${width}-light.png`),
        );
        await merchant.tab("结算与收益");
        await expect(
          merchant.shop.getByText("¥80.00", { exact: true }).first(),
        ).toBeVisible();
        metrics.push({
          surface: "merchant-settlement-grid-alignment",
          width,
          ...(await merchantVisual.gridAlignment(merchant.shop)),
        });
        await expect(
          merchant.shop.getByRole("button", { name: "记录打款", exact: true }),
        ).toHaveCount(0);
        await expect(
          merchant.shop.getByRole("button", {
            name: "生成周结单",
            exact: true,
          }),
        ).toHaveCount(0);
        await merchantVisual.pageBounds(merchant.shop);
        if (width >= 1280) {
          metrics.push({
            surface: "merchant-earnings-commission",
            width,
            ...(await merchantVisual.firstScreenCell(
              merchant.shop,
              "l3dp-commission-cell",
              "¥80.00",
            )),
          });
          metrics.push({
            surface: "merchant-earnings-status",
            width,
            ...(await merchantVisual.firstScreenCell(
              merchant.shop,
              "l3dp-settlement-state-cell",
              "已生成",
            )),
          });
        }
        metrics.push({
          surface: "merchant-earnings-pagination",
          width,
          ...(await merchantVisual.paginationInsideCard(merchant.shop)),
        });
        await merchantVisual.capture(
          path.join(captures, `${stamp}-merchant-earnings-${width}.png`),
        );
      }
      await merchantPage.setViewportSize({ width: 1280, height: 960 });
      await merchant.goto();
      await merchantVisual.theme("dark");
      await merchantVisual.pageBounds(merchant.shop);
      await merchantVisual.capture(
        path.join(captures, `${stamp}-merchant-1280-dark.png`),
      );
      expect(
        merchantPlatformRequests,
        "商户工作台不得调用平台专用候选或管理API并产生403提示",
      ).toEqual([]);
      metrics.push({
        surface: "merchant-no-platform-management-requests",
        requests: merchantPlatformRequests,
      });
      await writeFile(
        path.join(captures, `${stamp}-visual-layout-metrics.json`),
        JSON.stringify(metrics, null, 2),
      );
    } finally {
      await merchantContext?.close();
      await merchantAPI?.dispose();
      if (customerId)
        execPgSQL(
          `BEGIN; DELETE FROM plugin_l3dp_service_message WHERE ticket_id IN (SELECT id FROM plugin_l3dp_service_ticket WHERE customer_id=${customerId}); DELETE FROM plugin_l3dp_service_ticket WHERE customer_id=${customerId}; DELETE FROM plugin_l3dp_settlement_item WHERE settlement_id IN (SELECT id FROM plugin_l3dp_settlement WHERE shop_id=${shopId}); DELETE FROM plugin_l3dp_settlement WHERE shop_id=${shopId}; DELETE FROM plugin_l3dp_order_event WHERE order_id IN (SELECT id FROM plugin_l3dp_order WHERE customer_id=${customerId}); DELETE FROM plugin_l3dp_order_item WHERE order_id IN (SELECT id FROM plugin_l3dp_order WHERE customer_id=${customerId}); DELETE FROM plugin_l3dp_order WHERE customer_id=${customerId}; DELETE FROM plugin_l3dp_model WHERE customer_id=${customerId}; SET LOCAL session_replication_role=replica; DELETE FROM plugin_l3dp_customer WHERE id=${customerId}; COMMIT;`,
        );
      if (userId) {
        execPgSQL(
          `DELETE FROM plugin_l3dp_shop_user WHERE host_user_id='${userId}'`,
        );
        await api.delete(`user/${userId}`);
      }
      if (roleId) await api.delete(`role/${roleId}`);
      if (materialId)
        await api.delete(
          pluginApiPath("l3dp", `platform/materials/${materialId}`),
        );
      if (factoryId)
        await api.delete(
          pluginApiPath("l3dp", `platform/factories/${factoryId}`),
        );
      if (shopId)
        await api.delete(pluginApiPath("l3dp", `platform/shops/${shopId}`));
      await api.dispose();
    }
  });
});
