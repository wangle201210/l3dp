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
  <PlatformPage
    title="工厂管理"
    description="管理合作工厂与取件信息，查看当前生产负载。"
    icon="lucide:factory"
    permission="l3dp:factories:read"
  >
    <FactoryPanel />
  </PlatformPage>
</template>
