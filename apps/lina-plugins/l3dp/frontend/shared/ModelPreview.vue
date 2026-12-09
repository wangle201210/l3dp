<script setup lang="ts">
// The native full-height H5 drawer gives the model a usable viewport without manual height calculations.
import type { PreviewFile, PreviewModel } from "./model-preview-file";
import { Drawer } from "ant-design-vue";
import ModelPreviewContent from "./ModelPreviewContent.vue";
defineProps<{
  model: PreviewModel | null;
  load: (id: number, signal: AbortSignal) => Promise<PreviewFile>;
}>();
const emit = defineEmits<{ close: [] }>();
</script>
<template>
  <Drawer
    :open="!!model"
    title="速立印 · 3D预览"
    placement="bottom"
    height="100%"
    destroy-on-close
    :body-style="{
      display: 'flex',
      flexDirection: 'column',
      overflow: 'hidden',
      padding: 0,
    }"
    @close="emit('close')"
    data-testid="l3dp-model-preview"
  >
    <ModelPreviewContent :model="model" :load="load" />
  </Drawer>
</template>
