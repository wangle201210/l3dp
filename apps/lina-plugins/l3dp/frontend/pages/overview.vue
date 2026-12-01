<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/overview",
  title: "经营看板",
};
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import OverviewPanel from "./components/overview-panel.vue";
</script>

<template>
  <PlatformPage
    title="经营看板"
    description="从真实订单与资金记录了解业务，优先处理当前待办。"
    icon="lucide:chart-no-axes-combined"
    permission="l3dp:dashboard:read"
  >
    <OverviewPanel />
  </PlatformPage>
</template>
