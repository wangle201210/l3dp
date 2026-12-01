<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/pricing", title: "计价配置" };
</script>
<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import PricingPanel from "./components/pricing-panel.vue";
</script>
<template>
  <PlatformPage
    title="计价配置"
    description="设置开机、后处理、运费与加急，成交订单保留当时的完整收费快照。"
    icon="lucide:calculator"
    permission="l3dp:pricing:read"
    ><PricingPanel
  /></PlatformPage>
</template>
