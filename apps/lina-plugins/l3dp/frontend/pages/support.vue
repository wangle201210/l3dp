<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/support",
  title: "客服与评价",
};
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import SupportPanel from "./components/support-panel.vue";
</script>

<template>
  <PlatformPage
    title="客服与评价"
    description="处理客户咨询和售后，跟进订单评价与平台回复。"
    icon="lucide:messages-square"
    permission="l3dp:support:read"
  >
    <SupportPanel />
  </PlatformPage>
</template>
