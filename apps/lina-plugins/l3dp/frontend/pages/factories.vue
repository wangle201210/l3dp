<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/factories",
  title: "工厂管理",
};
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import FactoryPanel from "./components/factory-panel.vue";
</script>

<template>
  <PlatformPage title="工厂管理" permission="l3dp:factories:read">
    <FactoryPanel />
  </PlatformPage>
</template>
