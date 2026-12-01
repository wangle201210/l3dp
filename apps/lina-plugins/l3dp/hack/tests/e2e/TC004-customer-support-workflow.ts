import type { APIRequestContext } from "@playwright/test";
import { request } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { createAdminApiContext, findPlugin } from "@host-tests/fixtures/plugin";
import { config, pluginApiPath } from "@host-tests/fixtures/config";
import { execPgSQL } from "@host-tests/support/postgres";
import { L3dpOperationsPage } from "../pages/L3dpOperationsPage";

test.describe("TC-4 l3dp 客服工单闭环", () => {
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
  test("TC-4a~d: 客服回复落库，解决须结果，关闭后禁止继续发送", async ({
    adminPage,
  }) => {
    adminPage.setDefaultTimeout(15000);
    const api = await createAdminApiContext();
    const ui = new L3dpOperationsPage(adminPage);
    const stamp = Date.now();
    const captures = path.resolve(
      process.cwd(),
      `../../temp/${new Date().toISOString().slice(0, 10).replaceAll("-", "")}`,
    );
    await mkdir(captures, { recursive: true });
    let ticketId = 0;
    let userId = 0;
    let customerApi: APIRequestContext | null = null;
    try {
      const account = await api.post("user", {
        data: {
          username: `l3dp_support_${stamp}`,
          password: "E2eSupport123",
          nickname: "客服隔离测试客户",
          status: 1,
          roleIds: [],
        },
      });
      const accountPayload = await account.json();
      expect(accountPayload.code).toBe(0);
      userId = Number(accountPayload.data.id);
      expect(userId).toBeGreaterThan(0);
      const login = await api.post("auth/login", {
        data: {
          username: `l3dp_support_${stamp}`,
          password: "E2eSupport123",
          clientType: "web",
        },
      });
      const loginPayload = await login.json();
      expect(loginPayload.code).toBe(0);
      customerApi = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: {
          Authorization: `Bearer ${loginPayload.data.accessToken}`,
        },
      });
      const created = await customerApi.post(
        pluginApiPath("l3dp", "customer/tickets"),
        {
          data: {
            kind: "consultation",
            title: `界面材料咨询${stamp}`,
            content: "请问打印材料的区别？",
            clientMessageKey: `create-${stamp}`,
          },
        },
      );
      const payload = await created.json();
      expect(payload.code).toBe(0);
      ticketId = Number(payload.data.id);
      expect(ticketId).toBeGreaterThan(0);
      await ui.goto("support");
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-loaded.png`),
        fullPage: true,
        animations: "disabled",
      });
      const detail = await ui.ticket(ticketId);
      await expect(
        detail.getByText("请问打印材料的区别？", { exact: true }),
      ).toBeVisible();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-dialog.png`),
        fullPage: true,
        animations: "disabled",
      });
      await ui.reply(`已说明PLA与树脂的用途${stamp}`);
      await expect(
        detail.getByText(`已说明PLA与树脂的用途${stamp}`, { exact: true }),
      ).toBeVisible();
      let saved = await api.get(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}`),
      );
      let data = (await saved.json()).data;
      expect(
        data.messages.some(
          (m: { content: string; senderType: string }) =>
            m.content === `已说明PLA与树脂的用途${stamp}` &&
            m.senderType === "operator",
        ),
      ).toBeTruthy();
      await ui.state("已解决");
      await ui.saveState();
      await expect(
        adminPage.getByText("解决或关闭工单前，请填写处理结果", {
          exact: true,
        }),
      ).toBeVisible();
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-resolution-required.png`),
        fullPage: true,
        animations: "disabled",
      });
      await ui.resolution("已完成材料说明，客户确认");
      const resolved = adminPage.waitForResponse(
        (r) =>
          r.url().includes(`/platform/tickets/${ticketId}`) &&
          r.request().method() === "PUT",
      );
      await ui.saveState();
      expect((await (await resolved).json()).code).toBe(0);
      saved = await api.get(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}`),
      );
      data = (await saved.json()).data;
      expect(data.ticket.status).toBe("resolved");
      expect(data.ticket.resolvedAt).toBeGreaterThan(0);
      await ui.state("已关闭");
      const closed = adminPage.waitForResponse(
        (r) =>
          r.url().includes(`/platform/tickets/${ticketId}`) &&
          r.request().method() === "PUT",
      );
      await ui.saveState();
      expect((await (await closed).json()).code).toBe(0);
      await expect(
        detail.getByRole("button", { name: "发送回复" }),
      ).toHaveCount(0);
      const rejected = await api.post(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}/messages`),
        {
          data: { content: "关闭后拒绝", clientMessageKey: `closed-${stamp}` },
        },
      );
      expect((await rejected.json()).code).not.toBe(0);
      saved = await api.get(
        pluginApiPath("l3dp", `platform/tickets/${ticketId}`),
      );
      data = (await saved.json()).data;
      expect(data.ticket.status).toBe("closed");
      expect(data.messages).toHaveLength(2);
      await adminPage.screenshot({
        path: path.join(captures, `${stamp}-support-closed.png`),
        fullPage: true,
        animations: "disabled",
      });
    } finally {
      if (Number.isSafeInteger(ticketId) && ticketId > 0)
        execPgSQL(
          `DELETE FROM plugin_l3dp_service_message WHERE ticket_id=${ticketId}; DELETE FROM plugin_l3dp_service_ticket WHERE id=${ticketId};`,
        );
      if (customerApi) await customerApi.dispose();
      if (Number.isSafeInteger(userId) && userId > 0) {
        execPgSQL(
          `DELETE FROM plugin_l3dp_customer WHERE host_user_id='${userId}';`,
        );
        await api.delete(`user/${userId}`);
      }
      await api.dispose();
    }
  });
});
