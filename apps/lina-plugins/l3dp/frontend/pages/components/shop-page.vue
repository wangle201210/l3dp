<script setup lang="ts">
import { i18n } from "@vben/locales";
import { registerPrintingErrorMessages } from "../printing-errors";

// Share the own-shop boundary and disabled-state notice across independent merchant pages.
import type { Shop } from "../catalog-client";
import "../workspace.css";

import { onMounted, ref } from "vue";
import { Page } from "@vben/common-ui";
import { Alert, Button, Empty, Flex, Skeleton } from "ant-design-vue";
import { getMyShop } from "../catalog-client";
import { useOrderAttention } from "../use-order-attention";

registerPrintingErrorMessages(i18n);

withDefaults(defineProps<{ fill?: boolean }>(), { fill: true });
const shop = ref<Shop | null>(null);
useOrderAttention(true, () => shop.value?.id || 0);
const loading = ref(true);
const failed = ref(false);
async function load() {
  loading.value = true;
  failed.value = false;
  try {
    shop.value = await getMyShop();
  } catch {
    failed.value = true;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
</script>

<template>
  <div class="l3dp-workspace" :class="{ 'l3dp-fill-workspace': fill }">
    <Page :auto-content-height="fill">
      <Skeleton v-if="loading" active class="l3dp-surface p-6" />
      <Flex
        v-else-if="shop && !failed"
        component="section"
        vertical
        gap="middle"
        class="l3dp-my-shop l3dp-surface"
        :class="{ 'l3dp-fill-surface': fill }"
      >
        <Alert
          v-if="shop.status !== 'active'"
          type="warning"
          show-icon
          message="门店已停用，已有客户归属与历史收益仍保留。"
        />
        <slot :shop="shop" :reload="load" />
      </Flex>
      <div v-else class="l3dp-surface px-6 py-20">
        <Empty description="暂时无法读取本店信息，请确认账号已关联商户">
          <template #extra
            ><Button type="primary" @click="load">重新加载</Button></template
          >
        </Empty>
      </div>
    </Page>
  </div>
</template>
