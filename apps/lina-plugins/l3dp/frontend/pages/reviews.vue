<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/reviews", title: "订单评价" };
</script>
<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import ReviewPanel from "./components/review-panel.vue";
</script>
<template>
  <PlatformPage permission="l3dp:support:read"><ReviewPanel /></PlatformPage>
</template>
