<script setup lang="ts">
import { useAccess } from "@vben/access";
import { Page } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import { Empty } from "ant-design-vue";
import "../workspace.css";

defineProps<{
  title: string;
  description: string;
  icon: string;
  permission: string;
}>();
const { hasAccessByCodes } = useAccess();
</script>

<template>
  <Page>
    <div class="l3dp-workspace" data-testid="l3dp-workspace">
      <header class="l3dp-page-heading">
        <div>
          <div class="l3dp-eyebrow">
            <span class="l3dp-brand-mark"><IconifyIcon :icon="icon" /></span
            >速立印<span class="opacity-40">/</span>数字印务
          </div>
          <h1>{{ title }}</h1>
          <p class="l3dp-page-description">{{ description }}</p>
        </div>
        <slot name="extra" />
      </header>
      <section class="l3dp-surface">
        <slot v-if="hasAccessByCodes([permission])" />
        <Empty v-else class="py-20" description="当前账号无此页面的访问权限" />
      </section>
    </div>
  </Page>
</template>
