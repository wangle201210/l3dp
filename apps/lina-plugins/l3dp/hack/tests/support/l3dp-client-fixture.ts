import type { APIRequestContext, APIResponse } from "@playwright/test";
import { request, expect } from "@playwright/test";
import { mkdir, realpath, rm } from "node:fs/promises";
import path from "node:path";
import { createAdminApiContext } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import {
  execPgSQL,
  queryPgRows,
  queryPgScalar,
} from "@host-tests/support/postgres";

export const clientPath = (suffix: string) => pluginApiPath("l3dp", suffix);
type ClientResponse = Pick<APIResponse, "ok" | "status" | "json">;
export async function clientSuccess<T>(
  pending: Promise<ClientResponse>,
): Promise<T> {
  const response = await pending;
  const result = await response.json();
  expect(response.ok(), `${response.status()}: ${result.message}`).toBeTruthy();
  expect(result.code, result.message).toBe(0);
  return result.data as T;
}
export async function clientDenied(pending: Promise<ClientResponse>) {
  const response = await pending;
  const result = await response.json();
  expect(result.code).not.toBe(0);
}
export interface ClientActor {
  id: number;
  username: string;
  password: string;
  api: APIRequestContext;
}
export class ClientFixture {
  readonly stamp = Date.now();
  readonly actors: ClientActor[] = [];
  readonly userIds: number[] = [];
  readonly shopIds: number[] = [];
  readonly materialIds: number[] = [];
  readonly factoryIds: number[] = [];
  readonly noticeIds: number[] = [];
  readonly files = new Set<string>();
  private readonly metadataModels = new Map<number, number>();
  readonly output = path.resolve(
    process.cwd(),
    `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
  );
  private constructor(readonly admin: APIRequestContext) {}
  static async create() {
    const fixture = new ClientFixture(await createAdminApiContext());
    await mkdir(fixture.output, { recursive: true });
    return fixture;
  }
  image(name: string) {
    return path.join(this.output, `${this.stamp}-h5-${name}.png`);
  }
  async actor(suffix: string, email?: string) {
    const username = `139${String(this.stamp + this.userIds.length).slice(-8)}`,
      password = "E2eClient123";
    const user = await clientSuccess<{ id: number }>(
      this.admin.post("user", {
        data: {
          username,
          password,
          nickname: `H5客户${suffix}`,
          email,
          roleIds: [],
          status: 1,
        },
      }),
    );
    this.userIds.push(user.id);
    const login = await clientSuccess<{ accessToken: string }>(
      this.admin.post("auth/login", {
        data: { username, password, clientType: "mobile" },
      }),
    );
    const api = await request.newContext({
      baseURL: config.apiBaseURL,
      extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
    });
    const actor = { id: user.id, username, password, api };
    this.actors.push(actor);
    return actor;
  }
  async register(actor: ClientActor) {
    return clientSuccess<{
      customerId: number;
      registeredAt: number;
      shopId: number;
      boundAt: number;
    }>(actor.api.post(clientPath("customer/registration"), { data: {} }));
  }
  async shop(suffix: string) {
    const code = `H5${suffix}${this.stamp}`;
    const value = await clientSuccess<{ id: number }>(
      this.admin.post(clientPath("platform/shops"), {
        data: {
          code,
          name: `H5归属门店${suffix}${this.stamp}`,
          status: "active",
          commissionRateBps: 1000,
        },
      }),
    );
    this.shopIds.push(value.id);
    return { ...value, code };
  }
  async material(suffix = "") {
    const value = await clientSuccess<{ id: number }>(
      this.admin.post(clientPath("platform/materials"), {
        data: {
          code: `H5M${suffix}${this.stamp}`,
          name: `H5真实计价材料${suffix}${this.stamp}`,
          status: "active",
          densityGCm3: "1.24",
          pricePerGramFen: "20",
          pricingParams: { weightFactor: "1" },
        },
      }),
    );
    this.materialIds.push(value.id);
    return value;
  }
  async address(actor: ClientActor) {
    return clientSuccess<{ id: number }>(
      actor.api.post(clientPath("customer/addresses"), {
        data: {
          receiverName: "H5收件人",
          receiverPhone: "13800000012",
          province: "广东省",
          city: "深圳市",
          district: "南山区",
          address: `H5专属地址${this.stamp}`,
          isDefault: true,
        },
      }),
    );
  }
  async factory() {
    const value = await clientSuccess<{ id: number }>(
      this.admin.post(clientPath("platform/factories"), {
        data: {
          code: `H5F${this.stamp}`,
          name: `H5测试工厂${this.stamp}`,
          contactName: "测试",
          contactPhone: "13800000012",
          province: "广东省",
          city: "深圳市",
          address: "独立测试地址",
          status: "active",
        },
      }),
    );
    this.factoryIds.push(value.id);
    return value;
  }
  async notice() {
    const value = await clientSuccess<{ id: number }>(
      this.admin.post(pluginApiPath("linapro-content-notice", "notice"), {
        data: {
          title: `H5公告${this.stamp}`,
          type: 2,
          status: 0,
          content: `<p>H5只读公告${this.stamp}</p>`,
        },
      }),
    );
    this.noticeIds.push(value.id);
    // Only this newly created draft is made readable without invoking the owner's broadcast path.
    execPgSQL(
      `UPDATE plugin_linapro_content_notice SET status=1 WHERE id=${value.id}`,
    );
    return value;
  }
  commercialOrder(
    customerId: number,
    suffix: string,
    status: string,
    materialId: number,
    factoryId: number,
    signed = true,
  ) {
    // Persisted commercial UI facts only; this fixture never claims real provider payment or delivery calls.
    const approved =
      status !== "pending_review" && status !== "pending_payment";
    const id = Number(
      queryPgScalar(
        `INSERT INTO plugin_l3dp_order(order_no,customer_id,status,review_status,reviewed_by,reviewed_at,receiver_snapshot,goods_amount_fen,total_amount_fen,paid_amount_fen,paid_goods_amount_fen,paid_at,delivered_at,completed_at,idempotency_key,request_hash) VALUES('H5${suffix}${this.stamp}',${customerId},'${["shipped", "completed"].includes(status) ? "pending_production" : status}','${approved ? "approved" : "pending"}',${approved ? "'1'" : "NULL"},${approved ? "CURRENT_TIMESTAMP" : "NULL"},'{"name":"H5收件人","phone":"13800000012","province":"广东省","city":"深圳市","district":"南山区","address":"H5私有地址"}',1234,1234,${status === "pending_payment" ? 0 : 1234},${status === "pending_payment" ? 0 : 1234},${status === "pending_payment" ? "NULL" : "CURRENT_TIMESTAMP"},${["shipped", "completed"].includes(status) ? "CURRENT_TIMESTAMP" : "NULL"},${status === "completed" ? "CURRENT_TIMESTAMP" : "NULL"},'h5-${suffix}-${this.stamp}','${String(this.stamp).padStart(64, "0")}') RETURNING id`,
      ),
    );
    if (["shipped", "completed"].includes(status))
      execPgSQL(
        `UPDATE plugin_l3dp_order SET status='${status}',factory_id=${factoryId},assigned_at=CURRENT_TIMESTAMP,production_started_at=CURRENT_TIMESTAMP,production_finished_at=CURRENT_TIMESTAMP,delivered_at=${signed ? "CURRENT_TIMESTAMP" : "NULL"} WHERE id=${id}`,
      );
    execPgSQL(
      `INSERT INTO plugin_l3dp_order_item(order_id,model_id,material_id,material_snapshot,quantity,print_spec,estimated_weight_g,unit_amount_fen,goods_amount_fen,pricing_snapshot) VALUES(${id},${this.metadataModel(customerId)},${materialId},'{"name":"H5展示材料","processCode":"fdm"}',1,'{"metrics":{"volumeCm3":"1","dimensionsMm":["10","10","10"]}}',1.24,1234,1234,'{}')`,
    );
    return id;
  }
  private metadataModel(customerId: number) {
    const existing = this.metadataModels.get(customerId);
    if (existing) return existing;
    const id = Number(
      queryPgScalar(
        `INSERT INTO plugin_l3dp_model(customer_id,source_file_id,sha256,extension,size_bytes,parse_status,next_action_at) VALUES(${customerId},'h5-metadata-${customerId}-${this.stamp}','${String(this.stamp).padStart(64, "0")}','stl',684,'ready','2099-01-01') RETURNING id`,
      ),
    );
    this.metadataModels.set(customerId, id);
    return id;
  }
  async dispose() {
    const ids = this.userIds;
    const customers = ids.length
      ? queryPgRows(
          `SELECT id FROM plugin_l3dp_customer WHERE host_user_id IN(${ids.map((id) => `'${id}'`).join(",")})`,
        ).map(Number)
      : [];
    const keys = customers.length
      ? queryPgRows(
          `SELECT archive_storage_path FROM plugin_l3dp_model WHERE customer_id IN(${customers.join(",")}) AND archive_storage_path IS NOT NULL`,
        )
      : [];
    if (customers.length) {
      for (const file of queryPgRows(
        `SELECT source_file_id FROM plugin_l3dp_model WHERE customer_id IN(${customers.join(",")}) AND source_file_id ~ '^[0-9]+$'`,
      ))
        this.files.add(file);
      const list = customers.join(",");
      execPgSQL(
        `BEGIN; DELETE FROM plugin_l3dp_account_event WHERE customer_id IN(${list}); DELETE FROM plugin_l3dp_service_message WHERE ticket_id IN(SELECT id FROM plugin_l3dp_service_ticket WHERE customer_id IN(${list})); DELETE FROM plugin_l3dp_service_ticket WHERE customer_id IN(${list}); DELETE FROM plugin_l3dp_order_review WHERE customer_id IN(${list}); DELETE FROM plugin_l3dp_order_event WHERE order_id IN(SELECT id FROM plugin_l3dp_order WHERE customer_id IN(${list})); DELETE FROM plugin_l3dp_order_item WHERE order_id IN(SELECT id FROM plugin_l3dp_order WHERE customer_id IN(${list})); DELETE FROM plugin_l3dp_refund WHERE order_id IN(SELECT id FROM plugin_l3dp_order WHERE customer_id IN(${list})); DELETE FROM plugin_l3dp_payment WHERE order_id IN(SELECT id FROM plugin_l3dp_order WHERE customer_id IN(${list})); DELETE FROM plugin_l3dp_order WHERE customer_id IN(${list}); DELETE FROM plugin_l3dp_model WHERE customer_id IN(${list}); DELETE FROM plugin_l3dp_address WHERE customer_id IN(${list}); SET LOCAL session_replication_role=replica; DELETE FROM plugin_l3dp_customer WHERE id IN(${list}); COMMIT;`,
      );
    }
    for (const file of this.files) {
      // Private model uploads are cleaned up by archive key below.
      if (/^model-\d{14}[0-9a-f]{16}$/.test(file)) continue;
      expect(/^\d+$/.test(file)).toBe(true);
      await clientSuccess(this.admin.delete(`file?ids%5B%5D=${file}`));
    }
    if (keys.length) {
      const root = await realpath(
        process.env.E2E_L3DP_STORAGE_ROOT ||
          path.resolve(
            process.cwd(),
            "../../temp/output/.capability-storage/plugins/l3dp/platform",
          ),
      );
      for (const key of keys) {
        expect(customers.some((id) => key.startsWith(`models/${id}/`))).toBe(
          true,
        );
        const object = await realpath(path.resolve(root, ...key.split("/")));
        expect(path.relative(root, object)).toBe(key.split("/").join(path.sep));
        await rm(object);
      }
    }
    for (const id of this.materialIds)
      await this.admin.delete(clientPath(`platform/materials/${id}`));
    for (const id of this.factoryIds)
      await this.admin.delete(clientPath(`platform/factories/${id}`));
    for (const id of this.shopIds)
      await this.admin.delete(clientPath(`platform/shops/${id}`));
    for (const id of this.noticeIds)
      await this.admin.delete(
        pluginApiPath("linapro-content-notice", "notice"),
        { params: { "ids[]": String(id) } },
      );
    for (const actor of this.actors) {
      await actor.api.dispose();
    }
    for (const id of ids) await this.admin.delete(`user/${id}`);
    await this.admin.dispose();
  }
}
// A real binary STL box with outward faces, in millimeters. The header distinguishes independent uploaded sources.
export function boxSTL(
  label: string,
  dimensions: readonly [number, number, number] = [10, 10, 10],
): Buffer {
  const [x, y, z] = dimensions;
  const vertices = [
    [0, 0, 0],
    [x, 0, 0],
    [x, y, 0],
    [0, y, 0],
    [0, 0, z],
    [x, 0, z],
    [x, y, z],
    [0, y, z],
  ];
  const faces = [
    [0, 2, 1],
    [0, 3, 2],
    [4, 5, 6],
    [4, 6, 7],
    [0, 1, 5],
    [0, 5, 4],
    [3, 7, 6],
    [3, 6, 2],
    [0, 4, 7],
    [0, 7, 3],
    [1, 2, 6],
    [1, 6, 5],
  ];
  const data = Buffer.alloc(84 + faces.length * 50);
  data.write(label, 0, 80, "ascii");
  data.writeUInt32LE(faces.length, 80);
  const normals = [
    [0, 0, -1],
    [0, 0, 1],
    [0, -1, 0],
    [0, 1, 0],
    [-1, 0, 0],
    [1, 0, 0],
  ];
  for (const [i, face] of faces.entries()) {
    for (const [axis, normal] of normals[Math.floor(i / 2)]!.entries())
      data.writeFloatLE(normal, 84 + i * 50 + axis * 4);
    for (const [j, vertex] of face.entries())
      for (const [axis, coordinate] of vertices[vertex]!.entries())
        data.writeFloatLE(coordinate, 84 + i * 50 + 12 + j * 12 + axis * 4);
  }
  return data;
}

export const closedCubeSTL = boxSTL("l3dp closed 10 mm cube");
