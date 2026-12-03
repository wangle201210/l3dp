<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/shop/settlements",
  title: "结算收益",
};
</script>

<script setup lang="ts">
import SettlementPanel from "./components/settlement-panel.vue";
import ShopPage from "./components/shop-page.vue";
</script>

<template>
  <ShopPage><SettlementPanel :merchant="true" /></ShopPage>
</template>
