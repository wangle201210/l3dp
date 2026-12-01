<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/orders", title: "打印订单" };
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import OrderPanel from "./components/order-panel.vue";
</script>

<template>
  <PlatformPage title="打印订单" permission="l3dp:orders:read">
    <OrderPanel :merchant="false" />
  </PlatformPage>
</template>
