<script setup lang="ts">
// H5 uses the native Ant shell; both clients share one real rendering/lifecycle component.
import type { PreviewFile, PreviewModel } from "./model-preview-file";
import { computed } from "vue";
import { Modal } from "ant-design-vue";
import ModelPreviewContent from "./ModelPreviewContent.vue";
const props = defineProps<{
  model: PreviewModel | null;
  load: (id: number, signal: AbortSignal) => Promise<PreviewFile>;
}>();
const emit = defineEmits<{ close: [] }>();
const title = computed(
  () =>
    props.model?.name ||
    (props.model
      ? `模型 #${props.model.id}.${props.model.extension}`
      : "模型预览"),
);
</script>
<template>
  <Modal
    :open="!!model"
    :title="title"
    :footer="null"
    :width="960"
    @cancel="emit('close')"
    data-testid="l3dp-model-preview"
  >
    <ModelPreviewContent :model="model" :load="load" />
  </Modal>
</template>
