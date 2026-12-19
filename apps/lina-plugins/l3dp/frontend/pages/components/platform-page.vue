<script setup lang="ts">
import { i18n } from "@vben/locales";
import { registerPrintingErrorMessages } from "../printing-errors";

import { useAccess } from "@vben/access";
import { Page } from "@vben/common-ui";
import { Empty } from "ant-design-vue";
import "../workspace.css";
import { useSupportAttention } from "../use-support-attention";
import { useOrderAttention } from "../use-order-attention";

registerPrintingErrorMessages(i18n);

withDefaults(defineProps<{ permission: string; fill?: boolean }>(), {
  fill: true,
});
const { hasAccessByCodes } = useAccess();
useOrderAttention(false);
useSupportAttention();
</script>

<template>
  <div
    class="l3dp-workspace"
    :class="{ 'l3dp-fill-workspace': fill }"
    data-testid="l3dp-workspace"
  >
    <Page :auto-content-height="fill">
      <section class="l3dp-surface" :class="{ 'l3dp-fill-surface': fill }">
        <slot v-if="hasAccessByCodes([permission])" />
        <Empty v-else class="py-20" description="当前账号无此页面的访问权限" />
      </section>
    </Page>
  </div>
</template>
