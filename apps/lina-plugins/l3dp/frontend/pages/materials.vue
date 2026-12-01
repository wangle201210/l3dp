<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/materials",
  title: "材料管理",
};
</script>

<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import MaterialPanel from "./components/material-panel.vue";
</script>

<template>
  <PlatformPage title="材料管理" permission="l3dp:materials:read">
    <MaterialPanel />
  </PlatformPage>
</template>
