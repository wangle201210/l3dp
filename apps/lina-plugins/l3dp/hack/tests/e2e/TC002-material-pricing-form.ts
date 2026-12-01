// Verifies exact decimal material settings, invalid input rejection and retained server values.
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { pluginApiPath } from "@host-tests/fixtures/config";
import { L3dpCatalogPage } from "../pages/L3dpCatalogPage";

test.describe("TC-2 l3dp 材料计价表单", () => {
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
  test("TC-2a~b: 拒绝非法小数并以精确字符串保存材料参数", async ({
    adminPage,
  }) => {
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const ui = new L3dpCatalogPage(adminPage);
    const stamp = Date.now();
    const name = `界面材料${stamp}`;
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    let createdID = 0;
    try {
      await ui.goto("materials");
      const panel = ui.materialPanel;
      const dialog = await ui.addMaterial();
      await ui.fill({
        材料编码: `MAT${stamp}`,
        材料名称: name,
        "密度（g/cm³）": "-1",
        "克价（分/克）": "20.1234567",
      });
      await ui.confirm();
      await expect(dialog).toBeVisible();
      await expect(
        dialog.getByText("请输入最多6位小数的正数").first(),
      ).toBeVisible();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-material-invalid.png`),
        fullPage: true,
        animations: "disabled",
      });
      await ui.fill({
        "密度（g/cm³）": "1.240000",
        "克价（分/克）": "20.123456",
        耗材估重系数: "0.350000",
      });
      const created = adminPage.waitForResponse(
        (response) =>
          response
            .url()
            .includes(pluginApiPath("l3dp", "platform/materials")) &&
          response.request().method() === "POST",
      );
      await ui.confirm();
      const payload = await (await created).json();
      expect(payload.code).toBe(0);
      createdID = Number(payload.data.id);
      expect(createdID).toBeGreaterThan(0);
      await expect(dialog).toBeHidden();
      await expect(
        panel.getByText(name, { exact: true }).first(),
      ).toBeVisible();
      const response = await api.get(
        pluginApiPath("l3dp", "platform/materials"),
        { params: { keyword: name, page: 1, pageSize: 20 } },
      );
      const record = (await response.json()).data.items.find(
        (item: { id: number }) => item.id === createdID,
      );
      expect(record.pricePerGramFen).toBe("20.123456");
      expect(record.pricingParams.weightFactor).toBe("0.350000");
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-material-created.png`),
        fullPage: true,
        animations: "disabled",
      });
    } finally {
      if (createdID)
        await api.delete(
          pluginApiPath("l3dp", `platform/materials/${createdID}`),
        );
      await api.dispose();
    }
  });
});
