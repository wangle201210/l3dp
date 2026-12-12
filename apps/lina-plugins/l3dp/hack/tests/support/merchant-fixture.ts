import type { APIRequestContext, APIResponse } from "@playwright/test";
import { request, expect } from "@playwright/test";
import { realpath, rm, rmdir } from "node:fs/promises";
import path from "node:path";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import { merchantMenuIds, type MerchantMenuNode } from "./merchant-menu";

/** Isolated native merchant data; only generated IDs and business keys are cleaned. */
export class MerchantFixture {
  readonly stamp = Date.now();
  readonly username = `merchant_pages_${this.stamp}`;
  readonly password = "E2eMerchantPages123";
  readonly name = `独立页面门店${this.stamp}`;
  readonly ownNumber = `MP${this.stamp}`;
  readonly otherNumber = `MO${this.stamp}`;
  userId = 0;
  otherUserId = 0;
  roleId = 0;
  shopId = 0;
  otherShopId = 0;
  orderId = 0;
  otherOrderId = 0;
  qrFileId = "";
  customerIds: number[] = [];
  userApi: APIRequestContext | undefined;
  constructor(readonly admin: APIRequestContext) {}

  async success<T>(pending: Promise<APIResponse>): Promise<T> {
    const response = await pending,
      body = await response.json();
    expect(response.ok(), body.message).toBe(true);
    expect(body.code, body.message).toBe(0);
    return body.data as T;
  }
  async create() {
    expect(
      queryPgScalar("SELECT to_regclass('plugin_l3dp_shop') IS NOT NULL"),
      "E2E 数据库必须明确指向已启用 l3dp 的本地实例",
    ).toBe("t");
    const menus = await this.success<{
      list: MerchantMenuNode[];
    }>(this.admin.get("menu"));
    const menuIds = merchantMenuIds(menus.list);
    expect(menuIds).toHaveLength(4);
    this.roleId = (
      await this.success<{ id: number }>(
        this.admin.post("role", {
          data: {
            name: `商户页面角色${this.stamp}`,
            key: `merchant_pages_${this.stamp}`,
            dataScope: 2,
            status: 1,
            menuIds,
          },
        }),
      )
    ).id;
    this.userId = (
      await this.success<{ id: number }>(
        this.admin.post("user", {
          data: {
            username: this.username,
            password: this.password,
            nickname: "独立商户页面验证",
            status: 1,
            roleIds: [this.roleId],
          },
        }),
      )
    ).id;
    this.otherUserId = (
      await this.success<{ id: number }>(
        this.admin.post("user", {
          data: {
            username: `merchant_other_pages_${this.stamp}`,
            password: this.password,
            nickname: "其他门店隔离验证",
            status: 1,
            roleIds: [],
          },
        }),
      )
    ).id;
    for (const other of [false, true]) {
      const shop = await this.success<{ id: number }>(
        this.admin.post(pluginApiPath("l3dp", "platform/shops"), {
          data: {
            code: `${other ? "MPO" : "MPP"}${this.stamp}`,
            name: other ? `其他页面门店${this.stamp}` : this.name,
            status: "active",
            contactName: "独立页面联系人",
            contactPhone: "13800000027",
            address: "独立门店页面验证地址",
            commissionRateBps: 1000,
          },
        }),
      );
      if (other) this.otherShopId = shop.id;
      else this.shopId = shop.id;
    }
    await this.success(
      this.admin.put(
        pluginApiPath("l3dp", `platform/shops/${this.shopId}/members`),
        { data: { hostUserId: String(this.userId), status: "active" } },
      ),
    );
    for (const other of [false, true]) {
      const uid = other ? this.otherUserId : this.userId,
        sid = other ? this.otherShopId : this.shopId;
      const cid = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_customer(host_user_id,shop_id,bound_at) VALUES ('${uid}',${sid},CURRENT_TIMESTAMP) RETURNING id`,
        ),
      );
      this.customerIds.push(cid);
      // Cancelled unpaid fixtures cannot trigger payment, recovery, production or carrier work.
      const oid = Number(
        queryPgScalar(
          `INSERT INTO plugin_l3dp_order(order_no,customer_id,shop_id,status,receiver_snapshot,goods_amount_fen,total_amount_fen,cancelled_at,idempotency_key,request_hash) VALUES ('${other ? this.otherNumber : this.ownNumber}',${cid},${sid},'cancelled','{}',10000,10000,CURRENT_TIMESTAMP,'merchant-pages-${this.stamp}','${String(this.stamp).padStart(64, "0")}') RETURNING id`,
        ),
      );
      if (other) this.otherOrderId = oid;
      else this.orderId = oid;
    }
    const login = await this.success<{ accessToken: string }>(
      this.admin.post("auth/login", {
        data: {
          username: this.username,
          password: this.password,
          clientType: "web",
        },
      }),
    );
    this.userApi = await request.newContext({
      baseURL: config.apiBaseURL,
      extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
    });
  }
  async generateQRCode() {
    await this.success(
      this.admin.post(
        pluginApiPath("l3dp", `platform/shops/${this.shopId}/qrcode`),
      ),
    );
    const shop = await this.success<{ id: number; qrcodeFileId: string }>(
      this.userApi!.get(pluginApiPath("l3dp", "shop")),
    );
    expect(shop.id).toBe(this.shopId);
    expect(shop.qrcodeFileId).toMatch(/^\d+$/);
    this.qrFileId = shop.qrcodeFileId;
  }
  async cleanup() {
    if (!this.roleId && !this.userId && !this.shopId && !this.otherShopId)
      return;
    const errors: unknown[] = [];
    const clean = async (action: () => Promise<unknown>) => {
      try {
        await action();
      } catch (error) {
        errors.push(error);
      }
    };
    await clean(async () => this.userApi?.dispose());
    if (this.qrFileId) {
      await clean(() =>
        this.success(this.admin.delete(`file?ids%5B%5D=${this.qrFileId}`)),
      );
      await clean(async () =>
        execPgSQL(
          `DELETE FROM sys_file WHERE id=${this.qrFileId} AND original='MPP${this.stamp}.png' AND deleted_at IS NOT NULL`,
        ),
      );
      await clean(async () => {
        const root = await realpath(
          process.env.E2E_L3DP_STORAGE_ROOT ||
            path.resolve(
              process.cwd(),
              "../../temp/output/.capability-storage/plugins/l3dp/platform",
            ),
        );
        const directory = await realpath(
          path.resolve(root, "shops", String(this.shopId)),
        );
        expect(path.relative(root, directory)).toBe(
          path.join("shops", String(this.shopId)),
        );
        await rm(path.join(directory, `qrcode-${this.qrFileId}.png`), {
          force: true,
        });
        await rmdir(directory);
      });
    }
    const ids = [this.orderId, this.otherOrderId].filter((id) => id > 0);
    if (ids.length)
      await clean(async () =>
        execPgSQL(
          `DELETE FROM plugin_l3dp_order WHERE id IN (${ids.join(",")}) AND order_no IN ('${this.ownNumber}','${this.otherNumber}')`,
        ),
      );
    if (this.customerIds.length)
      await clean(async () =>
        execPgSQL(
          `BEGIN; SET LOCAL session_replication_role=replica; DELETE FROM plugin_l3dp_customer WHERE id IN (${this.customerIds.join(",")}) AND host_user_id IN ('${this.userId}','${this.otherUserId}'); COMMIT;`,
        ),
      );
    if (this.userId)
      await clean(async () =>
        execPgSQL(
          `DELETE FROM plugin_l3dp_shop_user WHERE host_user_id='${this.userId}' AND shop_id=${this.shopId}`,
        ),
      );
    for (const id of [this.userId, this.otherUserId])
      if (id) await clean(() => this.success(this.admin.delete(`user/${id}`)));
    if (this.roleId)
      await clean(() => this.success(this.admin.delete(`role/${this.roleId}`)));
    for (const id of [this.shopId, this.otherShopId])
      if (id)
        await clean(() =>
          this.success(
            this.admin.delete(pluginApiPath("l3dp", `platform/shops/${id}`)),
          ),
        );
    // The owner APIs perform soft deletion; remove only this fixture's identified tombstones.
    await clean(async () =>
      execPgSQL(
        `DELETE FROM plugin_l3dp_shop WHERE id IN (${[this.shopId, this.otherShopId].filter((id) => id > 0).join(",") || "0"}) AND code IN ('MPP${this.stamp}','MPO${this.stamp}') AND deleted_at IS NOT NULL; DELETE FROM sys_user WHERE id IN (${[this.userId, this.otherUserId].filter((id) => id > 0).join(",") || "0"}) AND username IN ('${this.username}','merchant_other_pages_${this.stamp}') AND deleted_at IS NOT NULL; DELETE FROM sys_role WHERE id=${this.roleId} AND key='merchant_pages_${this.stamp}' AND deleted_at IS NOT NULL;`,
      ),
    );
    await clean(async () => {
      const remaining = Number(
        queryPgScalar(
          `SELECT (SELECT count(*) FROM plugin_l3dp_order WHERE order_no IN ('${this.ownNumber}','${this.otherNumber}')) + (SELECT count(*) FROM plugin_l3dp_customer WHERE id IN (${this.customerIds.join(",") || "0"})) + (SELECT count(*) FROM plugin_l3dp_shop_user WHERE host_user_id='${this.userId}' AND shop_id=${this.shopId}) + (SELECT count(*) FROM plugin_l3dp_shop WHERE id IN (${[this.shopId, this.otherShopId].filter((id) => id > 0).join(",") || "0"}) AND code IN ('MPP${this.stamp}','MPO${this.stamp}')) + (SELECT count(*) FROM sys_user WHERE id IN (${[this.userId, this.otherUserId].filter((id) => id > 0).join(",") || "0"}) AND username IN ('${this.username}','merchant_other_pages_${this.stamp}')) + (SELECT count(*) FROM sys_role WHERE id=${this.roleId} AND key='merchant_pages_${this.stamp}') + (SELECT count(*) FROM sys_file WHERE id=${this.qrFileId || "0"})`,
        ),
      );
      expect(remaining, "本次商户页面测试及软删除资料应完整清理").toBe(0);
    });
    expect(queryPgScalar("SHOW session_replication_role")).toBe("origin");
    if (errors.length)
      throw new AggregateError(errors, "Merchant fixture cleanup failed");
  }
}
