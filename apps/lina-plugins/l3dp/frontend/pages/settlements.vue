<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/settlements",
  title: "商户周结",
};
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import SettlementPanel from "./components/settlement-panel.vue";
</script>

<template>
  <PlatformPage permission="l3dp:finance:read">
    <SettlementPanel :merchant="false" />
  </PlatformPage>
</template>
