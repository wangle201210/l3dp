<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/customers",
  title: "客户管理",
};
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import CustomerPanel from "./components/customer-panel.vue";
</script>

<template>
  <PlatformPage
    title="客户管理"
    description="查看注册、消费记录与首次扫码形成的永久商户归属。"
    icon="lucide:users"
    permission="l3dp:customers:read"
  >
    <CustomerPanel />
  </PlatformPage>
</template>
