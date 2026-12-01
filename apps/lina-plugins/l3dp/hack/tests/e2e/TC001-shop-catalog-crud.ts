// Verifies real catalog writes and version-preserving edits through the platform UI.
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
  test("TC-1a~d: 创建、查询、编辑和删除均反映真实业务记录", async ({
    adminPage,
  }) => {
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const ui = new L3dpCatalogPage(adminPage);
    const stamp = Date.now();
    const code = `UI${stamp}`;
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
      await expect(
        adminPage.getByRole("heading", { name: "商户管理" }),
      ).toBeVisible();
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
        dialog.getByText("仅支持1至30位字母、数字、下划线或连字符", {
          exact: true,
        }),
      ).toBeVisible();
      const codeError = await dialog
        .getByText("仅支持1至30位字母、数字、下划线或连字符", { exact: true })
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

      const editDialog = await ui.editShop(createdID);
      await expect(editDialog.getByLabel("商户编码")).toBeDisabled();
      await ui.fill({ 商户名称: renamed });
      await ui.confirm();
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
