import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { workspacePath } from "@host-tests/fixtures/config";
import { MainLayout } from "@host-tests/pages/MainLayout";
import { waitForRouteReady, waitForTableReady } from "@host-tests/support/ui";

export const l3dpPages = {
  overview: {
    title: "经营看板",
    panel: "l3dp-overview-panel",
    permission: "l3dp:dashboard:read",
    api: "platform/insights",
  },
  orders: {
    title: "打印订单",
    panel: "l3dp-order-panel",
    permission: "l3dp:orders:read",
    api: "platform/orders",
  },
  shops: {
    title: "商户管理",
    panel: "l3dp-shop-panel",
    permission: "l3dp:shops:read",
    api: "platform/shops",
  },
  factories: {
    title: "工厂管理",
    panel: "l3dp-factory-panel",
    permission: "l3dp:factories:read",
    api: "platform/factories",
  },
  materials: {
    title: "材料管理",
    panel: "l3dp-material-panel",
    permission: "l3dp:materials:read",
    api: "platform/materials",
  },
  customers: {
    title: "客户管理",
    panel: "l3dp-customer-panel",
    permission: "l3dp:customers:read",
    api: "platform/customers",
  },
  settlements: {
    title: "商户周结",
    panel: "l3dp-settlement-panel",
    permission: "l3dp:finance:read",
    api: "platform/settlements",
  },
  pricing: {
    title: "计价配置",
    panel: "l3dp-pricing-panel",
    permission: "l3dp:pricing:read",
    api: "platform/pricing",
  },
  support: {
    title: "客服工单",
    panel: "l3dp-support-panel",
    permission: "l3dp:support:read",
    api: "platform/tickets",
  },
  reviews: {
    title: "订单评价",
    panel: "l3dp-review-panel",
    permission: "l3dp:support:read",
    api: "platform/reviews",
  },
} as const;
export type L3dpSection = keyof typeof l3dpPages;

export const l3dpMenuGroups: Partial<Record<L3dpSection, string>> = {
  orders: "订单与服务",
  customers: "订单与服务",
  support: "订单与服务",
  reviews: "订单与服务",
  factories: "生产与材料",
  materials: "生产与材料",
  shops: "商户与财务",
  settlements: "商户与财务",
};

/** A business page has its own route and sidebar entry, independent of host tabbar state. */
export class L3dpNavigationPage {
  constructor(readonly page: Page) {}

  get root() {
    return this.page.locator(".l3dp-workspace").first();
  }
  get sidebar() {
    return new MainLayout(this.page).sidebar;
  }
  path(section: L3dpSection) {
    return workspacePath(`/l3dp/${section}`);
  }

  async ready(section: L3dpSection) {
    await waitForRouteReady(this.page);
    await expect(this.page).toHaveURL(
      new RegExp(`${this.path(section)}(?:[?#].*)?$`),
    );
    await expect(this.page.getByTestId(l3dpPages[section].panel)).toBeVisible();
    if (section !== "overview" && section !== "pricing")
      await waitForTableReady(this.page);
    else
      await expect(
        this.page
          .getByTestId(l3dpPages[section].panel)
          .locator(".ant-skeleton:visible, .ant-spin-spinning:visible"),
      ).toHaveCount(0);
    await expect(
      this.page
        .locator(".ant-message-notice")
        .filter({ hasText: "加载菜单中" }),
    ).toHaveCount(0);
  }

  async goto(section: L3dpSection) {
    await this.page.goto(this.path(section));
    await this.ready(section);
  }

  async concise(section: L3dpSection) {
    const title = l3dpPages[section].title;
    await expect(
      this.root.locator("h1"),
      "业务内容不重复宿主页签和面包屑中的页面名称",
    ).toHaveCount(0);
    await expect(this.root.getByText(title, { exact: true })).toHaveCount(0);
    await expect(
      this.root.locator(".l3dp-eyebrow, .l3dp-page-description, .l3dp-policy"),
      "页面不再常驻品牌眉题、重复描述或政策横条",
    ).toHaveCount(0);
    const oldListTitles: Partial<Record<L3dpSection, string[]>> = {
      orders: ["打印订单"],
      shops: ["商户资料"],
      factories: ["工厂资料"],
      materials: ["材料与报价参数"],
      customers: ["客户与商户归属"],
      settlements: ["商户周结单"],
      support: ["客户工单"],
      reviews: ["客户评价与平台回复"],
    };
    for (const repeated of oldListTitles[section] || [])
      await expect(
        this.root.locator(".vxe-toolbar").getByText(repeated, { exact: true }),
        "列表不再重复呈现页面标题",
      ).toHaveCount(0);
    return {
      title,
      noRepeatedPageHeading: true,
      noRepeatedPageChrome: true,
      noPolicyBanner: true,
    };
  }

  async statistic(testId: string, expectedValue: string) {
    const content = this.root
      .getByTestId(testId)
      .locator(".ant-statistic-content");
    await expect(content).toBeVisible();
    await expect
      .poll(async () => (await content.innerText()).replace(/\s|,/g, ""), {
        message: "框架统计组件必须显示服务端实际数值、精度与单位",
      })
      .toBe(expectedValue);
  }

  async clickSidebar(section: L3dpSection) {
    const group = l3dpMenuGroups[section];
    const item = new MainLayout(this.page).sidebarMenuItem(
      l3dpPages[section].title,
    );
    if (!(await item.isVisible()) && group)
      await new MainLayout(this.page).expandSidebarGroup(group);
    await expect(item).toBeVisible();
    await item.click();
    await expect(this.page).toHaveURL(
      new RegExp(`${this.path(section)}(?:[?#].*)?$`),
    );
    await this.ready(section);
  }

  async refresh(section: L3dpSection) {
    await this.page.reload({ waitUntil: "domcontentloaded" });
    await this.ready(section);
  }

  async denied(section: L3dpSection) {
    await this.page.goto(this.path(section));
    await waitForRouteReady(this.page);
    await expect(this.page.getByTestId(l3dpPages[section].panel)).toHaveCount(
      0,
    );
    await expect(
      this.page.getByText(
        /当前账号无此页面的访问权限|抱歉，您没有权限访问此页面。|抱歉，我们无法找到您要找的页面。/,
      ),
    ).toBeVisible();
  }
}
