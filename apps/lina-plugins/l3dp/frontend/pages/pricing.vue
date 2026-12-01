<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/pricing", title: "计价配置" };
</script>
<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import PricingPanel from "./components/pricing-panel.vue";
</script>
<template>
  <PlatformPage permission="l3dp:pricing:read" :fill="false"
    ><PricingPanel
  /></PlatformPage>
</template>
