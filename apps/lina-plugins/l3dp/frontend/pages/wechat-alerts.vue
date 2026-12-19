<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/wechat-alerts",
  title: "微信提醒",
};
</script>
<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import WechatAlertSettings from "./components/wechat-alert-settings.vue";
</script>
<template>
  <PlatformPage permission="l3dp:wechat-alerts:manage" :fill="false">
    <WechatAlertSettings />
  </PlatformPage>
</template>
