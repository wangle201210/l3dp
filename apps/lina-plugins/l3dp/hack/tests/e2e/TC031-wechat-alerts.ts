import { test, expect } from "@host-tests/fixtures/auth";
import { pluginApiPath } from "@host-tests/fixtures/config";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { WechatAlertsPage } from "../pages/WechatAlertsPage";
test.describe("TC-31 微信提醒配置", () => {
  test("TC-31a: 独立选人和模板、乐观锁、模板异常时保留设置", async ({
    authenticatedPage: page,
  }) => {
    const ui = new WechatAlertsPage(page);
    const captures = path.resolve(
      process.cwd(),
      "../../temp",
      new Date().toISOString().slice(0, 10).replaceAll("-", ""),
    );
    await mkdir(captures, { recursive: true });
    const shot = (name: string) =>
      page.screenshot({
        path: path.join(captures, Date.now() + "-wx-" + name + ".png"),
        animations: "disabled",
        fullPage: true,
      });
    const base = "**" + pluginApiPath("l3dp", "platform/wechat-alerts");
    const presetId = "UohfdqWkiouz0IvC5nqWtJ9LKG3WuW6aIIvXvm_NsWg";
    const openId = "oTestOnlyLocalEmployee01";
    const staff = [{ name: "小张", openId }];
    const rules = ["painting", "paid", "consultation", "reprint"].map(
      (kind) => ({
        kind,
        enabled: kind === "painting",
        recipients: kind === "painting" ? [openId] : [],
        templateId: kind === "painting" ? "test-template" : "",
        fields: kind === "painting" ? { thing1: "task", time2: "time" } : {},
      }),
    );
    let config = { version: 3, appId: "wx-test-app", staff, rules };
    let failed = false,
      conflict = false;
    await page.route(base, async (route) => {
      if (route.request().method() === "PUT") {
        if (conflict)
          return route.fulfill({
            json: { code: 1, message: "冲突", errorCode: "L3DP_CONFLICT" },
          });
        const next = route.request().postDataJSON();
        expect(next.version).toBe(config.version);
        config = { ...next, version: next.version + 1 };
      }
      return route.fulfill({ json: { code: 0, data: config } });
    });
    await page.route(base + "/templates", (route) =>
      route.fulfill({
        json: failed
          ? { code: 1, message: "模板不可用" }
          : {
              code: 0,
              data: {
                items: [
                  {
                    id: presetId,
                    title: "新订单通知",
                    fields: [
                      { key: "character_string2", label: "订单号" },
                      { key: "thing3", label: "订单类型" },
                      { key: "time6", label: "下单时间" },
                    ],
                  },
                  {
                    id: "test-template",
                    title: "待办通知",
                    fields: [
                      { key: "thing1", label: "事项" },
                      { key: "time2", label: "时间" },
                    ],
                  },
                ],
              },
            },
      }),
    );
    await ui.open();
    await expect(ui.event("painting")).toContainText("小张", {
      timeout: 17000,
    });
    await expect(ui.event("painting")).toContainText("待办事项");
    await expect(page.getByText("加载菜单中...", { exact: true })).toHaveCount(
      0,
    );
    for (const kind of ["paid", "consultation", "reprint"]) {
      await expect(ui.event(kind)).toContainText("新订单通知");
      await expect(
        ui.event(kind).getByTestId("field-character_string2"),
      ).toContainText("业务编号");
      await expect(ui.event(kind).getByTestId("field-thing3")).toContainText(
        "事项名称",
      );
      await expect(ui.event(kind).getByTestId("field-time6")).toContainText(
        "提交时间",
      );
      await expect(ui.event(kind).getByRole("switch")).not.toBeChecked();
    }
    await shot("initial");
    const other = "oTestOnlyLocalEmployee02";
    await ui.add("小王", other);
    await ui.select("paid", "recipients", "小王");
    await ui.select("paid", "template", "待办通知");
    await ui.select("paid", "field-thing1", "服务名称");
    await ui.event("paid").getByRole("switch").click();
    await ui.save();
    await expect.poll(() => config.version).toBe(4);
    expect(config.rules[0]).toEqual(rules[0]);
    expect(config.rules[1]).toEqual({
      kind: "paid",
      enabled: true,
      templateId: "test-template",
      fields: { thing1: "service", time2: "time" },
      recipients: [other],
    });
    for (const r of config.rules.slice(2)) {
      expect(r.templateId).toBe(presetId);
      expect(r.fields).toEqual({
        character_string2: "reference",
        thing3: "task",
        time6: "submittedAt",
      });
      expect(r.enabled).toBe(false);
      expect(r.recipients).toEqual([]);
    }
    await shot("saved");
    conflict = true;
    await ui.save();
    await expect(page.getByText(/配置已由其他管理员更新/)).toBeVisible();
    failed = true;
    await page.getByRole("button", { name: "刷新模板" }).click();
    await expect(page.getByText(/未能读取微信模板/)).toBeVisible();
    await expect(ui.event("paid")).toContainText("小王");
    await expect(ui.event("paid").getByRole("switch")).toBeChecked();
    await shot("error");
    conflict = false;
    await ui.open();
    await expect(page.getByText(/未能读取微信模板/)).toBeVisible();
    await ui.event("paid").getByRole("switch").click();
    await ui.save();
    await expect.poll(() => config.version).toBe(5);
    expect(config.rules[0]).toEqual(rules[0]);
    expect(config.rules[1]?.enabled).toBe(false);
  });
});
