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
  <PlatformPage title="客服与评价" permission="l3dp:support:read">
    <SupportPanel />
  </PlatformPage>
</template>
