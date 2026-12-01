<script setup lang="ts">
import { useAccess } from "@vben/access";
import { Page } from "@vben/common-ui";
import { Empty } from "ant-design-vue";
import "../workspace.css";

defineProps<{
  permission: string;
}>();
const { hasAccessByCodes } = useAccess();
</script>

<template>
  <div class="l3dp-workspace" data-testid="l3dp-workspace">
    <Page>
      <section class="l3dp-surface">
        <slot v-if="hasAccessByCodes([permission])" />
        <Empty v-else class="py-20" description="当前账号无此页面的访问权限" />
      </section>
    </Page>
  </div>
</template>
