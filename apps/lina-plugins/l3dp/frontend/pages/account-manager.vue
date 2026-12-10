<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/account-manager",
  title: "客户经理",
};
</script>
<script setup lang="ts">
import PlatformPage from "./components/platform-page.vue";
import AccountManagerForm from "./components/account-manager-form.vue";
</script>
<template>
  <PlatformPage permission="l3dp:account-manager:read" :fill="false"
    ><AccountManagerForm
  /></PlatformPage>
</template>
