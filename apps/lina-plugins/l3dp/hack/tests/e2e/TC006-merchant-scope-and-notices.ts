import { merchantMenuIds, merchantMenuPaths } from "../support/merchant-menu";
import type {
  APIRequestContext,
  APIResponse,
  BrowserContext,
} from "@playwright/test";
import { request } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import { L3dpMerchantPage } from "../pages/L3dpMerchantPage";
import { MainLayout } from "@host-tests/pages/MainLayout";
import { L3dpNavigationPage } from "../pages/L3dpNavigationPage";
import { L3dpVisualPage } from "../pages/L3dpVisualPage";

interface MenuNode {
  path: string;
  id: number;
  perms: string;
  children?: MenuNode[];
}
function menuBranch(
  nodes: MenuNode[],
  permission: string,
  parents: number[] = [],
): number[] {
  for (const node of nodes) {
    const branch = [...parents, node.id];
    if (node.perms === permission) return branch;
    const found = menuBranch(node.children || [], permission, branch);
    if (found.length) return found;
  }
  return [];
}
async function identityDenied(pending: Promise<APIResponse>) {
  const response = await pending;
  const payload = await response.json();
  expect(payload.code).not.toBe(0);
  expect(payload.errorCode).toBe("L3DP_DENIED");
}

test.describe("TC-6 l3dp 商户工作台权限与公告", () => {
  test("TC-6a~h: 独立商户导航、本店隔离、混合角色双拒及公告恢复", async ({
    browser,
  }) => {
    const api = await createAdminApiContext();
    const stamp = Date.now();
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    let context: BrowserContext | null = null,
      userApi: APIRequestContext | null = null;
    let roleId = 0,
      conflictRoleId = 0,
      userId = 0,
      otherUserId = 0,
      shopId = 0,
      otherShopId = 0,
      factoryId = 0,
      customerId = 0,
      otherCustomerId = 0,
      orderId = 0,
      otherOrderId = 0,
      statementId = 0,
      otherStatementId = 0,
      noticeId = 0;
    let noticeDisabled = false;
    const name = `商户工作台验证${stamp}`,
      otherName = `另一门店${stamp}`;
    try {
      const noticeState = await findPlugin(api, "linapro-content-notice");
      expect(noticeState?.enabled).toBeTruthy();
      const menus = (await (await api.get("menu")).json()).data.list;
      const menuIds = merchantMenuIds(menus);
      expect(menuIds).toHaveLength(4);
      const role = await (
        await api.post("role", {
          data: {
            name: `商户角色${stamp}`,
            key: `merchant_${stamp}`,
            dataScope: 2,
            status: 1,
            menuIds,
          },
        })
      ).json();
      expect(role.code).toBe(0);
      roleId = Number(role.data.id);
      const ownAccount = await (
        await api.post("user", {
          data: {
            username: `merchant_${stamp}`,
            password: "E2eMerchant123",
            nickname: "隔离测试商户",
            status: 1,
            roleIds: [roleId],
          },
        })
      ).json();
      expect(ownAccount.code).toBe(0);
      userId = Number(ownAccount.data.id);
      const otherAccount = await (
        await api.post("user", {
          data: {
            username: `merchant_other_${stamp}`,
            password: "E2eMerchant123",
            nickname: "另一隔离测试客户",
            status: 1,
            roleIds: [],
          },
        })
      ).json();
      expect(otherAccount.code).toBe(0);
      otherUserId = Number(otherAccount.data.id);
      for (const [other, shopName] of [
        [false, name],
        [true, otherName],
      ] as const) {
        const shop = await (
          await api.post(pluginApiPath("l3dp", "platform/shops"), {
            data: {
              code: `${other ? "OTHER" : "OWN"}${stamp}`,
              name: shopName,
              status: "active",
              contactName: "本店联系人",
              contactPhone: "13800000001",
              address: "本店资料地址",
              commissionRateBps: 1000,
              payee: { name: "隔离收款人", account: "E2E-NO-TRANSFER" },
            },
          })
        ).json();
        expect(shop.code).toBe(0);
        if (other) otherShopId = Number(shop.data.id);
        else shopId = Number(shop.data.id);
      }
      const mapping = await api.put(
        pluginApiPath("l3dp", `platform/shops/${shopId}/members`),
        { data: { hostUserId: String(userId), status: "active" } },
      );
      expect((await mapping.json()).code).toBe(0);
      const blocked = await api.delete(
        pluginApiPath("l3dp", `platform/shops/${shopId}`),
      );
      expect((await blocked.json()).errorCode).toBe("L3DP_SHOP_ACTIVE_MEMBERS");
      const factory = await (
        await api.post(pluginApiPath("l3dp", "platform/factories"), {
          data: {
            code: `MF${stamp}`,
            name: `隔离工厂${stamp}`,
            status: "active",
            contactName: "工厂",
            contactPhone: "13800000002",
            province: "广东省",
            city: "深圳市",
            address: "工厂测试地址",
          },
        })
      ).json();
      expect(factory.code).toBe(0);
      factoryId = Number(factory.data.id);
      customerId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_customer(host_user_id,shop_id,bound_at) VALUES ('${userId}',${shopId},CURRENT_TIMESTAMP) RETURNING id`,
        ),
      );
      otherCustomerId = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_customer(host_user_id,shop_id,bound_at) VALUES ('${otherUserId}',${otherShopId},CURRENT_TIMESTAMP) RETURNING id`,
        ),
      );
      for (const [other, cid, sid, amount] of [
        [false, customerId, shopId, 10000],
        [true, otherCustomerId, otherShopId, 20000],
      ] as const) {
        const oid = Number(
          queryPgScalar(
            `INSERT INTO plugin_l3dp_order(order_no,customer_id,shop_id,factory_id,assigned_at,production_started_at,production_finished_at,status,review_status,reviewed_by,reviewed_at,receiver_snapshot,goods_amount_fen,total_amount_fen,paid_amount_fen,paid_goods_amount_fen,commission_rate_bps,commission_amount_fen,paid_at,delivered_at,completed_at,idempotency_key,request_hash) VALUES ('${other ? "OTHER" : "OWN"}ORDER${stamp}',${cid},${sid},${factoryId},CURRENT_TIMESTAMP-INTERVAL '10 days',CURRENT_TIMESTAMP-INTERVAL '9 days',CURRENT_TIMESTAMP-INTERVAL '8 days','completed','approved','1',CURRENT_TIMESTAMP-INTERVAL '10 days','{"name":"订单收件隐私","phone":"13912345678","address":"不向商户暴露的收件地址"}',${amount},${amount},${amount},${amount},1000,${amount / 10},CURRENT_TIMESTAMP-INTERVAL '11 days',CURRENT_TIMESTAMP-INTERVAL '8 days',CURRENT_TIMESTAMP-INTERVAL '8 days','merchant-${stamp}','${String(stamp).padStart(64, "0")}') RETURNING id`,
          ),
        );
        if (other) otherOrderId = oid;
        else orderId = oid;
      }
      for (const [other, sid] of [
        [false, shopId],
        [true, otherShopId],
      ] as const) {
        const result = await (
          await api.post(pluginApiPath("l3dp", "platform/settlements"), {
            data: { shopId: sid },
          })
        ).json();
        expect(result.code).toBe(0);
        expect(result.data.orderCount).toBe(1);
        if (other) otherStatementId = Number(result.data.id);
        else statementId = Number(result.data.id);
      }
      // Create a draft through its owner, then promote only this isolated fixture without fan-out to other users.
      const notice = await (
        await api.post(pluginApiPath("linapro-content-notice", "notice"), {
          data: {
            title: `商户只读公告${stamp}`,
            type: 2,
            status: 0,
            content: `<h2>商户服务公告${stamp}</h2><p>仅阅读平台已发布公告。</p><script>parent.__l3dpUnsafeNotice=true</script>`,
          },
        })
      ).json();
      expect(notice.code).toBe(0);
      noticeId = Number(notice.data.id);
      execPgSQL(
        `UPDATE plugin_linapro_content_notice SET status=1 WHERE id=${noticeId}`,
      );
      const login = await (
        await api.post("auth/login", {
          data: {
            username: `merchant_${stamp}`,
            password: "E2eMerchant123",
            clientType: "web",
          },
        })
      ).json();
      expect(login.code).toBe(0);
      userApi = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: { Authorization: `Bearer ${login.data.accessToken}` },
      });
      const info = (await (await userApi.get("user/info")).json()).data;
      expect(info.permissions).toContain("l3dp:shop:view");
      expect(info.permissions).not.toContain("l3dp:orders:write");
      expect(info.permissions).not.toContain("l3dp:finance:pay");
      expect(info.permissions).not.toContain("system:notice:query");
      const merchantRoutes = (await (await userApi.get("menus/all")).json())
        .data.list;
      expect(merchantRoutes.map((node: MenuNode) => node.path)).toEqual([
        ...merchantMenuPaths,
      ]);
      const ownShop = await (
        await userApi.get(pluginApiPath("l3dp", "shop"), {
          params: { shopId: otherShopId },
        })
      ).json();
      expect(ownShop.code).toBe(0);
      expect(ownShop.data.id).toBe(shopId);
      expect(ownShop.data.qrcodeFileId || "").toBe("");
      const orderList = (
        await (
          await userApi.get(pluginApiPath("l3dp", "shop/orders"), {
            params: { page: 1, pageSize: 20 },
          })
        ).json()
      ).data;
      expect(orderList.total).toBe(1);
      expect(orderList.items.map((o: { id: number }) => o.id)).toEqual([
        orderId,
      ]);
      const filteredOther = (
        await (
          await userApi.get(pluginApiPath("l3dp", "shop/orders"), {
            params: { page: 1, pageSize: 20, shopId: otherShopId },
          })
        ).json()
      ).data;
      expect(
        filteredOther.items.some(
          (item: { shopId: number }) => item.shopId === otherShopId,
        ),
      ).toBe(false);
      const ownOrder = await (
        await userApi.get(pluginApiPath("l3dp", `shop/orders/${orderId}`))
      ).json();
      expect(ownOrder.code).toBe(0);
      expect(ownOrder.data.order.receiver).toEqual({});
      for (const suffix of [
        `shop/orders/${otherOrderId}`,
        `shop/settlements/${otherStatementId}`,
        "platform/shops",
        "platform/orders",
        "platform/insights",
        "platform/settlements",
      ]) {
        const denied = await userApi.get(pluginApiPath("l3dp", suffix));
        if (denied.ok()) expect((await denied.json()).code).not.toBe(0);
        else expect([403, 404]).toContain(denied.status());
      }
      const settlements = (
        await (
          await userApi.get(pluginApiPath("l3dp", "shop/settlements"), {
            params: { page: 1, pageSize: 20 },
          })
        ).json()
      ).data;
      expect(settlements.total).toBe(1);
      expect(settlements.items[0].id).toBe(statementId);
      expect(settlements.items[0].commissionAmountFen).toBe(1000);
      const published = await (
        await userApi.get(
          pluginApiPath(
            "linapro-content-notice",
            `published-notices/${noticeId}`,
          ),
        )
      ).json();
      expect(published.code).toBe(0);
      expect(published.data.title).toBe(`商户只读公告${stamp}`);
      context = await browser.newContext({ baseURL: config.baseURL });
      const page = await context.newPage();
      page.setDefaultTimeout(15000);
      const ui = new L3dpMerchantPage(page);
      await ui.login(`merchant_${stamp}`, "E2eMerchant123");
      const sidebar = new MainLayout(page).sidebar;
      await expect(sidebar.getByRole("menuitem")).toHaveCount(4);
      for (const group of ["门店业务", "我的门店"])
        await expect(sidebar.getByText(group, { exact: true })).toHaveCount(0);
      await new L3dpNavigationPage(page).denied("orders");
      await ui.goto("profile");
      await expect(
        ui.shop.getByRole("heading", { name, exact: true }),
      ).toBeVisible();
      await expect(ui.shop.locator(".ant-collapse, .ant-tabs")).toHaveCount(0);
      await expect(
        ui.shop.getByText("本店联系人", { exact: true }),
      ).toBeVisible();
      await expect(
        ui.shop.getByText("本店资料地址", { exact: true }),
      ).toBeVisible();
      await ui.qrcode();
      await expect(
        ui.shop.getByText("接单码尚未生成", { exact: true }),
      ).toBeVisible();
      await expect(
        ui.shop.getByRole("button", { name: "下载接单码" }),
      ).toHaveCount(0);
      await page.screenshot({
        path: path.join(captures, `${stamp}-merchant-information.png`),
        fullPage: false,
        animations: "disabled",
      });
      await ui.goto("orders");
      await expect(
        ui.shop.getByText("本店联系人", { exact: true }),
      ).toBeHidden();
      await expect(
        ui.shop.getByText(`OWNORDER${stamp}`, { exact: true }).first(),
      ).toBeVisible();
      await expect(
        ui.shop.getByText(`OTHERORDER${stamp}`, { exact: true }),
      ).toHaveCount(0);
      await page.screenshot({
        path: path.join(captures, `${stamp}-merchant-overview.png`),
        fullPage: true,
        animations: "disabled",
      });
      const detail = await ui.order(orderId);
      await expect(
        detail.getByText("订单收件隐私", { exact: false }),
      ).toHaveCount(0);
      for (const button of [
        "人工审图",
        "分配工厂",
        "记录开始生产",
        "预约取件",
        "确认订单完成",
      ])
        await expect(
          detail.getByRole("button", { name: button, exact: true }),
        ).toHaveCount(0);
      await ui.close();
      await ui.goto("settlements");
      await expect(
        ui.shop.getByText("¥10.00", { exact: true }).first(),
      ).toBeVisible();
      await expect(
        ui.shop.getByRole("button", { name: "生成周结单" }),
      ).toHaveCount(0);
      await expect(
        ui.shop.getByRole("button", { name: "记录打款" }),
      ).toHaveCount(0);
      await expect(ui.shop.getByText("¥20.00", { exact: true })).toHaveCount(0);
      const incomeBodyHeight = await ui.shop
        .locator(".vxe-table--body-wrapper:visible")
        .first()
        .evaluate((el) => el.getBoundingClientRect().height);
      expect(incomeBodyHeight).toBeLessThanOrEqual(
        (await ui.shop.locator(".l3dp-grid").boundingBox())!.height,
      );
      await new L3dpVisualPage(page).paginationInsideCard(ui.shop);
      for (const attempt of ["first", "reopened"]) {
        const detailRead = page.waitForResponse(
          (response) =>
            new URL(response.url()).pathname ===
              pluginApiPath("l3dp", `shop/settlements/${statementId}`) &&
            response.request().method() === "GET",
        );
        const statementDetail = await ui.statement(statementId);
        const detailPayload = await (await detailRead).json();
        expect(detailPayload.code).toBe(0);
        expect(detailPayload.data.total).toBe(1);
        expect(detailPayload.data.items).toEqual([
          expect.objectContaining({
            orderId,
            paidGoodsAmountFen: 10000,
            commissionAmountFen: 1000,
          }),
        ]);
        const detailRows = statementDetail.locator(
          ".vxe-table--main-wrapper .vxe-body--row",
        );
        await expect(detailRows).toHaveCount(1);
        await expect(
          detailRows.getByText(String(orderId), { exact: true }),
        ).toBeVisible();
        await expect(
          detailRows.getByText("¥100.00", { exact: true }),
        ).toBeVisible();
        await expect(
          detailRows.getByText("¥10.00", { exact: true }),
        ).toBeVisible();
        await page.screenshot({
          path: path.join(
            captures,
            `${stamp}-merchant-settlement-detail-${attempt}.png`,
          ),
          fullPage: false,
          animations: "disabled",
        });
        await ui.close();
      }
      const [confirmed] = await Promise.all([
        page.waitForResponse(
          (r) =>
            r.url().includes(`/shop/settlements/${statementId}/confirmation`) &&
            r.request().method() === "PUT",
          { timeout: 30000 },
        ),
        ui.confirmStatement(statementId),
      ]);
      expect((await confirmed.json()).code).toBe(0);
      const confirmedData = (
        await (
          await userApi.get(
            pluginApiPath("l3dp", `shop/settlements/${statementId}`),
          )
        ).json()
      ).data;
      expect(confirmedData.statement.status).toBe("confirmed");
      await page.screenshot({
        path: path.join(captures, `${stamp}-merchant-earnings.png`),
        fullPage: false,
        animations: "disabled",
      });
      await ui.goto("notices");
      await expect(
        ui.shop.getByText(`商户只读公告${stamp}`, { exact: true }).first(),
      ).toBeVisible();
      await ui.notice(noticeId);
      const frame = page.getByTitle("平台公告正文");
      await expect(frame).toHaveAttribute("sandbox", "");
      await expect(
        frame
          .contentFrame()
          .getByRole("heading", { name: `商户服务公告${stamp}` }),
      ).toBeVisible();
      expect(await page.evaluate(() => "__l3dpUnsafeNotice" in window)).toBe(
        false,
      );
      await page.screenshot({
        path: path.join(captures, `${stamp}-merchant-notice.png`),
        fullPage: false,
        animations: "disabled",
      });
      await ui.close();
      // This is last in the serial plugin suite; always restore the one global capability changed here.
      noticeDisabled = true;
      const disabled = await api.put("plugins/linapro-content-notice/disable");
      expect((await disabled.json()).code).toBe(0);
      noticeDisabled = true;
      await ui.goto("profile");
      await expect(sidebar.getByText("平台公告", { exact: true })).toHaveCount(
        0,
      );
      await page.screenshot({
        path: path.join(captures, `${stamp}-merchant-notice-disabled.png`),
        fullPage: true,
        animations: "disabled",
      });
      const enabled = await api.put("plugins/linapro-content-notice/enable");
      expect((await enabled.json()).code).toBe(0);
      noticeDisabled = false;
      await ui.goto("profile");
      await expect(
        sidebar.getByText("平台公告", { exact: true }),
      ).toBeVisible();

      // Erroneous platform-role grants must not turn a mapped merchant into a dual identity.
      const conflictRole = await (
        await api.post("role", {
          data: {
            name: `互斥角色${stamp}`,
            key: `mconflict_${stamp}`,
            dataScope: 2,
            status: 1,
            menuIds: menuBranch(menus, "l3dp:orders:read"),
          },
        })
      ).json();
      expect(conflictRole.code).toBe(0);
      conflictRoleId = Number(conflictRole.data.id);
      const assigned = await api.put(`user/${userId}`, {
        data: {
          nickname: "隔离测试商户",
          roleIds: [roleId, conflictRoleId],
        },
      });
      expect((await assigned.json()).code).toBe(0);
      let conflictAPI: APIRequestContext | null = null;
      try {
        const mixedLogin = await (
          await api.post("auth/login", {
            data: {
              username: `merchant_${stamp}`,
              password: "E2eMerchant123",
              clientType: "web",
            },
          })
        ).json();
        expect(mixedLogin.code).toBe(0);
        conflictAPI = await request.newContext({
          baseURL: config.apiBaseURL,
          extraHTTPHeaders: {
            Authorization: `Bearer ${mixedLogin.data.accessToken}`,
          },
        });
        const beforeColdInfo = (
          await (await conflictAPI.get("user/info")).json()
        ).data;
        expect(beforeColdInfo.permissions).toEqual(
          expect.arrayContaining(["l3dp:shop:view", "l3dp:orders:read"]),
        );
        // Invalidate the host permission revision after login to exercise a cold snapshot.
        const revisionChanged = await api.put(`role/${conflictRoleId}`, {
          data: {
            name: `互斥角色${stamp}`,
            key: `mconflict_${stamp}`,
            dataScope: 2,
            status: 1,
            menuIds: menuBranch(menus, "l3dp:orders:read"),
          },
        });
        expect((await revisionChanged.json()).code).toBe(0);
        const mixedRoutes = (await (await conflictAPI.get("menus/all")).json())
          .data.list;
        expect(mixedRoutes.map((node: MenuNode) => node.path)).toEqual([
          ...merchantMenuPaths,
        ]);
        const mixedInfo = (await (await conflictAPI.get("user/info")).json())
          .data;
        expect(mixedInfo.permissions).toEqual(
          expect.arrayContaining(["l3dp:shop:view", "l3dp:orders:read"]),
        );
        expect(
          [...mixedInfo.permissions].sort(),
          "Navigation-first rebuilding must preserve the full pre-invalidation permission snapshot",
        ).toEqual([...beforeColdInfo.permissions].sort());
        await identityDenied(conflictAPI.get(pluginApiPath("l3dp", "shop")));
        await identityDenied(
          conflictAPI.get(pluginApiPath("l3dp", "platform/orders")),
        );
      } finally {
        await conflictAPI?.dispose();
        const restored = await api.put(`user/${userId}`, {
          data: {
            nickname: "隔离测试商户",
            roleIds: [roleId],
          },
        });
        expect((await restored.json()).code).toBe(0);
      }
      const restoredLogin = await (
        await api.post("auth/login", {
          data: {
            username: `merchant_${stamp}`,
            password: "E2eMerchant123",
            clientType: "web",
          },
        })
      ).json();
      expect(restoredLogin.code).toBe(0);
      const restoredAPI = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: {
          Authorization: `Bearer ${restoredLogin.data.accessToken}`,
        },
      });
      try {
        const restoredShop = await (
          await restoredAPI.get(pluginApiPath("l3dp", "shop"))
        ).json();
        expect(restoredShop.code).toBe(0);
        expect(restoredShop.data.id).toBe(shopId);
      } finally {
        await restoredAPI.dispose();
      }
    } finally {
      if (noticeDisabled)
        await api.put("plugins/linapro-content-notice/enable");
      if (context) await context.close();
      if (userApi) await userApi.dispose();
      if (noticeId)
        await api.delete(pluginApiPath("linapro-content-notice", "notice"), {
          params: { "ids[]": String(noticeId) },
        });
      const statements = [statementId, otherStatementId].filter(
        (n) => Number.isSafeInteger(n) && n > 0,
      );
      if (statements.length)
        execPgSQL(
          `DELETE FROM plugin_l3dp_settlement_item WHERE settlement_id IN (${statements.join(",")});DELETE FROM plugin_l3dp_settlement WHERE id IN (${statements.join(",")});`,
        );
      const orders = [orderId, otherOrderId].filter(
        (n) => Number.isSafeInteger(n) && n > 0,
      );
      if (orders.length)
        execPgSQL(
          `DELETE FROM plugin_l3dp_order WHERE id IN (${orders.join(",")});`,
        );
      const customers = [customerId, otherCustomerId].filter(
        (n) => Number.isSafeInteger(n) && n > 0,
      );
      // Only this fixture cleanup transaction bypasses the permanent-binding delete guard.
      // SET LOCAL rolls back automatically on error and never changes another database session.
      if (customers.length)
        execPgSQL(
          `BEGIN; SET LOCAL session_replication_role = replica; DELETE FROM plugin_l3dp_customer WHERE id IN (${customers.join(",")}); COMMIT;`,
        );
      expect(queryPgScalar("SHOW session_replication_role")).toBe("origin");
      if (userId) {
        execPgSQL(
          `DELETE FROM plugin_l3dp_shop_user WHERE host_user_id='${userId}';`,
        );
        await api.delete(`user/${userId}`);
      }
      if (otherUserId) await api.delete(`user/${otherUserId}`);
      if (roleId) await api.delete(`role/${roleId}`);
      if (conflictRoleId) await api.delete(`role/${conflictRoleId}`);
      if (factoryId)
        await api.delete(
          pluginApiPath("l3dp", `platform/factories/${factoryId}`),
        );
      for (const id of [shopId, otherShopId])
        if (id) await api.delete(pluginApiPath("l3dp", `platform/shops/${id}`));
      await api.dispose();
    }
  });
});
