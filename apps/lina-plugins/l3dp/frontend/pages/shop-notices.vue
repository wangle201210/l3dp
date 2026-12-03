<script lang="ts">
export const pluginPageMeta = {
  routePath: "/l3dp/shop/notices",
  title: "平台公告",
};
</script>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";
import { Empty, Skeleton } from "ant-design-vue";
import {
  getPluginStateMap,
  onPluginRegistryChanged,
} from "#/plugins/slot-registry";
import ShopNotices from "./components/shop-notices.vue";
import ShopPage from "./components/shop-page.vue";

const noticeEnabled = ref(false);
const loading = ref(true);
let disposeRegistry: (() => void) | undefined;
async function updateNoticeState() {
  try {
    const state = (await getPluginStateMap()).get("linapro-content-notice");
    const enabledFlag = (value: unknown) =>
      value === true || value === 1 || value === "1";
    noticeEnabled.value =
      !!state &&
      enabledFlag(state.installed) &&
      enabledFlag(state.enabled) &&
      (!state.runtimeState || state.runtimeState === "normal");
  } catch {
    noticeEnabled.value = false;
  } finally {
    loading.value = false;
  }
}
onMounted(() => {
  void updateNoticeState();
  disposeRegistry = onPluginRegistryChanged(updateNoticeState);
});
onBeforeUnmount(() => disposeRegistry?.());
</script>

<template>
  <ShopPage>
    <Skeleton v-if="loading" active class="p-6" />
    <ShopNotices v-else-if="noticeEnabled" />
    <Empty v-else class="py-20" description="平台公告暂未开放" />
  </ShopPage>
</template>
