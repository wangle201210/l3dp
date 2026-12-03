<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/shop/qrcode",
  title: "接单码",
};
</script>

<script setup lang="ts">
import ShopPage from "./components/shop-page.vue";
import ShopQRCode from "./components/shop-qrcode.vue";
</script>

<template>
  <ShopPage :fill="false" v-slot="{ shop }"
    ><ShopQRCode :shop="shop"
  /></ShopPage>
</template>
