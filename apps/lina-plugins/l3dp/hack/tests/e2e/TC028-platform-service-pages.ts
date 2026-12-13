import type {
  APIRequestContext,
  BrowserContext,
  Request,
} from "@playwright/test";
import { request } from "@playwright/test";
import { writeFile } from "node:fs/promises";
import path from "node:path";
import { test, expect } from "@host-tests/fixtures/auth";
import { config } from "@host-tests/fixtures/config";
import { LoginPage } from "@host-tests/pages/LoginPage";
import { execPgSQL, queryPgScalar } from "@host-tests/support/postgres";
import {
  ClientFixture,
  clientPath,
  clientSuccess,
} from "../support/l3dp-client-fixture";
import { L3dpNavigationPage, l3dpPages } from "../pages/L3dpNavigationPage";
import { L3dpOperationsPage } from "../pages/L3dpOperationsPage";
import { L3dpReviewsPage } from "../pages/L3dpReviewsPage";

interface Menu {
  id: number;
  path: string;
  children?: Menu[];
}
function routeBranch(
  nodes: Menu[],
  path: string,
  parents: number[] = [],
): number[] {
  for (const node of nodes) {
    const here = [...parents, node.id];
    if (node.path === path) return here;
    const children = routeBranch(node.children || [], path, here);
    if (children.length) return children;
  }
  return [];
}
function flatten(nodes: Menu[]): Menu[] {
  return nodes.flatMap((node) => [node, ...flatten(node.children || [])]);
}
async function denied(
  api: APIRequestContext,
  method: "get" | "put",
  url: string,
  data?: unknown,
) {
  const response = await api[method](
    url,
    data === undefined ? undefined : { data },
  );
  if (response.status() === 403) return;
  expect((await response.json()).code).not.toBe(0);
}

test.describe("TC-28 平台客服与评价独立页面", () => {
  test("TC-28a~d: 两侧栏直达刷新只加载本页数据，评价真实处理和只读双菜单权限保持", async ({
    adminPage,
    browser,
  }) => {
    test.setTimeout(180000);
    const fixture = await ClientFixture.create();
    const nav = new L3dpNavigationPage(adminPage);
    const reviewUI = new L3dpReviewsPage(adminPage);
    const file = (name: string) =>
      path.join(fixture.output, `${fixture.stamp}-service-pages-${name}`);
    const requests: string[] = [];
    const track = (request: Request) => {
      const path = new URL(request.url()).pathname;
      if (
        request.method() === "GET" &&
        [
          clientPath("platform/tickets"),
          clientPath("platform/reviews"),
        ].includes(path)
      )
        requests.push(path);
    };
    const demoHash = () =>
      queryPgScalar(
        "SELECT md5(COALESCE(json_agg(row_to_json(o) ORDER BY id)::text,'[]')) FROM plugin_l3dp_order o WHERE order_no LIKE 'L3DP_DEMO_ORDER_%'",
      );
    const before = demoHash();
    let roleId = 0,
      readerId = 0,
      context: BrowserContext | undefined,
      reader: APIRequestContext | undefined,
      completed = false;
    const readerName = `service_read_${fixture.stamp}`;
    const cleanupErrors: string[] = [];
    adminPage.on("request", track);
    try {
      const customer = await fixture.actor("servicepages");
      const registration = await fixture.register(customer);
      const material = await fixture.material(),
        factory = await fixture.factory();
      // Completed order is an isolated review prerequisite; no payment, geometry or carrier success is claimed here.
      const orderId = fixture.commercialOrder(
        registration.customerId,
        "SERVICE",
        "completed",
        material.id,
        factory.id,
      );
      const original = `独立评价页原文${fixture.stamp}`,
        reply = `独立评价页平台回复${fixture.stamp}`;
      const review = await clientSuccess<{ id: number }>(
        customer.api.post(clientPath(`customer/orders/${orderId}/review`), {
          data: { score: 5, content: original },
        }),
      );
      const ticket = await clientSuccess<{ id: number }>(
        customer.api.post(clientPath("customer/tickets"), {
          data: {
            kind: "consultation",
            title: `独立客服工单${fixture.stamp}`,
            content: "本例内部测试文字，不发送任何外部通知",
            clientMessageKey: `service-${fixture.stamp}`,
          },
        }),
      );

      await adminPage.setViewportSize({ width: 1280, height: 960 });
      await nav.goto("support");
      await expect(
        adminPage.getByTestId(`l3dp-ticket-open-${ticket.id}`),
      ).toBeVisible();
      await expect(adminPage.getByRole("tab")).toHaveCount(0);
      await expect(adminPage.getByTestId("l3dp-review-panel")).toHaveCount(0);
      expect(
        requests.filter((path) => path === clientPath("platform/reviews")),
      ).toHaveLength(0);
      await nav.refresh("support");
      await expect(
        adminPage.getByTestId(`l3dp-ticket-open-${ticket.id}`),
      ).toBeVisible();
      expect(
        requests.filter((path) => path === clientPath("platform/reviews")),
      ).toHaveLength(0);
      await adminPage.screenshot({
        path: file("tickets-1280.png"),
        fullPage: false,
        animations: "disabled",
      });
      const ticketRequests = requests.filter(
        (path) => path === clientPath("platform/tickets"),
      ).length;
      await nav.clickSidebar("reviews");
      await expect(
        reviewUI.panel.getByText(original, { exact: true }),
      ).toBeVisible();
      await expect(adminPage.getByTestId("l3dp-support-panel")).toHaveCount(0);
      await expect(adminPage.getByRole("tab")).toHaveCount(0);
      await nav.refresh("reviews");
      const orderNo = `H5SERVICE${fixture.stamp}`;
      await reviewUI.filterOrder(orderNo);
      await expect(
        reviewUI.panel.getByText(original, { exact: true }),
      ).toBeVisible();
      expect(
        requests.filter((path) => path === clientPath("platform/tickets")),
      ).toHaveLength(ticketRequests);
      const updating = adminPage.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            clientPath(`platform/reviews/${review.id}`) &&
          response.request().method() === "PUT",
      );
      await reviewUI.moderate(review.id, reply);
      expect((await (await updating).json()).code).toBe(0);
      await expect(
        reviewUI.panel.getByText(reply, { exact: true }),
      ).toBeVisible();
      const persisted = await clientSuccess<{
        items: Array<{
          score: number;
          content: string;
          reply: string;
          editToken: string;
          repliedAt: number;
          repliedBy: string;
          visibility: string;
        }>;
      }>(
        fixture.admin.get(clientPath("platform/reviews"), {
          params: { orderNo, page: 1, pageSize: 20 },
        }),
      );
      expect(persisted.items).toEqual([
        expect.objectContaining({
          score: 5,
          content: original,
          reply,
          visibility: "hidden",
        }),
      ]);
      await adminPage.screenshot({
        path: file("reviews-handled-1280.png"),
        fullPage: false,
        animations: "disabled",
      });
      const previous = persisted.items[0]!;
      const visibilityChange = adminPage.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            clientPath(`platform/reviews/${review.id}`) &&
          response.request().method() === "PUT",
      );
      await reviewUI.moderate(review.id);
      const saved = await visibilityChange;
      expect(saved.request().postDataJSON()).toEqual({
        editToken: previous.editToken,
        visibility: "visible",
      });
      expect((await saved.json()).code).toBe(0);
      const latest = await clientSuccess<typeof persisted>(
        fixture.admin.get(clientPath("platform/reviews"), {
          params: { orderNo },
        }),
      );
      expect(latest.items[0]).toMatchObject({
        visibility: "visible",
        reply,
        repliedAt: previous.repliedAt,
        repliedBy: previous.repliedBy,
      });
      expect(latest.items[0]!.editToken).not.toEqual(previous.editToken);

      const menus = await clientSuccess<{ list: Menu[] }>(
        fixture.admin.get("menu"),
      );
      const branches = ["/l3dp/support", "/l3dp/reviews"].map((path) =>
        routeBranch(menus.list, path),
      );
      expect(branches.every((branch) => branch.length >= 2)).toBe(true);
      // Select both actual M nodes by route: they intentionally share the same business permission code.
      const menuIds = [...new Set(branches.flat())];
      roleId = (
        await clientSuccess<{ id: number }>(
          fixture.admin.post("role", {
            data: {
              name: `客服评价只读${fixture.stamp}`,
              key: readerName,
              dataScope: 2,
              menuIds,
              status: 1,
            },
          }),
        )
      ).id;
      readerId = (
        await clientSuccess<{ id: number }>(
          fixture.admin.post("user", {
            data: {
              username: readerName,
              nickname: "客服评价双页只读",
              password: "E2eServiceRead123",
              roleIds: [roleId],
              status: 1,
            },
          }),
        )
      ).id;
      const login = await clientSuccess<{ accessToken: string }>(
        fixture.admin.post("auth/login", {
          data: {
            username: readerName,
            password: "E2eServiceRead123",
            clientType: "web",
          },
        }),
      );
      reader = await request.newContext({
        baseURL: config.apiBaseURL,
        extraHTTPHeaders: { Authorization: `Bearer ${login.accessToken}` },
      });
      const info = await clientSuccess<{
        permissions: string[];
        menus: Menu[];
      }>(reader.get("user/info"));
      expect(info.permissions).toContain("l3dp:support:read");
      expect(info.permissions).not.toContain("l3dp:support:write");
      expect(
        flatten(info.menus)
          .filter((menu) =>
            Object.keys(l3dpPages).some(
              (section) => menu.path === `/l3dp/${section}`,
            ),
          )
          .map((menu) => menu.path)
          .sort(),
      ).toEqual(["/l3dp/reviews", "/l3dp/support"]);
      context = await browser.newContext({
        baseURL: config.baseURL,
        viewport: { width: 1280, height: 960 },
      });
      const readPage = await context.newPage();
      const loginPage = new LoginPage(readPage);
      await loginPage.goto();
      await loginPage.loginAndWaitForRedirect(readerName, "E2eServiceRead123");
      const readNav = new L3dpNavigationPage(readPage);
      await readNav.goto("support");
      await readNav.clickSidebar("support");
      await readNav.refresh("support");
      const operations = new L3dpOperationsPage(readPage);
      const detail = await operations.ticket(ticket.id);
      await expect(
        detail.getByRole("button", { name: "发送回复", exact: true }),
      ).toHaveCount(0);
      await expect(
        detail.getByRole("button", { name: "保存处理结果", exact: true }),
      ).toHaveCount(0);
      await operations.dismiss();
      await readNav.clickSidebar("reviews");
      await readNav.refresh("reviews");
      const readReviews = new L3dpReviewsPage(readPage);
      await readReviews.filterOrder(orderNo);
      await expect(
        readReviews.panel.getByText(original, { exact: true }),
      ).toBeVisible();
      await expect(
        readPage.getByTestId(`l3dp-review-edit-${review.id}`),
      ).toHaveCount(0);
      await expect(
        readReviews.panel.getByText("只读", { exact: true }),
      ).toBeVisible();
      await denied(reader, "put", clientPath(`platform/reviews/${review.id}`), {
        editToken: latest.items[0]!.editToken,
        reply: "只读账号不得修改",
      });
      for (const endpoint of ["platform/reviews", "platform/tickets"])
        await denied(customer.api, "get", clientPath(endpoint));
      await readNav.denied("shops");
      await readNav.goto("reviews");
      await readPage.screenshot({
        path: file("readonly-reviews-1280.png"),
        fullPage: false,
        animations: "disabled",
      });
      completed = true;
    } finally {
      adminPage.off("request", track);
      const attempt = async (name: string, action: () => Promise<unknown>) => {
        try {
          await action();
        } catch {
          cleanupErrors.push(name);
        }
      };
      if (context) await attempt("reader browser", () => context!.close());
      if (reader) await attempt("reader API", () => reader!.dispose());
      if (readerId)
        await attempt("reader user", () =>
          clientSuccess(fixture.admin.delete(`user/${readerId}`)),
        );
      if (roleId)
        await attempt("reader role", () =>
          clientSuccess(fixture.admin.delete(`role/${roleId}`)),
        );
      await attempt("business fixture", () => fixture.dispose());
      if (readerId)
        execPgSQL(
          `DELETE FROM sys_user WHERE id=${readerId} AND username='${readerName}' AND deleted_at IS NOT NULL`,
        );
      if (roleId)
        execPgSQL(
          `DELETE FROM sys_role WHERE id=${roleId} AND key='${readerName}' AND deleted_at IS NOT NULL`,
        );
      const after = demoHash();
      await writeFile(
        file("verification.json"),
        JSON.stringify(
          {
            completed,
            readerId,
            roleId,
            requests,
            cleanupErrors,
            demoBefore: before,
            demoAfter: after,
          },
          null,
          2,
        ),
      );
      expect(cleanupErrors).toEqual([]);
      expect(after).toBe(before);
    }
  });
});
