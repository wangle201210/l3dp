<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/pricing", title: "计价配置" };
</script>
<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import PricingPanel from "./components/pricing-panel.vue";
</script>
<template>
  <PlatformPage class="l3dp-pricing-page" permission="l3dp:pricing:read"
    ><PricingPanel
  /></PlatformPage>
</template>
