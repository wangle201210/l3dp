<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/orders", title: "打印订单" };
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import OrderPanel from "./components/order-panel.vue";
</script>

<template>
  <PlatformPage
    title="打印订单"
    description="审图、生产与履约集中处理，追踪订单从付款到完成。"
    icon="lucide:clipboard-list"
    permission="l3dp:orders:read"
  >
    <OrderPanel :merchant="false" />
  </PlatformPage>
</template>
