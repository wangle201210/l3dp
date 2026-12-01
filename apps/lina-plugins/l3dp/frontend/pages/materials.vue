<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/materials",
  title: "材料管理",
};
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import MaterialPanel from "./components/material-panel.vue";
</script>

<template>
  <PlatformPage
    title="材料管理"
    description="维护工艺、材料和精确克价，新价格用于后续报价。"
    icon="lucide:layers"
    permission="l3dp:materials:read"
  >
    <MaterialPanel />
  </PlatformPage>
</template>
