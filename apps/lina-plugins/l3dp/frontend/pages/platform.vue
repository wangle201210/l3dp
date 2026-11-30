<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/platform",
  title: "打印业务管理",
};
</script>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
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
    { key: "orders", label: "打印订单", permission: "l3dp:orders:read" },
    { key: "shops", label: "商户", permission: "l3dp:shops:read" },
    { key: "factories", label: "工厂", permission: "l3dp:factories:read" },
    {
      key: "materials",
      label: "材料与价格",
      permission: "l3dp:materials:read",
    },
    { key: "customers", label: "客户归属", permission: "l3dp:customers:read" },
    { key: "settlements", label: "商户周结", permission: "l3dp:finance:read" },
    { key: "support", label: "客服与评价", permission: "l3dp:support:read" },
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
  <Page auto-content-height>
    <div
      class="mb-5 flex flex-wrap items-center justify-between gap-4 rounded-xl border border-border bg-card px-6 py-5"
    >
      <div class="flex items-center gap-4">
        <div
          class="flex h-12 w-12 items-center justify-center rounded-xl bg-primary/10 text-primary"
        >
          <IconifyIcon icon="lucide:printer" class="text-2xl" />
        </div>
        <div>
          <h1 class="m-0 text-xl font-semibold tracking-tight">打印业务管理</h1>
          <p class="mb-0 mt-1 text-sm text-muted-foreground">
            维护商户、工厂与材料，让每一笔订单有据可循。
          </p>
        </div>
      </div>
      <span
        class="rounded-full border border-primary/20 bg-primary/5 px-3 py-1 text-xs font-medium text-primary"
        >速立印 · 平台工作台</span
      >
    </div>
    <div class="flex-1 rounded-xl border border-border bg-card px-5 pb-4">
      <Tabs
        v-if="available.length"
        v-model:active-key="active"
        size="large"
        :destroy-inactive-tab-pane="true"
        class="l3dp-tabs"
        data-testid="l3dp-platform-tabs"
      >
        <TabPane v-for="tab in available" :key="tab.key" :tab="tab.label">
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
          <SupportPanel v-if="tab.key === 'support' && active === 'support'" />
        </TabPane>
      </Tabs>
      <Empty
        v-else
        class="py-20"
        description="当前账号尚无打印业务资料的访问权限"
      />
    </div>
  </Page>
</template>
