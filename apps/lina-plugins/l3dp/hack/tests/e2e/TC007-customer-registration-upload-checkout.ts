import { boxSTL } from "../support/l3dp-client-fixture";
import type { APIRequestContext, APIResponse } from "@playwright/test";
import { request } from "@playwright/test";
import { createHash } from "node:crypto";
import { mkdir, realpath, rm, stat, writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import {
  execPgSQL,
  queryPgRows,
  queryPgScalar,
} from "@host-tests/support/postgres";

interface Registration {
  customerId: number;
  registeredAt: number;
  shopId: number;
  boundAt: number;
}
interface Model {
  id: number;
  fileId: string;
  extension: string;
  status: string;
  metrics: { volumeCm3: string; dimensionsMm: string[]; watertight: boolean };
  error: string;
}
interface Quotation {
  quoteDigest: string;
  shippingAmountFen: number;
  rushAmountFen: number;
  totalAmountFen: number;
  items: Array<{
    modelId: number;
    materialId: number;
    quantity: number;
    unitAmountFen: number;
    goodsAmountFen: number;
  }>;
  goodsAmountFen: number;
}

async function success<T>(
  response: Promise<APIResponse>,
  label: string,
): Promise<T> {
  const result = await response;
  expect(result.ok(), `${label}: HTTP ${result.status()}`).toBeTruthy();
  const payload = await result.json();
  expect(
    payload.code,
    `${label}: ${payload.errorCode || payload.message || ""}`,
  ).toBe(0);
  return payload.data as T;
}

async function registrationRequired(response: Promise<APIResponse>) {
  const result = await response;
  const payload = await result.json();
  expect(payload.code).not.toBe(0);
  expect(payload.errorCode).toBe("L3DP_REGISTRATION_REQUIRED");
}

async function denied(response: Promise<APIResponse>) {
  const result = await response;
  if (result.ok()) expect((await result.json()).code).not.toBe(0);
  else expect([403, 404]).toContain(result.status());
}

test.describe("TC-7 l3dp 客户确认注册、本人上传与真实报价下单", () => {
  test("TC-7a~i: 确认注册、本人上传、附件隔离及删原件后归档审图", async () => {
    test.setTimeout(180000);
    const archiveRoot = process.env.E2E_L3DP_STORAGE_ROOT;
    expect(
      archiveRoot,
      "请指定当前原生本地l3dp Storage根，供精确归档夹具清理",
    ).toBeTruthy();
    const admin = await createAdminApiContext();
    const stamp = Date.now();
    const artifactRoot = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(artifactRoot, { recursive: true });
    const source = boxSTL(`isolated customer fixture ${stamp}`);
    const sourceHash = createHash("sha256").update(source).digest("hex");
    const uploadedFileIDs: string[] = [];
    const users: Array<{ id: number; api?: APIRequestContext }> = [];
    let customerA: APIRequestContext | undefined;
    let customerB: APIRequestContext | undefined;
    let shopId = 0;
    let qrRoleId = 0;
    let materialId = 0;
    let modelId = 0;
    let orderId = 0;
    let registeredA: Registration | undefined;

    async function createCustomer(suffix: string) {
      const username = `l3dp_upload_${suffix}_${stamp}`;
      const user = await success<{ id: number }>(
        admin.post("user", {
          data: {
            username,
            password: "E2eUpload123",
            nickname: `上传隔离客户${suffix}`,
            status: 1,
            roleIds: [],
          },
        }),
        "创建无角色账号",
      );
      expect(user.id).toBeGreaterThan(0);
      const owned: { id: number; api?: APIRequestContext } = { id: user.id };
      users.push(owned);
      const login = await success<{ accessToken: string }>(
        admin.post("auth/login", {
          data: { username, password: "E2eUpload123", clientType: "web" },
        }),
        "无角色账号登录",
      );
      owned.api = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
      });
      const info = await success<{ permissions: string[] }>(
        owned.api.get("user/info"),
        "读取普通账号权限",
      );
      expect(info.permissions).not.toContain("system:file:upload");
      expect(info.permissions).not.toContain("system:file:query");
      expect(info.permissions).not.toContain("l3dp:platform:view");
      return owned.api;
    }

    try {
      const plugin = await findPlugin(admin, "l3dp");
      expect(plugin?.enabled).toBeTruthy();
      customerA = await createCustomer("a");
      customerB = await createCustomer("b");
      const initial = await success<Registration>(
        customerA.get(pluginApiPath("l3dp", "customer/registration")),
        "登录不等于确认注册",
      );
      expect(initial.registeredAt).toBe(0);
      expect(initial.shopId).toBe(0);
      await registrationRequired(
        customerA.post(pluginApiPath("l3dp", "customer/files"), {
          multipart: {
            file: {
              name: `before-${stamp}.stl`,
              mimeType: "application/octet-stream",
              buffer: source,
            },
          },
        }),
      );
      await registrationRequired(
        customerA.post(pluginApiPath("l3dp", "customer/models"), {
          data: { fileId: "not-a-real-file" },
        }),
      );

      const shop = await success<{ id: number }>(
        admin.post(pluginApiPath("l3dp", "platform/shops"), {
          data: {
            code: `UPLOAD${stamp}`,
            name: `上传链路商户${stamp}`,
            status: "active",
            commissionRateBps: 1000,
          },
        }),
        "建立隔离商户",
      );
      shopId = shop.id;
      await success(
        admin.post(pluginApiPath("l3dp", `platform/shops/${shopId}/qrcode`)),
        "生成真实H5接单二维码",
      );
      const shopPage = await success<{
        items: Array<{ id: number; qrcodeFileId: string }>;
      }>(
        admin.get(pluginApiPath("l3dp", "platform/shops"), {
          params: { page: 1, pageSize: 20, keyword: `上传链路商户${stamp}` },
        }),
        "读取二维码文件引用",
      );
      const qrFileId = shopPage.items.find(
        (item) => item.id === shopId,
      )!.qrcodeFileId;
      expect(qrFileId).toMatch(/^\d+$/);
      uploadedFileIDs.push(qrFileId);
      const qrImage = await admin.get(`file/download/${qrFileId}`);
      expect(qrImage.ok()).toBe(true);
      const png = await qrImage.body();
      expect(png.subarray(0, 8)).toEqual(
        Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
      );
      const landing = await admin.get(`/x/l3dp/h5?shopCode=UPLOAD${stamp}`, {
        maxRedirects: 0,
      });
      expect(landing.status()).toBe(200);
      expect(landing.headers()["content-type"]).toContain("text/html");
      expect(new URL(landing.url()).searchParams.get("shopCode")).toBe(
        `UPLOAD${stamp}`,
      );
      const menuTree = await success<{
        list: Array<{ id: number; perms: string; children?: unknown[] }>;
      }>(admin.get("menu"), "读取商户角色授权树");
      const findShop = (nodes: typeof menuTree.list): number[] => {
        for (const node of nodes) {
          if (node.perms === "l3dp:shop:view") return [node.id];
          const child = findShop((node.children || []) as typeof nodes);
          if (child.length) return [node.id, ...child];
        }
        return [];
      };
      qrRoleId = (
        await success<{ id: number }>(
          admin.post("role", {
            data: {
              name: `扫码角色${stamp}`,
              key: `qr_${stamp}`,
              dataScope: 2,
              status: 1,
              menuIds: findShop(menuTree.list),
            },
          }),
          "创建独立二维码商户角色",
        )
      ).id;
      const qrUser = (
        await success<{ id: number }>(
          admin.post("user", {
            data: {
              username: `qr_${stamp}`,
              nickname: "二维码测试商户",
              password: "E2eUpload123",
              roleIds: [qrRoleId],
              status: 1,
            },
          }),
          "创建独立二维码商户",
        )
      ).id;
      const qrOwned: { id: number; api?: APIRequestContext } = { id: qrUser };
      users.push(qrOwned);
      await success(
        admin.put(pluginApiPath("l3dp", `platform/shops/${shopId}/members`), {
          data: { hostUserId: String(qrUser), status: "active" },
        }),
        "关联本例商户",
      );
      const qrLogin = await success<{ accessToken: string }>(
        admin.post("auth/login", {
          data: {
            username: `qr_${stamp}`,
            password: "E2eUpload123",
            clientType: "web",
          },
        }),
        "商户登录",
      );
      qrOwned.api = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: { Authorization: `Bearer ${qrLogin.accessToken}` },
      });
      const merchantImage = await qrOwned.api.get(
        pluginApiPath("l3dp", "shop/qrcode"),
      );
      expect(merchantImage.ok()).toBe(true);
      expect(merchantImage.headers()["content-type"]).toContain("image/png");
      expect(await merchantImage.body()).toEqual(png);
      expect(
        (
          await customerB.post(
            pluginApiPath("l3dp", `platform/shops/${shopId}/qrcode`),
          )
        ).status(),
      ).toBe(403);

      await success(
        customerA.put(pluginApiPath("l3dp", "customer/shop"), {
          data: { shopCode: `UPLOAD${stamp}` },
        }),
        "确认注册前扫码绑定",
      );
      const scanned = await success<Registration>(
        customerA.get(pluginApiPath("l3dp", "customer/registration")),
        "扫码不自动确认注册",
      );
      expect(scanned.customerId).toBeGreaterThan(0);
      expect(scanned).toMatchObject({ registeredAt: 0, shopId });
      expect(scanned.boundAt).toBeGreaterThan(0);
      await registrationRequired(
        customerA.post(pluginApiPath("l3dp", "customer/files"), {
          multipart: {
            file: {
              name: `bound-unregistered-${stamp}.stl`,
              mimeType: "application/octet-stream",
              buffer: source,
            },
          },
        }),
      );

      // Registration requires neither a nickname nor a second password/phone payload.
      registeredA = await success<Registration>(
        customerA.post(pluginApiPath("l3dp", "customer/registration"), {
          data: {},
        }),
        "明确确认注册",
      );
      expect(registeredA).toMatchObject({
        customerId: scanned.customerId,
        shopId,
        boundAt: scanned.boundAt,
      });
      expect(registeredA.customerId).toBeGreaterThan(0);
      expect(registeredA.registeredAt).toBeGreaterThan(0);
      const replay = await success<Registration>(
        customerA.post(pluginApiPath("l3dp", "customer/registration")),
        "空请求体重复确认",
      );
      expect(replay).toEqual(registeredA);
      const registeredRead = await success<Registration>(
        customerA.get(pluginApiPath("l3dp", "customer/registration")),
        "确认后读取注册状态",
      );
      expect(registeredRead).toEqual(registeredA);
      const attributed = registeredRead;

      const uploaded = await success<{
        fileId: string;
        filename: string;
        sizeBytes: number;
      }>(
        customerA.post(pluginApiPath("l3dp", "customer/files"), {
          multipart: {
            file: {
              name: `cube-${stamp}.stl`,
              mimeType: "application/octet-stream",
              buffer: source,
            },
          },
        }),
        "普通客户上传本人STL",
      );
      expect(typeof uploaded.fileId).toBe("string");
      expect(uploaded.fileId).toMatch(/^[1-9]\d*$/);
      uploadedFileIDs.push(String(uploaded.fileId));
      expect(uploaded.filename).toBe(`cube-${stamp}.stl`);
      expect(uploaded.sizeBytes).toBe(source.length);
      await denied(
        customerA.post("file/upload", {
          multipart: {
            file: {
              name: `admin-denied-${stamp}.stl`,
              mimeType: "application/octet-stream",
              buffer: source,
            },
            scene: "other",
          },
        }),
      );

      // B cannot bypass confirmation by registering A's known real file identifier.
      await registrationRequired(
        customerB.post(pluginApiPath("l3dp", "customer/models"), {
          data: { fileId: uploaded.fileId },
        }),
      );
      await success<Registration>(
        customerB.post(pluginApiPath("l3dp", "customer/registration"), {
          data: {},
        }),
        "客户B独立确认",
      );
      await denied(
        customerB.post(pluginApiPath("l3dp", "customer/models"), {
          data: { fileId: uploaded.fileId },
        }),
      );

      const consultation = await success<{ id: number }>(
        customerB.post(pluginApiPath("l3dp", "customer/tickets"), {
          data: {
            kind: "consultation",
            title: `普通客户文本咨询${stamp}`,
            content: "本人正常文本咨询",
            clientMessageKey: `text-consultation-${stamp}`,
          },
        }),
        "普通客户文本咨询成功",
      );
      expect(consultation.id).toBeGreaterThan(0);
      await denied(
        customerB.post(
          pluginApiPath("l3dp", `customer/tickets/${consultation.id}/messages`),
          {
            data: {
              content: "不得引用他人附件",
              attachmentFileId: uploaded.fileId,
              clientMessageKey: `cross-owner-attachment-${stamp}`,
            },
          },
        ),
      );
      const consultationAfterRejected = await success<{
        messages: Array<{ content: string; attachmentFileId: string }>;
      }>(
        customerB.get(
          pluginApiPath("l3dp", `customer/tickets/${consultation.id}`),
        ),
        "附件拒绝后核实原咨询未增加消息",
      );
      expect(consultationAfterRejected.messages).toHaveLength(1);
      expect(consultationAfterRejected.messages[0]).toMatchObject({
        content: "本人正常文本咨询",
        attachmentFileId: "",
      });

      const model = await success<Model>(
        customerA.post(pluginApiPath("l3dp", "customer/models"), {
          data: { fileId: uploaded.fileId },
        }),
        "登记本人模型",
      );
      modelId = model.id;
      expect(modelId).toBeGreaterThan(0);
      let parsed: Model = model;
      await expect
        .poll(
          async () => {
            parsed = await success<Model>(
              customerA!.get(
                pluginApiPath("l3dp", `customer/models/${modelId}`),
              ),
              "查询真实解析进度",
            );
            expect(parsed.status, parsed.error).not.toBe("failed");
            return parsed.status;
          },
          { timeout: 90000, intervals: [500, 1000, 2000, 5000] },
        )
        .toBe("ready");
      expect(parsed.extension).toBe("stl");
      expect(parsed.metrics.watertight).toBe(true);
      expect(Number(parsed.metrics.volumeCm3)).toBe(1);
      expect(parsed.metrics.dimensionsMm.map(Number)).toEqual([10, 10, 10]);
      const archivedKey = queryPgScalar(
        `SELECT archive_storage_path FROM plugin_l3dp_model WHERE id=${modelId} AND customer_id=${registeredA.customerId}`,
      );
      expect(archivedKey).toBe(
        `models/${registeredA.customerId}/${sourceHash}/source.stl`,
      );
      const nativeArchiveRoot = await realpath(path.resolve(archiveRoot!));
      const archivedObject = await realpath(
        path.resolve(nativeArchiveRoot, ...archivedKey.split("/")),
      );
      expect(path.relative(nativeArchiveRoot, archivedObject)).toBe(
        archivedKey.split("/").join(path.sep),
      );
      expect((await stat(archivedObject)).size).toBe(source.length);

      await denied(
        customerB.get(pluginApiPath("l3dp", `customer/models/${modelId}`)),
      );

      const material = await success<{ id: number }>(
        admin.post(pluginApiPath("l3dp", "platform/materials"), {
          data: {
            code: `UPMAT${stamp}`,
            name: `真实报价材料${stamp}`,
            status: "active",
            densityGCm3: "1.24",
            pricePerGramFen: "20",
            pricingParams: { weightFactor: "1" },
          },
        }),
        "建立确定性计价材料",
      );
      materialId = material.id;
      const quotation = await success<Quotation>(
        customerA.get(pluginApiPath("l3dp", "customer/quotation"), {
          params: {
            "modelIds[]": String(modelId),
            "materialIds[]": String(materialId),
            "quantities[]": "1",
          },
        }),
        "真实几何自动报价",
      );
      expect(quotation.items).toHaveLength(1);
      const activePricing = await success<{
        minimumMaterialFen: number;
        startFeePerPieceFen: number;
        shippingFeeFen: number;
      }>(
        customerA.get(pluginApiPath("l3dp", "pricing")),
        "读取当前实际开机和运费规则",
      );
      const expectedGoods =
        Math.max(25, activePricing.minimumMaterialFen) +
        activePricing.startFeePerPieceFen;
      expect(quotation.items[0]).toMatchObject({
        modelId,
        materialId,
        quantity: 1,
        unitAmountFen: expectedGoods,
        goodsAmountFen: expectedGoods,
      });
      expect(quotation.goodsAmountFen).toBe(expectedGoods);
      expect(quotation.shippingAmountFen).toBe(activePricing.shippingFeeFen);
      await denied(
        customerB.get(pluginApiPath("l3dp", "customer/quotation"), {
          params: {
            "modelIds[]": String(modelId),
            "materialIds[]": String(materialId),
            "quantities[]": "1",
          },
        }),
      );

      const addressInput = {
        receiverName: "真实API隔离客户",
        receiverPhone: "13800000007",
        province: "广东省",
        city: "深圳市",
        district: "南山区",
        address: `隔离测试地址${stamp}`,
        isDefault: true,
      };
      const address = await success<{ id: number }>(
        customerA.post(pluginApiPath("l3dp", "customer/addresses"), {
          data: addressInput,
        }),
        "手机号仅填写在收货地址",
      );
      const addressB = await success<{ id: number }>(
        customerB.post(pluginApiPath("l3dp", "customer/addresses"), {
          data: addressInput,
        }),
        "客户B本人地址",
      );
      const addressBook = await success<{
        items: Array<{ id: number; digest: string }>;
      }>(
        customerA.get(pluginApiPath("l3dp", "customer/addresses")),
        "读取收货地址确认摘要",
      );
      const orderInput = {
        quoteDigest: quotation.quoteDigest,
        items: quotation.items.map((item) => ({
          modelId: item.modelId,
          materialId: item.materialId,
          quantity: item.quantity,
          unitAmountFen: item.unitAmountFen,
          goodsAmountFen: item.goodsAmountFen,
        })),
        addressId: address.id,
        addressDigest: addressBook.items.find((item) => item.id === address.id)!
          .digest,
        goodsAmountFen: quotation.goodsAmountFen,
        shippingAmountFen: quotation.shippingAmountFen,
        rushAmountFen: quotation.rushAmountFen,
        totalAmountFen: quotation.totalAmountFen,
        idempotencyKey: `upload-checkout-${stamp}`,
        remark: "真实注册上传解析下单验收，不发起支付",
      };
      await denied(
        customerB.post(pluginApiPath("l3dp", "customer/orders"), {
          data: {
            ...orderInput,
            addressId: addressB.id,
            idempotencyKey: `cross-owner-${stamp}`,
          },
        }),
      );
      await denied(
        customerA.post(pluginApiPath("l3dp", "customer/orders"), {
          data: { ...orderInput, addressDigest: "0".repeat(64) },
        }),
      );
      const order = await success<{
        id: number;
        status: string;
        paidAmountFen: number;
        reviewStatus: string;
        shopId: number;
      }>(
        customerA.post(pluginApiPath("l3dp", "customer/orders"), {
          data: orderInput,
        }),
        "本人确认报价创建待付款订单",
      );
      orderId = order.id;
      expect(orderId).toBeGreaterThan(0);
      expect(order).toMatchObject({
        status: "pending_payment",
        paidAmountFen: 0,
        reviewStatus: "pending",
        shopId,
      });
      expect(
        queryPgScalar(
          `SELECT status FROM plugin_l3dp_order WHERE id=${orderId}`,
        ),
      ).toBe("pending_payment");

      const placedDetail = await success<{
        items: Array<{ id: number; modelId: number }>;
      }>(
        customerA.get(pluginApiPath("l3dp", `customer/orders/${orderId}`)),
        "读取本人真实订单明细",
      );
      expect(placedDetail.items).toHaveLength(1);
      expect(placedDetail.items[0]!.modelId).toBe(modelId);
      const wrongItem = await admin.get(
        pluginApiPath(
          "l3dp",
          `platform/orders/${orderId}/items/${placedDetail.items[0]!.id + 1000000}/model`,
        ),
      );
      expect(wrongItem.headers()["content-type"]).toContain("application/json");
      const wrongItemError = await wrongItem.json();
      expect(wrongItemError.code).not.toBe(0);
      expect(wrongItemError.errorCode).toBe("L3DP_NOT_FOUND");

      await success(
        admin.delete(`file?ids%5B%5D=${encodeURIComponent(uploaded.fileId)}`),
        "通过官方文件中心删除原文件",
      );
      uploadedFileIDs.splice(uploadedFileIDs.indexOf(uploaded.fileId), 1);
      expect(
        queryPgScalar(
          `SELECT count(*) FROM sys_file WHERE id=${Number(uploaded.fileId)} AND deleted_at IS NULL`,
        ),
      ).toBe("0");
      const reviewSource = await admin.get(
        pluginApiPath(
          "l3dp",
          `platform/orders/${orderId}/items/${placedDetail.items[0]!.id}/model`,
        ),
      );
      expect(reviewSource.ok()).toBe(true);
      expect(reviewSource.headers()["content-type"]).toContain(
        "application/octet-stream",
      );
      expect(await reviewSource.body()).toEqual(source);
      const quoteAfterOriginalDeletion = await success<Quotation>(
        customerA.get(pluginApiPath("l3dp", "customer/quotation"), {
          params: {
            "modelIds[]": String(modelId),
            "materialIds[]": String(materialId),
            "quantities[]": "1",
          },
        }),
        "删除原文件后依然可使用归档模型报价",
      );
      expect(quoteAfterOriginalDeletion).toEqual(quotation);

      await writeFile(
        path.join(artifactRoot, `${stamp}-customer-registration-api.json`),
        JSON.stringify(
          {
            registration: attributed,
            registrationReplaySame: true,
            scannedBeforeRegistration: scanned,
            uploaded,
            model: {
              id: modelId,
              status: parsed.status,
              metrics: parsed.metrics,
            },
            quotation,
            archivedKey,
            order,
            consultation: {
              id: consultation.id,
              messageCount: consultationAfterRejected.messages.length,
            },
            rejected: [
              "unregistered upload",
              "unregistered model registration",
              "host management upload",
              "ordinary customer QR generation",
              "wrong order-item review download",
              "cross-customer file registration",
              "cross-customer support attachment",
              "cross-customer model query",
              "cross-customer quotation",
              "cross-customer order",
            ],
            adminQRCodePNGGenerated: true,
            merchantQRCodeMatches: true,
            wrongReviewItemError: wrongItemError.errorCode,
            originalDeletedBeforeReviewDownload: true,
            archivedDownloadMatchesUploaded: true,
            quotationAfterOriginalDeletion: quoteAfterOriginalDeletion,
            externalPaymentCalled: false,
            largeFileAllocated: false,
          },
          null,
          2,
        ),
      );
    } finally {
      // Read only this run's newly created actors before removing their exact dependent records.
      const userIDs = users
        .map((user) => user.id)
        .filter((id) => Number.isSafeInteger(id) && id > 0);
      const customerIDs = userIDs.length
        ? queryPgRows(
            `SELECT id FROM plugin_l3dp_customer WHERE host_user_id IN (${userIDs.map((id) => `'${id}'`).join(",")})`,
          ).map(Number)
        : [];
      const cidList = customerIDs.length ? customerIDs.join(",") : "0";
      const archiveKeys = customerIDs.length
        ? queryPgRows(
            `SELECT archive_storage_path FROM plugin_l3dp_model WHERE customer_id IN (${cidList}) AND archive_storage_path IS NOT NULL`,
          )
        : [];
      if (customerIDs.length)
        execPgSQL(
          `BEGIN; DELETE FROM plugin_l3dp_service_message WHERE ticket_id IN (SELECT id FROM plugin_l3dp_service_ticket WHERE customer_id IN (${cidList})); DELETE FROM plugin_l3dp_service_ticket WHERE customer_id IN (${cidList}); DELETE FROM plugin_l3dp_order_event WHERE order_id IN (SELECT id FROM plugin_l3dp_order WHERE customer_id IN (${cidList})); DELETE FROM plugin_l3dp_order_item WHERE order_id IN (SELECT id FROM plugin_l3dp_order WHERE customer_id IN (${cidList})); DELETE FROM plugin_l3dp_order WHERE customer_id IN (${cidList}); DELETE FROM plugin_l3dp_model WHERE customer_id IN (${cidList}); DELETE FROM plugin_l3dp_address WHERE customer_id IN (${cidList}); SET LOCAL session_replication_role=replica; DELETE FROM plugin_l3dp_customer WHERE id IN (${cidList}); COMMIT;`,
        );
      const qrFileId = shopId
        ? queryPgRows(
            `SELECT qrcode_file_id FROM plugin_l3dp_shop WHERE id=${shopId} AND qrcode_file_id IS NOT NULL`,
          )[0]
        : undefined;
      if (shopId) {
        if (userIDs.length)
          execPgSQL(
            `DELETE FROM plugin_l3dp_shop_user WHERE shop_id=${shopId} AND host_user_id IN (${userIDs.map((id) => `'${id}'`).join(",")})`,
          );
        await success(
          admin.delete(pluginApiPath("l3dp", `platform/shops/${shopId}`)),
          "清理本例商户",
        );
        expect(
          queryPgScalar(
            `SELECT count(*) FROM plugin_l3dp_shop WHERE id=${shopId} AND deleted_at IS NULL`,
          ),
        ).toBe("0");
      }
      if (qrFileId && !uploadedFileIDs.includes(qrFileId))
        uploadedFileIDs.push(qrFileId);
      for (const fileId of uploadedFileIDs) {
        expect(/^\d+$/.test(fileId)).toBe(true);
        await success(
          admin.delete(`file?ids%5B%5D=${encodeURIComponent(fileId)}`),
          "清理本例上传原件",
        );
      }
      // The caller supplies the native local l3dp Storage root; no plugin-wide purge is used.
      if (archiveKeys.length) {
        expect(
          archiveRoot,
          "真实归档夹具清理需要当前本地l3dp Storage根目录",
        ).toBeTruthy();
        for (const key of archiveKeys) {
          expect(
            customerIDs.some(
              (cid) => key === `models/${cid}/${sourceHash}/source.stl`,
            ),
          ).toBe(true);
          const root = await realpath(path.resolve(archiveRoot!));
          const object = await realpath(path.resolve(root, ...key.split("/")));
          expect(path.relative(root, object)).toBe(
            key.split("/").join(path.sep),
          );
          await rm(object, { force: true });
        }
      }
      if (materialId)
        await admin.delete(
          pluginApiPath("l3dp", `platform/materials/${materialId}`),
        );
      for (const user of users) {
        await user.api?.dispose();
        await admin.delete(`user/${user.id}`);
      }
      if (qrRoleId) await admin.delete(`role/${qrRoleId}`);
      if (shopId && qrFileId) {
        const root = await realpath(path.resolve(archiveRoot!));
        const key = `shops/${shopId}/qrcode-${qrFileId}.png`;
        const object = await realpath(path.resolve(root, ...key.split("/")));
        expect(path.relative(root, object)).toBe(key.split("/").join(path.sep));
        await rm(object);
      }
      await admin.dispose();
    }
  });
});
