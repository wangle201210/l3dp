// Verifies real catalog writes and version-preserving edits through the platform UI.
import type { Request } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { pluginApiPath } from "@host-tests/fixtures/config";
import { L3dpCatalogPage } from "../pages/L3dpCatalogPage";

test.describe("TC-1 l3dp 商户资料闭环", () => {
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
  test("TC-1a~f: 资料CRUD、更多账号入口与取消接单码生成不触发外部请求", async ({
    adminPage,
  }) => {
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const ui = new L3dpCatalogPage(adminPage);
    const stamp = Date.now();
    const code = `UI${stamp}`.padEnd(32, "X");
    const name = `界面验证商户${stamp}`;
    const renamed = `${name}已编辑`;
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    let createdID = 0;
    try {
      await ui.goto("shops");
      const panel = ui.shopPanel;
      await expect(panel).toBeVisible();
      await expect(adminPage.locator(".l3dp-workspace h1")).toHaveCount(0);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-catalog-loaded.png`),
        fullPage: true,
        animations: "disabled",
      });

      const dialog = await ui.addShop();
      await ui.confirm();
      await expect(dialog).toBeVisible();
      await ui.fill({
        商户编码: "含空格 编码",
        商户名称: name,
        分成万分比: "1000",
      });
      await ui.confirm();
      await expect(
        dialog.getByText("仅支持1至32位字母、数字、下划线或连字符", {
          exact: true,
        }),
      ).toBeVisible();
      const codeError = await dialog
        .getByText("仅支持1至32位字母、数字、下划线或连字符", { exact: true })
        .boundingBox();
      const nextInput = await dialog.getByLabel("联系人").boundingBox();
      expect(codeError).not.toBeNull();
      expect(nextInput).not.toBeNull();
      expect(
        codeError!.y + codeError!.height,
        "两行编码错误提示不可覆盖下一行联系人输入",
      ).toBeLessThanOrEqual(nextInput!.y);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-shop-invalid-code.png`),
        fullPage: true,
        animations: "disabled",
      });
      await ui.fill({
        商户编码: code,
        商户名称: name,
        联系人: "界面测试联系人",
        联系电话: "13800000001",
        分成万分比: "1000",
      });
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-shop-form.png`),
        fullPage: true,
        animations: "disabled",
      });
      const created = adminPage.waitForResponse(
        (response) =>
          response.url().includes(pluginApiPath("l3dp", "platform/shops")) &&
          response.request().method() === "POST",
      );
      await ui.confirm();
      const response = await created;
      expect(response.ok()).toBeTruthy();
      const payload = await response.json();
      expect(payload.code).toBe(0);
      createdID = Number(payload.data.id);
      expect(createdID).toBeGreaterThan(0);
      await expect(dialog).toBeHidden();
      await expect(
        panel.getByText(name, { exact: true }).first(),
      ).toBeVisible();

      let result = await api.get(pluginApiPath("l3dp", "platform/shops"), {
        params: { keyword: name, page: 1, pageSize: 20 },
      });
      let data = (await result.json()).data;
      expect(
        data.items.some(
          (shop: { id: number; code: string; name: string }) =>
            shop.id === createdID && shop.code === code && shop.name === name,
        ),
      ).toBeTruthy();

      const membersRead = adminPage.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            pluginApiPath("l3dp", `platform/shops/${createdID}/members`) &&
          response.request().method() === "GET",
      );
      const membersDialog = await ui.members(createdID);
      const membersPayload = await (await membersRead).json();
      expect(membersPayload.code).toBe(0);
      expect(membersPayload.data.total).toBe(0);
      expect(membersPayload.data.items).toEqual([]);
      await expect(
        membersDialog.getByText("已关联账号", { exact: true }),
      ).toBeVisible();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-shop-members-menu.png`),
        fullPage: false,
        animations: "disabled",
      });
      await ui.close();

      const qrRequests: string[] = [];
      const trackQRCode = (request: Request) => {
        if (
          request.method() === "POST" &&
          new URL(request.url()).pathname ===
            pluginApiPath("l3dp", `platform/shops/${createdID}/qrcode`)
        )
          qrRequests.push(request.url());
      };
      adminPage.on("request", trackQRCode);
      try {
        const prompt = await ui.qrConfirmation(createdID);
        await expect(
          prompt.getByText("使用已配置的H5站点生成本店接单二维码？", {
            exact: true,
          }),
        ).toBeVisible();
        await adminPage.screenshot({
          path: path.join(captures, `${stamp}-shop-qr-confirmation.png`),
          fullPage: false,
          animations: "disabled",
        });
        await ui.cancelQRConfirmation();
        expect(qrRequests, "取消二次确认不能生成接单码或调用微信").toEqual([]);
      } finally {
        adminPage.off("request", trackQRCode);
      }

      const editDialog = await ui.editShop(createdID);
      await expect(editDialog.getByLabel("商户编码")).toBeDisabled();
      await ui.fill({ 商户名称: renamed });
      const saved = adminPage.waitForRequest(
        (request) =>
          request.method() === "PUT" &&
          new URL(request.url()).pathname ===
            pluginApiPath("l3dp", `platform/shops/${createdID}`),
      );
      await ui.confirm();
      expect((await saved).postDataJSON()).not.toHaveProperty("qrcodeFileId");
      await expect(editDialog).toBeHidden();
      await expect(
        panel.getByText(renamed, { exact: true }).first(),
      ).toBeVisible();
      result = await api.get(pluginApiPath("l3dp", "platform/shops"), {
        params: { keyword: renamed, page: 1, pageSize: 20 },
      });
      data = (await result.json()).data;
      expect(
        data.items.find((shop: { id: number }) => shop.id === createdID)
          ?.version,
      ).toBe(1);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-shop-edited.png`),
        fullPage: true,
        animations: "disabled",
      });

      await ui.searchShop(renamed);
      await expect(
        panel.getByText(renamed, { exact: true }).first(),
      ).toBeVisible();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-shop-filtered.png`),
        fullPage: true,
        animations: "disabled",
      });
      await ui.deleteShop(createdID);
      await expect(panel.getByText(renamed, { exact: true })).toHaveCount(0);
      result = await api.get(pluginApiPath("l3dp", "platform/shops"), {
        params: { keyword: renamed, page: 1, pageSize: 20 },
      });
      expect((await result.json()).data.items).toHaveLength(0);
      createdID = 0;
    } finally {
      if (createdID)
        await api.delete(pluginApiPath("l3dp", `platform/shops/${createdID}`));
      await api.dispose();
    }
  });
});
