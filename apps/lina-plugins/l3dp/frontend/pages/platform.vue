<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/platform",
  title: "打印业务管理",
};
</script>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import "./workspace.css";
import { useAccess } from "@vben/access";
import { Page } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import { Empty, Tabs, TabPane } from "ant-design-vue";
import ShopPanel from "./components/shop-panel.vue";
import FactoryPanel from "./components/factory-panel.vue";
import MaterialPanel from "./components/material-panel.vue";
import CustomerPanel from "./components/customer-panel.vue";
import SettlementPanel from "./components/settlement-panel.vue";
import SupportPanel from "./components/support-panel.vue";
import OrderPanel from "./components/order-panel.vue";

const { hasAccessByCodes } = useAccess();
const available = computed(() =>
  [
    {
      key: "orders",
      label: "打印订单",
      icon: "lucide:clipboard-list",
      permission: "l3dp:orders:read",
    },
    {
      key: "shops",
      label: "商户",
      icon: "lucide:store",
      permission: "l3dp:shops:read",
    },
    {
      key: "factories",
      label: "工厂",
      icon: "lucide:factory",
      permission: "l3dp:factories:read",
    },
    {
      key: "materials",
      icon: "lucide:layers",
      label: "材料与价格",
      permission: "l3dp:materials:read",
    },
    {
      key: "customers",
      label: "客户归属",
      icon: "lucide:users",
      permission: "l3dp:customers:read",
    },
    {
      key: "settlements",
      label: "商户周结",
      icon: "lucide:wallet",
      permission: "l3dp:finance:read",
    },
    {
      key: "support",
      label: "客服与评价",
      icon: "lucide:messages-square",
      permission: "l3dp:support:read",
    },
  ].filter((item) => hasAccessByCodes([item.permission])),
);
const active = ref("");
watch(
  available,
  (tabs) => {
    if (!tabs.some((tab) => tab.key === active.value))
      active.value = tabs[0]?.key ?? "";
  },
  { immediate: true },
);
</script>

<template>
  <Page>
    <div class="l3dp-workspace" data-testid="l3dp-workspace">
      <header class="l3dp-page-heading">
        <div>
          <div class="l3dp-eyebrow">
            <span class="l3dp-brand-mark"
              ><IconifyIcon icon="lucide:printer" /></span
            >速立印<span class="opacity-40">/</span>运营工作台
          </div>
          <h1>打印业务管理</h1>
          <p class="l3dp-page-description">
            从审图、生产到交付，在这里处理每一笔打印订单。
          </p>
        </div>
        <div class="l3dp-workflow" aria-label="业务流程">
          <span><IconifyIcon icon="lucide:scan-line" />订单审核</span>
          <IconifyIcon icon="lucide:chevron-right" class="opacity-40" />
          <span><IconifyIcon icon="lucide:package-check" />工厂履约</span>
          <IconifyIcon icon="lucide:chevron-right" class="opacity-40" />
          <span><IconifyIcon icon="lucide:wallet" />商户结算</span>
        </div>
      </header>
      <section class="l3dp-surface">
        <Tabs
          v-if="available.length"
          v-model:active-key="active"
          size="large"
          :destroy-inactive-tab-pane="true"
          class="l3dp-main-tabs"
          data-testid="l3dp-platform-tabs"
        >
          <TabPane v-for="tab in available" :key="tab.key">
            <template #tab
              ><span class="l3dp-nav-label"
                ><IconifyIcon :icon="tab.icon" />{{ tab.label }}</span
              ></template
            >
            <OrderPanel
              v-if="tab.key === 'orders' && active === 'orders'"
              :merchant="false"
            />
            <ShopPanel v-if="tab.key === 'shops' && active === 'shops'" />
            <FactoryPanel
              v-if="tab.key === 'factories' && active === 'factories'"
            />
            <MaterialPanel
              v-if="tab.key === 'materials' && active === 'materials'"
            />
            <CustomerPanel
              v-if="tab.key === 'customers' && active === 'customers'"
            />
            <SettlementPanel
              v-if="tab.key === 'settlements' && active === 'settlements'"
              :merchant="false"
            />
            <SupportPanel
              v-if="tab.key === 'support' && active === 'support'"
            />
          </TabPane>
        </Tabs>
        <Empty
          v-else
          class="py-20"
          description="当前账号尚无打印业务资料的访问权限"
        />
      </section>
    </div>
  </Page>
</template>
