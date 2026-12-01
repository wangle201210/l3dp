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
  <PlatformPage permission="l3dp:dashboard:read" :fill="false">
    <OverviewPanel />
  </PlatformPage>
</template>
