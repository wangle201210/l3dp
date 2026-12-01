<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/shops", title: "商户管理" };
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import ShopPanel from "./components/shop-panel.vue";
</script>

<template>
  <PlatformPage permission="l3dp:shops:read">
    <ShopPanel />
  </PlatformPage>
</template>
