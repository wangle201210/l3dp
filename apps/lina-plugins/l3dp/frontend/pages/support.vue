<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/support",
  title: "客服工单",
};
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import TicketPanel from "./components/ticket-panel.vue";
</script>

<template>
  <PlatformPage permission="l3dp:support:read">
    <TicketPanel />
  </PlatformPage>
</template>
