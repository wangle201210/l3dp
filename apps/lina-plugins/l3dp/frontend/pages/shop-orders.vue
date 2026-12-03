<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/shop/orders",
  title: "客户订单",
};
</script>

<script setup lang="ts">
import OrderPanel from "./components/order-panel.vue";
import ShopPage from "./components/shop-page.vue";
</script>

<template>
  <ShopPage><OrderPanel :merchant="true" /></ShopPage>
</template>
