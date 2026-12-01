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
  <PlatformPage
    title="商户周结"
    description="按商品实付快照核对收益，结算与实际打款分别记录。"
    icon="lucide:wallet"
    permission="l3dp:finance:read"
  >
    <SettlementPanel :merchant="false" />
  </PlatformPage>
</template>
