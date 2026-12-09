<script setup lang="ts">
// The admin shell uses the host's native nested-modal/focus lifecycle; rendering remains shared with H5.
import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import type { PreviewModel } from "../../shared/model-preview-file";
import ModelPreviewContent from "../../shared/ModelPreviewContent.vue";
import { loadCustomerModelPreview } from "../catalog-client";

const model = ref<PreviewModel | null>(null);
const [Modal, modalApi] = useVbenModal({
  fullscreen: true,
  fullscreenButton: false,
  footer: false,
  destroyOnClose: true,
  onOpenChange(open) {
    model.value = open
      ? (modalApi.getData<{ model: PreviewModel }>()?.model ?? null)
      : null;
  },
});
</script>

<template>
  <Modal
    title="速立印 · 3D预览"
    content-class="flex min-h-0 overflow-hidden p-0"
    data-testid="l3dp-platform-model-preview"
  >
    <ModelPreviewContent :model="model" :load="loadCustomerModelPreview" />
  </Modal>
</template>
