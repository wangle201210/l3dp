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
  <PlatformPage title="客户管理" permission="l3dp:customers:read">
    <CustomerPanel />
  </PlatformPage>
</template>
